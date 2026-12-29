package holyarrs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/model"
)

const (
	filmLookup = "/api/v1/titles/lookup?term=tmdb%3A"
	aDay       = 24 * time.Hour
)

// replies is what a pretend HolyArrs says by path, and by term for a lookup. It can change on the way. What isn't in it comes from testdata.
type replies struct {
	mu   sync.Mutex
	said map[string]string // a number is a status
}

func (r *replies) set(path, text string) { r.mu.Lock(); defer r.mu.Unlock(); r.said[path] = text }
func (r *replies) answer(w http.ResponseWriter, q *http.Request) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	text, ok := r.said[cmp.Or(q.URL.Query().Get("term"), q.URL.Path)]
	var code int
	if n, _ := fmt.Sscanf(text, "%d", &code); n == 1 {
		w.WriteHeader(code)
		return true
	}
	fmt.Fprint(w, text)
	return ok
}

func saying(t *testing.T, said map[string]string) (*replies, *server) {
	r := &replies{said: said}
	return r, serve(t, r.answer)
}

// film is a movie as a lookup by its number tells it. more is what it says about a series.
func film(number, more string) string {
	return `{"movies":[{"name":"It","ids":{"imdb":"tt0133093","tmdb":"` + number + `"}` + more + `}]}`
}

const (
	alone    = `,"collection_known":true`
	inSeries = `,"collection_known":true,"collection":{"id":"9","name":"Its Collection"}`
)

func TestAMovieInFull(t *testing.T) {
	s, dir := serve(t, nil), t.TempDir()
	c, _ := client(s, dir)
	m, err := c.Show(t.Context(), "m603")
	if err != nil || !slices.Equal(s.seen(), []string{films + "603"}) {
		t.Fatalf("%v, asked %v", err, s.seen())
	}
	if m.TMDB != "m603" || m.Kind != "movie" || m.Name != "The Matrix" || m.Year != 1999 || m.Minutes != 136 || m.Votes != 29654 || m.Seasons != 0 || m.InLibrary || m.NeverAdd || m.Soon || m.Unsure {
		t.Errorf("wrong basics: %+v", m)
	}
	if !slices.Equal(m.Series, []string{"m603", "m604", "m605", "m624860"}) || !slices.Contains(m.Keywords, "dystopia") {
		t.Errorf("wrong lists: %+v", m)
	}
	if len(m.Similar) < 5 || slices.ContainsFunc(m.Similar, func(id string) bool { return model.Kind(id) != "movie" || !model.IsID(id) }) {
		t.Errorf("similar: %v", m.Similar)
	}
	for _, when := range []string{"at once", "after a restart"} {
		if b, ok := c.Peek("m604"); !ok || b.Kind != "movie" || b.Name != "The Matrix Reloaded" || b.Year != 2003 || b.Poster == "" || b.Similar != nil {
			t.Errorf("%s, another film of the series: %v %+v", when, ok, b)
		}
		if got, _ := c.Peek("m603"); !reflect.DeepEqual(got, m) {
			t.Errorf("%s: %+v", when, got)
		}
		c, _ = client(s, dir)
	}
}

// A show and a movie can have the same number.
func TestSameNumberTwoFiles(t *testing.T) {
	_, s := saying(t, map[string]string{"tmdb:1396": `{"shows":[{"ids":{"imdb":"tt0903747","tmdb":"1396"}}],"movies":[{"ids":{"imdb":"tt0072443","tmdb":"1396"},"collection_known":true}]}`})
	dir := t.TempDir()
	c, _ := client(s, dir)
	both := []string{"1396", "m1396"}
	c.Warm(t.Context(), both)
	idle(t, c)
	c.Identify(t.Context(), both)
	idle(t, c)
	for _, when := range []string{"at once", "after a restart"} {
		show, _ := c.Peek("1396")
		film, _ := c.Peek("m1396")
		if show.Name != "Breaking Bad" || show.Kind != "show" || show.Seasons != 5 || show.IMDb != "tt0903747" || film.Name != "Mirror" || film.Kind != "movie" || film.Minutes == 0 || film.IMDb != "tt0072443" {
			t.Errorf("%s: %+v and %+v", when, show, film)
		}
		c, _ = client(s, dir)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "m1396.json")); !strings.Contains(string(raw), `"tmdb_id":"m1396"`) {
		t.Error("the file doesn't hold the title's id")
	}
	if s.count(details+"1396") != 1 || s.count(films+"1396") != 1 || s.count(lookup+"1396") != 1 || s.count(filmLookup+"1396") != 1 || len(s.seen()) != 4 {
		t.Errorf("asked %v", s.seen())
	}
}

