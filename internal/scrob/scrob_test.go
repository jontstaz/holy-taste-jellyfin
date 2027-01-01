package scrob_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/scrob"
	"taste/internal/watch"
)

var (
	me  = scrob.Identity{Client: "Example"}
	ctx = context.Background()
)

const (
	code   = "ABCD-EFGH"
	secret = "device-secret"
	access = "ACCESS-1"
	fresh  = "REFRESH-1"
)

// pretend is a Scrob server at one address. It fails the test when something other than a sign-in writes anything.
type pretend struct {
	*httptest.Server
	t         *testing.T
	mu        sync.Mutex
	calls     []string
	tokens    []string // the bearer token each call came with, "" when none
	approved  bool
	expired   bool
	denied    bool
	page      int // how many items a page holds; 100 when 0
	events    []event
	shows     []show
	ratings   []rating
	token     string // the token it takes now
	refresh   string // the refresh token it takes now
	refreshOK bool   // it gives a new pair from the refresh token
	first     func(w http.ResponseWriter, r *http.Request) bool
}

type event struct {
	ID        int     `json:"id"`
	Media     evMedia `json:"media"`
	WatchedAt any     `json:"watched_at"`
	Completed bool    `json:"completed"`
}
type evMedia struct {
	TMDB      int    `json:"tmdb_id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Season    *int   `json:"season_number,omitempty"`
	Episode   *int   `json:"episode_number,omitempty"`
	ShowTMDB  *int   `json:"show_tmdb_id,omitempty"`
	ShowTitle string `json:"show_title,omitempty"`
}
type show struct {
	TMDB    int      `json:"tmdb_id"`
	Title   string   `json:"title"`
	Seasons []season `json:"seasons_meta"`
}
type season struct {
	Number   int `json:"season_number"`
	Episodes int `json:"episode_count"`
}
type rating struct {
	Media struct {
		TMDB  int    `json:"tmdb_id"`
		Type  string `json:"type"`
		Title string `json:"title"`
	} `json:"media"`
	Season  *int   `json:"season_number"`
	Rating  int    `json:"rating"`
	RatedAt string `json:"rated_at"`
}

func start(t *testing.T) *pretend {
	p := &pretend{t: t, token: access, refresh: fresh, refreshOK: true}
	p.Server = httptest.NewServer(p)
	t.Cleanup(p.Close)
	return p
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if v, ok := strings.CutPrefix(h, "Bearer "); ok {
		return v
	}
	return ""
}

func (p *pretend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.calls = append(p.calls, r.Method+" "+r.URL.Path)
	p.tokens = append(p.tokens, bearer(r))
	p.mu.Unlock()
	send := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if r.Header.Get("Accept") != "application/json" {
		p.t.Errorf("%s: Accept is %q", r.URL.Path, r.Header.Get("Accept"))
	}
	if q := strings.ToLower(r.URL.RawQuery); strings.Contains(q, "token=") || strings.Contains(q, "secret=") {
		p.t.Errorf("%s: %q does not belong in the address", r.URL.Path, r.URL.RawQuery)
	}
	if p.first != nil && p.first(w, r) {
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/proxy/") {
		send(404, map[string]string{"detail": "Not Found"})
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/proxy")
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == "GET" && path == "/auth/has-users":
		send(200, map[string]any{"has_users": true})
	case r.Method == "POST" && path == "/auth/device/code":
		var got struct {
			ClientName string `json:"client_name"`
			Scope      string `json:"scope"`
		}
		_ = json.Unmarshal(body, &got)
		if got.ClientName != me.Client || got.Scope != "read" {
			p.t.Errorf("asked for a code as %+v", got)
		}
		send(200, map[string]any{"device_code": secret, "user_code": code, "verification_uri": "http://localhost:7330/link", "verification_uri_complete": "http://localhost:7330/link?code=" + code, "expires_in": 900, "interval": 5})
	case r.Method == "POST" && path == "/auth/device/token":
		var got struct {
			GrantType    string `json:"grant_type"`
			DeviceCode   string `json:"device_code"`
			RefreshToken string `json:"refresh_token"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			send(400, map[string]string{"error": "invalid_request"})
			return
		}
		switch got.GrantType {
		case "urn:ietf:params:oauth:grant-type:device_code":
			if got.DeviceCode != secret {
				send(400, map[string]string{"error": "invalid_grant"})
				return
			}
			switch {
			case p.denied:
				send(400, map[string]string{"error": "access_denied"})
			case p.expired:
				send(400, map[string]string{"error": "expired_token"})
			case !p.approved:
				send(400, map[string]string{"error": "authorization_pending"})
			default:
				send(200, map[string]any{"access_token": p.token, "refresh_token": p.refresh, "token_type": "bearer", "expires_in": 86400, "scope": "read"})
			}
		case "refresh_token":
			if !p.refreshOK || got.RefreshToken != p.refresh {
				send(400, map[string]string{"error": "invalid_grant"})
				return
			}
			p.token, p.refresh = p.token+"-new", p.refresh+"-new"
			send(200, map[string]any{"access_token": p.token, "refresh_token": p.refresh, "token_type": "bearer", "expires_in": 86400, "scope": "read"})
		default:
			send(400, map[string]string{"error": "unsupported_grant_type"})
		}
	case r.Method == "GET" && (path == "/history" || path == "/shows" || path == "/ratings"):
		if bearer(r) != p.token {
			send(401, map[string]string{"detail": "Could not validate credentials"})
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		size := p.page
		if size == 0 {
			size = 100
		}
		cut := func(n int) (int, int) {
			from := (page - 1) * size
			if from > n {
				from = n
			}
			return from, min(from+size, n)
		}
		pages := func(n int) int { return max(1, (n+size-1)/size) }
		switch path {
		case "/history":
			from, to := cut(len(p.events))
			send(200, map[string]any{"page": page, "page_size": size, "total_results": len(p.events), "total_pages": pages(len(p.events)), "results": p.events[from:to]})
		case "/shows":
			if r.URL.Query().Get("watched") != "watched" {
				p.t.Errorf("asked for shows without watched=watched: %q", r.URL.RawQuery)
			}
			from, to := cut(len(p.shows))
			send(200, map[string]any{"page": page, "page_size": size, "total_results": len(p.shows), "total_pages": pages(len(p.shows)), "results": p.shows[from:to]})
		case "/ratings":
			send(200, map[string]any{"results": p.ratings})
		}
	default:
		if r.Method != "GET" {
			p.t.Errorf("%s %s: only reading is allowed", r.Method, r.URL.Path)
		}
		send(404, map[string]string{"detail": "Not Found"})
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

func TestCheck(t *testing.T) {
	p := start(t)
	if err := scrob.Check(ctx, p.URL, me); err != nil {
		t.Fatalf("got %v", err)
	}
	if p.tokens[0] != "" {
		t.Errorf("a check sends a token: %q", p.tokens[0])
	}
	for name, answer := range map[string]func(w http.ResponseWriter){
		"something else":  func(w http.ResponseWriter) { _, _ = io.WriteString(w, `{"name":"x"}`) },
		"a page":          func(w http.ResponseWriter) { _, _ = io.WriteString(w, "<html></html>") },
		"asks to sign in": func(w http.ResponseWriter) { w.WriteHeader(401) },
	} {
		p.first = func(w http.ResponseWriter, _ *http.Request) bool { answer(w); return true }
		if err := scrob.Check(ctx, p.URL, me); err != scrob.Other {
			t.Errorf("%s: %v, want Other", name, err)
		}
	}
	p.first = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(503); return true }
	if err := scrob.Check(ctx, p.URL, me); err != scrob.Away {
		t.Errorf("restarting: %v, want Away", err)
	}
	if err := scrob.Check(ctx, "ftp://scrob", me); err != scrob.Unusable {
		t.Errorf("not an address: %v, want Unusable", err)
	}
}

