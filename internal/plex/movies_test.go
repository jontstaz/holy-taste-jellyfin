package plex_test

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/watch"
)

// holds makes p a server with these libraries. lists is what is in them, by the key of the library and the type asked for,
// such as "3/1" for the movies in library 3.
func holds(p *pretend, sections string, lists map[string]string) {
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		key := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/library/sections/"), "all")
		body := `"Metadata":[` + lists[key+r.URL.Query().Get("type")] + `]`
		if r.URL.Path == "/library/sections" {
			body = `"Directory":[` + sections + `]`
		}
		io.WriteString(w, `{"MediaContainer":{`+body+`}}`)
		return true
	}
}

const movies3 = `{"key":"3","type":"movie","title":"Movies","agent":"tv.plex.agents.movie"}`

// film is a movie as Plex lists it. more is what this person did with it.
func film(key, number int, more string) string {
	return fmt.Sprintf(`{"ratingKey":"%d","type":"movie","title":"Film %d","duration":6000000,"Guid":[{"id":"imdb://tt1"},{"id":"tmdb://%d"}]%s}`, key, number, number, more)
}

// seen is a movie as this package gives it, watched on a day in November. Without a day nobody knows when.
func seen(id string, day int, rating *float64) plex.Show {
	e := watch.Episode{Season: 1, Number: 1}
	if day > 0 {
		e.At = ep(1, 1, day).At
	}
	return plex.Show{TMDB: id, Total: 1, Seen: []watch.Episode{e}, Rating: rating}
}

func TestMoviesAreRead(t *testing.T) {
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/library/sections" {
			p.file(w, r, "sections-movies.json")
		}
		return r.URL.Path == "/library/sections"
	}
	shows, err := one(ctx, p.URL, "server-home")
	if err != nil {
		t.Fatal(err)
	}
	who := model.New()
	apply(&who, shows...)
	once := func(last int64) model.Watched {
		w := model.Watched{Total: 1, Seen: 1}
		if last > 0 {
			w.Last, w.Played = time.Unix(last, 0), time.Unix(last, 0)
		}
		return w
	}
	want := map[string]model.Watched{"m603": once(1764576000), "m105": once(0), "m78": once(1764576000), "m157336": once(1764576000)}
	for id, w := range want {
		if got := who.Watched[id]; got != w {
			t.Errorf("%s: got %+v, want %+v", id, got, w)
		}
	}
	if len(who.Watched) != len(want) || len(who.Entries) != 2 || who.Entries["m603"].Answer != model.Loved || who.Entries["m348"].Answer != model.Disliked || who.Plex.Unmatched != 1 {
		t.Errorf("got %+v, %+v and %d without a number", who.Watched, who.Entries, who.Plex.Unmatched)
	}
	for _, s := range shows {
		if s.Total != 1 || s.Name == "" {
			t.Errorf("got %+v", s)
		}
	}
	if len(shows) != 9 || len(p.calls) != 3 { // the libraries, and once for each with movies. No seasons, no music
		t.Errorf("%d titles with %v", len(shows), p.calls)
	}
}

func TestManyMoviesComeInPages(t *testing.T) {
	const n = 1201
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/library/sections" {
			fmt.Fprintf(w, `{"MediaContainer":{"Directory":[%s]}}`, movies3)
			return true
		}
		if r.URL.RawQuery != "type=1&includeGuids=1" || r.Header.Get("X-Plex-Container-Size") != "500" {
			t.Errorf("asked for %s, %s at a time", r.URL.RawQuery, r.Header.Get("X-Plex-Container-Size"))
		}
		var out []string
		from, _ := strconv.Atoi(r.Header.Get("X-Plex-Container-Start"))
		for i := from; i < min(n, from+500); i++ {
			out = append(out, film(i+1, i+1, `,"viewCount":1`))
		}
		fmt.Fprintf(w, `{"MediaContainer":{"totalSize":%d,"Metadata":[%s]}}`, n, strings.Join(out, ","))
		return true
	}
	if all := read(t, p); len(all) != n || len(all["m1201"].Seen) != 1 || p.asked("GET /library/sections/3/all") != 3 {
		t.Errorf("%d movies with %v", len(all), p.calls)
	}
}

