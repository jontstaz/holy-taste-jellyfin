package holyarrs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/model"
)

const (
	details = "/api/v1/metadata/show/"
	films   = "/api/v1/metadata/movie/"
)

// server is a pretend HolyArrs. It serves testdata/shows and testdata/movies unless answer takes the call.
type server struct {
	*httptest.Server
	mu         sync.Mutex
	calls      []string // path and query, in order of arrival
	open, most int
	slow       time.Duration
	answer     func(w http.ResponseWriter, r *http.Request) bool
}

func serve(t *testing.T, answer func(w http.ResponseWriter, r *http.Request) bool) *server {
	s := &server{answer: answer}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.calls = append(s.calls, r.URL.RequestURI())
		s.open++
		s.most = max(s.most, s.open)
		s.mu.Unlock()
		defer func() { s.mu.Lock(); s.open--; s.mu.Unlock() }()
		time.Sleep(s.slow)
		if r.Header.Get("Authorization") != "Bearer key" {
			w.WriteHeader(401)
			return
		}
		if s.answer != nil && s.answer(w, r) {
			return
		}
		folder := map[string]string{details: "shows", films: "movies"}[strings.TrimSuffix(r.URL.Path, filepath.Base(r.URL.Path))]
		raw, err := os.ReadFile("../../testdata/" + folder + "/" + filepath.Base(r.URL.Path) + ".json")
		if err != nil || folder == "" {
			w.WriteHeader(404)
			return
		}
		w.Write(raw)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *server) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// clock only moves when told to, or when the client waits.
type clock struct {
	mu    sync.Mutex
	at    time.Time
	waits []time.Duration
}

func (k *clock) now() time.Time { k.mu.Lock(); defer k.mu.Unlock(); return k.at }
func (k *clock) pass(d time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.at = k.at.Add(d)
}

func client(s *server, dir string) (*Client, *clock) {
	k := &clock{at: time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)}
	c := New(s.URL, "key", dir)
	c.now = k.now
	c.sleep = func(ctx context.Context, d time.Duration) error {
		k.pass(d)
		k.mu.Lock()
		k.waits = append(k.waits, d)
		k.mu.Unlock()
		return ctx.Err()
	}
	return c, k
}

func body(text string) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, _ *http.Request) bool { fmt.Fprint(w, text); return true }
}

func status(code int) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(code); return true }
}

func ids(shows []model.Show) []string {
	var out []string
	for _, s := range shows {
		out = append(out, s.TMDB)
	}
	return out
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never happened: " + what)
		}
	}
}

func TestShowReadsTheAnswer(t *testing.T) {
	c, _ := client(serve(t, nil), t.TempDir())
	s, err := c.Show(t.Context(), "1396")
	if err != nil {
		t.Fatal(err)
	}
	if s.TMDB != "1396" || s.Kind != "show" || s.Name != "Breaking Bad" || s.Year != 2008 || s.Seasons != 5 || s.Votes != 19417 || s.InLibrary || s.NeverAdd {
		t.Errorf("wrong basics: %+v", s)
	}
	if !strings.HasPrefix(s.Overview, "A stand-in for what Breaking Bad") || !strings.HasSuffix(s.Poster, "/anFx9aTOOYqgS3v7x3R84Kz67ly.jpg") || !strings.HasSuffix(s.Backdrop, "/tsRy63Mu5cu8etL1X7ZLyf7UP1M.jpg") {
		t.Errorf("wrong text or pictures: %+v", s)
	}
	if !slices.Equal(s.Genres, []string{"Drama", "Crime"}) || !slices.Contains(s.Keywords, "drug lord") || !slices.Contains(s.Similar, "60059") {
		t.Errorf("wrong lists: %+v", s)
	}
}

func TestShowIsCached(t *testing.T) {
	s, dir := serve(t, nil), t.TempDir()
	c, _ := client(s, dir)
	first, err := c.Show(t.Context(), "1396")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := c.Show(t.Context(), "1396")
	c, k := client(s, dir) // a restart
	k.pass(29 * 24 * time.Hour)
	kept, _ := c.Show(t.Context(), "1396")
	if !reflect.DeepEqual(first, again) || !reflect.DeepEqual(first, kept) {
		t.Error("a kept copy differs from the answer")
	}
	if n := len(s.seen()); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
	k.pass(2 * 24 * time.Hour)
	if _, err := c.Show(t.Context(), "1396"); err != nil || len(s.seen()) != 2 {
		t.Fatalf("after 31 days: %d requests, want 2 (%v)", len(s.seen()), err)
	}
	if c.Show(t.Context(), "1396"); len(s.seen()) != 2 {
		t.Error("the new copy was not kept")
	}
}

