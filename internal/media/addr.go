package media

import (
	"cmp"
	"net"
	"net/url"
	"slices"
	"strings"
	"unicode"
)

// Addresses takes a setting apart: one or more addresses with commas or spaces between them. "plex:32400" is fine too.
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