// Stopping halfway leaves a date as well, so only the count says that it was watched.
func TestHalfAMovieIsNotWatched(t *testing.T) {
	p, who := start(t), model.New()
	holds(p, movies3, map[string]string{"3/1": strings.Join([]string{
		film(1, 11, `,"viewOffset":3000000,"lastViewedAt":1764576000`),
		film(2, 12, `,"viewOffset":3000000,"lastViewedAt":1764576000,"viewCount":0`),
		film(3, 13, `,"viewOffset":3000000,"lastViewedAt":1764576000,"viewCount":1`), // again, and stopped halfway this time
	}, ",")})
	shows, err := one(ctx, p.URL, "x")
	if apply(&who, shows...); err != nil || len(shows) != 3 || len(who.Watched) != 1 || who.Watched["m13"].Seen != 1 {
		t.Errorf("%v, got %+v from %+v", err, who.Watched, shows)
	}
}

func TestAMovieWithoutADateIsWatched(t *testing.T) {
	p, who := start(t), model.New()
	holds(p, movies3, map[string]string{"3/1": film(1, 11, `,"viewCount":1`)})
	shows, err := one(ctx, p.URL, "x")
	if apply(&who, shows...); err != nil || who.Watched["m11"] != (model.Watched{Total: 1, Seen: 1}) {
		t.Errorf("%v, got %+v", err, who.Watched)
	}
}