func TestOldCopyWhenHolyArrsIsDown(t *testing.T) {
	s := serve(t, nil)
	c, k := client(s, t.TempDir())
	want, err := c.Show(t.Context(), "1396")
	if err != nil {
		t.Fatal(err)
	}
	k.pass(40 * 24 * time.Hour)
	s.mu.Lock()
	s.answer = status(500)
	s.mu.Unlock()
	if got, err := c.Show(t.Context(), "1396"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("answers 500: got %q, %v", got.Name, err)
	}
	s.Close()
	if got, err := c.Show(t.Context(), "1396"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("not there: got %q, %v", got.Name, err)
	}
	if _, err := c.Show(t.Context(), "1399"); err == nil {
		t.Error("no copy and no answer must be an error")
	}
}

func TestSlowsDownOn429(t *testing.T) {
	left := 2
	s := serve(t, func(w http.ResponseWriter, _ *http.Request) bool {
		if left == 0 {
			return false
		}
		left--
		w.WriteHeader(429)
		return true
	})
	c, k := client(s, "")
	if got, err := c.Show(t.Context(), "1396"); err != nil || got.Name != "Breaking Bad" {
		t.Fatalf("got %q, %v", got.Name, err)
	}
	if len(k.waits) != 2 || k.waits[0] < time.Second || k.waits[1] <= k.waits[0] {
		t.Errorf("waited %v, want two waits, the second longer", k.waits)
	}
}

func TestGivesUpAfterAMinuteInAll(t *testing.T) {
	for _, took := range []time.Duration{0, 9 * time.Second} { // how long HolyArrs takes to refuse
		var k *clock
		s := serve(t, func(w http.ResponseWriter, _ *http.Request) bool { k.pass(took); w.WriteHeader(429); return true })
		c, clk := client(s, "")
		k = clk
		start := k.now()
		if _, err := c.Show(t.Context(), "1396"); err == nil {
			t.Fatal("want an error")
		}
		// HolyArrs counts by the minute, so the last try comes when a minute is over.
		if all := k.now().Sub(start); all < time.Minute || all > time.Minute+took {
			t.Errorf("refusing takes %v: gave up after %v, want a minute", took, all)
		}
		if longest := slices.Max(k.waits); longest > 5*time.Second {
			t.Errorf("waited %v at once, so it notices too late that HolyArrs answers again", longest)
		}
	}
}

func TestAWaitHoldsNoPlace(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasPrefix(r.URL.Path, details) {
			return status(429)(w, r)
		}
		return body(`{"shows":[{"name":"Severance","ids":{"tmdb":"95480"}}]}`)(w, r)
	})
	c, _ := client(s, "")
	waiting := make(chan bool, 9)
	ctx, stop := context.WithCancel(t.Context())
	c.sleep = func(ctx context.Context, _ time.Duration) error { waiting <- true; <-ctx.Done(); return ctx.Err() }
	var all sync.WaitGroup
	for _, id := range []string{"1396", "1399", "1400"} {
		all.Go(func() { c.Show(ctx, id) })
	}
	defer all.Wait()
	defer stop()
	until(t, "three calls wait for HolyArrs", func() bool { return len(waiting) == 3 })
	cx, end := context.WithTimeout(t.Context(), time.Second)
	defer end()
	if found, err := c.Search(cx, "show", "Severance"); err != nil || len(found) != 1 {
		t.Errorf("a search has to wait behind them: %v", err)
	}
}

func TestAWaitEndsWithItsContext(t *testing.T) {
	c := New(serve(t, status(429)).URL, "key", "")
	ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	start := time.Now()
	if _, err := c.Show(ctx, "1396"); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}

