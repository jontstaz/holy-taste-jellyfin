package holyarrs

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const lookup = "/api/v1/shows/lookup?term=tmdb%3A"

// named answers lookups by TMDB id as HolyArrs does. A show that isn't in ids has no IMDb id.
func named(ids map[string]string) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		id, ok := strings.CutPrefix(r.URL.Query().Get("term"), "tmdb:")
		if !ok {
			return false
		}
		return body(`{"source":"tmdb","shows":[{"name":"Other","ids":{"imdb":"tt999","tmdb":"7"}},{"name":"It","ids":{"imdb":"`+ids[id]+`","tmdb":"`+id+`"}}]}`)(w, r)
	}
}

func (s *server) count(part string) (n int) {
	for _, c := range s.seen() {
		if strings.Contains(c, part) {
			n++
		}
	}
	return n
}

func TestIdentifyKeepsTheIDWithTheDetails(t *testing.T) {
	s, dir := serve(t, named(map[string]string{"1396": "tt0903747"})), t.TempDir()
	c, k := client(s, dir)
	for _, id := range []string{"1396", "1399"} {
		if got, err := c.Show(t.Context(), id); err != nil || got.IMDb != "" {
			t.Fatalf("%q %v", got.IMDb, err)
		}
	}
	list := []string{"1396", "60059", "1399", "x"} // 60059 is only known from a list
	for _, when := range []string{"at first", "again", "after a restart"} {
		c.Identify(t.Context(), list)
		idle(t, c)
		if a, _ := c.Peek("1396"); a.IMDb != "tt0903747" || a.Name != "Breaking Bad" || a.Votes != 19417 {
			t.Errorf("%s: %+v", when, a)
		}
		if b, _ := c.Peek("1399"); b.IMDb != "" {
			t.Errorf("%s: %q", when, b.IMDb)
		}
		if n := s.count("lookup"); n != 2 || !slices.Contains(s.seen(), lookup+"1396") { // also for the one that has none
			t.Errorf("%s: %d lookups, %v", when, n, s.seen())
		}
		if when == "again" {
			c, k = client(s, dir)
		}
	}
	k.pass(31 * 24 * time.Hour) // new details, but the id is for ever. One that was missing may be there by now
	for _, id := range []string{"1396", "1399"} {
		if _, err := c.Show(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if a, _ := c.Peek("1396"); a.IMDb != "tt0903747" || s.count(details) != 4 {
		t.Errorf("%q after %d calls for details", a.IMDb, s.count(details))
	}
	c.Identify(t.Context(), list)
	idle(t, c)
	if n := s.count("lookup"); n != 3 {
		t.Errorf("%d lookups", n)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 2 {
		t.Errorf("files: %v", left)
	}
}

func TestIdentifyWithoutAnAnswer(t *testing.T) {
	var mu sync.Mutex
	bad := true
	good := named(map[string]string{"1396": "tt0903747"})
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		defer mu.Unlock()
		if bad && strings.Contains(r.URL.Path, "lookup") {
			return status(500)(w, r)
		}
		return good(w, r)
	})
	c, _ := client(s, "") // keeps nothing on disk
	c.Show(t.Context(), "1396")
	c.Identify(t.Context(), []string{"1396"})
	idle(t, c)
	mu.Lock()
	bad = false
	mu.Unlock()
	c.Identify(t.Context(), []string{"1396"})
	idle(t, c)
	if a, _ := c.Peek("1396"); a.IMDb != "tt0903747" || s.count("lookup") != 2 {
		t.Errorf("%q after %d lookups", a.IMDb, s.count("lookup"))
	}
}

func TestOddIMDbIDsAreNone(t *testing.T) {
	s := serve(t, named(map[string]string{"1396": "0903747", "1399": "tt12\\t9", "1400": "tt0098904"}))
	c, _ := client(s, t.TempDir())
	ids := []string{"1396", "1399", "1400"}
	for _, id := range ids {
		c.Show(t.Context(), id)
	}
	c.Identify(t.Context(), ids)
	idle(t, c)
	for id, want := range map[string]string{"1396": "", "1399": "", "1400": "tt0098904"} {
		if a, _ := c.Peek(id); a.IMDb != want {
			t.Errorf("%s: %q", id, a.IMDb)
		}
	}
}

// Both kinds of lookups share one pace, and the details never wait for more than one id.
func TestIdentifyKeepsThePaceOfWarm(t *testing.T) {
	var k *clock
	var mu sync.Mutex
	var came []time.Time
	open, most := 0, 0
	answer := named(nil)
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		came = append(came, k.now())
		id := strings.Contains(r.URL.Path, "lookup")
		if id {
			open++
			most = max(most, open)
		}
		mu.Unlock()
		if id {
			time.Sleep(3 * time.Millisecond)
			mu.Lock()
			open--
			mu.Unlock()
		}
		return answer(w, r)
	})
	c, k := client(s, t.TempDir())
	first := []string{"1396", "1399", "1400", "1404", "1407", "1408"}
	for _, id := range first {
		c.Show(t.Context(), id)
	}
	k.pass(time.Hour)
	mu.Lock()
	start := k.now()
	came = nil
	mu.Unlock()
	c.Identify(t.Context(), first[:3])
	c.Identify(t.Context(), first) // the same ones aren't asked for twice
	c.Warm(t.Context(), []string{"1416", "1419", "1420", "1421"})
	until(t, "all are there", func() bool { mu.Lock(); defer mu.Unlock(); return len(came) == 10 })
	idle(t, c)
	slices.SortFunc(came, time.Time.Compare)
	for i, at := range came {
		if want := time.Duration(i) * time.Second / 5; at.Sub(start) < want {
			t.Errorf("call %d came after %v, want %v or later", i+1, at.Sub(start), want)
		}
	}
	if most != 1 || s.count("lookup") != 6 {
		t.Errorf("%d ids at once, %d lookups", most, s.count("lookup"))
	}
}
