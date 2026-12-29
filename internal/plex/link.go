package plex

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// StartLink asks for a code. base is https://plex.tv, or a pretend one in tests.
func StartLink(ctx context.Context, base string, id Identity) (Pin, error) {
	var a pinAnswer
	err := account(base, id, "").send(ctx, "POST", pathPins, -1, &a)
	if err == nil && (a.ID < 1 || a.Code == "") {
		err = failed{problem: Service, why: "POST " + pathPins + ": no code in the answer"}
	}
	if err != nil {
		return Pin{}, tell(err)
	}
	lasts := time.Duration(a.ExpiresIn) * time.Second // by our own clock, which may differ from Plex's
	if lasts <= 0 {
		lasts = 15 * time.Minute
	}
	return Pin{ID: int(a.ID), Code: string(a.Code), Until: time.Now().Add(lasts)}, nil
}

// CheckLink gives the account's token once the code was typed, and "" before that. SignIn means the code ran out: ask for a new one. After Service, just ask again.
func CheckLink(ctx context.Context, base string, id Identity, pin Pin) (string, error) {
	var a pinAnswer
	err := account(base, id, "").get(ctx, pathPins+"/"+strconv.Itoa(pin.ID), -1, &a)
	var f failed
	if errors.As(err, &f) && f.status == 404 || err == nil && a.AuthToken == "" && !pin.Until.IsZero() && time.Now().After(pin.Until) {
		return "", SignIn
	}
	if err != nil {
		return "", tell(err)
	}
	return string(a.AuthToken), nil
}

// Access is one server and how to open it.
type Access struct {
	Token string
	ID    string // the server's machine id
	Way   string // the address the token may go to
}

// Check asks whether a Plex server answers at address, without any token.
func Check(ctx context.Context, address string, id Identity) error {
	if _, err := whose(ctx, address, id); err != nil {
		return tell(err)
	}
	return nil
}

// whose gives the machine id of the server at address. It tells that to anyone, so no token goes there.
func whose(ctx context.Context, address string, id Identity) (text, error) {
	home, err := server(address, id, "")
	if err != nil {
		return "", err
	}
	var a answer
	if err := home.get(ctx, pathIdentity, -1, &a); err != nil {
		var f failed
		if errors.As(err, &f) && f.problem == SignIn { // Plex never asks for one here
			f.problem = Other
			return "", f
		}
		return "", err
	}
	if a.Container.Machine == "" {
		return "", failed{problem: Other, why: "GET " + pathIdentity + ": no machine id in the answer"}
	}
	return a.Container.Machine, nil
}

// ServerToken finds the token for the server at address among the account's servers, by its machine id, and where it may be
// sent: never over the internet in the clear. So plain http is only for a server at home. Any other one is reached by its own
// secure address. With Secure that one doesn't answer yet, and everything in Access is known.
// With Service only plex.tv can't be reached. An older token may be used then, but only if it belongs to the machine id.
func ServerToken(ctx context.Context, base, address string, id Identity, token string) (Access, error) {
	machine, err := whose(ctx, address, id)
	if err != nil {
		return Access{}, tell(err)
	}
	var mine []resource
	if err := account(base, id, token).get(ctx, pathResources, -1, &mine); err != nil {
		if err = tell(err); err == Service {
			return Access{ID: string(machine)}, err
		}
		return Access{}, err
	}
	i := slices.IndexFunc(mine, func(r resource) bool { return r.Machine == machine && r.Token != "" })
	if i < 0 {
		return Access{}, tell(failed{problem: NoAccess, why: "this account has no access to the server at the address"})
	}
	got := Access{Token: string(mine[i].Token), ID: string(machine), Way: address}
	if strings.HasPrefix(address, "https://") || mine[i].atHome(address) {
		return got, nil
	}
	if got.Way = mine[i].secure(); got.Way == "" {
		return Access{ID: got.ID}, tell(failed{problem: Unsafe, why: "this server is not at home and has no secure address"})
	}
	if there, err := whose(ctx, got.Way, id); err != nil {
		return got, tell(failed{problem: Secure, why: "at the secure address, " + err.Error()})
	} else if there != machine {
		return got, tell(failed{problem: Secure, why: "another server is at the secure address"})
	}
	return got, nil
}

// atHome says whether plex.tv counts the server as being where we are, or address as one inside the server's own network.
func (r resource) atHome(address string) bool {
	return r.Near || slices.ContainsFunc(r.Ways, func(c connection) bool {
		return c.Local && Name(string(c.URI)) == Name(address)
	})
}

// secure gives the server's own https address, or "". One that is open to the internet comes first, and IPv4 before IPv6.
func (r resource) secure() (best string) {
	least := 4
	for _, c := range r.Ways {
		u, err := url.Parse(string(c.URI))
		if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), secureNames) || c.Relay {
			continue
		}
		n := 0
		if c.Local {
			n += 2
		}
		if c.IPv6 {
			n++
		}
		if n < least {
			best, least = "https://"+u.Host, n
		}
	}
	return best
}

func account(base string, id Identity, token string) line {
	return line{base: strings.TrimRight(base, "/"), id: id, token: token}
}

func server(address string, id Identity, token string) (line, error) {
	if u, err := url.Parse(address); err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return line{}, failed{problem: Unusable, why: "the address in the settings is not usable"}
	}
	return line{base: address, id: id, token: token, server: true}, nil
}

// Addresses takes the setting apart: one or more addresses with commas or spaces between them. "plex:32400" is fine too.
// One that can't work stays in the list as it was typed, so that the page can say so.
func Addresses(setting string) (list []string) {
	for _, a := range strings.FieldsFunc(setting, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		whole := strings.TrimRight(a, "/")
		if !strings.Contains(whole, "://") {
			whole = "http://" + whole
		}
		if u, err := url.Parse(whole); err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") {
			a = u.Scheme + "://" + strings.ToLower(u.Host) + u.Path
		}
		if !slices.Contains(list, a) {
			list = append(list, a)
		}
	}
	return list
}

// Name is the name and port of an address, the way HolyArrs wants to have them under "Also allow your own server".
func Name(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return address
	}
	return net.JoinHostPort(u.Hostname(), cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[u.Scheme]))
}