func TestNeverMoreThanThreeAtOnce(t *testing.T) {
	s := serve(t, nil)
	s.slow = 10 * time.Millisecond
	c, _ := client(s, t.TempDir())
	files, _ := filepath.Glob("../../testdata/shows/*.json")
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			if i%5 == 0 {
				c.Owned(t.Context())
			} else if _, err := c.Show(t.Context(), strings.TrimSuffix(filepath.Base(files[i]), ".json")); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if len(s.seen()) != 20 || s.most != 3 {
		t.Errorf("%d calls, %d at once; want 20 and 3", len(s.seen()), s.most)
	}
}

func TestSpecialsAreNotASeason(t *testing.T) {
	c, _ := client(serve(t, body(`{"name":"A","seasons":[{"number":0},{"number":1},{"number":2}]}`)), "")
	if s, err := c.Show(t.Context(), "7"); err != nil || s.Seasons != 2 {
		t.Errorf("%d seasons, want 2 (%v)", s.Seasons, err)
	}
}

// The clock was ahead when a copy was made.
func TestACopyFromTheFuture(t *testing.T) {
	for ahead, want := range map[time.Duration]int{time.Hour: 1, 5 * 365 * 24 * time.Hour: 2} { // an hour is no reason to fetch everything again
		s, dir := serve(t, nil), t.TempDir()
		c, k := client(s, dir)
		k.pass(ahead)
		c.Show(t.Context(), "1396")
		c, _ = client(s, dir) // started again with the right clock
		c.Show(t.Context(), "1396")
		if _, err := c.Show(t.Context(), "1396"); err != nil || len(s.seen()) != want {
			t.Errorf("%v ahead: %d requests, want %d (%v)", ahead, len(s.seen()), want, err)
		}
	}
}

func TestPeekNeverAsks(t *testing.T) {
	s, dir := serve(t, nil), t.TempDir()
	c, k := client(s, dir)
	if _, ok := c.Peek("1396"); ok {
		t.Error("found a show nobody fetched")
	}
	want, _ := c.Show(t.Context(), "1396")
	k.pass(90 * 24 * time.Hour)
	if got, ok := c.Peek("1396"); !ok || !reflect.DeepEqual(got, want) {
		t.Error("an old copy is still a copy")
	}
	got, _ := c.Peek("1396")
	got.Genres[0], got.Similar[0] = "changed", "changed"
	if again, _ := c.Peek("1396"); !reflect.DeepEqual(again, want) {
		t.Error("a caller could change the kept copy")
	}
	if n := len(s.seen()); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

func TestPeekGivesSimilarShowsBare(t *testing.T) {
	s, dir := serve(t, nil), t.TempDir()
	c, _ := client(s, dir)
	if _, err := c.Show(t.Context(), "1396"); err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"at once", "after a restart"} {
		b, ok := c.Peek("60059")
		if !ok || b.TMDB != "60059" || b.Kind != "show" || b.Name != "Better Call Saul" || b.Year != 2015 || !strings.HasSuffix(b.Poster, "/fC2HDm5t0kHl7mTm7jxMR31b7by.jpg") || !strings.HasSuffix(b.Backdrop, "/rfxryDIv8huejujg4JueDJx8zCz.jpg") {
			t.Errorf("%s: %v %+v", when, ok, b)
		}
		if b.Votes != 0 || len(b.Keywords) != 0 || b.Similar != nil {
			t.Errorf("%s: a bare show looks like a full one: %+v", when, b)
		}
		c, _ = client(s, dir)
	}
	s.mu.Lock()
	s.answer = body(`{"tmdb_id":"60059","name":"Better Call Saul"}`)
	s.mu.Unlock()
	if _, err := c.Show(t.Context(), "60059"); err != nil || len(s.seen()) != 2 {
		t.Errorf("a bare show must not count as fetched (%v)", err)
	}
	if f, _ := c.Peek("60059"); f.Similar == nil {
		t.Error("a full show without similar ones looks bare")
	}
}

// idle waits until Warm has finished what it started, files included.
func idle(t *testing.T, c *Client) {
	t.Helper()
	until(t, "Warm is done, and every place is free", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return len(c.warming) == 0 && len(c.warm) == 0
	})
}