func TestLink(t *testing.T) {
	p := start(t)
	c, err := scrob.StartLink(ctx, p.URL, me)
	if err != nil || c.User != code || c.Device != secret || c.Link != "http://localhost:7330/link?code="+code || c.Until.Before(time.Now()) || c.Interval != 5*time.Second {
		t.Fatalf("got %+v, %v", c, err)
	}
	// Nobody approved it yet.
	if s, err := scrob.CheckLink(ctx, p.URL, me, c); err != nil || s != (scrob.Session{}) {
		t.Errorf("before it was approved: %+v, %v", s, err)
	}
	// Approved in Scrob.
	p.approved = true
	s, err := scrob.CheckLink(ctx, p.URL, me, c)
	if err != nil || s.Access != access || s.Refresh != fresh || s.Until.Before(time.Now()) {
		t.Errorf("approved: %+v, %v", s, err)
	}
	// Turned down, or ran out.
	p.approved, p.denied = false, true
	if _, err := scrob.CheckLink(ctx, p.URL, me, c); err != scrob.SignIn {
		t.Errorf("turned down: %v, want SignIn", err)
	}
	p.denied, p.expired = false, true
	if _, err := scrob.CheckLink(ctx, p.URL, me, c); err != scrob.SignIn {
		t.Errorf("ran out: %v, want SignIn", err)
	}
	// By our own clock.
	p.expired = false
	if _, err := scrob.CheckLink(ctx, p.URL, me, scrob.Code{Device: secret, Until: time.Now().Add(-time.Minute)}); err != scrob.SignIn {
		t.Errorf("too late: %v, want SignIn", err)
	}
	// The wrong secret is no code at all.
	if _, err := scrob.CheckLink(ctx, p.URL, me, scrob.Code{Device: "other"}); err != scrob.SignIn {
		t.Errorf("stranger: %v, want SignIn", err)
	}
}

