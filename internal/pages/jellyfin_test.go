package pages

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"taste/internal/jellyfin"
	"taste/internal/lang"
	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/scrob"
	"taste/internal/watch"
)

// From a code typed in Jellyfin to picks, and what happens when the server goes away or is let go.
func TestJellyfinFromCodeToPicks(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.work()
	b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.Building })
	if s := b.ok(hello).State.Jellyfin; !s.Configured || s.Connected || s.Checked != "" || len(s.Servers) != 1 || s.Servers[0].Name != "jellyfin:8096" || s.Servers[0].Problem != "" || s.Allow != "jellyfin:8096" {
		t.Errorf("at first: %+v", s)
	}
	if s := b.ok(`{"do":"jellyfin-start"}`).State.Jellyfin; len(s.Servers) != 1 || s.Servers[0].Code != "QK7QF" || s.Servers[0].Problem != "" {
		t.Errorf("a code: %+v", s)
	}
	if s := b.ok(`{"do":"jellyfin-check"}`).State.Jellyfin; s.Connected || len(s.Servers) != 1 || s.Servers[0].Code != "QK7QF" {
		t.Errorf("connected before the code was typed: %+v", s)
	}
	b.jellyfin.mu.Lock()
	b.jellyfin.session = jellyfin.Session{Token: "SECRET-jf", User: "USER-1"}
	b.jellyfin.shows = []media.Show{{TMDB: "3", Name: "Show 03", Total: 8}, {TMDB: "777", Name: "Rare", Total: 6}}
	b.jellyfin.mu.Unlock()
	if s := b.ok(`{"do":"jellyfin-check"}`).State.Jellyfin; !s.Connected || len(s.Servers) != 1 || s.Servers[0].Code != "" {
		t.Errorf("typed: %+v", s)
	}
	a := b.until("reading", func(a answered) bool { return a.State.Jellyfin.Checked != "" && a.State.Day.Fresh })
	if len(a.State.Day.Cards) != 2 || !slices.Equal(a.State.Mine, []string{"777", "3", "1"}) || a.State.Shows["777"].Name != "Rare" || a.State.Shows["3"].Seen != 8 {
		t.Errorf("cards %v, mine %v", ids(a.State.Day.Cards), a.State.Mine)
	}
	if strings.Contains(a.raw, "SECRET") {
		t.Error("the state holds the token")
	}
	if p := b.profile().Jellyfin; p.ClientID == "" || p.Servers[jfHome].Token != "SECRET-jf" || p.Servers[jfHome].User != "USER-1" || p.Servers[jfHome].ID != "server-id" {
		t.Errorf("kept: %+v", p)
	}

	// The server goes away: what was watched stays, and the page says why.
	b.jellyfin.mu.Lock()
	b.jellyfin.err = media.Away
	b.jellyfin.mu.Unlock()
	b.ok(`{"do":"jellyfin-now"}`)
	a = b.until("the problem", func(a answered) bool { return a.State.Jellyfin.Problem != "" })
	if p := a.State.Jellyfin.Problem; p != "jellyfin.problem.away" || lang.T(p, nil) == p || !a.State.Jellyfin.Connected || len(a.State.Mine) != 3 {
		t.Errorf("%+v", a.State.Jellyfin)
	}
	if a.State.Jellyfin.Servers[0].Problem != "away" {
		t.Errorf("server: %+v", a.State.Jellyfin.Servers[0])
	}

	a = b.ok(`{"do":"jellyfin-disconnect"}`)
	if a.State.Jellyfin.Connected || a.State.Jellyfin.Problem != "" || len(a.State.Answers) != 1 || len(a.State.Mine) != 3 {
		t.Errorf("disconnected: %+v", a.State.Jellyfin)
	}
	// Only what each server had watched or rated is kept, for the next sign-in. Never its key.
	if p := b.profile().Jellyfin; p.ClientID == "" || len(p.Servers) != 1 || p.Servers[jfHome].Token != "" || p.Servers[jfHome].User != "" || p.Servers[jfHome].Shows == nil {
		t.Errorf("kept after disconnect: %+v", p)
	}
	raw := b.serveFile("profiles/owner.json.bak")
	if raw != "" && strings.Contains(raw, "SECRET") {
		t.Errorf("the copy before holds a key: %s", raw)
	}
}

