package holyarrs

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

// still is a clock that stands until the test moves it. Whoever waits goes on when their time has come.
type still struct {
	mu    sync.Mutex
	at    time.Time
	waits map[chan struct{}]time.Time
}

func (k *still) now() time.Time { k.mu.Lock(); defer k.mu.Unlock(); return k.at }
func (k *still) waiting() int   { k.mu.Lock(); defer k.mu.Unlock(); return len(k.waits) }
func (k *still) pass(d time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.at = k.at.Add(d)
	for up, until := range k.waits {
		if !until.After(k.at) {
			close(up)
			delete(k.waits, up)
		}
	}
}

func (k *still) sleep(ctx context.Context, d time.Duration) error {
	up := make(chan struct{})
	k.mu.Lock()
	k.waits[up] = k.at.Add(d)
	k.mu.Unlock()
	select {
	case <-up:
		return nil
	case <-ctx.Done():
		k.mu.Lock()
		defer k.mu.Unlock()
		delete(k.waits, up)
		return ctx.Err()
	}
}

// held is a client with such a clock. What still waits at the end of the test stops then.
func held(t *testing.T, s *server) (*Client, *still) {
	k := &still{at: time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC), waits: map[chan struct{}]time.Time{}}
	c := New(s.URL, "key", "")
	c.now, c.sleep = k.now, k.sleep
	return c, k
}

// quiet gives everything that could happen now the time to happen.
func quiet() { time.Sleep(20 * time.Millisecond) }

const (
	pageCall = "/api/v1/plugin-hooks/pages"
	ownCall  = "/spent"
)

