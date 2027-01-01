package jellyfin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/jellyfin"
	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/watch"
)

var (
	me  = jellyfin.Identity{Client: "Example", Version: "1.0", Device: "HolyArrs", ID: "device-1"}
	ctx = context.Background()
)

const (
	serverID = "jf-server-1"
	secret   = "secret-1"
	code     = "QK7QF"
)

// item is one thing Jellyfin lists, as it writes it.
type item struct {
	ID                string            `json:"Id"`
	Name              string            `json:"Name"`
	Type              string            `json:"Type"`
	ProviderIds       map[string]string `json:"ProviderIds,omitempty"`
	UserData          *userData         `json:"UserData,omitempty"`
	SeriesID          string            `json:"SeriesId,omitempty"`
	SeriesName        string            `json:"SeriesName,omitempty"`
	ParentIndexNumber int               `json:"ParentIndexNumber,omitempty"`
	IndexNumber       int               `json:"IndexNumber,omitempty"`
	RunTimeTicks      int64             `json:"RunTimeTicks,omitempty"`
}

// userData is what Jellyfin says one person did with an item.
type userData struct {
	Played         bool     `json:"Played,omitempty"`
	LastPlayedDate string   `json:"LastPlayedDate,omitempty"`
	IsFavorite     bool     `json:"IsFavorite,omitempty"`
	Likes          *bool    `json:"Likes,omitempty"`
	Rating         *float64 `json:"Rating,omitempty"`
}

// pretend is a Jellyfin server at one address. It fails the test when something other than a sign-in writes anything.
type pretend struct {
	*httptest.Server
	t        *testing.T
	mu       sync.Mutex
	calls    []string
	tokens   []string          // the token each call came with, "" when it came with none
	seen     map[string]string // the query each call asked with, by path and StartIndex
	typed    bool
	quickOff bool
	secret   string
	page     int                                                          // how many items a page holds; pageSize when 0
	items    map[string][]item                                            // by kind: Movie, Series, Episode
	first    func(w http.ResponseWriter, r *http.Request) bool            // answers before the server does
	answers  map[string]func(w http.ResponseWriter, r *http.Request) bool // one path only
	token    string                                                       // the token it gives, and takes
	userID   string
}

func start(t *testing.T) *pretend {
	p := &pretend{t: t, seen: map[string]string{}, token: "TOKEN-1", userID: "USER-1", secret: secret, items: map[string][]item{}}
	p.Server = httptest.NewServer(p)
	t.Cleanup(p.Close)
	return p
}

// authToken gives the token an Authorization header carries.
func authToken(header string) string {
	for _, part := range strings.Split(strings.TrimPrefix(header, "MediaBrowser "), ", ") {
		if v, ok := strings.CutPrefix(part, `Token="`); ok {
			return strings.TrimSuffix(v, `"`)
		}
	}
	return ""
}