// Nothing is suggested before it is out. Without a word about that, only one from an earlier year is out for sure.
func TestNotOutYet(t *testing.T) {
	c, _ := client(serve(t, nil), "")
	if m, err := c.Show(t.Context(), "m99000001"); err != nil || !m.Soon {
		t.Errorf("Post Production: %+v, %v", m, err)
	}
	for text, want := range map[string]bool{
		`"status":"Released","year":2026`: false, `"status":"Released"`: false, `"status":"Planned","year":2020`: true, `"status":"Canceled"`: true,
		`"year":2025`: false, `"year":2026`: true, `"year":2027`: true, `"year":0`: true,
	} {
		c, _ := client(serve(t, body(`{"name":"A",`+text+`}`)), "")
		if m, err := c.Show(t.Context(), "m7"); err != nil || m.Soon != want {
			t.Errorf("%s: %v, %v", text, m.Soon, err)
		}
		if s, _ := c.Show(t.Context(), "7"); s.Soon {
			t.Errorf("a show with %s", text)
		}
	}
}

// step asks for the ids again, as the pages do every ten minutes, and gives what is known then.
func step(t *testing.T, c *Client, id string) model.Show {
	t.Helper()
	for range 2 {
		c.Identify(t.Context(), []string{id})
		idle(t, c)
	}
	m, _ := c.Peek(id)
	return m
}

// 13155 is a sequel, and its details name no series.
func TestASequelWithoutASeriesIsUnsure(t *testing.T) {
	const id, path = "m13155", films + "13155"
	begin := func(t *testing.T, lookup string) (*replies, *server, string, *Client, *clock) {
		r, s := saying(t, map[string]string{"tmdb:13155": lookup})
		dir := t.TempDir()
		c, k := client(s, dir)
		if m, err := c.Show(t.Context(), id); err != nil || !m.Unsure || len(m.Series) != 0 {
			t.Fatalf("%+v, %v", m, err)
		}
		return r, s, dir, c, k
	}
	again := func(s *server, dir string, k *clock) (*Client, *clock) { // a restart, at the same time of day
		c, k2 := client(s, dir)
		k2.pass(k.now().Sub(k2.now()))
		return c, k2
	}

	t.Run("a lookup says there is none", func(t *testing.T) {
		_, s, dir, c, k := begin(t, film("13155", alone))
		if m := step(t, c, id); m.Unsure || m.IMDb != "tt0133093" {
			t.Errorf("%+v", m)
		}
		c, k = again(s, dir, k)
		k.pass(3 * aDay)
		if m := step(t, c, id); m.Unsure || s.count("lookup") != 1 || s.count(path) != 1 {
			t.Errorf("unsure: %v, asked %v", m.Unsure, s.seen())
		}
		k.pass(40 * aDay) // new details, which say no more than the old ones
		if m, err := c.Show(t.Context(), id); err != nil || m.Unsure || s.count(path) != 2 {
			t.Errorf("%+v, %v", m, err)
		}
	})

	t.Run("a lookup names one", func(t *testing.T) {
		r, s, dir, c, k := begin(t, film("13155", inSeries))
		if m := step(t, c, id); !m.Unsure || s.count(path) != 2 {
			t.Errorf("unsure: %v, asked %v", m.Unsure, s.seen())
		}
		for range 9 { // HolyArrs goes on leaving it out, as it does while all other films of the series are hidden
			k.pass(aDay)
			if m := step(t, c, id); !m.Unsure {
				t.Fatal("a film of a series became one without")
			}
		}
		if s.count("lookup") != 10 || s.count(path) != 11 {
			t.Errorf("asked %v", s.seen())
		}
		c, k = again(s, dir, k)
		r.set(path, `{"name":"Return to Oz","year":1985,"keywords":["sequel"],"collection":{"parts":[{"tmdb_id":"630","kind":"movie","name":"The Wizard of Oz","year":1939},{"tmdb_id":"13155","kind":"movie","name":"Return to Oz","year":1985}]}}`)
		if m := step(t, c, id); !m.Unsure {
			t.Error("asked twice on one day")
		}
		k.pass(aDay)
		if m := step(t, c, id); m.Unsure || !slices.Equal(m.Series, []string{"m630", id}) || m.IMDb != "tt0133093" {
			t.Errorf("%+v", m)
		}
		n := len(s.seen())
		k.pass(aDay)
		if step(t, c, id); len(s.seen()) != n {
			t.Error("still asked, although it is known")
		}
	})

	t.Run("no lookup says for sure", func(t *testing.T) {
		_, s, dir, c, k := begin(t, film("13155", ""))
		for later := range 4 {
			if m := step(t, c, id); m.Unsure != (later < 3) || m.IMDb != "tt0133093" || s.count("lookup") != later+1 {
				t.Errorf("%d days later: %+v, %d lookups", later, m, s.count("lookup"))
			}
			c, k = again(s, dir, k) // the days are in its file
			k.pass(aDay)
		}
		k.pass(40 * aDay)
		n := s.count(path)
		if m, _ := c.Show(t.Context(), id); m.Unsure || s.count(path) != n+1 {
			t.Error("new details began the three days anew")
		}
	})

	t.Run("it has no IMDb id either", func(t *testing.T) {
		_, s, _, c, k := begin(t, `{"movies":[{"ids":{"tmdb":"13155"}`+inSeries+`}]}`)
		for later := range 3 {
			step(t, c, id)
			if m := step(t, c, id); !m.Unsure || s.count("lookup") != later+1 || s.count(path) != later+2 {
				t.Errorf("%d days later: %v, asked %v", later, m.Unsure, s.seen())
			}
			k.pass(aDay)
		}
	})

	t.Run("no answer isn't one of the days", func(t *testing.T) {
		r, _, _, c, k := begin(t, "500")
		for _, bad := range []string{"500", "404", "<html>", `{"movies":[]}`, film("7", alone)} {
			r.set("tmdb:13155", bad)
			for range 5 {
				k.pass(aDay)
				if m := step(t, c, id); !m.Unsure {
					t.Fatalf("%s: became a film without a series", bad)
				}
			}
		}
		r.set("tmdb:13155", film("13155", alone))
		k.pass(aDay)
		if m := step(t, c, id); m.Unsure || m.IMDb != "tt0133093" {
			t.Errorf("%+v", m)
		}
	})
}

