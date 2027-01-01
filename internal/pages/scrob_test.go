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
)

// From a code approved in Scrob to picks, and what happens when the server goes away or is let go.
func TestScrobFromCodeToPicks(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.work()
	b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.Building })
	if s := b.ok(hello).State.Scrob; !s.Configured || s.Connected || s.Checked != "" || len(s.Servers) != 1 || s.Servers[0].Name != "scrob:7330" || s.Servers[0].Problem != "" || s.Allow != "scrob:7330" {
		t.Errorf("at first: %+v", s)
	}
	if s := b.ok(`{"do":"scrob-start"}`).State.Scrob; len(s.Servers) != 1 || s.Servers[0].Code != "ABCD-EFGH" || s.Servers[0].Link != "http://scrob:7330/link?code=ABCD-EFGH" || s.Servers[0].Problem != "" {
		t.Errorf("a code: %+v", s)
	}
	if s := b.ok(`{"do":"scrob-check"}`).State.Scrob; s.Connected || len(s.Servers) != 1 || s.Servers[0].Code != "ABCD-EFGH" {
		t.Errorf("connected before the code was approved: %+v", s)
	}
	b.scrob.mu.Lock()
	b.scrob.session = scrob.Session{Access: "SECRET-scrob", Refresh: "SECRET-refresh", Until: noon.Add(24 * time.Hour)}
	b.scrob.shows = []media.Show{{TMDB: "3", Name: "Show 03", Total: 8}, {TMDB: "777", Name: "Rare", Total: 6}}
	b.scrob.mu.Unlock()
	if s := b.ok(`{"do":"scrob-check"}`).State.Scrob; !s.Connected || len(s.Servers) != 1 || s.Servers[0].Code != "" {
		t.Errorf("approved: %+v", s)
	}
	a := b.until("reading", func(a answered) bool { return a.State.Scrob.Checked != "" && a.State.Day.Fresh })
	if len(a.State.Day.Cards) != 2 || !slices.Equal(a.State.Mine, []string{"777", "3", "1"}) || a.State.Shows["777"].Name != "Rare" || a.State.Shows["3"].Seen != 8 {
		t.Errorf("cards %v, mine %v", ids(a.State.Day.Cards), a.State.Mine)
	}
	if strings.Contains(a.raw, "SECRET") {
		t.Error("the state holds a token")
	}
	if p := b.profile().Scrob; p.Servers[scrobHome].Token != "SECRET-scrob" || p.Servers[scrobHome].Refresh != "SECRET-refresh" || p.Servers[scrobHome].Until.IsZero() || p.Servers[scrobHome].Way != scrobHome {
		t.Errorf("kept: %+v", p)
	}

	// Scrob goes away: what was watched stays, and the page says why.
	b.scrob.mu.Lock()
	b.scrob.err = media.Away
	b.scrob.mu.Unlock()
	b.ok(`{"do":"scrob-now"}`)
	a = b.until("the problem", func(a answered) bool { return a.State.Scrob.Problem != "" })
	if p := a.State.Scrob.Problem; p != "scrob.problem.away" || lang.T(p, nil) == p || !a.State.Scrob.Connected || len(a.State.Mine) != 3 {
		t.Errorf("%+v", a.State.Scrob)
	}
	if a.State.Scrob.Servers[0].Problem != "away" {
		t.Errorf("server: %+v", a.State.Scrob.Servers[0])
	}

	a = b.ok(`{"do":"scrob-disconnect"}`)
	if a.State.Scrob.Connected || a.State.Scrob.Problem != "" || len(a.State.Answers) != 1 || len(a.State.Mine) != 3 {
		t.Errorf("disconnected: %+v", a.State.Scrob)
	}
	// Only what each server had watched or rated is kept, for the next sign-in. Never its tokens.
	if p := b.profile().Scrob; len(p.Servers) != 1 || p.Servers[scrobHome].Token != "" || p.Servers[scrobHome].Refresh != "" || p.Servers[scrobHome].Shows == nil {
		t.Errorf("kept after disconnect: %+v", p)
	}
	if raw, err := os.ReadFile(filepath.Join(b.dir, "profiles", "owner.json.bak")); err == nil && strings.Contains(string(raw), "SECRET") {
		t.Errorf("the copy before holds a token: %s", raw)
	}
}