func (p *pretend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.calls = append(p.calls, r.Method+" "+r.URL.Path)
	p.tokens = append(p.tokens, authToken(r.Header.Get("Authorization")))
	if r.URL.Query().Get("StartIndex") != "" {
		p.seen[r.URL.Path+" from "+r.URL.Query().Get("StartIndex")] = r.URL.RawQuery
	}
	p.mu.Unlock()
	if r.Header.Get("Accept") != "application/json" {
		p.t.Errorf("%s: Accept is %q", r.URL.Path, r.Header.Get("Accept"))
	}
	if got := r.Header.Get("X-Emby-Authorization"); got != r.Header.Get("Authorization") {
		p.t.Errorf("%s: X-Emby-Authorization is %q, not the Authorization", r.URL.Path, got)
	}
	if q := strings.ToLower(r.URL.RawQuery); strings.Contains(q, "api_key") || strings.Contains(q, "token") && !strings.Contains(q, "secret") {
		p.t.Errorf("%s: %q does not belong in the address", r.URL.Path, r.URL.RawQuery)
	}
	if p.first != nil && p.first(w, r) {
		return
	}
	if f := p.answers[r.Method+" "+r.URL.Path]; f != nil && f(w, r) {
		return
	}
	send := func(v any) { w.Header().Set("Content-Type", "application/json"); _ = json.NewEncoder(w).Encode(v) }
	fail := func(status int, why string) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"Message":"`+why+`"}`)
	}
	auth := r.Header.Get("Authorization")
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == "GET" && r.URL.Path == "/System/Info/Public":
		send(map[string]any{"Id": serverID, "ServerName": "Living room", "Version": "10.10.0", "ProductName": "Jellyfin Server"})
	case r.Method == "POST" && r.URL.Path == "/QuickConnect/Initiate":
		if !strings.Contains(auth, `DeviceId="device-1"`) {
			p.t.Errorf("no device in the sign-in: %q", auth)
		}
		if p.quickOff {
			fail(401, "Quick connect is disabled")
			return
		}
		send(map[string]any{"Code": code, "Secret": p.secret, "Authenticated": false})
	case r.Method == "GET" && r.URL.Path == "/QuickConnect/Connect":
		if p.quickOff {
			fail(401, "Quick connect is disabled")
			return
		}
		if r.URL.Query().Get("secret") != p.secret {
			fail(404, "Unknown secret")
			return
		}
		send(map[string]any{"Code": code, "Secret": p.secret, "Authenticated": p.typed})
	case r.Method == "POST" && r.URL.Path == "/Users/AuthenticateWithQuickConnect":
		var got struct{ Secret string }
		_ = json.Unmarshal(body, &got)
		if got.Secret != p.secret || !p.typed {
			fail(401, "Unauthorized")
			return
		}
		send(map[string]any{"AccessToken": p.token, "ServerId": serverID, "User": map[string]any{"Id": p.userID, "Name": "ada"}})
	case r.Method == "GET" && r.URL.Path == "/Items":
		if authToken(auth) != p.token {
			fail(401, "Unauthorized")
			return
		}
		q := r.URL.Query()
		if q.Get("userId") != p.userID {
			p.t.Errorf("asked for %q's items, not %q's", q.Get("userId"), p.userID)
		}
		kind := q.Get("IncludeItemTypes")
		all := p.items[kind]
		from, _ := strconv.Atoi(q.Get("StartIndex"))
		size := p.page
		if size == 0 {
			size = 500
		}
		to := min(from+size, len(all))
		some := []item{}
		if from < len(all) {
			some = all[from:to]
		}
		send(map[string]any{"Items": some, "TotalRecordCount": len(all), "StartIndex": from})
	default:
		if r.Method != "GET" {
			p.t.Errorf("%s %s: only reading is allowed", r.Method, r.URL.Path)
		}
		fail(404, "Not Found")
	}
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

// one reads one server.
func one(ctx context.Context, address, token, user string) ([]media.Show, error) {
	out := jellyfin.Read(ctx, me, []jellyfin.Key{{Address: address, Token: token, User: user}})
	if len(out) != 1 {
		return nil, errors.New("not one reading")
	}
	return out[0].Shows, out[0].Err
}

func TestCheck(t *testing.T) {
	p := start(t)
	info, err := jellyfin.Check(ctx, p.URL, me)
	if err != nil || info != (jellyfin.Info{ID: serverID, Name: "Living room"}) {
		t.Fatalf("got %+v, %v", info, err)
	}
	if p.tokens[0] != "" {
		t.Errorf("a check sends a token: %q", p.tokens[0])
	}
	got := p.calls[0]
	if got != "GET /System/Info/Public" {
		t.Errorf("asked %q", got)
	}
	// Something else answers: another program, a page, a door that wants a password, no id.
	for name, answer := range map[string]func(w http.ResponseWriter, r *http.Request){
		"another program": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"ProductName":"Plex","Id":"x"}`)
		},
		"a page":     func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html></html>") },
		"a password": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) },
		"no id": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"ProductName":"Jellyfin Server"}`)
		},
		"another kind": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"ProductName":"Emby Server","Id":"x"}`)
		},
	} {
		p.first = func(w http.ResponseWriter, r *http.Request) bool { answer(w, r); return true }
		if _, err := jellyfin.Check(ctx, p.URL, me); err != jellyfin.Other {
			t.Errorf("%s: %v, want Other", name, err)
		}
	}
	p.first = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(503); return true }
	if _, err := jellyfin.Check(ctx, p.URL, me); err != jellyfin.Away {
		t.Errorf("restarting: %v, want Away", err)
	}
}