// serveFile gives a file of the data folder, or "" when there is none.
func (b *bench) serveFile(where string) string {
	b.t.Helper()
	raw, err := os.ReadFile(filepath.Join(b.dir, where))
	if err != nil {
		return ""
	}
	return string(raw)
}

// Jellyfin and Scrob are read beside each other: what one watched joins what the other watched, and what only one of
// them knows still counts.
func TestJellyfinAndScrobTogether(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "client", Token: "SECRET-account", Servers: map[string]model.Server{home: {Token: "SECRET-server", ID: "machine", Checked: noon}}}
	})
	b.jellyfin.mu.Lock()
	b.jellyfin.session = jellyfin.Session{Token: "SECRET-jf", User: "USER-1"}
	b.jellyfin.shows = []media.Show{
		{TMDB: "3", Name: "Show 03", Total: 8, Seen: episodes(1, 1, 5)}, // five episodes, watched here
		{TMDB: "4", Name: "Show 04", Total: 2, Seen: []watch.Episode{}}, // in the library here, not watched
	}
	b.jellyfin.mu.Unlock()
	b.scrob.mu.Lock()
	b.scrob.session = scrob.Session{Access: "SECRET-scrob", Refresh: "SECRET-refresh", Until: noon.Add(24 * time.Hour)}
	b.scrob.shows = []media.Show{
		{TMDB: "3", Name: "Show 03", Total: 8, Seen: episodes(1, 1, 7)},                     // the same show, watched further elsewhere
		{TMDB: "4", Name: "Show 04", Total: 2, Seen: episodes(1, 1, 1), Rating: called(10)}, // watched elsewhere, and loved
		{TMDB: "777", Name: "Rare", Total: 1, Seen: episodes(1, 1, 1)},                      // only Scrob knows it
	}
	b.scrob.mu.Unlock()
	b.work()
	b.ok(`{"do":"jellyfin-start"}`)
	if a := b.ok(`{"do":"jellyfin-check"}`); !a.State.Jellyfin.Connected {
		t.Fatalf("Jellyfin: %+v", a.State.Jellyfin)
	}
	b.ok(`{"do":"scrob-start"}`)
	if a := b.ok(`{"do":"scrob-check"}`); !a.State.Jellyfin.Connected || !a.State.Scrob.Connected {
		t.Fatalf("Jellyfin %+v, Scrob %+v", a.State.Jellyfin, a.State.Scrob)
	}
	a := b.until("both read", func(a answered) bool { return a.State.Jellyfin.Checked != "" && a.State.Scrob.Checked != "" })
	// Watched on one is watched: the show joins, with as many episodes as the most of them saw.
	if got := a.State.Shows["3"].Seen; got != 7 {
		t.Errorf("show 3: seen %d, want 7", got)
	}
	// Jellyfin has it in its library unwatched; Scrob says it was watched elsewhere. Watch it stays, and loved.
	if s := a.State.Shows["4"]; s.Seen != 1 || a.State.Answers["4"].Answer != model.Loved {
		t.Errorf("show 4: %+v, %+v", s, a.State.Answers["4"])
	}
	if a.State.Shows["777"].Seen != 1 {
		t.Errorf("show 777, which only Scrob knows: %+v", a.State.Shows["777"])
	}

	// Scrob takes its word back on show 3: what Jellyfin says stands.
	b.scrob.mu.Lock()
	b.scrob.shows = []media.Show{{TMDB: "3", Name: "Show 03", Total: 8, Seen: []watch.Episode{}}} // still in its list, not watched there anymore
	b.scrob.mu.Unlock()
	b.ok(`{"do":"scrob-now"}`)
	a = b.until("Scrob read again", func(a answered) bool { return a.State.Shows["3"].Seen == 5 })
	// Reading Jellyfin again, which still has show 4 unwatched, takes nothing back from Scrob.
	b.ok(`{"do":"jellyfin-now"}`)
	b.until("Jellyfin read again", func(a answered) bool { return a.State.Jellyfin.Checked != "" })
	if s := b.ok(hello).State.Shows; s["4"].Seen != 1 || s["777"].Seen != 1 || s["3"].Seen != 5 {
		t.Errorf("after Jellyfin read again: %+v", s)
	}

	// Letting go of Scrob leaves Jellyfin signed in.
	a = b.ok(`{"do":"scrob-disconnect"}`)
	if a.State.Scrob.Connected || !a.State.Jellyfin.Connected || !a.State.Plex.Connected {
		t.Errorf("after disconnect: Scrob %+v, Jellyfin %+v, Plex %+v", a.State.Scrob, a.State.Jellyfin, a.State.Plex)
	}
}

