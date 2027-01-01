package media

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ErrBlocked is what the way out says when HolyArrs let nothing through.
var ErrBlocked = errors.New("HolyArrs let nothing through")

// ErrNever is for an address HolyArrs lets no addon go to, whatever is allowed: its own computer's.
var ErrNever = fmt.Errorf("%w, and never will", ErrBlocked)

// Transport goes out through HolyArrs, which tells an addon the way in HTTP_PROXY and HTTPS_PROXY. When it refuses, the
// answer to an http call is its 403, and for https the way isn't opened at all.
func Transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
		if res.StatusCode == 403 && res.Header.Get("X-HolyArrs-Refused") == "name points to a private or local address" {
			return ErrNever
		} else if res.StatusCode == 403 {
			return ErrBlocked
		}
		return nil
	}
	return t
}

// Client never follows a redirect, because that would carry a token to another address.
var Client = &http.Client{Transport: Transport(), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Failed is one call that went wrong. Why is for the log and holds no address, name or token.
type Failed struct {
	Problem Problem
	Status  int // 0 when no answer came
	Why     string
	Never   bool // allowing it in HolyArrs would change nothing
}

func (f Failed) Error() string { return f.Why }

// Tell writes down what went wrong and gives the caller the problem, or Away when the caller stopped. Who is the kind
// of server, such as "plex", and stands before what went wrong in the log.
func Tell(who string, err error) error {
	var f Failed
	if !errors.As(err, &f) { // the caller stopped
		return Away
	}
	log.Printf("%s: %s", who, f.Why)
	return f.Problem
}

// BlockedHost tells apart what the owner can allow in HolyArrs and what it never lets an addon reach: numbers and this
// computer.
func BlockedHost(host string) Problem {
	last := host[strings.LastIndexByte(host, '.')+1:]
	if _, err := strconv.ParseUint(last, 0, 64); err == nil || strings.Contains(host, ":") || last == "localhost" {
		return Unusable
	}
	return Blocked
}