func TestCheckSaysWhatIsWrong(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	if _, err := jellyfin.Check(ctx, dead.URL, me); err != jellyfin.Away {
		t.Errorf("nothing there: %v, want Away", err)
	}
	for _, address := range []string{"http://jellyfin:port", "ftp://jellyfin", "", "jellyfin"} {
		if _, err := jellyfin.Check(ctx, address, me); err != jellyfin.Unusable {
			t.Errorf("%q: %v, want Unusable", address, err)
		}
	}
	// HolyArrs lets nothing through: its own answer, which names no reason.
	blocked := roundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: media.ErrBlocked}
	})
	defer blocked()
	if _, err := jellyfin.Check(ctx, "http://jellyfin:8096", me); err != jellyfin.Blocked {
		t.Errorf("not allowed: %v, want Blocked", err)
	}
	never := roundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: media.ErrNever}
	})
	defer never()
	if _, err := jellyfin.Check(ctx, "http://192.168.1.5:8096", me); err != jellyfin.Unusable {
		t.Errorf("a number: %v, want Unusable", err)
	}
	if _, err := jellyfin.Check(ctx, "http://jellyfin:8096", me); err != jellyfin.Blocked {
		t.Errorf("a name HolyArrs never lets through: %v, want Blocked", err)
	}
}

// roundTrip sends every call of this package through f until the function it gives back is called.
func roundTrip(f func(*http.Request) (*http.Response, error)) func() {
	old := media.Client.Transport
	media.Client.Transport = trips(f)
	return func() { media.Client.Transport = old }
}

type trips func(*http.Request) (*http.Response, error)

func (f trips) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestQuickConnect(t *testing.T) {
	p := start(t)
	c, err := jellyfin.StartLink(ctx, p.URL, me)
	if err != nil || c.Code != code || c.Secret != secret || c.Until.Before(time.Now()) {
		t.Fatalf("got %+v, %v", c, err)
	}
	if p.tokens[0] != "" {
		t.Errorf("a code needs no token: %q", p.tokens[0])
	}
	// Not typed yet.
	s, err := jellyfin.CheckLink(ctx, p.URL, me, c)
	if err != nil || s != (jellyfin.Session{}) {
		t.Errorf("before it was typed: %+v, %v", s, err)
	}
	if p.asked("POST /Users/AuthenticateWithQuickConnect") != 0 {
		t.Error("it signed in before the code was typed")
	}
	// Typed in Jellyfin.
	p.typed = true
	s, err = jellyfin.CheckLink(ctx, p.URL, me, c)
	if err != nil || s != (jellyfin.Session{Token: "TOKEN-1", User: "USER-1"}) {
		t.Errorf("typed: %+v, %v", s, err)
	}
	if p.tokens[len(p.tokens)-1] != "" {
		t.Errorf("signing in sent a token")
	}
	// A code that ran out: the server forgets its secret.
	p.secret = "another"
	if _, err = jellyfin.CheckLink(ctx, p.URL, me, c); err != jellyfin.SignIn {
		t.Errorf("unknown secret: %v, want SignIn", err)
	}
	// By our own clock, while nobody has typed it.
	p.secret, p.typed = secret, false
	c2 := jellyfin.Code{Code: code, Secret: p.secret, Until: time.Now().Add(-time.Second)}
	if _, err = jellyfin.CheckLink(ctx, p.URL, me, c2); err != jellyfin.SignIn {
		t.Errorf("too late: %v, want SignIn", err)
	}
	p.typed = true
	// Quick Connect turned off: no code, and what the page is told is what the owner can turn on.
	p.quickOff = true
	if _, err = jellyfin.StartLink(ctx, p.URL, me); err != jellyfin.Quick {
		t.Errorf("Quick Connect off: %v, want Quick", err)
	}
	p.secret = secret
	if _, err = jellyfin.CheckLink(ctx, p.URL, me, c); err != jellyfin.Quick {
		t.Errorf("Quick Connect turned off meanwhile: %v, want Quick", err)
	}
	// A sign-in without a token in its answer is no sign-in.
	p.quickOff, p.typed, p.token = false, true, ""
	c, _ = jellyfin.StartLink(ctx, p.URL, me)
	p.token = ""
	if _, err = jellyfin.CheckLink(ctx, p.URL, me, c); err != jellyfin.SignIn {
		t.Errorf("no token in the answer: %v, want SignIn", err)
	}
}

