package plex_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/queue"
	"taste/internal/watch"
)

var (
	me  = plex.Identity{ClientID: "example-client", Product: "Example"}
	ctx = context.Background()
)

// pretend is plex.tv and a Plex server at one address. It fails the test when something other than a code is asked for with anything but GET.
type pretend struct {
	*httptest.Server
	t      *testing.T
	typed  bool
	first  func(w http.ResponseWriter, r *http.Request) bool // answers before the files do
	mu     sync.Mutex
	calls  []string
	tokens map[string]string // path to the token it was asked with
	open   int
	most   int // open calls at the same time
}

func start(t *testing.T) *pretend {
	p := &pretend{t: t, tokens: map[string]string{}}
	p.Server = httptest.NewServer(p)
	t.Cleanup(p.Close)
	return p
}

func (p *pretend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.calls = append(p.calls, r.Method+" "+r.URL.Path)
	p.tokens[r.URL.Path] = r.Header.Get("X-Plex-Token")
	p.open++
	p.most = max(p.most, p.open)
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.open--; p.mu.Unlock() }()
	if r.Method != "GET" && !(r.Method == "POST" && r.URL.Path == "/api/v2/pins") {
		p.t.Errorf("%s %s: only reading is allowed", r.Method, r.URL.Path)
	}
	if r.Header.Get("Accept") != "application/json" || r.Header.Get("X-Plex-Client-Identifier") != me.ClientID || r.Header.Get("X-Plex-Product") != me.Product {
		p.t.Errorf("%s: headers are missing: %v", r.URL.Path, r.Header)
	}
	if strings.Contains(strings.ToLower(r.URL.RawQuery), "token") || r.URL.Query().Has("strong") {
		p.t.Errorf("%s: %q does not belong in the address", r.URL.Path, r.URL.RawQuery)
	}
	if p.first != nil && p.first(w, r) {
		return
	}
	part := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.Method == "POST":
		w.WriteHeader(201)
		p.file(w, r, "pin.json")
	case r.URL.Path == "/api/v2/pins/1987654321" && p.typed:
		p.file(w, r, "pin-typed.json")
	case r.URL.Path == "/api/v2/pins/1987654321":
		p.file(w, r, "pin.json")
	case r.URL.Path == "/api/v2/resources" && r.URL.RawQuery == "includeHttps=1":
		p.file(w, r, "resources.json")
	case r.URL.Path == "/identity":
		p.file(w, r, "identity.json")
	case r.URL.Path == "/library/sections":
		p.file(w, r, "sections.json")
	case len(part) == 4 && part[3] == "all" && r.URL.RawQuery == "type=2&includeGuids=1":
		p.file(w, r, "shows-"+part[2]+".json")
	case len(part) == 4 && part[3] == "all" && r.URL.RawQuery == "type=4&unwatched=0":
		p.file(w, r, "episodes-"+part[2]+".json")
	case len(part) == 4 && part[3] == "all" && r.URL.RawQuery == "type=1&includeGuids=1":
		p.file(w, r, "movies-"+part[2]+".json")
	case len(part) == 4 && part[3] == "children":
		p.file(w, r, "seasons-"+part[2]+".json")
	default:
		w.WriteHeader(404)
	}
}

func (p *pretend) file(w http.ResponseWriter, r *http.Request, name string) {
	raw, err := os.ReadFile("../../testdata/plex/" + name)
	if err != nil {
		w.WriteHeader(404)
		return
	}
	w.Write(raw)
}

func (p *pretend) asked(call string) (n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.calls {
		if c == call {
			n++
		}
	}
	return n
}

// one reads a single server.
func one(ctx context.Context, address, token string) ([]plex.Show, error) {
	r := plex.Read(ctx, me, []plex.Key{{Address: address, Way: address, Token: token}})[0]
	return r.Shows, r.Err
}

// from is a reading that went well.
func from(address string, shows ...plex.Show) plex.Reading {
	return plex.Reading{Address: address, Shows: shows}
}

func apply(p *model.Profile, shows ...plex.Show) {
	plex.Apply(p, []plex.Reading{from("http://plex:32400", shows...)}, now)
}