func TestRefresh(t *testing.T) {
	p := start(t)
	s, err := scrob.Refresh(ctx, p.URL, me, fresh)
	if err != nil || s.Access != access+"-new" || s.Refresh != fresh+"-new" || s.Until.Before(time.Now()) {
		t.Fatalf("got %+v, %v", s, err)
	}
	// The old one is used up: presenting it again cancels the sign-in there.
	if _, err := scrob.Refresh(ctx, p.URL, me, fresh); err != scrob.SignIn {
		t.Errorf("used before: %v, want SignIn", err)
	}
	p.refreshOK = false
	if _, err := scrob.Refresh(ctx, p.URL, me, "whatever"); err != scrob.SignIn {
		t.Errorf("no such sign-in: %v, want SignIn", err)
	}
}

func TestStartLinkWithoutACode(t *testing.T) {
	p := start(t)
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = io.WriteString(w, `{"device_code":"","user_code":""}`)
		return true
	}
	if _, err := scrob.StartLink(ctx, p.URL, me); err != scrob.Other {
		t.Errorf("got %v, want Other", err)
	}
}

func intp(n int) *int { return &n }

// library fills a server with what was watched and rated.
func library(p *pretend, now time.Time) {
	stamp := func(days int) string { return now.AddDate(0, 0, -days).Format("2006-01-02T15:04:05.000000") }
	p.events = []event{
		{ID: 1, Media: evMedia{TMDB: 603, Type: "movie", Title: "The Matrix"}, WatchedAt: stamp(2), Completed: true},
		{ID: 2, Media: evMedia{TMDB: 384018, Type: "movie", Title: "Fast & Furious"}, WatchedAt: stamp(5), Completed: true},
		{ID: 3, Media: evMedia{TMDB: 384018, Type: "movie", Title: "Fast & Furious"}, WatchedAt: stamp(1), Completed: true}, // again, a rewatch
		{ID: 4, Media: evMedia{TMDB: 0, Type: "movie", Title: "A Film Nobody Matched"}, WatchedAt: nil, Completed: true},
		{ID: 5, Media: evMedia{TMDB: 1399, Type: "episode", Title: "Winter Is Coming", Season: intp(1), Episode: intp(1), ShowTMDB: intp(1399), ShowTitle: "Game of Thrones"}, WatchedAt: stamp(10), Completed: true},
		{ID: 6, Media: evMedia{TMDB: 1399, Type: "episode", Title: "The Kingsroad", Season: intp(1), Episode: intp(2), ShowTMDB: intp(1399), ShowTitle: "Game of Thrones"}, WatchedAt: stamp(9), Completed: true},
		{ID: 7, Media: evMedia{TMDB: 1399, Type: "episode", Title: "A Special", Season: intp(0), Episode: intp(1), ShowTMDB: intp(1399), ShowTitle: "Game of Thrones"}, WatchedAt: stamp(1), Completed: true},
		{ID: 8, Media: evMedia{TMDB: 1, Type: "episode", Title: "Pilot", Season: intp(2), Episode: intp(4), ShowTMDB: intp(12345), ShowTitle: "Our Holidays"}, WatchedAt: stamp(3), Completed: true},
		{ID: 9, Media: evMedia{TMDB: 2, Type: "episode", Title: "Half", Season: intp(1), Episode: intp(1), ShowTMDB: intp(1396), ShowTitle: "Sense8"}, WatchedAt: stamp(1), Completed: false},
	}
	p.shows = []show{
		{TMDB: 1399, Title: "Game of Thrones", Seasons: []season{{Number: 0, Episodes: 2}, {Number: 1, Episodes: 10}, {Number: 8, Episodes: 6}}},
		{TMDB: 1396, Title: "Sense8", Seasons: []season{{Number: 1, Episodes: 12}}},
		{TMDB: 60059, Title: "Better Call Saul", Seasons: []season{{Number: 1, Episodes: 10}}},
	}
	mk := func(kind string, tmdb int, title string, season *int, score int, days int) rating {
		var r rating
		r.Media.TMDB, r.Media.Type, r.Media.Title = tmdb, kind, title
		r.Season, r.Rating, r.RatedAt = season, score, stamp(days)
		return r
	}
	p.ratings = []rating{
		mk("movie", 603, "The Matrix", nil, 10, 2),
		mk("movie", 157336, "Interstellar", nil, 7, 30), // rated, not watched
		mk("series", 1399, "Game of Thrones", nil, 9, 2),
		mk("series", 1399, "Game of Thrones", intp(1), 4, 2), // a season's own rating: not the show's
		mk("episode", 5, "Winter Is Coming", nil, 8, 2),
	}
}