// Not every sequel has the keyword. What a lookup says counts for all.
func TestASeriesOnlyTheLookupKnows(t *testing.T) {
	r, s := saying(t, map[string]string{films + "7": `{"name":"Two","year":2001}`, "tmdb:7": film("7", inSeries)})
	c, k := client(s, "") // keeps nothing on disk
	if m, _ := c.Show(t.Context(), "m7"); m.Unsure {
		t.Error("unsure without a reason")
	}
	if m := step(t, c, "m7"); !m.Unsure || s.count(films) != 2 {
		t.Errorf("unsure: %v, asked %v", m.Unsure, s.seen())
	}
	r.set("tmdb:7", film("7", "")) // knows less now
	k.pass(aDay)
	if m := step(t, c, "m7"); !m.Unsure || m.IMDb == "" {
		t.Errorf("%+v", m)
	}
	r.set("tmdb:7", film("7", alone))
	k.pass(aDay)
	if m := step(t, c, "m7"); m.Unsure {
		t.Error("the newest sure answer counts")
	}
}

// Films that someone hid or never wants added are missing from the series HolyArrs names.
func TestHiddenFilmsOfASeries(t *testing.T) {
	part := func(id string, year int) string {
		return fmt.Sprintf(`{"tmdb_id":"%s","kind":"movie","name":"Film %s","year":%d}`, id, id, year)
	}
	for _, x := range []struct {
		name, own string
		parts     []string
		series    []string
		unsure    bool
	}{
		{"itself", `"year":2005`, []string{part("1", 2001), part("3", 2009), part("4", 0)}, []string{"m1", "m2", "m3", "m4"}, false},
		{"itself, the last one", `"year":2012`, []string{part("1", 2001), part("3", 2009)}, []string{"m1", "m3", "m2"}, false},
		{"itself, before one without a date", `"year":2012`, []string{part("1", 2001), part("4", 0)}, []string{"m1", "m2", "m4"}, false},
		{"itself, without a date", `"status":"Planned"`, []string{part("1", 2001), part("4", 0)}, []string{"m1", "m4", "m2"}, false},
		{"the first one", `"year":2005,"keywords":["sequel"]`, []string{part("2", 2005), part("3", 2009)}, []string{"m2", "m3"}, true},
		{"none", `"year":2005,"keywords":["sequel"]`, []string{part("1", 2001), part("2", 2005)}, []string{"m1", "m2"}, false},
		{"none, and one has no name", `"year":2005`, []string{`{"tmdb_id":"1","kind":"movie","name":"","year":2001}`, part("2", 2005)}, []string{"m1", "m2"}, false},
	} {
		c, _ := client(serve(t, body(`{"name":"Film 2",`+x.own+`,"collection":{"id":"9","name":"Films","parts":[`+strings.Join(x.parts, ",")+`]}}`)), "")
		if m, err := c.Show(t.Context(), "m2"); err != nil || !slices.Equal(m.Series, x.series) || m.Unsure != x.unsure {
			t.Errorf("missing: %s: %v, unsure %v, %v", x.name, m.Series, m.Unsure, err)
		}
	}
}