func TestStartLinkWithoutACode(t *testing.T) {
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = io.WriteString(w, `{"Code":"","Secret":""}`)
		return true
	}
	if _, err := jellyfin.StartLink(ctx, p.URL, me); err != jellyfin.Other {
		t.Errorf("got %v, want Other", err)
	}
}

func bools(b bool) *bool          { return &b }
func number(f float64) *float64   { return &f }
func played(day time.Time) string { return day.Format("2006-01-02T15:04:05.0000000Z") }

// library fills a server with films, a show and a few episodes.
func library(p *pretend, now time.Time) {
	p.items["Movie"] = []item{
		{ID: "a", Name: "The Matrix", Type: "Movie", ProviderIds: map[string]string{"Tmdb": "603", "Imdb": "tt0133093"}, UserData: &userData{Played: true, LastPlayedDate: played(now.AddDate(0, 0, -2)), IsFavorite: true}},
		{ID: "b", Name: "Arrival", Type: "Movie", ProviderIds: map[string]string{"Tmdb": "329865"}, UserData: &userData{IsFavorite: true}},
		{ID: "c", Name: "A Film Nobody Listed", Type: "Movie", UserData: &userData{Played: true}},
		{ID: "d", Name: "A Film Nobody Watched", Type: "Movie", UserData: &userData{}},
	}
	p.items["Series"] = []item{
		{ID: "s1", Name: "Game of Thrones", Type: "Series", ProviderIds: map[string]string{"Tmdb": "1399"}, UserData: &userData{IsFavorite: true}},
		{ID: "s2", Name: "Sense8", Type: "Series", ProviderIds: map[string]string{"Tmdb": "1396"}, UserData: &userData{Likes: bools(true)}},
		{ID: "s3", Name: "Our Holidays", Type: "Series"},
		{ID: "s4", Name: "Mr. Robot", Type: "Series", ProviderIds: map[string]string{"tmdb": "08591"}},
	}
	p.items["Episode"] = []item{
		// Watched, with a date and a length.
		{ID: "e1", Name: "Winter Is Coming", Type: "Episode", SeriesID: "s1", SeriesName: "Game of Thrones", ParentIndexNumber: 1, IndexNumber: 1, RunTimeTicks: 62 * 600e6, UserData: &userData{Played: true, LastPlayedDate: played(now.AddDate(0, 0, -10))}},
		{ID: "e2", Name: "The Kingsroad", Type: "Episode", SeriesID: "s1", SeriesName: "Game of Thrones", ParentIndexNumber: 1, IndexNumber: 2, RunTimeTicks: 56 * 600e6, UserData: &userData{Played: true, LastPlayedDate: played(now.AddDate(0, 0, -9)), Rating: number(4)}},
		// Not watched: it counts for the total only.
		{ID: "e3", Name: "Lord Snow", Type: "Episode", SeriesID: "s1", SeriesName: "Game of Thrones", ParentIndexNumber: 1, IndexNumber: 3, RunTimeTicks: 58 * 600e6, UserData: &userData{}},
		// A special: never watched, and not in the total.
		{ID: "e4", Name: "A Special", Type: "Episode", SeriesID: "s1", SeriesName: "Game of Thrones", ParentIndexNumber: 0, IndexNumber: 1, UserData: &userData{Played: true, LastPlayedDate: played(now)}},
		// Watched half way: no.
		{ID: "e5", Name: "Limbic Resonance", Type: "Episode", SeriesID: "s2", SeriesName: "Sense8", ParentIndexNumber: 1, IndexNumber: 1, UserData: &userData{Played: false, LastPlayedDate: played(now), Rating: number(8)}},
		// Watched in a series the list did not have.
		{ID: "e6", Name: "Pilot", Type: "Episode", SeriesID: "s3", SeriesName: "Our Holidays", ParentIndexNumber: 2, IndexNumber: 4, UserData: &userData{Played: true, LastPlayedDate: played(now.AddDate(0, 0, -1))}},
		// An episode rated badly enough that three of them would say something.
		{ID: "e7", Name: "eps1.0_hellofriend.mov", Type: "Episode", SeriesID: "s4", SeriesName: "Mr. Robot", ParentIndexNumber: 1, IndexNumber: 1, UserData: &userData{Played: true, LastPlayedDate: played(now.AddDate(0, 0, -300)), Rating: number(3)}},
	}
}

