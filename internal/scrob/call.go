package scrob

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"taste/internal/media"
)

const (
	callTime  = 30 * time.Second
	pageSize  = 100
	mostBytes = 64 << 20
)

// slots keeps it to 3 calls to one server at once, also when two readings overlap. By address.
var slots sync.Map

// line is the conversation with one Scrob instance. Its API lives under /api/proxy, which the server in front of the
// program's side of Scrob passes on to the program.
type line struct {
	base  string
	token string
}

// get asks for one thing without a body.
func (l line) get(ctx context.Context, path string, into any) error {
	return l.send(ctx, "GET", path, nil, into)
}

// send is for the few calls this package makes: reading, and the sign-in that makes a token.
func (l line) send(ctx context.Context, method, path string, body any, into any) error {
	c, _ := slots.LoadOrStore(l.base, make(chan struct{}, 3))
	slot := c.(chan struct{})
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	fail := func(p media.Problem, status int, why string) media.Failed {
		return media.Failed{Problem: p, Status: status, Why: method + " " + path + ": " + why}
	}
	cx, stop := context.WithTimeout(ctx, callTime)
	defer stop()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fail(media.Unusable, 0, "not something to send")
		}
		reader = bytes.NewReader(raw)
	}
	r, err := http.NewRequestWithContext(cx, method, l.base+path, reader)
	if err != nil {
		return fail(media.Unusable, 0, "not an address")
	}
	r.Header.Set("Accept", "application/json")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if l.token != "" {
		r.Header.Set("Authorization", "Bearer "+l.token)
	}
	res, err := media.Client.Do(r)
	if err != nil {
		var cert *tls.CertificateVerificationError
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return ctx.Err()
		case errors.Is(err, media.ErrBlocked):
			f := fail(media.BlockedHost(r.URL.Hostname()), 0, media.ErrBlocked.Error())
			f.Never = errors.Is(err, media.ErrNever)
			return f
		case errors.As(err, &cert) || errors.Is(err, http.ErrSchemeMismatch):
			return fail(media.HTTPS, 0, "https does not work there")
		}
		return fail(media.Away, 0, "no answer")
	}
	defer res.Body.Close()
	if res.StatusCode == 403 { // with nothing in it, it is HolyArrs' own answer
		if some, _ := io.ReadAll(io.LimitReader(res.Body, 1)); len(some) == 0 {
			return fail(media.BlockedHost(r.URL.Hostname()), 0, media.ErrBlocked.Error())
		}
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, mostBytes))
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return ctx.Err()
		}
		return fail(media.Away, 0, "the answer broke off")
	}
	if len(raw) == mostBytes {
		return fail(media.Away, res.StatusCode, "the answer is too big")
	}
	// An answer that says no is still read: a token answer that says what went wrong (a code nobody typed yet, a
	// refresh token that was used before) comes as a 400, with the reason in it.
	if res.StatusCode >= 300 {
		bad := fail(l.meaning(res.StatusCode), res.StatusCode, "answered "+strconv.Itoa(res.StatusCode))
		if into != nil {
			_ = json.Unmarshal(raw, into)
		}
		return bad
	}
	if into != nil {
		var shape *json.UnmarshalTypeError // one field of another kind than expected; the rest was read
		if err := json.Unmarshal(raw, into); err != nil && !errors.As(err, &shape) {
			return fail(media.Other, res.StatusCode, "the answer is not JSON")
		}
	}
	return nil
}

// meaning turns a status into what the person can do about it.
func (l line) meaning(status int) media.Problem {
	switch {
	case status == 401:
		return SignIn
	case status >= 500 || status == 408 || status == 429:
		return Away
	}
	return media.Other
}

func server(address string, token string) (line, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return line{}, media.Failed{Problem: media.Unusable, Why: "the address in the settings is not usable"}
	}
	return line{base: strings.TrimRight(address, "/") + apiBase, token: token}, nil
}

// apiBase is where Scrob's API lives: the page in front of its program hands /api/proxy on.
const apiBase = "/api/proxy"