func read(t *testing.T, p *pretend) map[string]plex.Show {
	t.Helper()
	shows, err := one(ctx, p.URL, "server-home")
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]plex.Show{}
	for _, s := range shows {
		if _, twice := all[s.TMDB]; twice {
			t.Errorf("%q is in the list twice", s.TMDB)
		}
		all[s.TMDB] = s
	}
	return all
}

func f(v float64) *float64 { return &v }

func ratings(s plex.Show) (out []float64) {
	for _, e := range s.Seen {
		if e.Rating > 0 {
			out = append(out, e.Rating)
		}
	}
	return out
}

// rated gives watched episodes with these ratings.
func rated(each ...float64) (out []watch.Episode) {
	for i, r := range each {
		out = append(out, watch.Episode{Season: 1, Number: i + 1, Rating: r})
	}
	return out
}

func TestLink(t *testing.T) {
	p := start(t)
	pin, err := plex.StartLink(ctx, p.URL, me)
	if err != nil || pin.ID != 1987654321 || pin.Code != "K7QF" {
		t.Fatalf("got %+v, %v", pin, err)
	}
	if left := time.Until(pin.Until); left < 14*time.Minute || left > 15*time.Minute {
		t.Errorf("the code should last 15 minutes by our own clock, not %v", left)
	}
	if token, err := plex.CheckLink(ctx, p.URL, me, pin); token != "" || err != nil {
		t.Errorf("before typing: %q, %v", token, err)
	}
	p.typed = true
	if token, err := plex.CheckLink(ctx, p.URL, me, pin); token != "account-example" || err != nil {
		t.Errorf("after typing: %q, %v", token, err)
	}
}

func TestCodeRunsOut(t *testing.T) {
	p := start(t)
	if _, err := plex.CheckLink(ctx, p.URL, me, plex.Pin{ID: 5, Code: "GONE", Until: time.Now().Add(time.Hour)}); err != plex.SignIn {
		t.Errorf("a code Plex forgot: %v", err)
	}
	if _, err := plex.CheckLink(ctx, p.URL, me, plex.Pin{ID: 1987654321, Until: time.Now().Add(-time.Second)}); err != plex.SignIn {
		t.Errorf("a code past its time: %v", err)
	}
	if _, err := plex.CheckLink(ctx, p.URL, me, plex.Pin{ID: 1987654321}); err != nil {
		t.Errorf("a code without a known end: %v", err)
	}
}

func TestRead(t *testing.T) {
	p := start(t)
	all := read(t, p) // Chernobyl is there twice, once in 4K
	if len(all) != 8 {
		t.Errorf("%d shows, want 8: %+v", len(all), all)
	}
	if got := all["39185"]; got.Total != 54 || got.Rating != nil || len(got.Seen) != 0 {
		t.Errorf("neither watched nor rated: %+v", got)
	}
	day := func(n int64) time.Time { return time.Unix(n, 0) }
	want := plex.Show{TMDB: "87108", Name: "Chernobyl", Total: 5, Rating: f(9), RatedAt: day(1764579600), Seen: []watch.Episode{
		{Season: 1, Number: 1, At: day(1764403200), Minutes: 59}, {Season: 1, Number: 2, At: day(1764489600), Minutes: 65}, {Season: 1, Number: 3, At: day(1764576000), Minutes: 62}, {Season: 1, Number: 4, At: day(1764579600), Minutes: 65}}}
	if got := all["87108"]; !reflect.DeepEqual(got, want) {
		t.Errorf("one show in two libraries:\n got %+v\nwant %+v", got, want)
	}
	if got := all["2316"]; len(got.Seen) != 1 || !got.Seen[0].At.IsZero() || got.Total != 307 {
		t.Errorf("no date, and no list of seasons: %+v", got)
	}
	if got := all["65494"]; got.Rating == nil || *got.Rating != 4 || len(got.Seen) != 0 || !got.RatedAt.IsZero() {
		t.Errorf("rated, not watched: %+v", got)
	}
	if got := all["1438"]; got.Rating != nil || len(got.Seen) != 1 {
		t.Errorf("an id in the old style, and 0 for no rating: %+v", got)
	}
	if got := all[""]; got.Name != "The Office" || len(got.Seen) != 1 {
		t.Errorf("without a TMDB id: %+v", got)
	}
	if p.asked("GET /library/sections/1/all") != 0 || p.asked("GET /library/metadata/140/children") != 0 || p.asked("GET /library/metadata/150/children") != 0 {
		t.Errorf("asked for more than needed: %v", p.calls)
	}
	for path, token := range p.tokens {
		if token != "server-home" {
			t.Errorf("%s was asked with %q", path, token)
		}
	}
}