func TestWarm(t *testing.T) {
	gate := make(chan bool)
	s := serve(t, func(http.ResponseWriter, *http.Request) bool { <-gate; return false })
	t.Cleanup(func() { close(gate) }) // a failure must not leave answers held back
	letOne := func() {
		select {
		case gate <- true:
		case <-time.After(5 * time.Second):
			t.Error("no call is open")
		}
	}
	c, _ := client(s, t.TempDir())
	go letOne()
	c.Show(t.Context(), "1399")
	list := []string{"1396", "1399", "1400", "0000", "1404", "1407", "1408"} // 1399 is kept, 0000 is no id
	c.Warm(t.Context(), list)
	c.Warm(t.Context(), list) // the same again: nothing is asked twice
	clear(list)               // the caller may use its list again
	for i, id := range []string{"1404", "1407", "1408"} {
		until(t, "two calls are open", func() bool { return len(s.seen()) == i+3 })
		time.Sleep(10 * time.Millisecond)
		if n := len(s.seen()); n != i+3 {
			t.Fatalf("%d calls, want %d: more than two at once", n, i+3)
		}
		letOne()
		until(t, id+" is next", func() bool { return slices.Contains(s.seen(), details+id) })
	}
	letOne()
	letOne()
	until(t, "every show is kept", func() bool {
		return !slices.ContainsFunc([]string{"1396", "1400", "1404", "1407", "1408"}, func(id string) bool { s, _ := c.Peek(id); return s.Votes == 0 })
	})
	time.Sleep(10 * time.Millisecond)
	idle(t, c)
	if n := len(s.seen()); n != 6 || s.most != 2 {
		t.Errorf("%d calls, %d at once; want 6 and 2", n, s.most)
	}
}

// HolyArrs allows 600 calls a minute, and the page needs them too.
func TestWarmIsPaced(t *testing.T) {
	var k *clock
	var mu sync.Mutex
	var came []time.Time
	s := serve(t, func(http.ResponseWriter, *http.Request) bool {
		mu.Lock()
		defer mu.Unlock()
		came = append(came, k.now())
		return false
	})
	c, k := client(s, t.TempDir())
	for _, round := range [][]string{{"1396", "1399", "1400", "1404", "1407", "1408", "1415"}, {"1416", "1419", "1420", "1421", "1438", "1668", "1695"}} {
		k.pass(time.Hour) // a quiet hour saves nothing up
		mu.Lock()
		start := k.now()
		came = nil
		mu.Unlock()
		c.Warm(t.Context(), round[:4])
		c.Warm(t.Context(), round[4:]) // both share one pace
		until(t, "all are fetched", func() bool { mu.Lock(); defer mu.Unlock(); return len(came) == len(round) })
		idle(t, c)
		slices.SortFunc(came, time.Time.Compare)
		for i, at := range came {
			if want := time.Duration(i) * time.Second / 5; at.Sub(start) < want {
				t.Errorf("call %d came after %v, want %v or later", i+1, at.Sub(start), want)
			}
		}
	}
}

func TestShowIsNotPaced(t *testing.T) {
	c, k := client(serve(t, nil), "")
	c.next = k.now().Add(time.Hour) // Warm has to wait
	for _, id := range []string{"1396", "1399", "1400", "1404", "1407", "1408", "1415"} {
		if _, err := c.Show(t.Context(), id); err != nil {
			t.Error(err)
		}
	}
	if len(k.waits) != 0 {
		t.Errorf("waited %v", k.waits)
	}
}

func TestWarmStopsWhileWaiting(t *testing.T) {
	s := serve(t, nil)
	c, k := client(s, "")
	c.next = k.now().Add(time.Hour)
	ctx, stop := context.WithCancel(t.Context())
	slept := make(chan bool)
	c.sleep = func(ctx context.Context, _ time.Duration) error { stop(); close(slept); return ctx.Err() }
	c.Warm(ctx, []string{"1396", "1399"})
	select {
	case <-slept:
	case <-time.After(5 * time.Second):
		t.Fatal("did not wait for its turn")
	}
	idle(t, c)
	if n := len(s.seen()); n != 0 {
		t.Errorf("%d calls after the end", n)
	}
}

