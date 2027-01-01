package plex

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"taste/internal/media"
)

// Server is one server of an account, as plex.tv names it.
type Server struct {
	ID, Name string
	Token    string
	Mine     bool     // it belongs to the account, and isn't only shared with it
	Off      bool     // plex.tv knows that it isn't running
	Ways     []string // its own https addresses, those that are nearer first. HolyArrs can allow each of them
}

// Servers lists the servers an account can use, by name.
func Servers(ctx context.Context, base string, id Identity, token string) ([]Server, error) {
	var all []resource
	if err := account(base, id, token).get(ctx, pathResources, -1, &all); err != nil {
		return nil, tell(err)
	}
	var out []Server
	for _, r := range all {
		if r.Machine != "" && r.Token != "" && slices.Contains(strings.Split(string(r.Kind), ","), "server") {
			out = append(out, Server{ID: string(r.Machine), Name: cmp.Or(string(r.Name), "Plex"), Token: string(r.Token), Mine: r.Mine, Off: r.On != nil && !*r.On, Ways: r.own()})
		}
	}
	slices.SortFunc(out, func(a, b Server) int { return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID)) })
	return out, nil
}

// own gives the server's https addresses with a name in them, because HolyArrs never lets an addon go to a number. Those over
// IPv6 only count when there is no other: few containers have it.
func (r resource) own() []string {
	var ways, six []string
	for _, local := range []bool{r.Near, !r.Near} {
		for _, c := range r.Ways {
			u, err := url.Parse(string(c.URI))
			if err != nil || u.Scheme != "https" || c.Relay || c.Local != local || media.BlockedHost(u.Hostname()) == Unusable {
				continue
			}
			into := &ways
			if c.IPv6 {
				into = &six
			}
			if w := "https://" + strings.ToLower(u.Host); !slices.Contains(*into, w) {
				*into = append(*into, w)
			}
		}
	}
	if len(ways) == 0 {
		return six
	}
	return ways
}

// Open asks at all of a server's addresses at once, without its key, and gives the first where this very server answers.
// Blocked: at least one of them isn't allowed yet. Lost: all are, and the server is at none.
func Open(ctx context.Context, id Identity, s Server) (way string, err error) {
	cx, stop := context.WithCancel(ctx)
	defer stop()
	type said struct {
		way string
		err error
	}
	answers := make(chan said, len(s.Ways))
	for _, w := range s.Ways {
		go func() {
			machine, err := whose(cx, w, id)
			if err == nil && string(machine) != s.ID {
				err = media.Failed{Problem: Lost, Why: "another server is at an address Plex gave"}
			}
			answers <- said{w, err}
		}()
	}
	blocked := false
	for range s.Ways {
		a := <-answers
		if a.err == nil {
			return a.way, nil
		}
		var f media.Failed
		blocked = tell(a.err) == Blocked && !(errors.As(a.err, &f) && f.Never) || blocked
	}
	switch {
	case ctx.Err() != nil:
		return "", Away
	case blocked:
		return "", Blocked
	case s.Off:
		return "", Away
	}
	return "", Lost
}