func TestSpecialsDontCount(t *testing.T) {
	all := read(t, start(t))
	got := all["1972"]
	if got.Total != 73 || len(got.Seen) != 3 || !reflect.DeepEqual(ratings(got), []float64{9, 9, 10}) {
		t.Errorf("got %+v", got)
	}
	if got.Seen[2].Minutes != 0 || got.Seen[0].Minutes != 44 {
		t.Errorf("minutes: %+v", got.Seen)
	}
	if got := all["326"]; len(got.Seen) != 0 {
		t.Errorf("only a special was watched: %+v", got)
	}
}

// A date that can't be true counts as unknown. It must not keep the rest from being saved.
func TestImpossibleDates(t *testing.T) {
	for _, date := range []string{"1764576000000", "1e300", "-5", `"1764576000000"`} {
		p := start(t)
		p.first = func(w http.ResponseWriter, r *http.Request) bool {
			name := map[string]string{"2": "shows-2.json", "4": "episodes-2.json"}[r.URL.Query().Get("type")]
			if name == "" || !strings.HasPrefix(r.URL.Path, "/library/sections/2/") {
				return false
			}
			raw, _ := os.ReadFile("../../testdata/plex/" + name)
			s := strings.Replace(string(raw), `"lastRatedAt": 1764579600`, `"lastRatedAt": `+date, 1)
			io.WriteString(w, strings.Replace(s, `"lastViewedAt": 1764403200`, `"lastViewedAt": `+date, 1)) // Chernobyl, the first episode
			return true
		}
		got := read(t, p)["87108"]
		if !got.RatedAt.IsZero() || len(got.Seen) != 4 || !got.Seen[0].At.IsZero() || got.Seen[1].At.Unix() != 1764489600 {
			t.Errorf("%s: got %+v", date, got)
		}
		who := model.New()
		apply(&who, got)
		if _, err := json.Marshal(who); err != nil || who.Entries["87108"].Answer != model.Loved || who.Watched["87108"].Last.Unix() != 1764579600 {
			t.Errorf("%s: %v, %+v, %+v", date, err, who.Entries, who.Watched)
		}
	}
}

// A big library comes in pages, with few calls at once.
func TestBigLibrary(t *testing.T) {
	const shows, episodes = 120, 2345
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		time.Sleep(time.Millisecond)
		n, line := 1, func(int) string { return `{"index":1,"leafCount":20}` }
		switch {
		case r.URL.Path == "/library/sections":
			fmt.Fprint(w, `{"MediaContainer":{"Directory":[{"key":"2","type":"show"}]}}`)
			return true
		case r.URL.Query().Get("type") == "2":
			n, line = shows, func(i int) string {
				return fmt.Sprintf(`{"ratingKey":"%d","Guid":[{"id":"tmdb://%d"}],"leafCount":20}`, i, i)
			}
		case r.URL.Query().Get("type") == "4":
			n, line = episodes, func(i int) string {
				return fmt.Sprintf(`{"ratingKey":"e%d","grandparentRatingKey":"%d","parentIndex":1,"index":%d,"viewCount":1,"lastViewedAt":%d}`, i, i%shows, i/shows, 1700000000+i)
			}
		}
		from, _ := strconv.Atoi(r.Header.Get("X-Plex-Container-Start"))
		size, _ := strconv.Atoi(r.Header.Get("X-Plex-Container-Size"))
		var out []string
		for i := from; i < min(n, from+size); i++ {
			out = append(out, line(i))
		}
		fmt.Fprintf(w, `{"MediaContainer":{"totalSize":%d,"Metadata":[%s]}}`, n, strings.Join(out, ","))
		return true
	}
	seen := 0
	all := read(t, p)
	for _, s := range all {
		seen += len(s.Seen)
		if s.Total != 20 {
			t.Errorf("total %d", s.Total)
		}
	}
	if len(all) != shows || seen != episodes {
		t.Errorf("%d shows with %d episodes", len(all), seen)
	}
	if p.most > 3 {
		t.Errorf("%d calls at once", p.most)
	}
}