// While details hang, the same shows are wished for again and again.
func TestWarmDoesNotPileUp(t *testing.T) {
	gate := make(chan bool)
	s := serve(t, func(http.ResponseWriter, *http.Request) bool { <-gate; return false })
	open := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(open)
	c, _ := client(s, t.TempDir())
	list := []string{"1396", "1399", "1400", "1404", "1407", "1408"}
	c.Warm(t.Context(), list)
	until(t, "two calls are open", func() bool { return len(s.seen()) == 2 })
	before := runtime.NumGoroutine()
	for range 200 {
		c.Warm(t.Context(), list)
	}
	time.Sleep(20 * time.Millisecond)
	if more := runtime.NumGoroutine() - before; more > 5 {
		t.Errorf("%d more goroutines wait for the same shows", more)
	}
	open()
	until(t, "all are kept", func() bool { s, _ := c.Peek("1408"); return s.Votes > 0 })
	idle(t, c)
	if n := len(s.seen()); n != len(list) {
		t.Errorf("%d calls for %d shows", n, len(list))
	}
}

func TestWarmStopsWithItsContext(t *testing.T) {
	s := serve(t, nil)
	c, _ := client(s, "")
	ctx, stop := context.WithCancel(t.Context())
	stop()
	c.Warm(ctx, []string{"1396", "1399", "1400"})
	time.Sleep(20 * time.Millisecond)
	if n := len(s.seen()); n != 0 {
		t.Errorf("%d calls after the end", n)
	}
}

func TestOwned(t *testing.T) {
	s := serve(t, body(`{"items":[{"kind":"show","tmdb":"108545","id":1,"state":"owned"},{"kind":"movie","tmdb":"5","id":2,"state":"owned"},{"kind":"show","tmdb":"6","id":3,"state":"wanted"},{"kind":"show","tmdb":"","id":4,"state":"owned"},{"kind":"movie","tmdb":"7","id":5,"state":"wanted"},{"kind":"movie","tmdb":"","id":6,"state":"owned"},{"kind":"artist","tmdb":"8","id":7,"state":"owned"}]}`))
	c, _ := client(s, "")
	got, err := c.Owned(t.Context())
	if err != nil || !reflect.DeepEqual(got, map[string]bool{"108545": true, "m5": true}) || s.seen()[0] != "/api/v1/titles/owned" {
		t.Errorf("%v %v %v", got, err, s.seen())
	}
	c, _ = client(serve(t, status(403)), "")
	if got, err := c.Owned(t.Context()); err == nil {
		t.Errorf("refused, but no error: %v", got)
	}
}

func TestSearch(t *testing.T) {
	s := serve(t, body(`{"shows":[{"name":"Severance","year":2022,"overview":"Mark leads a team.","ids":{"tmdb":"95480"},"poster":"p","backdrop":"b","genres":["Drama"],"score":8.4,"votes":2000,"title_id":16},{"name":"Other","ids":{"tmdb":"7"},"title_id":0},{"name":"No id","ids":{}}]}`))
	c, _ := client(s, "")
	got, err := c.Search(t.Context(), "show", " what & why? ")
	if err != nil || !slices.Equal(ids(got), []string{"95480", "7"}) || s.seen()[0] != "/api/v1/shows/lookup?term=what+%26+why%3F" {
		t.Fatalf("%v %v %v", got, err, s.seen())
	}
	if a := got[0]; a.Name != "Severance" || a.Year != 2022 || a.Overview == "" || a.Poster != "p" || a.Backdrop != "b" || !a.InLibrary || a.Kind != "show" || got[1].InLibrary {
		t.Errorf("%+v", got)
	}
	if p, ok := c.Peek("95480"); !ok || p.Name != "Severance" || p.Votes != 0 || p.Similar != nil {
		t.Errorf("a found show can be drawn, and is bare: %v %+v", ok, p)
	}
	if got, err := c.Search(t.Context(), "show", "  "); err != nil || len(got) != 0 || len(s.seen()) != 1 {
		t.Error("nothing to search for, nothing to ask")
	}
}

func TestByIMDb(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Query().Get("term") == "imdb:tt123" {
			return body(`{"shows":[{"name":"Severance","ids":{"tmdb":"95480"}}]}`)(w, r)
		}
		return body(`{"shows":[]}`)(w, r)
	})
	c, _ := client(s, "")
	if id, err := c.ByIMDb(t.Context(), "tt123"); id != "95480" || err != nil {
		t.Errorf("%q %v", id, err)
	}
	if id, err := c.ByIMDb(t.Context(), "tt9"); id != "" || err != nil {
		t.Errorf("%q %v", id, err)
	}
	if id, err := c.ByIMDb(t.Context(), ""); id != "" || err != nil || len(s.seen()) != 2 {
		t.Errorf("no IMDb id, nothing to ask: %q %v", id, err)
	}
}