func TestAMovieInTwoCopiesCountsOnce(t *testing.T) {
	a, b, who := start(t), start(t), model.New()
	holds(a, movies3+`,{"key":"4","type":"movie","agent":"tv.plex.agents.movie"}`, map[string]string{ // in HD, and in 4K
		"3/1": film(1, 11, `,"viewCount":1,"lastViewedAt":1764576000,"userRating":6,"lastRatedAt":1764576000`) + "," + film(2, 12, `,"viewCount":1`),
		"4/1": film(3, 11, `,"viewCount":3,"lastViewedAt":1764489600,"userRating":10,"lastRatedAt":1764662400`) + "," + film(4, 12, ""),
	})
	holds(b, movies3, map[string]string{"3/1": film(1, 11, `,"viewCount":1,"lastViewedAt":1764579600,"userRating":3,"lastRatedAt":1764579600`)})
	readings := plex.Read(ctx, me, []plex.Key{{Address: first, Way: a.URL}, {Address: second, Way: b.URL}})
	if len(readings[0].Shows) != 2 {
		t.Errorf("%d movies on the first server: %+v", len(readings[0].Shows), readings[0].Shows)
	}
	plex.Apply(&who, readings, now)
	if got, want := who.Watched["m11"], (model.Watched{Total: 1, Seen: 1, Last: time.Unix(1764579600, 0), Played: time.Unix(1764579600, 0)}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if who.Watched["m12"].Seen != 1 || who.Entries["m11"].Answer != model.Loved || who.PlexSaid["m11"] != 10 {
		t.Errorf("one copy was watched, and the newest rating counts: %+v, %+v", who.Watched, who.Entries)
	}
}

func TestAMoviesRating(t *testing.T) {
	for r, want := range map[float64]model.Answer{10: model.Loved, 9: model.Loved, 8: model.Liked, 6: model.Liked, 5: model.Disliked, 0.5: model.Disliked} {
		p := model.New()
		if got := answer(t, &p, seen("m7", 3, f(r))); got.Answer != want || got.From != "plex" {
			t.Errorf("%v: %+v, want %s", r, got, want)
		}
		if got := answer(t, &p, seen("m7", 3, nil)); got.Answer != "" || p.Watched["m7"].Seen != 1 {
			t.Errorf("the rating is gone from Plex: %+v", got)
		}
	}
	for _, a := range []model.Answer{model.Loved, model.Liked, model.Disliked, model.NotForMe} {
		p, e := model.New(), model.Entry{Answer: a, From: "page", At: now.AddDate(-1, 0, 0), Note: "mine"}
		p.Entries["m7"] = e
		for _, r := range []*float64{f(10), f(3), nil} {
			if got := answer(t, &p, seen("m7", 3, r)); got != e {
				t.Errorf("%s became %+v", a, got)
			}
		}
	}
	p := model.New()
	answer(t, &p, seen("m7", 3, f(9)))
	delete(p.Entries, "m7") // cleared on the page
	if got := answer(t, &p, seen("m7", 3, f(9))); got.Answer != "" {
		t.Errorf("the cleared answer came back: %+v", got)
	}
}

func TestHomeVideosAreLeftOut(t *testing.T) {
	p, who := start(t), model.New()
	holds(p, `{"key":"1","type":"movie","agent":"tv.plex.agents.none"},{"key":"2","type":"movie","agent":"com.plexapp.agents.none"},`+movies3, map[string]string{
		"1/1": film(1, 11, `,"viewCount":1`), "2/1": `{"ratingKey":"2","guid":"local://2","title":"Birthday","viewCount":1,"userRating":10}`,
		"3/1": film(3, 13, `,"viewCount":1`) + `,{"ratingKey":"4","guid":"local://4","title":"Lost Reel","viewCount":1}`,
	})
	shows, err := one(ctx, p.URL, "x")
	if apply(&who, shows...); err != nil || len(shows) != 2 || len(who.Watched) != 1 || who.Plex.Unmatched != 1 {
		t.Errorf("%v, got %+v and %d without a number", err, shows, who.Plex.Unmatched)
	}
	if p.asked("GET /library/sections/1/all")+p.asked("GET /library/sections/2/all") != 0 {
		t.Errorf("nobody needs to know about them: %v", p.calls)
	}
}

func TestSameNumberOnPlex(t *testing.T) {
	p, who := start(t), model.New()
	holds(p, `{"key":"2","type":"show","agent":"tv.plex.agents.series"},`+movies3, map[string]string{
		"2/2": `{"ratingKey":"1","title":"A show","leafCount":3,"userRating":10,"Guid":[{"id":"tmdb://1396"}]}`,
		"2/4": `{"ratingKey":"2","grandparentRatingKey":"1","parentIndex":1,"index":1,"viewCount":1}`,
		"3/1": film(3, 1396, `,"userRating":2`),
	})
	shows, err := one(ctx, p.URL, "x")
	if apply(&who, shows...); err != nil || len(shows) != 2 || who.Entries["1396"].Answer != model.Loved || who.Entries["m1396"].Answer != model.Disliked {
		t.Fatalf("%v, got %+v from %+v", err, who.Entries, shows)
	}
	if _, there := who.Watched["m1396"]; there || who.Watched["1396"] != (model.Watched{Total: 3, Seen: 1}) {
		t.Errorf("only the show was watched: %+v", who.Watched)
	}
}

// Only what can be an id gets into what is saved.
func TestAMovieWithAnOddNumber(t *testing.T) {
	p, who := start(t), model.New()
	var list []string
	for i, guid := range []string{"tmdb://0", "tmdb://", "tmdb://12345678901234", "tmdb://99999999999999999999", "imdb://tt1", "tvdb://603"} {
		list = append(list, fmt.Sprintf(`{"ratingKey":"%d","title":"Odd","viewCount":1,"userRating":9,"Guid":[{"id":%q}]}`, i, guid))
	}
	holds(p, movies3, map[string]string{"3/1": strings.Join(list, ",")})
	shows, err := one(ctx, p.URL, "x")
	if apply(&who, shows...); err != nil || len(who.Entries)+len(who.Watched) != 0 || who.Plex.Unmatched != len(list) {
		t.Errorf("%v, got %+v, %+v and %d without a number", err, who.Entries, who.Watched, who.Plex.Unmatched)
	}
}

func TestAMovieIsNeverBinged(t *testing.T) {
	who := model.New()
	at := func(day, hour int) plex.Show {
		s := seen("m7", 0, nil)
		s.Seen[0].At = time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC)
		return s
	}
	var read []plex.Reading // six servers have it, watched three times on each of two days
	for i, s := range []plex.Show{at(3, 12), at(3, 16), at(3, 20), at(4, 12), at(4, 16), at(4, 20)} {
		read = append(read, from("http://plex"+strconv.Itoa(i), s))
	}
	plex.Apply(&who, read, now)
	if got, want := who.Watched["m7"], (model.Watched{Total: 1, Seen: 1, Last: at(4, 20).Seen[0].At, Played: at(4, 20).Seen[0].At}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Marked as watched by mistake and taken back in Plex: that is something the person did, so it counts.
func TestAMovieIsUnmarked(t *testing.T) {
	who := model.New()
	apply(&who, seen("m7", 3, nil), seen("m8", 3, nil))
	apply(&who, plex.Show{TMDB: "m7", Total: 1}, seen("m8", 3, nil))
	if _, there := who.Watched["m7"]; there || who.Watched["m8"].Seen != 1 {
		t.Errorf("got %+v", who.Watched)
	}
}

// Films are often deleted once they were watched. That is no news about them, also when another server still has the film and
// nothing was watched or rated there, or something else long ago.
func TestAnAnswerOutlivesItsFilm(t *testing.T) {
	old, none := now.AddDate(0, -1, 0), []plex.Show(nil)
	loved, other := seen("m7", 20, f(9)), seen("m7", 3, f(4))
	loved.RatedAt, other.RatedAt = old, old.AddDate(0, -1, 0)
	untouched, unrated := plex.Show{TMDB: "m7", Total: 1}, seen("m7", 3, nil)
	for name, there := range map[string][]plex.Show{"nowhere else": none, "untouched on the other one": {untouched}, "watched on the other one": {unrated}, "rated lower on the other one, long ago": {other}} {
		who := model.New()
		both(&who, []plex.Show{loved}, there)
		entry, watched := who.Entries["m7"], who.Watched["m7"]
		if entry.Answer != model.Loved || watched.Seen != 1 {
			t.Fatalf("%s: got %+v, %+v", name, entry, watched)
		}
		same := func(when string) {
			t.Helper()
			if who.Entries["m7"] != entry || who.Watched["m7"] != watched || who.PlexSaid["m7"] != 9 {
				t.Errorf("%s, %s: got %+v, %+v", name, when, who.Entries["m7"], who.Watched["m7"])
			}
		}
		for range 2 { // it has to last longer than one reading
			both(&who, none, there)
			same("removed")
		}
		plex.Apply(&who, []plex.Reading{{Address: first, Err: plex.Away}, from(second, there...)}, now)
		same("removed, and that server is away")
		both(&who, none, there)
		same("back without it")
	}

	who := model.New()
	both(&who, []plex.Show{loved}, []plex.Show{untouched})
	both(&who, none, []plex.Show{untouched})
	news := seen("m7", 25, f(3))
	news.RatedAt = now
	if both(&who, none, []plex.Show{news}); who.Entries["m7"].Answer != model.Disliked || !who.Watched["m7"].Last.Equal(news.Seen[0].At) {
		t.Errorf("a new rating on the other one is news: %+v, %+v", who.Entries, who.Watched)
	}
	who.Entries["m7"] = model.Entry{Answer: model.Liked, From: "page"}
	if both(&who, none, none); who.Entries["m7"].Answer != model.Liked {
		t.Errorf("got %+v", who.Entries)
	}
}

func TestAMoviesServerIsAway(t *testing.T) {
	who, untouched := model.New(), plex.Show{TMDB: "m7", Total: 1}
	both(&who, []plex.Show{seen("m7", 3, f(9))}, []plex.Show{untouched})
	entry, watched := who.Entries["m7"], who.Watched["m7"]
	for _, wrong := range []plex.Problem{plex.Away, plex.SignIn, plex.NoAccess, plex.Secure} {
		plex.Apply(&who, []plex.Reading{{Address: first, Err: wrong}, from(second, untouched)}, now)
		if who.Entries["m7"] != entry || who.Watched["m7"] != watched {
			t.Errorf("%s: got %+v, %+v", wrong, who.Entries, who.Watched)
		}
	}
}

// After Disconnect, or when a server's address changed, nobody knows what a server had. So a film that is untouched there was not
// taken back by anyone, until it was seen there otherwise.
func TestConnectedAnew(t *testing.T) {
	who, untouched := model.New(), []plex.Show{{TMDB: "m7", Total: 1}}
	both(&who, []plex.Show{seen("m7", 3, f(9))}, untouched)
	entry, watched := who.Entries["m7"], who.Watched["m7"]
	for name, there := range map[string][]plex.Show{"untouched": untouched, "watched": {seen("m7", 1, nil)}} {
		for _, r := range []plex.Reading{{Address: first, Err: plex.Away}, from(first)} { // it is away, or the film was removed there
			who.Plex = model.Plex{}
			plex.Apply(&who, []plex.Reading{r, from(second, there...)}, now)
			if who.Entries["m7"] != entry || who.Watched["m7"] != watched {
				t.Errorf("%s on the other one, %v: got %+v, %+v", name, r.Err, who.Entries, who.Watched)
			}
		}
	}
	who.Plex = model.Plex{}
	both(&who, []plex.Show{seen("m7", 3, f(9))}, untouched)
	if both(&who, untouched, untouched); len(who.Entries)+len(who.Watched) != 0 {
		t.Errorf("now it was taken back: %+v, %+v", who.Entries, who.Watched)
	}
}

// A new name for a library, a library that is made anew, and one that becomes home videos.
func TestALibraryChanges(t *testing.T) {
	p, who := start(t), model.New()
	list := film(1, 11, `,"viewCount":1,"lastViewedAt":1764576000,"userRating":9`)
	for i, c := range []struct {
		section string
		lists   map[string]string
	}{
		{movies3, map[string]string{"3/1": list}},
		{strings.Replace(movies3, "Movies", "Filme", 1), map[string]string{"3/1": list}},
		{strings.Replace(movies3, "Movies", "Filme", 1), nil}, // empty until Plex has looked through the folder
		{`{"key":"9","type":"movie","agent":"tv.plex.agents.movie"}`, map[string]string{"9/1": strings.Replace(list, `"ratingKey":"1"`, `"ratingKey":"77"`, 1)}},
		{strings.Replace(movies3, "agents.movie", "agents.none", 1), map[string]string{"3/1": list}},
		{"", nil},
	} {
		holds(p, c.section, c.lists)
		shows, err := one(ctx, p.URL, "x")
		if apply(&who, shows...); err != nil || who.Entries["m11"].Answer != model.Loved || who.Watched["m11"].Seen != 1 {
			t.Errorf("%d: %v, got %+v, %+v", i, err, who.Entries, who.Watched)
		}
	}
}

// Someone the server is shared with has a key of their own, finds only what they did themselves, and a server that isn't
// shared with them says so.
func TestSomeoneTheServerIsSharedWith(t *testing.T) {
	urls, _ := devhost(t, `const box = await plex({machine: "machine-box", token: "server-box"}); all = [await plex({typed: "ada", also: [box], accounts: {ada: {movies: [{id: 603, ago: 2, rating: 10}, {id: 78, ago: 5, half: true}, {name: "Lost Reel", ago: 3}]}}}), box];`)
	url, box := urls[0], urls[1]
	pin, err := plex.StartLink(ctx, url, me)
	if err != nil {
		t.Fatal(err)
	}
	account, err := plex.CheckLink(ctx, url, me, pin)
	if err != nil {
		t.Fatal(err)
	}
	at, err := plex.ServerToken(ctx, url, url, me, account)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := plex.ServerToken(ctx, url, box, me, account); err != plex.NoAccess || got.Token != "" {
		t.Errorf("a server that isn't shared with them: %+v, %v", got, err)
	}
	who := model.New()
	plex.Apply(&who, []plex.Reading{plex.Read(ctx, me, []plex.Key{{Address: url, Way: at.Way, Token: at.Token}})[0], {Address: box, Err: plex.NoAccess}}, now)
	if len(who.Entries) != 1 || who.Entries["m603"].Answer != model.Loved || len(who.Watched) != 1 || who.Watched["m603"].Seen != 1 {
		t.Errorf("got %+v, %+v", who.Entries, who.Watched)
	}
	if s := who.Plex.Servers; who.Plex.Unmatched != 1 || s[url].Problem != "" || s[box].Problem != "access" || who.Plex.Problem != "plex.problem.some" {
		t.Errorf("got %+v", who.Plex)
	}
}