// Plex may leave anything out, or send another shape than expected.
func TestOddAnswers(t *testing.T) {
	p, body := start(t), ""
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/library/sections" {
			fmt.Fprint(w, `{"MediaContainer":{"Directory":[{"key":"2","type":"show"},{"type":"show"},{}]}}`)
			return true
		}
		if r.URL.Query().Get("type") == "4" {
			fmt.Fprint(w, body)
			return true
		}
		fmt.Fprint(w, `{"MediaContainer":{"Metadata":[{},{"ratingKey":"1","guid":"plex://show/1","Guid":"none"},{"ratingKey":"2","title":7,"Guid":[{"id":"tmdb://9"},{}],"leafCount":"many"}]}}`)
		return true
	}
	for _, body = range []string{`{"MediaContainer":{}}`, `{"MediaContainer":{"Metadata":null}}`, `{"MediaContainer":{"Metadata":[{},{"grandparentRatingKey":"2"},{"grandparentRatingKey":"2","viewCount":1}]}}`} {
		for _, s := range read(t, p) {
			if len(s.Seen) != 0 || s.Rating != nil || len(ratings(s)) != 0 {
				t.Errorf("%s gave %+v", body, s)
			}
		}
	}
	body = `{"MediaContainer":{"Metadata":[{"grandparentRatingKey":2,"parentIndex":1,"viewCount":true},{"grandparentRatingKey":2,"parentIndex":2,"viewCount":"1","duration":"NaN","userRating":{}}]}}`
	if got := read(t, p)["9"]; got.Name != "7" || len(got.Seen) != 1 || got.Total != 1 || got.Rating != nil {
		t.Errorf("got %+v", got)
	}
}

// profile knows one show from Plex and one from the page.
func profile() *model.Profile {
	p := model.New()
	p.Entries["1"] = model.Entry{Answer: model.Liked, From: "plex", Note: "slow", At: time.Unix(1000, 0)}
	p.Entries["2"] = model.Entry{Answer: model.Liked, From: "page", At: time.Unix(1000, 0)}
	p.Watched["1"] = model.Watched{Total: 6, Seen: 6}
	p.PlexSaid["1"] = 8
	return &p
}

func failing(t *testing.T, status int, want string) {
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/library/sections" { // it goes wrong halfway
			return false
		}
		w.WriteHeader(status)
		return true
	}
	who, before := profile(), profile()
	shows, err := one(ctx, p.URL, "server-home")
	if err == nil || shows != nil {
		t.Fatalf("got %v, %v", shows, err)
	}
	if plex.Apply(who, []plex.Reading{{Address: "http://plex:32400", Err: err}}, now); who.Plex.Problem != want {
		t.Errorf("problem %q, want %q", who.Plex.Problem, want)
	}
	if !reflect.DeepEqual(who.Entries, before.Entries) || !reflect.DeepEqual(who.Watched, before.Watched) {
		t.Error("something was lost")
	}
}

func TestServerAway(t *testing.T)    { failing(t, 502, "plex.problem.away") }
func TestSignInExpired(t *testing.T) { failing(t, 401, "plex.problem.signin") }

// One show that can't be opened must not hide all the others, but losing the sign-in there counts.
func TestOneShowFails(t *testing.T) {
	p, status := start(t), 500
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/library/metadata/110/children" {
			return false
		}
		w.WriteHeader(status)
		return true
	}
	if got := read(t, p)["1972"]; got.Total != 120 || len(got.Seen) != 3 {
		t.Errorf("got %+v", got)
	}
	status = 401
	if _, err := one(ctx, p.URL, "server-home"); err != plex.SignIn {
		t.Errorf("got %v", err)
	}
}

func TestStops(t *testing.T) {
	p := start(t)
	cx, stop := context.WithCancel(ctx)
	p.first = func(http.ResponseWriter, *http.Request) bool { stop(); time.Sleep(20 * time.Millisecond); return false }
	if _, err := one(cx, p.URL, "server-home"); err != plex.Away {
		t.Errorf("got %v", err)
	}
}

func TestOnlyReads(t *testing.T) {
	p := start(t) // fails the test on anything but GET
	read(t, p)
	if len(p.calls) < 5 {
		t.Errorf("only %v", p.calls)
	}
}