// When HolyArrs can't read a series it leaves it out without a word. What it said before still holds.
func TestASeriesIsNotForgotten(t *testing.T) {
	r, s := saying(t, map[string]string{})
	dir := t.TempDir()
	c, k := client(s, dir)
	want, _ := c.Show(t.Context(), "m604")
	r.set(films+"604", `{"name":"The Matrix Reloaded","year":2003,"status":"Released","never_add":true}`)
	for range 2 { // the second time the copy before had none either
		k.pass(31 * aDay)
		m, err := c.Show(t.Context(), "m604")
		if err != nil || len(want.Series) != 4 || !slices.Equal(m.Series, want.Series) || m.Unsure || !m.NeverAdd {
			t.Errorf("%+v, %v", m, err)
		}
		was := k.now()
		c, k = client(s, dir)
		k.pass(was.Sub(k.now()))
		if m, _ := c.Peek("m604"); !slices.Equal(m.Series, want.Series) {
			t.Errorf("after a restart: %v", m.Series)
		}
	}
}

// When its source is away HolyArrs answers with what its library knows, and says so.
func TestPartialDetailsAreNotKept(t *testing.T) {
	const partly = `{"tmdb_id":"604","kind":"movie","name":"The Matrix Reloaded","year":2003,"similar":[],"partial":true}`
	for id, path := range map[string]string{"m604": films + "604", "1396": details + "1396"} {
		r, s := saying(t, map[string]string{path: partly})
		dir := t.TempDir()
		c, k := client(s, dir)
		c.Show(t.Context(), "m603") // names 604
		before, _ := c.Peek(id)
		if m, err := c.Show(t.Context(), id); err == nil {
			t.Errorf("%s: kept %+v", id, m)
		}
		if now, _ := c.Peek(id); now.Similar != nil || !reflect.DeepEqual(now, before) {
			t.Errorf("%s isn't bare: %+v", id, now)
		}
		if files, _ := filepath.Glob(filepath.Join(dir, id+".json")); len(files) != 0 {
			t.Errorf("%s is on disk", id)
		}
		c.TranslateNow(t.Context(), "pl", []string{id})
		if w, asked := c.Words("pl", id); asked {
			t.Errorf("%s: kept the words %+v", id, w)
		}
		r.set(path, "")
		r.mu.Lock()
		delete(r.said, path)
		r.mu.Unlock()
		full, err := c.Show(t.Context(), id)
		if err != nil || full.Votes == 0 {
			t.Errorf("%s: asked again: %+v, %v", id, full, err)
		}
		r.set(path, partly)
		k.pass(40 * aDay)
		if m, err := c.Show(t.Context(), id); err != nil || !reflect.DeepEqual(m, full) {
			t.Errorf("%s: the old copy is better: %+v, %v", id, m, err)
		}
	}
}

func TestMoviesInLists(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/lookup") {
			return body(`{"movies":[{"name":"The Matrix","year":1999,"ids":{"tmdb":"603"},"poster":"p","title_id":4},{"name":"Other","ids":{"tmdb":"7"}},{"name":"No id","ids":{}}]}`)(w, r)
		}
		if r.URL.Query().Get("page") != "1" {
			return body(`{"items":[],"next":0}`)(w, r)
		}
		return body(`{"items":[{"tmdb_id":"603","kind":"movie","name":"The Matrix","overview":"A hacker."},{"tmdb_id":"1396","kind":"movie","name":"Mirror"},{"tmdb_id":"5","kind":"person","name":"Nobody"}],"next":0}`)(w, r)
	})
	c, _ := client(s, "")
	found, err := c.Search(t.Context(), "movie", "matrix")
	if err != nil || !slices.Equal(ids(found), []string{"m603", "m7"}) || !found[0].InLibrary || found[1].InLibrary || found[0].Kind != "movie" || !slices.Equal(s.seen(), []string{"/api/v1/titles/lookup?term=matrix"}) {
		t.Errorf("%+v, %v, asked %v", found, err, s.seen())
	}
	known, err := c.WellKnown(t.Context(), "movie")
	if err != nil || !slices.Equal(ids(known), []string{"m603", "m1396"}) {
		t.Errorf("%v, %v", ids(known), err)
	}
	if b, _ := c.Peek("m603"); b.Overview != "A hacker." {
		t.Errorf("%+v", b)
	}
	if _, ok := c.Peek("1396"); ok {
		t.Error("a movie became a show")
	}
	// Movies have about twice as many votes as shows.
	for _, votes := range []string{"votes=10000&", "votes=3000&from=2020", "votes=4000&from=2010", "votes=2000&from=2000", "votes=1000&from=1990", "votes=600&to=1989"} {
		if s.count("catalog?type=movies&sort=popular&"+votes) != 1 {
			t.Errorf("no list with %s in %v", votes, s.seen())
		}
	}
	if more, err := c.Explore(t.Context(), "movie"); err != nil || len(more) != 2 || s.count("catalog?type=movies&sort=score&votes=500&page=1") != 1 {
		t.Errorf("%v, %v", ids(more), err)
	}
}