func TestLists(t *testing.T) {
	pages := map[string]string{
		"1": `{"items":[{"tmdb_id":"1396","kind":"show","name":"A","year":2001,"poster":"p","backdrop":"b","overview":"o","genres":["Drama"],"in_library":true},{"tmdb_id":"2","kind":"show","name":"B"}],"next":2}`,
		"2": `{"items":[{"tmdb_id":"2","kind":"show","name":"B"},{"tmdb_id":"3","kind":"show","name":"C"}],"next":3}`,
		"3": `{"items":[{"tmdb_id":"4","kind":"show","name":"D"}],"next":4}`,
	}
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		text, ok := pages[r.URL.Query().Get("page")]
		if ok && strings.HasSuffix(r.URL.Path, "/catalog") {
			fmt.Fprint(w, text)
		}
		return ok
	})
	c, _ := client(s, t.TempDir())
	more, err := c.Explore(t.Context(), "show")
	if err != nil || !slices.Equal(ids(more), []string{"1396", "2", "3", "4"}) {
		t.Fatalf("%v %v", ids(more), err)
	}
	if a := more[0]; a.Name != "A" || a.Year != 2001 || a.Poster != "p" || a.Backdrop != "b" || a.Overview != "o" || !slices.Equal(a.Genres, []string{"Drama"}) || !a.InLibrary {
		t.Errorf("%+v", a)
	}
	if b, ok := c.Peek("1396"); !ok || b.Overview != "o" {
		t.Error("a listed show can be drawn without fetching it")
	}
	base := "/api/v1/explore/catalog?type=shows&sort="
	want := []string{base + "score&votes=500&page=1", base + "score&votes=500&page=2", base + "score&votes=500&page=3"}
	if !slices.Equal(s.seen(), want) {
		t.Errorf("asked %v", s.seen())
	}

	delete(pages, "2")
	if got, err := c.Explore(t.Context(), "show"); err != nil || len(got) != 2 {
		t.Errorf("a missing second page must not lose the first: %v %v", ids(got), err)
	}
	pages["1"] = `{"items":[],"next":null}`
	if got, err := c.Explore(t.Context(), "show"); err != nil || len(got) != 0 {
		t.Errorf("%v %v", got, err)
	}
	delete(pages, "1")
	if _, err := c.Explore(t.Context(), "show"); err == nil {
		t.Error("no page at all must be an error")
	}
}

// The first visit offers shows from every decade, at least 100 of them. The best known come first, each only once.
func TestWellKnown(t *testing.T) {
	down := ""
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		q := r.URL.Query()
		if down != "" && strings.Contains(r.URL.RawQuery, down) || q.Get("type") != "shows" || q.Get("sort") != "popular" {
			return false
		}
		from, year := q.Get("from"), 2015
		if q.Get("votes") != "5000" {
			year, _ = strconv.Atoi(cmp.Or(from, "1980")[:4])
			if to := q.Get("to"); from != "" && to != "" && (from[3:] != "0-01-01" || to != from[:3]+"9-12-31") {
				t.Errorf("not a decade: %s", r.URL.RawQuery)
			}
		}
		page, _ := strconv.Atoi(q.Get("page"))
		var items []string
		for i := range 20 {
			id := year*1000 + page*100 + i
			if i == 0 {
				id = 7 // one that is in every list
			}
			items = append(items, fmt.Sprintf(`{"tmdb_id":"%d","kind":"show","name":"S%d","year":%d}`, id, id, year))
		}
		fmt.Fprintf(w, `{"items":[%s],"next":%d}`, strings.Join(items, ","), page+1)
		return true
	})
	c, _ := client(s, "")
	l, err := c.WellKnown(t.Context(), "show")
	decades := map[int]int{}
	for _, d := range l {
		decades[d.Year/10]++
	}
	if err != nil || len(l) < 100 || l[0].TMDB != "7" || l[1].TMDB != "2015101" || len(slices.Compact(slices.Sorted(slices.Values(ids(l))))) != len(l) || len(decades) != 5 {
		t.Errorf("%d shows, %v, %v", len(l), decades, err)
	}
	if n := len(s.seen()); n > 12 || s.most > 3 {
		t.Errorf("%d calls, %d at once", n, s.most)
	}
	down = "votes=5000"
	if got, err := c.WellKnown(t.Context(), "show"); err != nil || len(got) < 80 {
		t.Errorf("one list that is missing must not lose the others: %d, %v", len(got), err)
	}
	down = "votes="
	if _, err := c.WellKnown(t.Context(), "show"); err == nil {
		t.Error("no list at all must be an error")
	}
}