var now = time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)

func answer(t *testing.T, p *model.Profile, s plex.Show) model.Entry {
	t.Helper()
	apply(p, s)
	return p.Entries[s.TMDB]
}

func TestBands(t *testing.T) {
	for r, want := range map[float64]model.Answer{10: model.Loved, 9: model.Loved, 8: model.Liked, 6: model.Liked, 5: model.Disliked, 0.5: model.Disliked} {
		p := model.New()
		if got := answer(t, &p, plex.Show{TMDB: "7", Rating: f(r)}); got.Answer != want || got.From != "plex" || !got.At.Equal(now) {
			t.Errorf("%v: %+v, want %s", r, got, want)
		}
	}
}

func TestEpisodeAverage(t *testing.T) {
	for _, x := range []struct {
		show *float64
		each []float64
		want model.Answer
		from string
	}{
		{nil, []float64{9, 9, 10}, model.Loved, "plex_episodes"},
		{nil, []float64{4, 5, 4}, model.Disliked, "plex_episodes"},
		{nil, []float64{8, 8, 8, 9, 9, 9}, model.Loved, "plex_episodes"},                         // 8.5
		{nil, []float64{5, 5, 5, 5, 5, 5, 5, 6, 6, 6, 6, 6, 6, 6}, model.Liked, "plex_episodes"}, // 5.5
		{nil, []float64{10, 10}, "", ""},
		{f(4), []float64{9, 9, 10}, model.Disliked, "plex"},
	} {
		p := model.New()
		if got := answer(t, &p, plex.Show{TMDB: "7", Rating: x.show, Seen: rated(x.each...)}); got.Answer != x.want || got.From != x.from {
			t.Errorf("%+v: got %+v", x, got)
		}
	}
}

func TestPageAnswerStays(t *testing.T) {
	for _, a := range []model.Answer{model.Loved, model.Liked, model.Disliked, model.Dropped, model.NotForMe} {
		p, e := model.New(), model.Entry{Answer: a, From: "page", At: now.AddDate(-1, 0, 0), Note: "mine"}
		p.Entries["7"] = e
		if got := answer(t, &p, plex.Show{TMDB: "7", Rating: f(7), RatedAt: now}); got != e {
			t.Errorf("%s became %+v", a, got)
		}
	}
}

// Being on the list or still watching is no rating, and ratings brought in or tapped on the first visit are older than news from Plex.
func TestNewsFromPlexReplaces(t *testing.T) {
	for _, e := range []model.Entry{{Answer: model.Want, From: "page"}, {Answer: model.Still, From: "page"}, {Answer: model.Liked, From: "import"}, {Answer: model.NotForMe, From: "import"}, {Answer: model.Loved, From: "first_visit"}} {
		e.At, e.Note = now.AddDate(-1, 0, 0), "mine"
		p := model.New()
		p.Entries["7"] = e
		if got := answer(t, &p, plex.Show{TMDB: "7"}); got != e {
			t.Errorf("%s from %s became %+v without a rating", e.Answer, e.From, got)
		}
		if got, want := answer(t, &p, plex.Show{TMDB: "7", Rating: f(5), RatedAt: now}), (model.Entry{Answer: model.Disliked, From: "plex", At: now, Note: "mine"}); got != want {
			t.Errorf("%s from %s became %+v", e.Answer, e.From, got)
		}
		p.Entries["7"] = e // given after that rating, so the rating is no news
		if got := answer(t, &p, plex.Show{TMDB: "7", Rating: f(5), RatedAt: now}); got != e {
			t.Errorf("%s from %s became %+v by an old rating", e.Answer, e.From, got)
		}
	}
}