func one(ctx context.Context, address, token string) ([]media.Show, error) {
	out := scrob.Read(ctx, me, []scrob.Key{{Address: address, Token: token}})
	if len(out) != 1 {
		return nil, errors.New("not one reading")
	}
	return out[0].Shows, out[0].Err
}

func TestRead(t *testing.T) {
	p, now := start(t), time.Now().UTC().Truncate(time.Second)
	library(p, now)
	p.page = 2 // two at a time, so every list needs more than one page
	shows, err := one(ctx, p.URL, access)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]media.Show{}
	for _, s := range shows {
		if _, twice := by[s.TMDB]; twice && s.TMDB != "" {
			t.Errorf("%s is there twice", s.TMDB)
		}
		by[s.TMDB] = s
	}
	if len(shows) != 6 {
		t.Errorf("%d titles, want 6: %+v", len(shows), shows)
	}
	m := by["m603"]
	if m.Name != "The Matrix" || m.Total != 1 || m.Rating == nil || *m.Rating != 10 || len(m.Seen) != 1 || !m.Seen[0].At.Equal(now.AddDate(0, 0, -2)) {
		t.Errorf("a rated film: %+v", m)
	}
	// Watched twice: the newest play counts, once.
	if f := by["m384018"]; len(f.Seen) != 1 || !f.Seen[0].At.Equal(now.AddDate(0, 0, -1)) || f.Rating != nil {
		t.Errorf("watched twice: %+v", f)
	}
	// Rated, not watched.
	if i := by["m157336"]; i.Rating == nil || *i.Rating != 7 || len(i.Seen) != 0 || i.Total != 1 {
		t.Errorf("rated, not watched: %+v", i)
	}
	// A show with a season rating: the show's own rating counts, the season's doesn't.
	got := by["1399"]
	if got.Name != "Game of Thrones" || got.Total != 16 || len(got.Seen) != 2 || got.Rating == nil || *got.Rating != 9 {
		t.Errorf("a show: %+v", got)
	}
	if got.Seen[0].Season != 1 || got.Seen[0].Number != 1 || got.Seen[1].Number != 2 || !got.Seen[0].At.Equal(now.AddDate(0, 0, -10)) {
		t.Errorf("its episodes: %+v", got.Seen)
	}
	// A show Scrob doesn't list as watched: its total is what was watched.
	if h := by["12345"]; h.Total != 1 || len(h.Seen) != 1 || h.Seen[0].Season != 2 || h.Seen[0].Number != 4 {
		t.Errorf("a show not in the list: %+v", h)
	}
	// An episode that wasn't finished is no play, and a film nobody matched is unknown.
	unknown, sense8 := 0, 0
	for _, s := range shows {
		if s.TMDB == "" {
			unknown++
		}
		if s.TMDB == "1396" {
			sense8++
		}
	}
	if unknown != 1 || sense8 != 0 {
		t.Errorf("%d unknown titles, %d for Sense8, which was not finished", unknown, sense8)
	}
	if n := p.asked("GET /api/proxy/history"); n < 3 {
		t.Errorf("%d calls for history, want it to go through the pages", n)
	}
	if n := p.asked("GET /api/proxy/shows"); n < 2 {
		t.Errorf("%d calls for shows, want it to go through the pages", n)
	}
}