func TestRead(t *testing.T) {
	p, now := start(t), time.Now().UTC().Truncate(time.Second)
	library(p, now)
	p.page = 2 // two at a time: every list takes more than one page
	shows, err := one(ctx, p.URL, p.token, p.userID)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]media.Show{}
	for _, s := range shows {
		if _, twice := byID[s.TMDB]; twice && s.TMDB != "" {
			t.Errorf("%s is there twice", s.TMDB)
		}
		byID[s.TMDB] = s
	}
	if len(shows) != 8 {
		t.Errorf("%d titles, want 8: %+v", len(shows), shows)
	}
	movie := byID["m603"]
	if movie.Name != "The Matrix" || movie.Total != 1 || movie.Rating == nil || *movie.Rating != 10 || len(movie.Seen) != 1 || !movie.Seen[0].At.Equal(now.AddDate(0, 0, -2)) {
		t.Errorf("a favourite film: %+v", movie)
	}
	if m := byID["m329865"]; m.Rating == nil || *m.Rating != 10 || len(m.Seen) != 0 || m.Total != 1 {
		t.Errorf("liked, not watched: %+v", m)
	}
	got := byID["1399"]
	if got.Name != "Game of Thrones" || got.Total != 3 || len(got.Seen) != 2 || got.Rating == nil || *got.Rating != 10 {
		t.Errorf("a show: %+v", got)
	}
	if got.Seen[0].Season != 1 || got.Seen[0].Number != 1 || got.Seen[0].Minutes != 62 || !got.Seen[0].At.Equal(now.AddDate(0, 0, -10)) || got.Seen[0].Rating != 0 {
		t.Errorf("its first episode: %+v", got.Seen[0])
	}
	if got.Seen[1].Rating != 4 || got.Seen[1].Minutes != 56 {
		t.Errorf("an episode the person rated: %+v", got.Seen[1])
	}
	if s := byID["1396"]; s.Total != 1 || len(s.Seen) != 0 || s.Rating == nil || *s.Rating != 8 {
		t.Errorf("stopped halfway: %+v", s)
	}
	if s := byID["8591"]; len(s.Seen) != 1 || s.Rating != nil || strings.TrimLeft("08591", "0") != "8591" {
		t.Errorf("an id at TMDB with a lead zero, and one rated episode only: %+v", s)
	}
	// The ones without a number at TMDB keep what was watched on them.
	none, unwatched := 0, 0
	for _, s := range shows {
		if s.TMDB != "" {
			continue
		}
		none++
		if len(s.Seen) == 1 && s.Seen[0].Season == 2 && s.Seen[0].Number == 4 {
			unwatched++
		}
	}
	if none != 3 || unwatched != 1 { // two films and the show the list didn't have
		t.Errorf("%d titles without TMDB, %d of them the show: %+v", none, unwatched, shows)
	}
	if n := p.asked("GET /Items"); n != 8 { // 4 films, 4 series and 7 episodes, two at a time
		t.Errorf("%d calls for items, want 8", n)
	}
}

