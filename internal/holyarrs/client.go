// Package holyarrs talks to HolyArrs' own API with the addon's key.
package holyarrs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"taste/internal/model"
)

// Client is safe for use from many goroutines.
type Client struct {
	base, token, dir string
	http             *http.Client
	slots            chan struct{} // at most 3 calls for show details at once; waiting for work is outside it
	now              func() time.Time
	sleep            func(ctx context.Context, d time.Duration) error
	warm             chan struct{} // at most 2 of the slots for Warm
	finding          chan struct{} // of these two, one for Identify
	naming           chan struct{} // and one for Translate: a name is read, so it doesn't wait for a line of ids
	load             sync.Once
	disk             sync.Mutex // held while a kept show changes
	mu               sync.Mutex // guards all below
	kept             map[string]kept
	words            map[string]map[string]spoken // by language, then by show
	bare             map[string]model.Show        // what lists and similar titles tell about shows
	warming          map[string]bool              // in the line of a Warm, or being fetched by one
	next             time.Time                    // when Warm may start its next call
	calls            []call                       // those of the last minute
	attended         time.Time                    // when a page was used last
	seated, waits    bool                         // a page has one of the places in warm, or still waits for it
	parts            map[string]part              // by side
}

// New makes a client. cacheDir keeps show details; empty keeps none.
func New(base, token, cacheDir string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), token: token, dir: cacheDir, http: &http.Client{Transport: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 8}}, slots: make(chan struct{}, 3), now: time.Now,
		sleep: sleep, warm: make(chan struct{}, 2), finding: make(chan struct{}, 1), naming: make(chan struct{}, 1), kept: map[string]kept{}, words: map[string]map[string]spoken{}, bare: map[string]model.Show{}, warming: map[string]bool{}, parts: map[string]part{}}
}

// Do sends one call. The time limit comes from ctx. A status of 400 or more is not an error; into is filled below 300.
func (c *Client) Do(ctx context.Context, method, path string, body, into any) (int, error) {
	var in io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		in = bytes.NewReader(raw)
	}
	r, err := http.NewRequestWithContext(ctx, method, c.base+path, in)
	if err != nil {
		return 0, err
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	if l, ok := ctx.Value(language{}).(string); ok {
		r.Header.Set("X-HolyArrs-Language", l)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	c.mu.Lock()
	now := c.now()
	c.calls = append(c.lately(now), call{now, strings.HasPrefix(path, "/api/v1/plugin-hooks/") || ctx.Value(awaited{}) != nil})
	c.mu.Unlock()
	res, err := c.http.Do(r)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return res.StatusCode, err
	}
	if into != nil && res.StatusCode < 300 && len(raw) > 0 {
		if err := json.Unmarshal(raw, into); err != nil {
			return res.StatusCode, fmt.Errorf("%s: unreadable answer: %w", path, err)
		}
	}
	return res.StatusCode, nil
}

// Aside is Do for what isn't urgent. It takes one of the places for the program's own calls, so that there are never more
// than those and the ones that wait for work: a page needs some of the 8 that may be open.
func (c *Client) Aside(ctx context.Context, method, path string, body, into any) (int, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	return c.Do(ctx, method, path, body, into)
}

// call is one call to HolyArrs. page: it is for a page that waits, or waits itself for the next wish of one.
type call struct {
	at   time.Time
	page bool
}

// awaited is where a context says that a page waits for the answer.
type awaited struct{}

// What the room beside the pages is for, in percent of it, see room.
const (
	newDay     = 100 // the details somebody's new day is made of
	background = 60  // details, ids and names ahead of time
	names      = 25  // names before a page is shown, when several people are busy: they can also come later
)

const lone = 30 // up to so many calls in 20 seconds are the work of one person

// lately gives the calls of the last minute, the first one first. The caller holds mu.
func (c *Client) lately(now time.Time) []call {
	old := 0
	for old < len(c.calls) && now.Sub(c.calls[old].at) >= time.Minute {
		old++
	}
	return c.calls[old:]
}

// Attend says that a page is being used. Until a minute after that it takes one of the two places for calls in the
// background: the page's own calls to HolyArrs count among the 8 that may be open too.
func (c *Client) Attend() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.attended = c.now()
	if c.seated {
		return
	}
	c.seated = true
	select {
	case c.warm <- struct{}{}:
		go c.sit()
	default: // both are taken: turn gives it the next one
		c.waits = true
	}
}

// sit keeps the page's place until nobody used one for a minute.
func (c *Client) sit() {
	for {
		c.mu.Lock()
		left := time.Minute - c.now().Sub(c.attended)
		c.seated = left > 0
		c.mu.Unlock()
		if left <= 0 {
			<-c.warm
			return
		}
		_ = c.sleep(context.Background(), left)
	}
}

// room says how long to wait until one more call fits in that no page waits for, 0 when it does now. HolyArrs allows 600
// calls a minute, and the pages come first: a click whose answer is refused is lost. What they made in the last 20 seconds,
// busy, tells how much they need. Of each second at most 6 count, because one person makes many at a time, and only several
// go on like that. Five times that is kept free, and of the rest up to 580 a part is for this kind of call. 190 always remain,
// because five people who begin at the same time need up to 400 (test/slow/five.mjs). HolyArrs' own minute can begin at any
// time, so it is always the last one that counts. The caller holds mu.
func (c *Client) room(now time.Time, part int) (wait time.Duration, busy int) {
	var made []time.Time // the calls that weren't for a page
	var each [20]int     // those that were, by how many seconds ago
	for _, x := range c.lately(now) {
		if ago := int(max(0, now.Sub(x.at)) / time.Second); !x.page {
			made = append(made, x.at)
		} else if ago < len(each) && each[ago] < 6 {
			each[ago]++
			busy++
		}
	}
	if n := len(made) - max(190, 580-5*busy)*part/100; n >= 0 {
		wait = time.Minute - now.Sub(made[n])
	}
	return wait, busy
}

const again = 5 * time.Second // after so long it is worth a new look: the pages may need less by then

// await waits until there is room for the details of a new day. When that would be too late, it says so at once.
func (c *Client) await(ctx context.Context) error {
	for {
		c.mu.Lock()
		wait, _ := c.room(c.now(), newDay)
		c.mu.Unlock()
		if wait <= 0 {
			return ctx.Err()
		}
		if end, ok := ctx.Deadline(); ok && time.Until(end) < wait {
			return context.DeadlineExceeded
		}
		wait = min(wait, again)
		if err := c.sleep(ctx, wait); err != nil {
			return err
		}
	}
}
