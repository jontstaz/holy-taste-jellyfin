package pages

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"taste/internal/jellyfin"
	"taste/internal/lang"
	"taste/internal/media"
	"taste/internal/model"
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

// One media server at a time: signing in to one lets go of the other, and its answers stay.
func TestOneMediaServerAtATime(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "client", Token: "SECRET-account", Servers: map[string]model.Server{home: {Token: "SECRET-server", ID: "machine", Checked: noon}}}
	})
	b.jellyfin.mu.Lock()
	b.jellyfin.session = jellyfin.Session{Token: "SECRET-jf", User: "USER-1"}
	b.jellyfin.shows = []media.Show{{TMDB: "4", Name: "Show 04", Total: 2}}
	b.jellyfin.mu.Unlock()
	b.work()
	b.ok(`{"do":"jellyfin-start"}`)
	a := b.ok(`{"do":"jellyfin-check"}`)
	if !a.State.Jellyfin.Connected || a.State.Plex.Connected {
		t.Errorf("Jellyfin %+v, Plex %+v", a.State.Jellyfin, a.State.Plex)
	}
	p := b.profile()
	if p.Plex.Token != "" || p.Plex.Servers[home].Token != "" || p.Plex.ClientID != "client" {
		t.Errorf("Plex after Jellyfin: %+v", p.Plex)
	}
	b.until("the reading", func(a answered) bool { return a.State.Jellyfin.Checked != "" })
	if len(b.profile().Entries) != 1 {
		t.Errorf("answers: %+v", b.profile().Entries)
	}

	// And back again: Plex, which lets go of Jellyfin.
	b.plex.token = "SECRET-account-2"
	b.ok(`{"do":"plex-start"}`)
	a = b.ok(`{"do":"plex-check"}`)
	if a.State.Jellyfin.Connected || !a.State.Plex.Connected {
		t.Errorf("Jellyfin %+v, Plex %+v", a.State.Jellyfin, a.State.Plex)
	}
	if p := b.profile().Jellyfin; p.Servers[jfHome].Token != "" || p.ClientID == "" {
		t.Errorf("Jellyfin after Plex: %+v", p)
	}
}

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