// spend makes n calls. The server has to answer them.
func spend(t *testing.T, c *Client, path string, n int) {
	t.Helper()
	for range n {
		if _, err := c.Do(t.Context(), "GET", path, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
}

// crowd is what the pages of several people need: some calls in each of the last 20 seconds.
func crowd(t *testing.T, c *Client, k *still, each int) {
	t.Helper()
	for range 20 {
		k.pass(time.Second)
		spend(t, c, pageCall, each)
	}
}

func spending(w http.ResponseWriter, r *http.Request) bool {
	return (r.URL.Path == ownCall || r.URL.Path == pageCall) && status(204)(w, r)
}

// fit is how many calls of a kind may be made in a minute in which the pages need so many in 20 seconds.
func fit(pages, part int) int { return max(190, 580-5*pages) * part / 100 }

// HolyArrs allows 600 calls a minute, and the pages come first. The less urgent a call is, the earlier it waits: names that
// can come later, then the background, then the details of a new day. What a page waits for never does.
func TestPagesComeBeforeTheBackground(t *testing.T) {
	s := serve(t, spending)
	c, k := held(t, s)
	crowd(t, c, k, 2) // two people
	n, own := 40, 0
	upTo := func(part int) { // as many own calls as there may be, less one
		t.Helper()
		more := fit(40, part) - 1 - own
		spend(t, c, ownCall, more)
		n, own = n+more, own+more
	}
	made := func(what string, least, most int) {
		t.Helper()
		d := len(s.seen()) - n
		if d < least || d > most {
			t.Errorf("%s: %d calls, want %d to %d", what, d, least, most)
		}
		n, own = n+d, own+d
	}

	c.Show(t.Context(), "1396")
	made("details", 1, 1)
	upTo(names)
	c.TranslateNow(t.Context(), "pl", []string{"m603", "m604", "m605", "m348", "m679", "m218", "m280", "m78"})
	made("names, with room for one", 1, cap(c.slots)+1) // or as many as are asked for side by side

	upTo(background)
	c.Warm(t.Context(), []string{"1399", "1400"})
	until(t, "the second one waits", func() bool { return len(s.seen()) == n+1 && k.waiting() == 1 })
	made("the background, with room for one", 1, 1)

	upTo(newDay)
	over, stop := context.WithCancel(t.Context())
	stop()
	if _, err := c.Show(over, "m603"); err == nil {
		t.Error("whoever has no more time got details")
	}
	made("nobody waits any more", 0, 0)
	if _, err := c.Show(t.Context(), "m603"); err != nil {
		t.Error("the details of a new day waited:", err)
	}
	made("a new day, with room for one", 1, 1)
	soon, stop := context.WithTimeout(t.Context(), 6*time.Second)
	defer stop()
	begin := time.Now()
	if _, err := c.Show(soon, "m604"); err == nil || time.Since(begin) > time.Second {
		t.Errorf("%v after %v: it can't be had in time, and that is known at once", err, time.Since(begin))
	}
	made("a new day, without room", 0, 0)
	_, _ = c.Search(t.Context(), "movie", "matrix") // it finds nothing here
	made("a search", 1, 1)
	if _, err := c.ShowNow(soon, "m604"); err != nil {
		t.Error("someone answered this one, and its details waited:", err)
	}
	made("the details of what someone just answered", 1, 1)

	until(t, "the background goes on", func() bool { k.pass(time.Second); return s.count("1400") == 1 })
	idle(t, c)
}

// The more the pages need, the less is left for everything else, and the background slows down as well.
func TestBusyPagesLeaveLessForTheRest(t *testing.T) {
	s := serve(t, spending)
	c, k := held(t, s)
	crowd(t, c, k, 7) // five people
	spend(t, c, ownCall, fit(120, background))
	n := len(s.seen())
	c.Warm(t.Context(), []string{"1399"})
	until(t, "the background waits", func() bool { return k.waiting() == 1 })
	c.TranslateNow(t.Context(), "pl", []string{"m603"})
	if d := len(s.seen()) - n; d != 0 {
		t.Errorf("%d calls that can wait", d)
	}
	spend(t, c, ownCall, 190-fit(120, background)-1)
	if _, err := c.Show(t.Context(), "m603"); err != nil {
		t.Error("a new day has to get its share:", err)
	}
	n = len(s.seen())
	soon, stop := context.WithTimeout(t.Context(), 6*time.Second)
	defer stop()
	if _, err := c.Show(soon, "m604"); err == nil || len(s.seen()) != n {
		t.Error("more than its share")
	}
	k.pass(time.Minute)
	until(t, "it goes on when the pages are quiet", func() bool { k.pass(time.Second); return s.count("1399") == 1 })
	idle(t, c)

	for each, slower := range map[int]time.Duration{1: 1, 2: 2, 9: 3} {
		c, k = held(t, s)
		crowd(t, c, k, each)
		c.Warm(t.Context(), []string{"1400", "1404", "1407"})
		was, began := s.count("1407"), k.now()
		until(t, "all three", func() bool { k.pass(20 * time.Millisecond); time.Sleep(time.Millisecond); return s.count("1407") > was })
		if d := k.now().Sub(began); d < 2*slower*pace-50*time.Millisecond || each == 1 && d > 3*pace {
			t.Errorf("%d calls a second for pages: three in %v", each, d)
		}
		idle(t, c)
	}
}

// Someone alone doesn't wait for the names they are about to read, however much the background has done. A page that opens
// makes many calls at a time, and that is no crowd yet.
func TestOnePersonGetsTheNamesAtOnce(t *testing.T) {
	s := serve(t, spending)
	c, k := held(t, s)
	spend(t, c, ownCall, fit(0, background))
	k.pass(time.Second)
	spend(t, c, pageCall, 40)
	k.pass(time.Second)
	spend(t, c, pageCall, 40)
	n := len(s.seen())
	c.TranslateNow(t.Context(), "pl", []string{"m603", "m604", "m605"})
	if d := len(s.seen()) - n; d != 3 {
		t.Errorf("%d of 3 names", d)
	}
}

// 8 calls may be open at once. 4 of them wait for work, and the page needs some for itself.
func TestThePagesHaveRoom(t *testing.T) {
	gate := make(chan bool)
	s := serve(t, func(http.ResponseWriter, *http.Request) bool { <-gate; return false })
	t.Cleanup(sync.OnceFunc(func() { close(gate) }))
	c, k := held(t, s)
	open := func() int { s.mu.Lock(); defer s.mu.Unlock(); return s.open }
	settle := func() { // as much as the pace allows, for two seconds
		for range 10 {
			k.pass(pace)
			time.Sleep(3 * time.Millisecond)
		}
	}
	is := func(when string, want int) {
		t.Helper()
		if settle(); open() != want {
			t.Errorf("%s: %d open, want %d", when, open(), want)
		}
	}
	one := func() { gate <- true }

	c.Attend()
	c.Warm(t.Context(), []string{"1396", "1399", "1400", "1404", "1407", "1408", "1415", "1416", "1419", "1420"})
	is("while a page is used", 1)
	one()
	is("the next one", 1)
	k.pass(40 * time.Second)
	c.Attend()
	k.pass(40 * time.Second)
	is("it is still used", 1)
	k.pass(20 * time.Second)
	is("a minute later", 2)
	one()
	is("and from then on", 2)
	c.Attend() // two are open, and end when they end
	c.Attend()
	one()
	is("used again", 1)
	one()
	is("one after the other", 1)
	k.pass(time.Minute)
	is("a minute later again", 2)
}

// Both places can be taken by calls that only wait for the minute to end. A page that is opened then still gets one.
func TestAPageComesBeforeCallsThatWait(t *testing.T) {
	gate := make(chan bool)
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		if spending(w, r) {
			return true
		}
		<-gate
		return false
	})
	t.Cleanup(func() { close(gate) })
	c, k := held(t, s)
	spend(t, c, ownCall, fit(0, background))
	c.Warm(t.Context(), []string{"1396"})
	c.Warm(t.Context(), []string{"1399"})
	until(t, "both wait", func() bool { return k.waiting() == 2 })
	k.pass(30 * time.Second)
	c.Attend()
	k.pass(30 * time.Second)
	for range 10 {
		k.pass(pace)
		time.Sleep(3 * time.Millisecond)
	}
	if n := s.count(details); n != 1 {
		t.Errorf("%d open, want 1", n)
	}
}