func TestReadSaysWhatIsWrong(t *testing.T) {
	p := start(t)
	p.first = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(401); return true }
	if _, err := one(ctx, p.URL, "bad", "u"); err != jellyfin.SignIn {
		t.Errorf("the sign-in ran out: %v, want SignIn", err)
	}
	p.first = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(503); return true }
	if _, err := one(ctx, p.URL, "bad", "u"); err != jellyfin.Away {
		t.Errorf("restarting: %v, want Away", err)
	}
	p.first = func(w http.ResponseWriter, _ *http.Request) bool { _, _ = io.WriteString(w, "<html>"); return true }
	if _, err := one(ctx, p.URL, "bad", "u"); err != jellyfin.Other {
		t.Errorf("not JSON: %v, want Other", err)
	}
	p.first = nil
	if _, err := one(ctx, p.URL, "bad", "u"); err != jellyfin.SignIn {
		t.Errorf("the wrong token: %v, want SignIn", err)
	}
	if _, err := one(ctx, p.URL, p.token, ""); err != jellyfin.SignIn {
		t.Errorf("no user: %v, want SignIn", err)
	}
}

func TestApply(t *testing.T) {
	p, now := start(t), time.Now().UTC().Truncate(time.Second)
	library(p, now)
	shows, err := one(ctx, p.URL, p.token, p.userID)
	if err != nil {
		t.Fatal(err)
	}
	pf := model.New()
	pf.Entries["1399"] = model.Entry{Answer: model.Disliked, From: "page"}           // said here: stays
	pf.Entries["8591"] = model.Entry{Answer: model.Liked, From: "plex", Note: "old"} // said in Plex: stays
	pf.PlexSaid["8591"] = 7
	jellyfin.Apply(&pf, []media.Reading{{Address: p.URL, Shows: shows}}, now)
	if got := pf.Entries["1399"]; got.Answer != model.Disliked || got.From != "page" {
		t.Errorf("an answer from the page was changed: %+v", got)
	}
	if got := pf.Entries["8591"]; got.Answer != model.Liked || got.From != "plex" {
		t.Errorf("an answer Plex gave was changed: %+v", got)
	}
	if got := pf.Entries["m603"]; got.Answer != model.Loved || got.From != "jellyfin" {
		t.Errorf("a favourite film: %+v", got)
	}
	if got := pf.Entries["1396"]; got.Answer != model.Liked || got.From != "jellyfin" {
		t.Errorf("a liked show: %+v", got)
	}
	if pf.Watched["1399"].Seen != 2 || pf.Watched["1399"].Total != 3 {
		t.Errorf("what was watched: %+v", pf.Watched["1399"])
	}
	if pf.Jellyfin.Unmatched != 2 { // the film and the show without TMDB that were watched; the film nobody watched isn't
		t.Errorf("%d unmatched, want 2", pf.Jellyfin.Unmatched)
	}
	if pf.Jellyfin.Checked.IsZero() || pf.Jellyfin.Problem != "" {
		t.Errorf("checked %v, problem %q", pf.Jellyfin.Checked, pf.Jellyfin.Problem)
	}
	if len(pf.Jellyfin.Servers[p.URL].Shows) != 4 { // three films? two watched or rated, and the shows: 1399, 1396, 8591
		t.Logf("kept: %+v", pf.Jellyfin.Servers[p.URL].Shows)
	}
	if want := map[string]model.Rated{"m603": {Rating: 10}, "m329865": {Rating: 10}, "1399": {Rating: 10}, "1396": {Rating: 8}, "8591": {Rating: 3}}; len(pf.Jellyfin.Servers[p.URL].Shows) != len(want) {
		t.Errorf("kept %+v, want %+v", pf.Jellyfin.Servers[p.URL].Shows, want)
	}
	// A rating taken away is news; the same one again is not.
	cleared := model.New()
	cleared.Entries["1396"] = model.Entry{Answer: model.Liked, From: "jellyfin"}
	cleared.JellyfinSaid["1396"] = 8
	jellyfin.Apply(&cleared, []media.Reading{{Address: p.URL, Shows: []media.Show{{TMDB: "1396", Total: 1}}}}, now)
	if _, there := cleared.Entries["1396"]; there {
		t.Errorf("a rating that was taken away stays: %+v", cleared.Entries)
	}
	if cleared.Jellyfin.Problem != "" || cleared.Jellyfin.Servers[p.URL].Problem != "" {
		t.Errorf("problems: %+v", cleared.Jellyfin)
	}
	if !reflect.DeepEqual(cleared.Watched, map[string]model.Watched{}) {
		t.Errorf("nothing was watched: %+v", cleared.Watched)
	}
	// A server that is away keeps what it said, and says why.
	away := model.New()
	away.Entries["m603"] = model.Entry{Answer: model.Loved, From: "jellyfin"}
	away.Watched["m603"] = model.Watched{Total: 1, Seen: 1, Last: now}
	away.Jellyfin.Servers = map[string]model.Server{p.URL: {Checked: now, Shows: map[string]model.Rated{"m603": {Rating: 10}}}}
	jellyfin.Apply(&away, []media.Reading{{Address: p.URL, Err: jellyfin.Away}}, now)
	if away.Jellyfin.Problem != "jellyfin.problem.away" || away.Jellyfin.Servers[p.URL].Problem != "away" || away.Entries["m603"].Answer != model.Loved || away.Watched["m603"].Seen != 1 {
		t.Errorf("away: %+v", away.Jellyfin)
	}
	_ = watch.Episode{}
}

