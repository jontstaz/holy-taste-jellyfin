package jellyfin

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
	pageSize  = 500
	mostBytes = 64 << 20
)

// slots keeps it to 3 calls to one server at once, also when two readings overlap. By address.
var slots sync.Map

// line is the conversation with one Jellyfin server.
type line struct {
	base  string
	id    Identity
	token string
}

// get asks for one thing without a body.
func (l line) get(ctx context.Context, path string, into any) error {
	return l.send(ctx, "GET", path, nil, into)
}

// send is for the few calls this package makes: reading, and the sign-in that makes a token.
func (l line) send(ctx context.Context, method, path string, body []byte, into any) error {
	c, _ := slots.LoadOrStore(l.base, make(chan struct{}, 3))
	slot := c.(chan struct{})
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	fail := func(p media.Problem, status int, why string) media.Failed {
		shown := path // a secret in the address stays out of the log
		if i := strings.Index(shown, "secret="); i >= 0 {
			shown = shown[:i] + "secret=..."
		}
		return media.Failed{Problem: p, Status: status, Why: method + " " + shown + ": " + why}
	}
	cx, stop := context.WithTimeout(ctx, callTime)
	defer stop()
	var r *http.Request
	var err error
	if body == nil {
		r, err = http.NewRequestWithContext(cx, method, l.base+path, nil)
	} else {
		r, err = http.NewRequestWithContext(cx, method, l.base+path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	if err != nil {
		return fail(media.Unusable, 0, "not an address")
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Authorization", l.auth())
	r.Header.Set("X-Emby-Authorization", l.auth()) // for Jellyfin before 10.9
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
	if res.StatusCode >= 300 {
		return fail(l.meaning(res.StatusCode), res.StatusCode, "answered "+strconv.Itoa(res.StatusCode))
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
	var shape *json.UnmarshalTypeError // one field of another kind than expected; the rest was read
	if err := json.Unmarshal(raw, into); err != nil && !errors.As(err, &shape) {
		return fail(media.Other, res.StatusCode, "the answer is not JSON")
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

// auth is how the addon introduces itself, and with a token when it has one. Jellyfin reads it from Authorization.
func (l line) auth() string {
	part := func(k, v string) string { return k + `="` + clean(v) + `"` }
	all := []string{part("Client", l.id.Client), part("Device", l.id.Device), part("DeviceId", l.id.ID), part("Version", l.id.Version)}
	if l.token != "" {
		all = append(all, part("Token", l.token))
	}
	return "MediaBrowser " + strings.Join(all, ", ")
}

// clean takes out what would end a value in the header, or a part of it.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == ',' || r == '\\' || r < ' ' {
			return -1
		}
		return r
	}, s)
}

func server(address string, id Identity, token string) (line, error) {
	if u, err := url.Parse(address); err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return line{}, media.Failed{Problem: media.Unusable, Why: "the address in the settings is not usable"}
	}
	return line{base: address, id: id, token: token}, nil
}

// query escapes a value for the address.
func query(s string) string { return url.QueryEscape(s) }

// quote writes a string as JSON, for a body.
func quote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

// isJellyfin says whether a server's own product name is Jellyfin's.
func isJellyfin(product media.Text) bool {
	return strings.Contains(strings.ToLower(string(product)), "jellyfin")
}