// The token that runs out gets a new one from the refresh token, which only works once, and the new pair is kept.
func TestScrobRefreshesItsToken(t *testing.T) {
	b := setup(t)
	b.edit(func(p *model.Profile) {
		p.Scrob = model.Scrob{Servers: map[string]model.Server{scrobHome: {Token: "old", Refresh: "SECRET-refresh-1", Until: noon.Add(-time.Hour), Way: scrobHome}}}
	})
	b.scrob.mu.Lock()
	b.scrob.shows = []media.Show{{TMDB: "3", Name: "Show 03", Total: 8}}
	b.scrob.mu.Unlock()
	b.work()
	b.until("the reading", func(a answered) bool { return a.State.Scrob.Checked != "" })
	if p := b.profile().Scrob; p.Servers[scrobHome].Token != "SECRET-access-2" || p.Servers[scrobHome].Refresh != "SECRET-refresh-2" || p.Servers[scrobHome].Problem != "" {
		t.Errorf("kept: %+v", p)
	}
	b.scrob.mu.Lock()
	keys := slices.Clone(b.scrob.keys)
	n := b.scrob.refreshes
	b.scrob.mu.Unlock()
	if n != 1 || len(keys) != 1 || keys[0].Token != "SECRET-access-2" {
		t.Errorf("%d refreshes, read with %+v", n, keys)
	}
}

// A token Scrob no longer takes is asked about again with the refresh token, before the person is told to connect again.
func TestScrobTokenNoLongerTaken(t *testing.T) {
	b := setup(t)
	b.edit(func(p *model.Profile) {
		p.Scrob = model.Scrob{Servers: map[string]model.Server{scrobHome: {Token: "old", Refresh: "SECRET-refresh-1", Until: noon.Add(time.Hour), Way: scrobHome}}}
	})
	reads := 0
	b.scrob.mu.Lock()
	b.scrob.read = func(context.Context) {
		reads++
		b.scrob.mu.Lock()
		if reads == 1 { // the first time it says the token is no good
			b.scrob.err = scrob.SignIn
		} else {
			b.scrob.err = nil
		}
		b.scrob.mu.Unlock()
	}
	b.scrob.shows = []media.Show{{TMDB: "3", Name: "Show 03", Total: 8}}
	b.scrob.mu.Unlock()
	b.work()
	b.until("the reading", func(a answered) bool { return a.State.Scrob.Checked != "" })
	if s := b.ok(hello).State.Scrob; s.Problem != "" || !s.Connected {
		t.Errorf("%+v", s)
	}
	if p := b.profile().Scrob; p.Servers[scrobHome].Token != "SECRET-access-2" || p.Servers[scrobHome].Refresh != "SECRET-refresh-2" {
		t.Errorf("kept: %+v", p)
	}
}