func TestReadSaysWhatIsWrong(t *testing.T) {
	p := start(t)
	if _, err := one(ctx, p.URL, "bad"); err != scrob.SignIn {
		t.Errorf("the wrong token: %v, want SignIn", err)
	}
	p.first = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(503); return true }
	if _, err := one(ctx, p.URL, access); err != scrob.Away {
		t.Errorf("restarting: %v, want Away", err)
	}
	p.first = func(w http.ResponseWriter, _ *http.Request) bool { _, _ = io.WriteString(w, "<html>"); return true }
	if _, err := one(ctx, p.URL, access); err != scrob.Other {
		t.Errorf("not JSON: %v, want Other", err)
	}
}

func TestApply(t *testing.T) {
	p, now := start(t), time.Now().UTC().Truncate(time.Second)
	library(p, now)
	shows, err := one(ctx, p.URL, access)
	if err != nil {
		t.Fatal(err)
	}
	pf := model.New()
	pf.Entries["1399"] = model.Entry{Answer: model.Disliked, From: "page"}  // said here: stays
	pf.Entries["1396"] = model.Entry{Answer: model.Liked, From: "jellyfin"} // said in Jellyfin: stays
	pf.JellyfinSaid["1396"] = 8
	scrob.Apply(&pf, []media.Reading{{Address: p.URL, Shows: shows}}, now)
	if got := pf.Entries["1399"]; got.Answer != model.Disliked || got.From != "page" {
		t.Errorf("an answer from the page was changed: %+v", got)
	}
	if got := pf.Entries["1396"]; got.Answer != model.Liked || got.From != "jellyfin" {
		t.Errorf("an answer Jellyfin gave was changed: %+v", got)
	}
	if got := pf.Entries["m603"]; got.Answer != model.Loved || got.From != "scrob" {
		t.Errorf("a film rated 10: %+v", got)
	}
	if got := pf.Entries["m157336"]; got.Answer != model.Liked || got.From != "scrob" {
		t.Errorf("a film rated 7: %+v", got)
	}
	if w := pf.Watched["1399"]; w.Seen != 2 || w.Total != 16 || w.Most() {
		t.Errorf("what was watched: %+v", w)
	}
	if pf.Scrob.Unmatched != 1 {
		t.Errorf("%d unmatched, want 1", pf.Scrob.Unmatched)
	}
	if pf.Scrob.Checked.IsZero() || pf.Scrob.Problem != "" {
		t.Errorf("checked %v, problem %q", pf.Scrob.Checked, pf.Scrob.Problem)
	}
	kept := pf.Scrob.Servers[p.URL].Shows
	if len(kept) != 5 || kept["m603"].Rating != 10 || kept["m157336"].Rating != 7 || kept["1399"].Rating != 9 || kept["m384018"].Rating != 0 || kept["12345"].Rating != 0 {
		t.Errorf("kept %+v", kept)
	}
	_ = reflect.DeepEqual
	// A rating taken away is news.
	cleared := model.New()
	cleared.Entries["m603"] = model.Entry{Answer: model.Loved, From: "scrob"}
	cleared.ScrobSaid["m603"] = 10
	cleared.Scrob.Servers = map[string]model.Server{p.URL: {Token: access, Shows: map[string]model.Rated{"m603": {Rating: 10}}}} // it was read before
	scrob.Apply(&cleared, []media.Reading{{Address: p.URL, Shows: []media.Show{{TMDB: "m603", Total: 1}}}}, now)
	if _, there := cleared.Entries["m603"]; there {
		t.Errorf("a rating that was taken away stays: %+v", cleared.Entries)
	}
	// Away keeps what it said.
	away := model.New()
	away.Entries["m603"] = model.Entry{Answer: model.Loved, From: "scrob"}
	away.Watched["m603"] = model.Watched{Total: 1, Seen: 1, Last: now}
	away.Scrob.Servers = map[string]model.Server{p.URL: {Token: access, Checked: now, Shows: map[string]model.Rated{"m603": {Rating: 10}}}}
	scrob.Apply(&away, []media.Reading{{Address: p.URL, Err: scrob.Away}}, now)
	if away.Scrob.Problem != "scrob.problem.away" || away.Scrob.Servers[p.URL].Problem != "away" || away.Entries["m603"].Answer != model.Loved || away.Scrob.Servers[p.URL].Token != access {
		t.Errorf("away: %+v", away.Scrob)
	}
	_ = watch.Episode{}
}
