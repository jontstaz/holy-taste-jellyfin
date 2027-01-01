package plex

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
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

// line is one side of the conversation: plex.tv or the person's own server.
type line struct {
	base   string
	id     Identity
	token  string
	server bool
}

// tell writes down what went wrong and gives the caller the problem.
func tell(err error) error { return media.Tell("plex", err) }

// get asks for one thing. page is the first item wanted, or -1 for an answer without pages.
func (l line) get(ctx context.Context, path string, page int, into any) error {
	return l.send(ctx, "GET", path, page, into)
}

// send is for get and StartLink only: nothing but GET may ever go to the server.
func (l line) send(ctx context.Context, method, path string, page int, into any) error {
	if l.server {
		c, _ := slots.LoadOrStore(l.base, make(chan struct{}, 3))
		slot := c.(chan struct{})
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	fail := func(p media.Problem, status int, why string) media.Failed {
		if p == Away && !l.server {
			p = Service
		}
		return media.Failed{Problem: p, Status: status, Why: method + " " + path + ": " + why}
	}
	cx, stop := context.WithTimeout(ctx, callTime)
	defer stop()
	r, err := http.NewRequestWithContext(cx, method, l.base+path, nil)
	if err != nil {
		return fail(Unusable, 0, "not an address")
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set(headerClient, l.id.ClientID)
	r.Header.Set(headerProduct, l.id.Product)
	if l.token != "" {
		r.Header.Set(headerToken, l.token)
	}
	if page >= 0 {
		r.Header.Set(headerStart, strconv.Itoa(page))
		r.Header.Set(headerSize, strconv.Itoa(pageSize))
	}
	res, err := media.Client.Do(r)
	if err != nil {
		var cert *tls.CertificateVerificationError
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return ctx.Err()
		case l.server && errors.Is(err, media.ErrBlocked):
			f := fail(media.BlockedHost(r.URL.Hostname()), 0, media.ErrBlocked.Error())
			f.Never = errors.Is(err, media.ErrNever)
			return f
		case l.server && (errors.As(err, &cert) || errors.Is(err, http.ErrSchemeMismatch)):
			return fail(HTTPS, 0, "https does not work there")
		}
		return fail(Away, 0, "no answer")
	}
	defer res.Body.Close()
	if res.StatusCode == 403 && l.server { // with nothing in it, it is HolyArrs' own answer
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
		return fail(Away, 0, "the answer broke off")
	}
	if len(raw) == mostBytes {
		return fail(Away, res.StatusCode, "the answer is too big")
	}
	var shape *json.UnmarshalTypeError // one field of another kind than expected; the rest was read
	if err := json.Unmarshal(raw, into); err != nil && !errors.As(err, &shape) {
		return fail(l.meaning(404), res.StatusCode, "the answer is not JSON")
	}
	if a, ok := into.(*answer); ok && a.Container == nil {
		return fail(Other, res.StatusCode, "the answer is not from a Plex server")
	}
	return nil
}

// meaning turns a status into what the person can do about it.
func (l line) meaning(status int) Problem {
	switch {
	case status == 401:
		return SignIn
	case status >= 500 || status == 408 || status == 429:
		return Away
	case l.server:
		return Other
	case status == 403:
		return SignIn
	}
	return Away
}

// all goes through every page of a list.
func (l line) all(ctx context.Context, path string, each func(item)) error {
	for from := 0; ; {
		var a answer
		if err := l.get(ctx, path, from, &a); err != nil {
			return err
		}
		got := len(a.Container.Items)
		for _, it := range a.Container.Items {
			each(it)
		}
		from += got
		total := int(a.Container.Total)
		if got == 0 || total > 0 && from >= total || total == 0 && got != pageSize {
			return nil
		}
	}
}