// When the refresh token is no good either, the page says the sign-in ran out, and connecting again repairs it.
func TestScrobSignInRanOut(t *testing.T) {
	b := setup(t)
	b.edit(func(p *model.Profile) {
		p.Scrob = model.Scrob{Servers: map[string]model.Server{scrobHome: {Token: "old", Refresh: "SECRET-refresh-1", Until: noon.Add(-time.Hour), Way: scrobHome}}}
	})
	b.scrob.mu.Lock()
	b.scrob.refresh = func(string, string) (scrob.Session, error) { return scrob.Session{}, scrob.SignIn }
	b.scrob.mu.Unlock()
	b.work()
	a := b.until("the problem", func(a answered) bool { return a.State.Scrob.Problem != "" })
	if a.State.Scrob.Problem != "scrob.problem.signin" || a.State.Scrob.Servers[0].Problem != "signin" || !a.State.Scrob.Connected {
		t.Errorf("%+v", a.State.Scrob)
	}
	b.scrob.mu.Lock()
	b.scrob.refresh = nil
	b.scrob.session = scrob.Session{Access: "SECRET-new", Refresh: "SECRET-new-refresh", Until: noon.Add(24 * time.Hour)}
	b.scrob.shows = []media.Show{{TMDB: "3", Name: "Show 03", Total: 8}}
	b.scrob.mu.Unlock()
	b.ok(`{"do":"scrob-start"}`)
	if s := b.ok(`{"do":"scrob-check"}`).State.Scrob; !s.Connected || len(s.Servers) != 1 || s.Servers[0].Code != "" {
		t.Errorf("%+v", s)
	}
	b.until("reading", func(a answered) bool { return a.State.Scrob.Checked != "" && a.State.Scrob.Problem == "" })
	if p := b.profile().Scrob; p.Servers[scrobHome].Token != "SECRET-new" {
		t.Errorf("kept: %+v", p)
	}
}

// Three ways to know what someone watched, one at a time: signing in to one lets go of the others, and answers stay.
func TestOneSourceAtATime(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "client", Token: "SECRET-account", Servers: map[string]model.Server{home: {Token: "SECRET-server", ID: "machine", Checked: noon}}}
		p.Jellyfin = model.Jellyfin{ClientID: "device", Servers: map[string]model.Server{jfHome: {Token: "SECRET-jf", User: "USER-1", Checked: noon}}}
	})
	b.scrob.mu.Lock()
	b.scrob.session = scrob.Session{Access: "SECRET-scrob", Refresh: "SECRET-refresh", Until: noon.Add(24 * time.Hour)}
	b.scrob.shows = []media.Show{{TMDB: "4", Name: "Show 04", Total: 2}}
	b.scrob.mu.Unlock()
	b.work()
	b.ok(`{"do":"scrob-start"}`)
	a := b.ok(`{"do":"scrob-check"}`)
	if !a.State.Scrob.Connected || a.State.Plex.Connected || a.State.Jellyfin.Connected {
		t.Errorf("Scrob %+v, Plex %+v, Jellyfin %+v", a.State.Scrob, a.State.Plex, a.State.Jellyfin)
	}
	p := b.profile()
	if p.Plex.Token != "" || p.Plex.Servers[home].Token != "" || p.Plex.ClientID != "client" {
		t.Errorf("Plex after Scrob: %+v", p.Plex)
	}
	if p.Jellyfin.Servers[jfHome].Token != "" || p.Jellyfin.ClientID != "device" {
		t.Errorf("Jellyfin after Scrob: %+v", p.Jellyfin)
	}
	b.until("the reading", func(a answered) bool { return a.State.Scrob.Checked != "" })
	if len(b.profile().Entries) != 1 {
		t.Errorf("answers: %+v", b.profile().Entries)
	}

	// And Jellyfin again, which lets go of Scrob.
	b.jellyfin.mu.Lock()
	b.jellyfin.session = jellyfin.Session{Token: "SECRET-jf-2", User: "USER-1"}
	b.jellyfin.shows = []media.Show{{TMDB: "4", Name: "Show 04", Total: 2}}
	b.jellyfin.mu.Unlock()
	b.ok(`{"do":"jellyfin-start"}`)
	a = b.ok(`{"do":"jellyfin-check"}`)
	if a.State.Scrob.Connected || !a.State.Jellyfin.Connected {
		t.Errorf("Scrob %+v, Jellyfin %+v", a.State.Scrob, a.State.Jellyfin)
	}
	if p := b.profile().Scrob; p.Servers[scrobHome].Token != "" || p.Servers[scrobHome].Refresh != "" || p.Servers[scrobHome].Shows == nil {
		t.Errorf("Scrob after Jellyfin: %+v", p)
	}
}