// Undo takes back what the person did, never what Plex said since.
func TestUndoKeepsNewsFromPlex(t *testing.T) {
	past := now.AddDate(0, 0, -1)
	fromPlex, onPage := model.Entry{Answer: model.Liked, From: "plex", At: past, Note: "mine"}, model.Entry{Answer: model.Loved, From: "page", At: past}
	news := func(a model.Answer, note string) model.Entry {
		return model.Entry{Answer: a, From: "plex", At: now, Note: note}
	}
	dislike := func(p *model.Profile) { queue.Answer(p, "7", model.Disliked, now) }
	for _, x := range []struct {
		name        string
		before      model.Entry
		act         func(p *model.Profile)
		rating      *float64    // from Plex, after the click
		then, after model.Entry // before and after Undo
	}{
		{"a skipped card gets a rating", model.Entry{}, func(p *model.Profile) { queue.Skip(p, "7") }, f(10), news(model.Loved, ""), news(model.Loved, "")},
		{"wanted, then rated", model.Entry{}, func(p *model.Profile) { queue.Answer(p, "7", model.Want, now) }, f(6), news(model.Liked, ""), news(model.Liked, "")},
		{"answered here, then changed there", fromPlex, dislike, f(10), model.Entry{Answer: model.Disliked, From: "page", At: now, Note: "mine"}, news(model.Loved, "mine")},
		{"cleared here, then changed there", fromPlex, func(p *model.Profile) { queue.Clear(p, "7") }, f(10), news(model.Loved, ""), news(model.Loved, "mine")},
		{"cleared here, no news", fromPlex, func(p *model.Profile) { queue.Clear(p, "7") }, f(8), model.Entry{}, fromPlex},
		{"answered here, then taken away there", model.Entry{Answer: model.Liked, From: "plex", At: past}, dislike, nil, model.Entry{Answer: model.Disliked, From: "page", At: now}, model.Entry{}},
		{"a rating given here before stays", onPage, func(p *model.Profile) { queue.Answer(p, "7", model.Want, now) }, f(3), news(model.Disliked, ""), onPage},
	} {
		p := model.New()
		p.Shows.Day = model.Day{Date: "2026-12-27", Cards: []model.Card{{TMDB: "7", Kind: "pick"}, {TMDB: "8", Kind: "pick"}}, Skipped: map[string]bool{}}
		if x.before.Answer != "" {
			p.Entries["7"] = x.before
		}
		if x.before.From == "plex" {
			p.PlexSaid["7"] = 8
		}
		x.act(&p)
		apply(&p, plex.Show{TMDB: "7", Rating: x.rating}, plex.Show{TMDB: "8", Rating: f(1)})
		if got := p.Entries["7"]; got != x.then {
			t.Errorf("%s: %+v, want %+v", x.name, got, x.then)
		}
		queue.Undo(&p)
		if got, there := p.Entries["7"]; got != x.after || there != (x.after != model.Entry{}) {
			t.Errorf("%s, after Undo: %+v, want %+v", x.name, got, x.after)
		}
		if p.Entries["8"].Answer != model.Disliked {
			t.Errorf("%s: Undo changed another show: %+v", x.name, p.Entries["8"])
		}
	}
}

// Marked as watched by mistake in Plex and taken back. A show that left the server keeps its count.
func TestUnmarkedInPlex(t *testing.T) {
	p := profile()
	p.Watched["39185"] = model.Watched{Total: 54, Seen: 54, Last: now}
	shows, err := one(ctx, start(t).URL, "server-home") // 39185 is there with nothing watched, 1 is not there
	if err != nil {
		t.Fatal(err)
	}
	apply(p, shows...)
	if w, there := p.Watched["39185"]; there || p.Watched["1"].Seen != 6 {
		t.Errorf("got %+v, and %+v for the show that left", w, p.Watched["1"])
	}
}