// episodes are n episodes of one season, watched a day apart, so that they don't look ticked off by hand.
func episodes(season, from, to int) (out []watch.Episode) {
	for n := from; n <= to; n++ {
		out = append(out, watch.Episode{Season: season, Number: n, At: noon.Add(-time.Duration(to-n) * 24 * time.Hour)})
	}
	return out
}

// called is a rating, for a show's own.
func called(r float64) *float64 { return &r }

// Without an address in the setting there is nothing to connect to, and nobody is told to look for one.
func TestJellyfinWithNoAddress(t *testing.T) {
	b := setup(t)
	b.jellyfin.mu.Lock()
	b.jellyfin.addresses = []string{}
	b.jellyfin.mu.Unlock()
	b.work()
	if s := b.ok(hello).State.Jellyfin; s.Configured || s.Connected || s.Allow != "" || len(s.Servers) != 0 {
		t.Errorf("%+v", s)
	}
	if s := b.ok(`{"do":"jellyfin-start"}`).State.Jellyfin; len(s.Servers) != 0 || s.Configured {
		t.Errorf("started without an address: %+v", s)
	}
	if n := b.jellyfin.starts; n != 0 {
		t.Errorf("%d codes asked for without an address", n)
	}
	if a := b.ok(theirs("p2", look)); a.State.Jellyfin.Configured || a.State.Jellyfin.Servers == nil {
		t.Errorf("for another: %+v", a.State.Jellyfin)
	}
}

// Each address has its own state, and only the owner is told how to repair it.
func TestJellyfinProblemsPerServer(t *testing.T) {
	b := setup(t)
	const second = "http://box:8096"
	b.jellyfin.mu.Lock()
	b.jellyfin.addresses = []string{jfHome, second}
	b.jellyfin.look = func(_ context.Context, address string) (jellyfin.Info, error) {
		switch address {
		case jfHome:
			return jellyfin.Info{ID: "server-id", Name: "Home"}, nil
		case second:
			return jellyfin.Info{}, jellyfin.Blocked
		}
		return jellyfin.Info{}, jellyfin.Away
	}
	b.jellyfin.noCode = media.Quick // Quick Connect is off at the first one
	b.jellyfin.mu.Unlock()
	b.work()
	// The owner: one server without Quick Connect, one HolyArrs doesn't let through, and what to allow.
	a := b.ok(`{"do":"jellyfin-start"}`)
	got := []string{}
	for _, x := range a.State.Jellyfin.Servers {
		got = append(got, strings.TrimSpace(x.Name+" "+x.Problem))
	}
	if !slices.Equal(got, []string{"jellyfin:8096 quick", "box:8096 blocked"}) || a.State.Jellyfin.Allow != "jellyfin:8096, box:8096" {
		t.Errorf("%v, allow %q", got, a.State.Jellyfin.Allow)
	}
	if a.State.Jellyfin.Servers[1].Allow != "box:8096" || a.State.Jellyfin.Servers[0].Code != "" {
		t.Errorf("%+v", a.State.Jellyfin.Servers)
	}
	// Another person, whose server HolyArrs blocks: not theirs to repair, and nothing tells them what to allow.
	b.editOf("p2", func(p *model.Profile) {
		p.Jellyfin = model.Jellyfin{ClientID: "device-2", Servers: map[string]model.Server{jfHome: {Token: "SECRET-p2", User: "USER-2", Checked: noon}}}
	})
	b.jellyfin.mu.Lock()
	b.jellyfin.eachK = func(k jellyfin.Key) ([]media.Show, error) {
		if k.Token == "SECRET-p2" {
			return nil, jellyfin.Other
		}
		return nil, nil
	}
	b.jellyfin.mu.Unlock()
	b.ok(theirs("p2", hello)) // they opened the page, so the program reads for them
	b.until("the server of the other person", func(a answered) bool { return b.profileOf("p2").Jellyfin.Servers[jfHome].Problem == "other" })
	a = b.ok(theirs("p2", look))
	if s := a.State.Jellyfin; len(s.Servers) != 2 || s.Servers[0].Problem != "ask" || s.Allow != "" || s.Servers[0].Allow != "" || s.Problem != "jellyfin.problem.some" {
		t.Errorf("for another: %+v", s)
	}
}