func TestMoviesInPolish(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		return r.Header.Get("X-HolyArrs-Language") == "pl" && body(`{"name":"`+strings.TrimPrefix(r.URL.Path, "/api/v1/metadata/")+`"}`)(w, r)
	})
	c, _ := client(s, t.TempDir())
	c.TranslateNow(t.Context(), "pl", []string{"1396"})
	c.Translate(t.Context(), "pl", []string{"m1396"})
	idle(t, c)
	show, _ := c.Words("pl", "1396")
	if film, asked := c.Words("pl", "m1396"); !asked || film.Name != "movie/1396" || show.Name != "show/1396" {
		t.Errorf("%+v and %+v", show, film)
	}
}

func TestAPartThatIsOff(t *testing.T) {
	const movies, shows = "/api/v1/titles/lookup", "/api/v1/shows/lookup"
	r, s := saying(t, map[string]string{movies: "400", shows: "400", "/api/v1/explore/catalog": `{"items":[],"next":0}`})
	c, k := client(s, t.TempDir())
	is := func(when string, calls int, want ...string) {
		t.Helper()
		on, err := c.Parts(t.Context())
		if err != nil || !slices.Equal(on, want) || s.count("lookup") != calls {
			t.Errorf("%s: %v, %v, after %d calls", when, on, err, s.count("lookup"))
		}
	}
	if l, err := c.Explore(t.Context(), "movie"); err != nil || len(l) != 0 {
		t.Errorf("%v, %v", l, err)
	}
	is("an empty list says nothing", 2, "show", "movie")
	r.set(movies, "409")
	k.pass(29 * time.Minute)
	is("not asked again yet", 2, "show", "movie")
	k.pass(time.Minute)
	is("after half an hour", 4, "show")
	for i, bad := range []string{"500", "429", "401", "403", "404"} { // nobody knows now
		r.set(movies, bad)
		r.set(shows, bad)
		k.pass(30 * time.Minute)
		is("a call that failed with "+bad, 6+2*i, "show")
	}
	r.set(movies, "400")
	r.set(shows, "409")
	is("a failed call isn't repeated at once", 14, "show")
	k.pass(time.Minute)
	is("but soon", 16, "movie")
	r.set(movies, "409")
	k.pass(30 * time.Minute)
	is("both are off", 18)

	for path, text := range map[string]string{films + "603": "409", details + "1396": "409", "matrix": "409"} {
		r.set(path, text)
	}
	_, one := c.Show(t.Context(), "m603")
	_, other := c.Show(t.Context(), "1396")
	_, search := c.Search(t.Context(), "movie", "matrix")
	c.TranslateNow(t.Context(), "pl", []string{"m603"})
	if _, asked := c.Words("pl", "m603"); asked || !errors.Is(one, ErrOff) || !errors.Is(other, ErrOff) || !errors.Is(search, ErrOff) {
		t.Errorf("%v, %v, %v, words kept: %v", one, other, search, asked)
	}

	s.Close()
	c, _ = client(s, "")
	if on, err := c.Parts(t.Context()); err == nil {
		t.Errorf("never told, but says %v", on)
	}
}

func TestUsers(t *testing.T) {
	r, s := saying(t, map[string]string{"/api/v1/plugin-hooks/users": `{"users":[{"id":7,"name":"adam"},{"id":1,"name":"Olga"}]}`})
	c, _ := client(s, "")
	if l, err := c.Users(t.Context()); err != nil || !slices.Equal(l, []model.Account{{ID: 7, Name: "adam"}, {ID: 1, Name: "Olga"}}) {
		t.Errorf("%v, %v", l, err)
	}
	for _, bad := range []string{"403", "500", "<html>", "", "{}"} { // nobody at all can't be: there is always the owner
		r.set("/api/v1/plugin-hooks/users", bad)
		if l, err := c.Users(t.Context()); err == nil {
			t.Errorf("%q gave %v", bad, l)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := c.Users(ctx); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}