func TestPlexChangesItsOwnAnswer(t *testing.T) {
	rated := now.AddDate(0, 0, -3)
	p := profile()
	if got := answer(t, p, plex.Show{TMDB: "1", Rating: f(8), RatedAt: rated}); got != profile().Entries["1"] {
		t.Errorf("the same rating changed something: %+v", got)
	}
	if got, want := answer(t, p, plex.Show{TMDB: "1", Rating: f(10), RatedAt: rated}), (model.Entry{Answer: model.Loved, From: "plex", Note: "slow", At: rated}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := answer(t, p, plex.Show{TMDB: "1"}); got.Answer != "" || got.Note != "slow" {
		t.Errorf("the rating is gone from Plex, the note stays: %+v", got)
	}
	if got := answer(t, p, plex.Show{TMDB: "1", Rating: f(3)}); got.Answer != model.Disliked || got.Note != "slow" || got.From != "plex" {
		t.Errorf("a note alone is no answer: %+v", got)
	}
}

func said(t *testing.T, p *model.Profile, want map[string]float64) {
	t.Helper()
	if !reflect.DeepEqual(p.PlexSaid, want) {
		t.Errorf("PlexSaid is %v, want %v", p.PlexSaid, want)
	}
}

// An answer cleared on the page comes back only when the rating in Plex changes.
func TestClearedStaysCleared(t *testing.T) {
	for name, show := range map[string]func(float64) plex.Show{
		"show":     func(r float64) plex.Show { return plex.Show{TMDB: "7", Rating: f(r)} },
		"episodes": func(r float64) plex.Show { return plex.Show{TMDB: "7", Seen: rated(r-1, r, r, r)} }, // rounds to r
	} {
		p := model.New()
		if got := answer(t, &p, show(9)); got.Answer != model.Loved {
			t.Errorf("%s, first: %+v", name, got)
		}
		said(t, &p, map[string]float64{"7": 9})
		delete(p.Entries, "7")
		if got := answer(t, &p, show(9)); got.Answer != "" {
			t.Errorf("%s: the cleared answer came back: %+v", name, got)
		}
		if got := answer(t, &p, show(10)); got.Answer != model.Loved {
			t.Errorf("%s: a new rating is news: %+v", name, got)
		}
		said(t, &p, map[string]float64{"7": 10})
	}
}

// What Plex said is remembered beside an answer from the page, so clearing that one brings nothing back either.
func TestSaidBesidePageAnswer(t *testing.T) {
	p := profile()
	if got := answer(t, p, plex.Show{TMDB: "2", Rating: f(10)}); got != profile().Entries["2"] {
		t.Errorf("got %+v", got)
	}
	said(t, p, map[string]float64{"1": 8, "2": 10})
	delete(p.Entries, "2")
	if got := answer(t, p, plex.Show{TMDB: "2", Rating: f(10)}); got.Answer != "" {
		t.Errorf("got %+v", got)
	}
}

func TestRatingRemovedInPlex(t *testing.T) {
	p := profile()
	p.Entries["3"], p.PlexSaid["2"], p.PlexSaid["3"] = model.Entry{Answer: model.Loved, From: "plex_episodes"}, 10, 9
	apply(p, plex.Show{TMDB: "2"}, plex.Show{TMDB: "3", Seen: rated(9, 9)})
	said(t, p, map[string]float64{"1": 8}) // 1 was not mentioned, as when a show leaves the server
	if _, there := p.Entries["3"]; there || p.Entries["2"] != profile().Entries["2"] || p.Entries["1"] != profile().Entries["1"] {
		t.Errorf("only the answer from Plex goes: %+v", p.Entries)
	}
	if got := answer(t, p, plex.Show{TMDB: "3", Seen: rated(9, 9, 9)}); got.Answer != model.Loved {
		t.Errorf("rated again as before: %+v", got)
	}
}

// A show nobody watched must still tell that its rating is gone, all the way from the server.
func TestRemovedRatingOfUnwatchedShow(t *testing.T) {
	shows, err := one(ctx, start(t).URL, "server-home")
	if err != nil {
		t.Fatal(err)
	}
	p := model.New()
	p.Entries["39185"], p.PlexSaid["39185"] = model.Entry{Answer: model.Liked, From: "plex"}, 8
	apply(&p, shows...)
	if _, there := p.Entries["39185"]; there {
		t.Error("the answer stayed")
	}
	said(t, &p, map[string]float64{"87108": 9, "1972": 9, "65494": 4})
}

func TestMatchedByIdOnly(t *testing.T) {
	shows, err := one(ctx, start(t).URL, "server-home")
	if err != nil {
		t.Fatal(err)
	}
	p := profile()
	p.Zone, p.Plex.Problem = "Europe/Warsaw", "plex.problem.away"
	apply(p, shows...)
	if p.Plex.Unmatched != 1 || p.Plex.Problem != "" || !p.Plex.Checked.Equal(now) {
		t.Errorf("got %+v", p.Plex)
	}
	if _, there := p.Watched["2316"]; !there || len(p.Watched) != 5 { // the one from before, and four with an id
		t.Errorf("got %+v", p.Watched)
	}
	if _, there := p.Entries[""]; there || p.Watched["1"].Seen != 6 {
		t.Error("a show without an id got in, or one that left the server was forgotten")
	}
	for id, want := range map[string]model.Watched{
		"87108": {Total: 5, Seen: 4, Last: time.Unix(1764579600, 0), Played: time.Unix(1764579600, 0)},
		"1972":  {Total: 73, Seen: 3, Last: time.Unix(1764662400, 0), Played: time.Unix(1764662400, 0)},
		"2316":  {Total: 307, Seen: 1},
	} {
		if got := p.Watched[id]; got != want {
			t.Errorf("%s: got %+v, want %+v", id, got, want)
		}
	}
}

// devhost starts the pretend Plex for the page tests. script puts one or more of them into all. stop gives what the first was asked for.
func devhost(t *testing.T, script string) (urls []string, stop func() (requests []struct{ Method, Path string })) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no Node here")
	}
	file, _ := filepath.Abs("../../tools/devhost/plex.mjs")
	c := exec.Command(node, "--input-type=module", "-e", `import {plex} from "file://`+file+`"; let all; `+script+`; console.log(JSON.stringify(all.map(p => p.url))); process.stdin.resume(); process.stdin.on("end", () => { console.log(JSON.stringify(all[0].requests)); for (const p of all) p.close(); });`)
	c.Stderr = os.Stderr
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	said := json.NewDecoder(out)
	if err := said.Decode(&urls); err != nil {
		t.Fatal(err)
	}
	return urls, func() (requests []struct{ Method, Path string }) {
		in.Close()
		if err := said.Decode(&requests); err != nil {
			t.Fatal(err)
		}
		return requests
	}
}