// Once the sign-in ran out, the page says so for the server, and connecting again repairs it.
func TestJellyfinSignInRanOut(t *testing.T) {
	b := setup(t)
	b.edit(func(p *model.Profile) {
		p.Jellyfin = model.Jellyfin{ClientID: "device", Servers: map[string]model.Server{jfHome: {Token: "old", User: "USER-1", ID: "server-id", Checked: noon}}}
	})
	b.jellyfin.err = jellyfin.SignIn
	b.work()
	a := b.until("the problem", func(a answered) bool { return a.State.Jellyfin.Problem != "" })
	if a.State.Jellyfin.Problem != "jellyfin.problem.signin" || a.State.Jellyfin.Servers[0].Problem != "signin" || !a.State.Jellyfin.Connected {
		t.Errorf("%+v", a.State.Jellyfin)
	}
	// Another person, with a sign-in that ran out too: signing in again is theirs, so they are told so.
	b.editOf("p2", func(p *model.Profile) {
		p.Jellyfin = model.Jellyfin{ClientID: "device-2", Servers: map[string]model.Server{jfHome: {Token: "SECRET-old", User: "USER-2", Problem: "signin", Checked: noon}}}
	})
	if p := b.ok(theirs("p2", look)).State.Jellyfin; p.Servers[0].Problem != "signin" || p.Problem != "jellyfin.problem.signin" {
		t.Errorf("for another: %+v", p)
	}
	b.jellyfin.mu.Lock()
	b.jellyfin.err = nil
	b.jellyfin.session = jellyfin.Session{Token: "SECRET-new", User: "USER-1"}
	b.jellyfin.shows = []media.Show{{TMDB: "3", Name: "Show 03", Total: 8}}
	b.jellyfin.mu.Unlock()
	b.ok(`{"do":"jellyfin-start"}`)
	if s := b.ok(`{"do":"jellyfin-check"}`).State.Jellyfin; !s.Connected || len(s.Servers) != 1 || s.Servers[0].Code != "" {
		t.Errorf("%+v", s)
	}
	b.until("reading", func(a answered) bool { return a.State.Jellyfin.Checked != "" && a.State.Jellyfin.Problem == "" })
	if p := b.profile().Jellyfin; p.Servers[jfHome].Token != "SECRET-new" {
		t.Errorf("kept: %+v", p)
	}
}

// The new fields in the profile are as the contract says: no key ever reaches the page.
func TestJellyfinStateHoldsNoToken(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Jellyfin = model.Jellyfin{ClientID: "SECRET-device", Servers: map[string]model.Server{jfHome: {Token: "SECRET-token", User: "SECRET-user", ID: "server-id"}}}
	})
	b.work()
	for _, action := range []string{hello, `{"do":"jellyfin-start"}`, `{"do":"jellyfin-check"}`, `{"do":"jellyfin-now"}`, `{"do":"jellyfin-disconnect"}`} {
		if a := b.ok(action); strings.Contains(a.raw, "SECRET") {
			t.Errorf("%.40s: the state holds a secret", action)
		}
	}
}