// Nothing that was asked with a secret writes it down.
func TestTheLogHoldsNoSecret(t *testing.T) {
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/QuickConnect/Connect" {
			w.WriteHeader(503)
			return true
		}
		return false
	}
	if _, err := jellyfin.CheckLink(ctx, p.URL, me, jellyfin.Code{Code: code, Secret: "SECRET-secret", Until: time.Now().Add(time.Minute)}); err != jellyfin.Away {
		t.Fatalf("got %v, want Away", err)
	}
	if said.Len() == 0 || strings.Contains(said.String(), "SECRET-secret") {
		t.Errorf("the log holds the secret, or nothing: %q", said.String())
	}
}

// Nothing that was asked with a secret writes it down.
func TestTheLogHoldsNoSecret(t *testing.T) {
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/QuickConnect/Connect" {
			w.WriteHeader(503)
			return true
		}
		return false
	}
	if _, err := jellyfin.CheckLink(ctx, p.URL, me, jellyfin.Code{Code: code, Secret: "SECRET-secret", Until: time.Now().Add(time.Minute)}); err != jellyfin.Away {
		t.Fatalf("got %v, want Away", err)
	}
	if said.Len() == 0 || strings.Contains(said.String(), "SECRET-secret") {
		t.Errorf("the log holds the secret, or nothing: %q", said.String())
	}
}