func TestABareShowKeepsItsDescription(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		return strings.HasSuffix(r.URL.Path, "/catalog") && body(`{"items":[{"tmdb_id":"60059","kind":"show","name":"Better Call Saul","overview":"A lawyer."}]}`)(w, r)
	})
	c, _ := client(s, "")
	c.Explore(t.Context(), "show")
	c.Show(t.Context(), "1396") // lists 60059 as similar, without a description
	if b, _ := c.Peek("60059"); b.Overview != "A lawyer." {
		t.Errorf("%+v", b)
	}
}

func TestAnEmptyAnswerIsNotKept(t *testing.T) {
	for _, text := range []string{"", "{}", "<html>"} {
		s := serve(t, body(text))
		c, _ := client(s, t.TempDir())
		if got, err := c.Show(t.Context(), "1396"); err == nil {
			t.Errorf("%q gave %+v", text, got)
		}
		if _, ok := c.Peek("1396"); ok {
			t.Errorf("%q was kept", text)
		}
	}
}

func TestABrokenCopyIsFetchedAgain(t *testing.T) {
	s, dir := serve(t, nil), t.TempDir()
	os.WriteFile(filepath.Join(dir, "1396.json"), []byte(`{"kept_at":"2026-12-2`), 0o600)
	os.WriteFile(filepath.Join(dir, "other.json"), []byte(`{"name":"x"}`), 0o600)
	c, _ := client(s, dir)
	if got, err := c.Show(t.Context(), "1396"); err != nil || got.Name != "Breaking Bad" {
		t.Errorf("%q %v", got.Name, err)
	}
	c, _ = client(s, dir)
	if _, ok := c.Peek("1396"); !ok {
		t.Error("the broken file was not replaced")
	}
}

func TestHalfWrittenFilesAreCleanedUp(t *testing.T) {
	s, dir := serve(t, nil), t.TempDir()
	c, _ := client(s, dir)
	c.Show(t.Context(), "1396")
	os.WriteFile(filepath.Join(dir, "new-123"), []byte(`{"name":"Half`), 0o600) // killed while saving
	c, _ = client(s, dir)
	c.Peek("1396")
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 1 || filepath.Base(left[0]) != "1396.json" {
		t.Errorf("left: %v", left)
	}
}

func TestOnlyNumbersAreIds(t *testing.T) {
	s, dir := serve(t, nil), t.TempDir()
	c, _ := client(s, filepath.Join(dir, "in"))
	for _, id := range []string{"", "0", "../1396", "1396/x", "1396?a", "tt1", "-1", strings.Repeat("9", 30)} {
		if _, err := c.Show(t.Context(), id); err == nil {
			t.Errorf("%q was accepted", id)
		}
	}
	if n := len(s.seen()); n != 0 {
		t.Errorf("%d calls", n)
	}
}

// Callers may log an error, and names, addresses and keys must never be logged.
func TestErrorsTellNothingPrivate(t *testing.T) {
	bad := serve(t, body("<html>"))
	gone := serve(t, nil)
	gone.Close()
	for _, s := range []*server{bad, gone, serve(t, status(500))} {
		c, _ := client(s, "")
		_, err := c.Search(t.Context(), "show", "Severance")
		if err == nil {
			t.Fatal("want an error")
		}
		if text := err.Error(); strings.Contains(text, "Severance") || strings.Contains(text, "127.0.0.1") {
			t.Errorf("tells too much: %s", text)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	c, _ := client(serve(t, nil), "")
	if _, err := c.Show(ctx, "1396"); !errors.Is(err, context.Canceled) {
		t.Errorf("%v, want the caller's own end", err)
	}
}