// The pretend Plex for the page tests must speak the same language as this package.
func TestAgainstDevhost(t *testing.T) {
	urls, stop := devhost(t, `all = [await plex({typed: true})]`)
	url := urls[0]
	pin, err := plex.StartLink(ctx, url, me)
	if err != nil {
		t.Fatal(err)
	}
	account, err := plex.CheckLink(ctx, url, me, pin)
	if err != nil || account == "" {
		t.Fatalf("got %q, %v", account, err)
	}
	at, err := plex.ServerToken(ctx, url, url, me, account)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := one(ctx, url, account); err != plex.SignIn {
		t.Errorf("the account's token should not open the server: %v", err)
	}
	shows, err := one(ctx, at.Way, at.Token)
	if err != nil {
		t.Fatal(err)
	}
	p := model.New()
	apply(&p, shows...)
	if p.Plex.Unmatched != 2 || p.Entries["1404"].Answer != model.Loved || p.Entries["1400"].From != "plex_episodes" { // a show and a movie
		t.Errorf("got %+v", p)
	}
	for id, want := range map[string]model.Answer{"m603": model.Loved, "m348": model.Liked, "m5491": model.Disliked, "m78": model.Loved, "m157336": "", "m105": ""} {
		if w := p.Watched[id]; p.Entries[id].Answer != want || w.Total != 1 || w.Seen != 1 || w.Binged || w.Last.IsZero() != (id == "m105") {
			t.Errorf("%s: got %+v, %+v", id, p.Entries[id], w)
		}
	}
	for _, id := range []string{"m329865", "m1396", "m238"} { // stopped halfway, and never started
		if w, there := p.Watched[id]; there {
			t.Errorf("%s: got %+v", id, w)
		}
	}
	for id, want := range map[string]struct {
		total, seen int
		binged      bool
		ask         string
	}{"1404": {13, 13, true, ""}, "790": {16, 15, false, "how"}, "1668": {24, 5, false, "what"}, "1972": {73, 73, false, "how"}, "1400": {5, 3, false, ""}} {
		w, e := p.Watched[id], p.Entries[id]
		if ask := watch.Ask(w, &e, time.Now()); w.Total != want.total || w.Seen != want.seen || w.Binged != want.binged || ask != want.ask {
			t.Errorf("%s: got %+v and %q, want %+v", id, w, ask, want)
		}
	}
	requests := stop()
	if len(requests) < 10 {
		t.Fatalf("requests: %v", requests)
	}
	for _, r := range requests {
		if r.Method != "GET" && r.Path != "/api/v2/pins" {
			t.Errorf("%s %s", r.Method, r.Path)
		}
	}
}