// Without an address in the setting there is nothing to connect to, and nobody is told to look for one.
func TestScrobWithNoAddress(t *testing.T) {
	b := setup(t)
	b.scrob.mu.Lock()
	b.scrob.addresses = []string{}
	b.scrob.mu.Unlock()
	b.work()
	if s := b.ok(hello).State.Scrob; s.Configured || s.Connected || s.Allow != "" || len(s.Servers) != 0 {
		t.Errorf("%+v", s)
	}
	if s := b.ok(`{"do":"scrob-start"}`).State.Scrob; len(s.Servers) != 0 || s.Configured {
		t.Errorf("started without an address: %+v", s)
	}
	if n := b.scrob.starts; n != 0 {
		t.Errorf("%d codes asked for without an address", n)
	}
}

// Each address has its own state, and only the owner is told how to repair it.
func TestScrobProblemsPerServer(t *testing.T) {
	b := setup(t)
	const second = "http://box:7330"
	b.scrob.mu.Lock()
	b.scrob.addresses = []string{scrobHome, second}
	b.scrob.look = func(_ context.Context, address string) error {
		if address == scrobHome {
			return nil
		}
		return scrob.Blocked
	}
	b.scrob.noCode = scrob.Unusable
	b.scrob.mu.Unlock()
	b.work()
	a := b.ok(`{"do":"scrob-start"}`)
	got := []string{}
	for _, x := range a.State.Scrob.Servers {
		got = append(got, strings.TrimSpace(x.Name+" "+x.Problem))
	}
	if !slices.Equal(got, []string{"scrob:7330 unusable", "box:7330 blocked"}) || a.State.Scrob.Allow != "scrob:7330, box:7330" {
		t.Errorf("%v, allow %q", got, a.State.Scrob.Allow)
	}
	if a.State.Scrob.Servers[1].Allow != "box:7330" || a.State.Scrob.Servers[0].Code != "" {
		t.Errorf("%+v", a.State.Scrob.Servers)
	}
	// Another person, whose server HolyArrs blocks: not theirs to repair, and nothing tells them what to allow.
	b.editOf("p2", func(p *model.Profile) {
		p.Scrob = model.Scrob{Servers: map[string]model.Server{scrobHome: {Token: "SECRET-p2", Refresh: "SECRET-p2-refresh", Until: noon.Add(24 * time.Hour), Checked: noon}}}
	})
	b.scrob.mu.Lock()
	b.scrob.eachK = func(k scrob.Key) ([]media.Show, error) {
		if k.Token == "SECRET-p2" {
			return nil, scrob.Other
		}
		return nil, nil
	}
	b.scrob.mu.Unlock()
	b.ok(theirs("p2", hello)) // they opened the page, so the program reads for them
	b.until("the server of the other person", func(a answered) bool { return b.profileOf("p2").Scrob.Servers[scrobHome].Problem == "other" })
	a = b.ok(theirs("p2", look))
	if s := a.State.Scrob; len(s.Servers) != 2 || s.Servers[0].Problem != "ask" || s.Allow != "" || s.Servers[0].Allow != "" || s.Problem != "scrob.problem.some" {
		t.Errorf("for another: %+v", s)
	}
}

// No token ever reaches the page.
func TestScrobStateHoldsNoToken(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Scrob = model.Scrob{Servers: map[string]model.Server{scrobHome: {Token: "SECRET-token", Refresh: "SECRET-refresh", Until: noon.Add(24 * time.Hour)}}}
	})
	b.work()
	for _, action := range []string{hello, `{"do":"scrob-start"}`, `{"do":"scrob-check"}`, `{"do":"scrob-now"}`, `{"do":"scrob-disconnect"}`} {
		if a := b.ok(action); strings.Contains(a.raw, "SECRET") {
			t.Errorf("%.40s: the state holds a secret", action)
		}
	}
}
