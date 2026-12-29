package pages

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/engine"
	"taste/internal/importer"
	"taste/internal/lang"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
	"taste/internal/watch"
)

func TestActionIsDoneOnce(t *testing.T) {
	b := setup(t)
	b.loved("1")
	file := click("x-1", `{"do":"answer","id":"21","answer":"want"}`)
	first := string(b.Serve(t.Context(), file).Body)
	turn := regexp.MustCompile(`"turn":\d+`) // each state has a number of its own
	if again := string(b.Serve(t.Context(), file).Body); turn.ReplaceAllString(again, "") != turn.ReplaceAllString(first, "") || !b.read("x-1", first).OK {
		t.Errorf("two different answers:\n%s\n%s", first, again)
	}
	b.ok(`{"do":"undo"}`)
	if p := b.profile(); len(p.Entries) != 1 {
		t.Error("done more than once")
	}
	b.start() // the program was started again in between
	if a := b.read("x-1", string(b.Serve(t.Context(), file).Body)); !a.OK || len(a.State.Answers) != 1 {
		t.Errorf("done again after a restart: %v", a.State.Answers)
	}
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() { b.Serve(t.Context(), click("x-2", `{"do":"answer","id":"22","answer":"want"}`)) })
	}
	all.Wait()
	b.ok(`{"do":"undo"}`)
	if p := b.profile(); len(p.Entries) != 1 {
		t.Errorf("done more than once: %d answers", len(p.Entries))
	}
}

func TestBadActionChangesNothing(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.day("2026-12-27", "21")
	before := b.profile()
	for _, bad := range []string{
		`nonsense`, `[]`, `{}`, `{"do":"dance"}`, `{"do":"answer","id":"21","answer":"hated"}`, `{"do":"answer","id":"9999","answer":"loved"}`,
		`{"do":"answer","id":"../1","answer":"loved"}`, `{"do":"answer","answer":"loved"}`, `{"do":"skip","id":"1"}`, `{"do":"go"}`, `{"do":"go","n":1}`, `{"do":"go","n":-1}`,
		`{"do":"note","id":"1","text":"` + strings.Repeat("a", 10<<10) + `"}`, `{"do":"clear","id":"9999"}`, `{"do":"place"}`, `{"do":"place","place":{"tab":"elsewhere"}}`, `{"do":"place","place":{"focus":"` + strings.Repeat("a", 300) + `"}}`,
		`{"do":"place","place":{"tab":"mine","words":"` + strings.Repeat("a", 5000) + `"}}`, `{"do":"requested","id":"1"}`, `{"do":"first","loved":["1","9999"]}`, `{"do":"import-add"}`,
	} {
		if a := b.do(bad); a.OK || a.Say == "" {
			t.Errorf("%.60s was accepted", bad)
		}
	}
	for _, file := range []string{"a/op-x/%%%.js", "a/op-x/" + strings.Repeat("A", 100<<10) + ".js"} {
		if a := b.read("op-x", string(b.Serve(t.Context(), file).Body)); a.OK {
			t.Errorf("%.20s was accepted", file)
		}
	}
	for _, file := range []string{"a/", "a/x.js", `a/");alert(1)//` + `/e30.js`, "a/x/e30.txt", "a/x/y/e30.js"} {
		if f := b.Serve(t.Context(), file); f.Status != 404 {
			t.Errorf("%s: %d", file, f.Status)
		}
	}
	if !reflect.DeepEqual(b.profile(), before) {
		t.Error("the profile changed")
	}
}

func TestReplyCannotBreakOut(t *testing.T) {
	b := setup(t)
	b.loved("1")
	text := "</script><script>alert('\"1\"')</script>\u2028 Łódź"
	raw, _ := json.Marshal(map[string]any{"do": "note", "id": "1", "text": text})
	a := b.ok(string(raw))
	if strings.ContainsAny(a.raw, "<>\u2028") {
		t.Error("the note can end the script")
	}
	if got := a.State.Answers["1"].Note; got != text {
		t.Errorf("the note became %q", got)
	}
}

func TestStateHoldsNoToken(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "SECRET-client", Token: "SECRET-token", Servers: map[string]model.Server{home: {Token: "SECRET-server", ID: "SECRET-id"}}}
	})
	b.plex.token = "SECRET-token"
	b.work()
	files := []string{"index.html"}
	for i, a := range []string{hello, `{"do":"plex-start"}`, `{"do":"plex-check"}`, `{"do":"plex-now"}`, `{"do":"answer","id":"21","answer":"want"}`} {
		files = append(files, click("s-"+string(rune('a'+i)), a))
	}
	for _, f := range files {
		if got := b.Serve(t.Context(), f); got.Status != 200 || strings.Contains(string(got.Body), "SECRET") {
			t.Errorf("%s: %d, holds a secret: %v", f, got.Status, strings.Contains(string(got.Body), "SECRET"))
		}
	}
}

// Every file of the page costs two of the 600 calls HolyArrs allows in a minute, so all of it comes in one.
func TestThePageIsOneFile(t *testing.T) {
	b := setup(t)
	f := b.Serve(t.Context(), "index.html")
	page := string(f.Body)
	if f.Status != 200 || f.Type != "text/html; charset=utf-8" || regexp.MustCompile(`<(script|link)[^>]*(src|href)=`).MatchString(page) {
		t.Fatalf("%d, or something is still loaded on its own", f.Status)
	}
	files, _ := filepath.Glob("web/*.*s")
	at := 0
	for _, name := range files {
		raw, _ := os.ReadFile(name)
		src := string(raw)
		if !strings.Contains(page, src) {
			t.Errorf("%s is not in the page; is it in index.html?", name)
		}
		if low := strings.ToLower(src); strings.Contains(low, "</script") || strings.Contains(low, "</style") || strings.Contains(low, "<!--") || strings.Contains(low, "<script") {
			t.Errorf("%s holds something that ends or confuses a script or style inside a page", name)
		}
	}
	for _, name := range []string{"core.js", "ui.js", "card.js", "reopen.js", "main.js"} { // in the order of index.html
		raw, _ := os.ReadFile("web/" + name)
		next := strings.Index(page, string(raw))
		if next < at {
			t.Errorf("%s comes too early", name)
		}
		at = next
	}
	texts := regexp.MustCompile(`taste\.texts=(\{.*?\});</script>`).FindStringSubmatch(page)
	var got map[string]string
	if texts == nil || json.Unmarshal([]byte(texts[1]), &got) != nil || got["app.name"] != lang.T("app.name", nil) {
		t.Error("the texts are missing")
	}
	for _, p := range []string{"", "web", "../pages.go", "web/index.html", "pages.go", "nothing.js", "./index.html", "core.js", "texts.js"} {
		if f := b.Serve(t.Context(), p); f.Status != 404 {
			t.Errorf("%q: %d", p, f.Status)
		}
	}
}

// The first answer of a new day already has the new picks, so nothing is swapped under the person's hands.
func TestANewDayIsThereAtOnce(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.day("2026-12-26", "40")
	b.work()
	if a := b.ok(hello); a.State.Building || !slices.Equal(ids(a.State.Day.Cards), []string{"21", "22"}) {
		t.Errorf("building %v, cards %v", a.State.Building, ids(a.State.Day.Cards))
	}
}

// When HolyArrs is slow, yesterday's picks come after two seconds. A page with nothing to wait for never waits.
func TestPageWaitsShortlyForADay(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) { p.Entries["2"] = model.Entry{Answer: model.Loved, At: noon, From: "page"} }) // its details are not there yet
	b.day("2026-12-26", "21")
	b.shows.block = make(chan struct{})
	b.work()
	begin := time.Now()
	a := b.ok(hello)
	if d := time.Since(begin); d < 1900*time.Millisecond || d > 2400*time.Millisecond || !a.State.Building || !slices.Equal(ids(a.State.Day.Cards), []string{"21"}) {
		t.Fatalf("after %v: building %v, cards %v", d, a.State.Building, ids(a.State.Day.Cards))
	}
	for _, act := range []string{hello, `{"do":"answer","id":"21","answer":"want"}`} { // still under construction
		begin = time.Now()
		if a = b.ok(act); time.Since(begin) > 300*time.Millisecond || !a.State.Building {
			t.Errorf("%s took %v, building %v", act, time.Since(begin), a.State.Building)
		}
	}
	close(b.shows.block)
	a = b.until("the new day", func(a answered) bool { return !a.State.Building })
	if a.State.Today != "2026-12-27" || len(a.State.Day.Cards) != 2 || b.profile().Shows.Day.Date != "2026-12-27" { // 21 was answered
		t.Errorf("today %s, cards %v", a.State.Today, ids(a.State.Day.Cards))
	}
	begin = time.Now()
	if b.ok(hello); time.Since(begin) > 300*time.Millisecond {
		t.Errorf("the same day took %v", time.Since(begin))
	}
}

// The page opens itself anew every few minutes. That is no new visit, also not after midnight.
func TestARenewalIsNoVisit(t *testing.T) {
	const again = `{"do":"place","quiet":true,"again":true,"place":{"tab":"you"}}`
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) { p.Plex = model.Plex{ClientID: "x", Token: "SECRET", Checked: noon} })
	b.work()
	// Plex is read at the start, and the first visit can wish for it once more. Only then is it known what counts as more.
	quiet := func() bool {
		b.Pages.mu.Lock()
		defer b.Pages.mu.Unlock()
		one := b.Pages.at(store.Owner)
		return !one.plexTried.IsZero() && !one.plexWanted && !one.reading
	}
	b.until("the day, and Plex", func(a answered) bool {
		return len(a.State.Day.Cards) == 2 && !a.State.Building && b.plex.count() > 0 && quiet()
	})
	n := b.plex.count()
	b.pass(11*time.Hour + 58*time.Minute) // 23:58
	b.ok(hello)
	soon(t, "Plex, on a visit", func() bool { return b.plex.count() == n+1 && quiet() })
	b.pass(3 * time.Minute) // 00:01: a look from the Plex window, before any renewal
	if a := b.ok(look); a.State.Building || b.profile().Shows.Day.Date != "2026-12-27" {
		t.Fatal("a look changed the picks")
	}
	for range 4 { // 00:10, 00:19, 00:28, 00:37
		b.pass(9 * time.Minute)
		b.ok(again)
		b.pass(2 * time.Second)
		for _, state := range []string{hello, look} {
			if a := b.ok(state); a.State.Building || a.State.Day.Cur != 0 || b.profile().Shows.Day.Date != "2026-12-27" {
				t.Fatal("the picks changed")
			}
		}
	}
	time.Sleep(30 * time.Millisecond)
	if more := b.plex.count() - n - 1; more != 0 {
		t.Errorf("Plex was read %d times more", more)
	}
	b.pass(20 * time.Minute) // gone, and back again
	b.ok(hello)
	b.until("the new day", func(a answered) bool { return b.profile().Shows.Day.Date == "2026-12-28" })

	b.pass(22*time.Hour + 55*time.Minute) // 23:52, a renewal, and then a visit after midnight
	b.ok(again)
	b.ok(hello)
	b.pass(9 * time.Minute)
	b.ok(hello)
	b.until("the day after", func(a answered) bool { return b.profile().Shows.Day.Date == "2026-12-29" })
}

func TestReopeningKeepsTheDay(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.work()
	b.until("the first day", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.Building })
	b.ok(`{"do":"answer","id":"21","answer":"loved"}`)
	for range 5 {
		b.pass(10 * time.Minute)
		if a := b.ok(hello); a.State.Building || a.State.Day.Cur != 1 || len(a.State.Day.Cards) != 2 {
			t.Fatal("reopening changed the day")
		}
	}
	// Flying west: the date goes back by one, and the day stays.
	b.pass(13 * time.Hour)
	b.until("the next day", func(a answered) bool { return b.profile().Shows.Day.Date == "2026-12-28" && !a.State.Building })
	if a := b.ok(`{"do":"state","zone":"America/Los_Angeles","open":true}`); a.State.Building || b.profile().Zone != "America/Los_Angeles" {
		t.Error("an earlier date made a new day")
	}
	b.Pages.mu.Lock()
	defer b.Pages.mu.Unlock()
	if b.wishes != 2 { // looks whether there would be better picks don't count
		t.Errorf("a day was wished for %d times, want 2", b.wishes)
	}
}

func TestNothingFoundKeepsYesterday(t *testing.T) {
	b := setup(t)
	b.loved("60") // no similar shows
	b.day("2026-12-26", "21")
	b.work()
	for range 3 {
		b.until("the end of the try", func(a answered) bool { return !a.State.Building })
	}
	if a := b.ok(hello); len(a.State.Day.Cards) != 1 || b.builds.Load() != 1 {
		t.Errorf("%d cards after %d builds", len(a.State.Day.Cards), b.builds.Load())
	}
	b.pass(2 * time.Minute)
	b.patience = 20 * time.Millisecond
	b.gate.Lock()
	defer b.gate.Unlock()
	if !b.ok(hello).State.Building {
		t.Error("it is never tried again")
	}
}

func TestAnswerDuringTheBuildCounts(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.pick = func(p model.Profile, side string, k map[string]model.Show, c []model.Show) ([]model.Card, []model.Row) {
		cards, rows := simplePick(p, side, k, c)
		b.ok(`{"do":"answer","id":"21","answer":"disliked"}`) // the person is faster
		return cards, rows
	}
	b.work()
	a := b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) > 0 })
	if got := ids(a.State.Day.Cards); !slices.Equal(got, []string{"22"}) || len(a.State.Day.Rows[0].Items) != 1 {
		t.Errorf("cards %v", got)
	}
}

func TestFirstVisit(t *testing.T) {
	b := setup(t)
	b.Pages.pick = func(p model.Profile, side string, k map[string]model.Show, c []model.Show) ([]model.Card, []model.Row) {
		return simplePick(p, side, k, slices.DeleteFunc(c, func(s model.Show) bool { return s.TMDB == "30" && s.Similar == nil })) // one is good enough only with its details
	}
	for i := 1; i <= 40; i++ {
		b.shows.known = append(b.shows.known, b.shows.full[itoa(i)].TMDB)
	}
	b.work()
	a := b.until("well-known shows", func(a answered) bool { return len(popular(a)) > 0 })
	if !a.State.First || len(popular(a)) != 40 || a.State.Shows["1"].Name != "Show 01" || a.State.Building {
		t.Fatalf("first %v, %d shows", a.State.First, len(popular(a)))
	}
	b.gate.Lock()
	a = b.ok(`{"do":"first","loved":["1","5","9"]}`)
	b.gate.Unlock()
	if a.State.First || !a.State.Building || a.State.Answers["5"].From != "first_visit" || strings.Contains(a.raw, "popular") {
		t.Errorf("first %v, building %v, %+v", a.State.First, a.State.Building, a.State.Answers)
	}
	a = b.until("the first picks", func(a answered) bool { return len(a.State.Day.Cards) == 5 && !a.State.Building })
	if a.State.Day.Fresh {
		t.Error("new picks are offered although nothing new is there")
	}
	before := ids(a.State.Day.Cards)
	a = b.until("the details", func(a answered) bool { b.shows.arrive(); return a.State.Day.Fresh })
	if !slices.Equal(ids(a.State.Day.Cards), before) {
		t.Error("the picks changed without a click")
	}
	b.ok(`{"do":"answer","id":"2","answer":"loved"}`)
	b.gate.Lock()
	if a = b.ok(`{"do":"new-picks"}`); !a.State.Building || a.State.Day.Fresh {
		t.Error("the click did nothing")
	}
	b.gate.Unlock()
	a = b.until("new picks", func(a answered) bool { return !a.State.Building })
	if len(a.State.Day.Cards) != 7 || a.State.Day.Fresh {
		t.Errorf("%d cards, fresh %v", len(a.State.Day.Cards), a.State.Day.Fresh)
	}
}

// slowStore finishes the day at the worst moment: right after the profile was read for an answer.
type slowStore struct {
	Store
	after func()
}

func (s slowStore) Read(who string) (model.Profile, error) {
	p, err := s.Store.Read(who)
	s.after()
	return p, err
}

func TestDoneMeansTheNewDayIsThere(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.ask(ownersShows, true)
	reads := 0
	finish := func() { // the first look is the click itself, the second is for the answer
		if reads++; reads == 2 {
			b.Pages.mu.Lock()
			b.on(ownersShows).built = b.on(ownersShows).asked
			b.Pages.mu.Unlock()
		}
	}
	b.Store = slowStore{b.Store, finish}
	if a := b.ok(`{"do":"place","place":{"tab":"mine"}}`); !a.State.Building || len(a.State.Day.Cards) != 0 {
		t.Error("the page is told that all is done, but gets the old day")
	}
}

// A list that is made anew must not forget the shows that were still waiting in the old one.
func TestNobodyIsForgottenInTheLine(t *testing.T) {
	b := setup(t)
	b.popular["show"] = []string{"21", "22"}
	line := b.unwarmed(nil)
	b.edit(func(p *model.Profile) { p.Entries["1"] = model.Entry{Answer: model.Loved} }) // nothing is known about it yet
	line = b.unwarmed(line)
	b.shows.keep(b.shows.full["1"])
	if line = b.unwarmed(line); !slices.Contains(line, "21") || !slices.Contains(line, "22") {
		t.Errorf("only %v will be fetched", line)
	}
}

func popular(a answered) []any { l, _ := a.State.Popular.([]any); return l }

func TestPlexFromCodeToPicks(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.work()
	b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.Building })
	if s := b.ok(hello).State.Plex; !s.Configured || s.Connected || s.Checked != "" {
		t.Errorf("%+v", s)
	}
	if s := b.ok(`{"do":"plex-start"}`).State.Plex; s.Code != "K7QF" {
		t.Errorf("%+v", s)
	}
	if s := b.ok(`{"do":"plex-check"}`).State.Plex; s.Connected || s.Code != "K7QF" {
		t.Errorf("connected before the code was typed: %+v", s)
	}
	b.plex.mu.Lock()
	b.plex.token, b.plex.shows = "SECRET", []plex.Show{{TMDB: "3", Name: "Show 03", Total: 8}, {TMDB: "777", Name: "Rare", Total: 6}}
	b.plex.mu.Unlock()
	if s := b.ok(`{"do":"plex-check"}`).State.Plex; !s.Connected || s.Code != "" {
		t.Errorf("%+v", s)
	}
	a := b.until("reading", func(a answered) bool { return a.State.Plex.Checked != "" && a.State.Day.Fresh })
	if len(a.State.Day.Cards) != 2 || !slices.Equal(a.State.Mine, []string{"777", "3", "1"}) || a.State.Shows["777"].Name != "Rare" || a.State.Shows["3"].Seen != 8 {
		t.Errorf("cards %v, mine %v", ids(a.State.Day.Cards), a.State.Mine)
	}

	b.plex.mu.Lock()
	b.plex.err = plex.Away
	b.plex.mu.Unlock()
	b.ok(`{"do":"plex-now"}`)
	a = b.until("the problem", func(a answered) bool { return a.State.Plex.Problem != "" })
	if lang.T(a.State.Plex.Problem, nil) == a.State.Plex.Problem || !a.State.Plex.Connected || len(a.State.Mine) != 3 {
		t.Errorf("%+v", a.State.Plex)
	}
	a = b.ok(`{"do":"plex-disconnect"}`)
	if a.State.Plex.Connected || a.State.Plex.Problem != "" || len(a.State.Answers) != 1 || len(a.State.Mine) != 3 {
		t.Errorf("%+v", a.State.Plex)
	}
	p := b.profile().Plex // only the titles each server had are kept, for the next sign-in
	for a, x := range p.Servers {
		p.Servers[a] = model.Server{Shows: x.Shows}
	}
	if now := b.profile().Plex; p.Token != "" || p.ClientID == "" || len(p.Servers) != 1 || p.Servers[home].Shows == nil || !reflect.DeepEqual(now, model.Plex{ClientID: p.ClientID, Servers: p.Servers}) {
		t.Errorf("kept: %+v", now)
	}
}

func TestPlexNeedsAnAddress(t *testing.T) {
	b := setup(t)
	b.Pages.Plex = nil
	b.edit(func(p *model.Profile) { p.Plex = model.Plex{Token: "SECRET", Checked: noon} }) // from when there was one
	b.work()
	if a := b.ok(hello); a.State.Plex.Configured || a.State.Plex.Connected {
		t.Errorf("without an address: %+v", a.State.Plex)
	}
	if b.profile().Plex.Token == "" {
		t.Error("the sign-in is gone; it is needed when the address comes back")
	}
	if a := b.do(`{"do":"plex-start"}`); a.OK || a.Say == "" {
		t.Error("a code without an address")
	}
}

func (f *fakePlex) count() int { f.mu.Lock(); defer f.mu.Unlock(); return f.reads }

// signedIn gives a person who connected Plex, with what was kept about each server.
func (b *bench) signedIn(servers map[string]model.Server) {
	b.t.Helper()
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "x", Token: "account", Servers: servers, Checked: noon}
	})
}

// problems gives what the page says about each server.
func problems(a answered) string {
	var l []string
	for _, x := range a.State.Plex.Servers {
		l = append(l, strings.TrimSpace(x.Name+" "+x.Problem))
	}
	return strings.Join(l, ", ")
}

// While plex.tv is away, the key of a server only goes to that same server, and only the way it went before.
func TestTheOldKeyOnlyGoesHome(t *testing.T) {
	for name, c := range map[string]struct {
		id   string
		err  plex.Problem
		used bool
		want string
	}{
		"no Plex server there":                {"", plex.Other, false, "other"},
		"nobody there":                        {"", plex.Away, false, "away"},
		"HolyArrs lets nothing through":       {"", plex.Blocked, false, "away"}, // it was allowed when it answered
		"another server, and plex.tv is away": {"other", plex.Service, false, "service"},
		"the same server, plex.tv is away":    {"home", plex.Service, true, ""},
		"the same server, signed out":         {"home", plex.SignIn, false, "signin"},
	} {
		t.Run(name, func(t *testing.T) {
			b := setup(t)
			b.plex.addresses = []string{box}
			b.signedIn(map[string]model.Server{box: {Token: "old", ID: "home", Way: safe, Checked: noon}})
			b.plex.server = func(string) (plex.Access, error) { return plex.Access{ID: c.id}, c.err }
			b.readPlex(t.Context(), store.Owner)
			if used := slices.Contains(b.plex.keys, plex.Key{Address: box, Way: safe, Token: "old"}); used != c.used || len(b.plex.keys) > 1 {
				t.Errorf("the server was read with %v", b.plex.keys)
			}
			if got := b.profile().Plex.Servers[box].Problem; got != c.want {
				t.Errorf("problem %q, want %q", got, c.want)
			}
		})
	}
}

// Something else can take over the address while the program runs.
func TestWhoseServerItIsIsAskedEachTime(t *testing.T) {
	b := setup(t)
	b.signedIn(nil)
	b.readPlex(t.Context(), store.Owner)
	b.plex.server = func(string) (plex.Access, error) { return plex.Access{}, plex.Other }
	b.readPlex(t.Context(), store.Owner)
	if len(b.plex.keys) != 1 {
		t.Errorf("the key went out %d times", len(b.plex.keys))
	}
}

// A code is no use when the server can't be reached, so that is looked at first.
func TestNoCodeWhileNoServerAnswers(t *testing.T) {
	b := setup(t)
	b.plex.addresses = []string{home, box}
	wrong := map[string]error{home: plex.Blocked, box: plex.Away}
	b.plex.look = func(_ context.Context, a string) error { return wrong[a] }
	a := b.ok(`{"do":"plex-start"}`)
	if got := problems(a); got != "plex:32400 blocked, box.example.com:13400 away" || a.State.Plex.Code != "" || b.plex.starts != 0 {
		t.Errorf("got %q, code %q, asked for %d", got, a.State.Plex.Code, b.plex.starts)
	}
	if a.State.Plex.Problem != "" || a.State.Plex.Connected || len(b.profile().Plex.Servers) != 0 {
		t.Errorf("nobody signed in, so nothing is wrong with the sign-in: %+v", a.State.Plex)
	}
	if allow := a.State.Plex.Servers[0].Allow; allow != "plex:32400" {
		t.Errorf("to allow: %q", allow)
	}
	delete(wrong, box) // one is enough
	if a = b.ok(`{"do":"plex-start"}`); a.State.Plex.Code != "K7QF" || problems(a) != "plex:32400 blocked, box.example.com:13400" {
		t.Errorf("code %q, %q", a.State.Plex.Code, problems(a))
	}
	wrong[box] = plex.Away
	if a = b.ok(`{"do":"plex-start"}`); a.State.Plex.Code != "" {
		t.Error("an old code is still shown")
	}
}

// HolyArrs waits 10 seconds for an answer. A server that says nothing must not use that up.
func TestASilentServerDoesntHoldUpTheCode(t *testing.T) {
	b := setup(t)
	b.patience = 200 * time.Millisecond
	b.plex.addresses = []string{home, box}
	b.plex.look = func(ctx context.Context, a string) error {
		if a == home {
			<-ctx.Done()
			return plex.Away
		}
		return nil
	}
	if a := b.ok(`{"do":"plex-start"}`); a.State.Plex.Code != "K7QF" || problems(a) != "plex:32400 away, box.example.com:13400" {
		t.Errorf("code %q, %q", a.State.Plex.Code, problems(a))
	}
}

func TestOneServerAwayStopsNoOther(t *testing.T) {
	b := setup(t)
	b.plex.addresses = []string{home, box}
	b.signedIn(nil)
	b.plex.server = func(a string) (plex.Access, error) {
		if a == home {
			return plex.Access{}, plex.Away
		}
		return plex.Access{Token: "SECRET-box", ID: "machine-box", Way: safe}, nil
	}
	b.plex.shows = []plex.Show{{TMDB: "3", Name: "Show 03", Total: 8}}
	b.readPlex(t.Context(), store.Owner)
	a := b.ok(look)
	if a.State.Shows["3"].Seen != 8 || problems(a) != "plex:32400 away, box.example.com:13400" || a.State.Plex.Problem != "plex.problem.some" || a.State.Plex.Checked == "" {
		t.Errorf("%q, %+v", problems(a), a.State.Plex)
	}
	if s := a.State.Plex.Servers; s[0].Checked != "" || s[1].Checked == "" {
		t.Errorf("last checked: %+v", s)
	}
	if want := []plex.Key{{Address: box, Way: safe, Token: "SECRET-box"}}; !slices.Equal(b.plex.keys, want) {
		t.Errorf("read with %+v", b.plex.keys)
	}
}

// The page says what to allow for a server on the internet, and again when its name changes.
func TestWhatToAllowForAServerThatIsNotAtHome(t *testing.T) {
	b := setup(t)
	b.plex.addresses = []string{home, box}
	b.signedIn(nil)
	way, open := safe, false
	b.plex.server = func(a string) (plex.Access, error) {
		if a == home {
			return plex.Access{Token: "SECRET-home", ID: "machine-home", Way: home}, nil
		}
		if got := (plex.Access{Token: "SECRET-box", ID: "machine-box", Way: way}); open {
			return got, nil
		} else {
			return got, plex.Secure
		}
	}
	see := func(want, allow string, keys int) {
		t.Helper()
		b.plex.keys = nil
		b.readPlex(t.Context(), store.Owner)
		a := b.ok(look)
		if s := a.State.Plex.Servers[1]; problems(a) != want || s.Allow != allow || s.Name != "box.example.com:13400" || len(b.plex.keys) != keys {
			t.Errorf("%q, %+v, read %v", problems(a), s, b.plex.keys)
		}
	}
	see("plex:32400, box.example.com:13400 secure", "203-0-113-4.abc.plex.direct:13400", 1)
	open = true
	see("plex:32400, box.example.com:13400", "box.example.com:13400", 2)
	way, open = "https://203-0-113-9.abc.plex.direct:13400", false
	see("plex:32400, box.example.com:13400 secure", "203-0-113-9.abc.plex.direct:13400", 1)
}

// A server that moved out of the house may not get its key the old way any more, also not when plex.tv is away later.
func TestAServerThatIsNoLongerAtHome(t *testing.T) {
	for _, now := range []plex.Problem{plex.Unsafe, plex.Secure, plex.NoAccess} {
		b := setup(t)
		b.signedIn(map[string]model.Server{home: {Token: "old", ID: "machine", Way: home, Checked: noon}})
		b.plex.server = func(string) (plex.Access, error) {
			got := plex.Access{ID: "machine"}
			if now == plex.Secure {
				got.Token, got.Way = "new", safe
			}
			return got, now
		}
		b.readPlex(t.Context(), store.Owner)
		b.plex.server = func(string) (plex.Access, error) { return plex.Access{ID: "machine"}, plex.Service }
		b.readPlex(t.Context(), store.Owner)
		for _, k := range b.plex.keys {
			if k.Way == home || k.Token == "old" {
				t.Errorf("%s: read with %+v", now, k)
			}
		}
	}
}

func TestAnAddressTakenOutIsForgotten(t *testing.T) {
	b := setup(t)
	b.plex.addresses = []string{box}
	b.signedIn(map[string]model.Server{home: {Token: "SECRET-home", ID: "machine-home", Way: home, Checked: noon}, box: {Token: "kept", ID: "machine-box", Way: safe}})
	b.plex.read = func(ctx context.Context) { <-ctx.Done() }
	b.work()
	for end := time.Now().Add(3 * time.Second); len(b.profile().Plex.Servers) != 1; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("still there: %+v", b.profile().Plex.Servers)
		}
	}
	files, _ := filepath.Glob(b.dir + "/profiles/*")
	for _, f := range files {
		if raw, _ := os.ReadFile(f); strings.Contains(string(raw), "SECRET-home") {
			t.Errorf("%s still holds its key", filepath.Base(f))
		}
	}
	if p := b.profile().Plex; p.Token != "account" || p.Servers[box].Token == "" || len(files) < 2 {
		t.Errorf("%+v, files %v", p, files)
	}
}

// The version before knew one server. Its profile goes on without a new sign-in, also with a second address in the setting.
func TestAProfileFromTheVersionBefore(t *testing.T) {
	b := setup(t)
	b.plex.addresses = []string{home, box}
	b.loved("1")
	file := filepath.Join(b.dir, "profiles", "owner.json")
	raw, _ := os.ReadFile(file)
	var all map[string]any
	if err := json.Unmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	all["plex"] = json.RawMessage(`{"client_id":"x","token":"account","server_token":"old","server_id":"machine-home","checked":"2026-12-26T12:00:00Z","unmatched":2,"problem":"plex.problem.address"}`)
	raw, _ = json.Marshal(all)
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	b.start()
	if a := b.ok(look); !a.State.Plex.Connected || a.State.Plex.Checked == "" || a.State.Plex.Unmatched != 2 || len(a.State.Plex.Servers) != 2 {
		t.Errorf("before the first reading: %+v", a.State.Plex)
	}
	b.keepServers()
	want := map[string]model.Server{home: {Token: "old", ID: "machine-home", Checked: noon.AddDate(0, 0, -1), Unmatched: 2}, box: {}}
	if p := b.profile().Plex; !reflect.DeepEqual(p.Servers, want) || p.ServerToken+p.ServerID != "" || p.Token != "account" {
		t.Errorf("got %+v", p)
	}
	b.readPlex(t.Context(), store.Owner)
	if a := b.ok(look); problems(a) != "plex:32400, box.example.com:13400" || a.State.Plex.Problem != "" || len(b.plex.keys) != 2 {
		t.Errorf("after it: %+v", a.State.Plex)
	}
}

// A new server brings much that is new, like the first one did.
func TestANewServerOffersNewPicks(t *testing.T) {
	b := setup(t)
	b.plex.addresses = []string{home, box}
	b.signedIn(map[string]model.Server{home: {ID: "machine", Checked: noon}})
	b.day("2026-12-27", "21")
	b.plex.shows = []plex.Show{{TMDB: "3", Total: 8}}
	b.plex.server = func(a string) (plex.Access, error) { return plex.Access{Token: "x", ID: "machine", Way: a}, nil }
	fail := errors.Join(plex.Away)
	b.plex.each = func(a string) ([]plex.Show, error) {
		if a == box && fail != nil {
			return nil, plex.Away
		}
		return b.plex.shows, nil
	}
	if b.readPlex(t.Context(), store.Owner); b.profile().Shows.Day.Fresh {
		t.Error("nothing new yet")
	}
	fail = nil
	if b.readPlex(t.Context(), store.Owner); !b.profile().Shows.Day.Fresh {
		t.Error("the second server is new")
	}
	b.edit(func(p *model.Profile) { p.Shows.Day.Fresh = false })
	if b.readPlex(t.Context(), store.Owner); b.profile().Shows.Day.Fresh {
		t.Error("and then it isn't any more")
	}
}

// signIn connects somebody with the account that has this key, and reads their Plex.
func (b *bench) signIn(who, key string, l ...plex.Show) {
	b.t.Helper()
	b.plex.token, b.plex.shows = key, l
	b.ok(theirs(who, `{"do":"plex-start"}`))
	if a := b.ok(theirs(who, `{"do":"plex-check"}`)); !a.State.Plex.Connected {
		b.t.Fatalf("not connected: %+v", a.State.Plex)
	}
	b.readPlex(b.t.Context(), who)
}

// seen is a title that was watched to the end, with a rating of its own if there is one. Without it, a title is only there.
func seen(id string, rating float64) plex.Show {
	s := plex.Show{TMDB: id, Name: "Title " + id, Total: 1, Seen: []watch.Episode{{Season: 1, Number: 1, At: noon.AddDate(0, 0, -9)}}}
	if rating > 0 {
		s.Rating, s.RatedAt = &rating, noon.AddDate(0, 0, -9)
	}
	return s
}

// The wrong account was connected first. Disconnect, and one's own takes back what that one had watched and rated.
func TestAnotherAccountAfterDisconnect(t *testing.T) {
	for _, who := range []string{"owner", "p2"} {
		b := setup(t)
		b.signIn(who, "SECRET-1", seen("m3", 10), seen("m4", 0), seen("5", 10), seen("m8", 2), seen("m9", 0))
		b.ok(as(who, "movie", `{"do":"answer","id":"m9","answer":"liked"}`)) // their own word
		if p := b.profileOf(who); len(p.Watched) != 5 || p.Entries["m3"].Answer != model.Loved || p.Entries["m8"].Answer != model.Disliked {
			t.Fatalf("%v %v", p.Watched, p.Entries)
		}
		b.ok(theirs(who, `{"do":"plex-disconnect"}`))
		there := func(id string) plex.Show { return plex.Show{TMDB: id, Name: "Title " + id} }
		b.signIn(who, "SECRET-2", there("m3"), there("m4"), there("5"), there("m8"), there("m9"), seen("m6", 0))
		p := b.profileOf(who)
		if w := keysOf(p.Watched); !slices.Equal(w, []string{"m6"}) {
			t.Errorf("%s watched %v", who, w)
		}
		if e := keysOf(p.Entries); !slices.Equal(e, []string{"m9"}) || p.Entries["m9"].Answer != model.Liked {
			t.Errorf("%s: %+v", who, p.Entries)
		}
	}
}

// Somebody who disconnects sees what somebody sees who never connected, also after a restart. No key is left anywhere, and
// what they had said or watched stays.
func TestNothingShowsAfterDisconnect(t *testing.T) {
	for _, who := range []string{"owner", "p2"} {
		b := setup(t)
		b.plex.addresses = []string{home, box}
		fresh := b.ok(theirs(who, look)).State.Plex
		b.plex.server = func(a string) (plex.Access, error) {
			if a == box {
				return plex.Access{Token: "SECRET-box", ID: "other", Way: safe}, plex.Secure
			}
			return plex.Access{Token: "SECRET-home", ID: "machine", Way: a}, nil
		}
		b.signIn(who, "SECRET-1", seen("m3", 10), seen("m4", 0), seen("5", 0), plex.Show{Name: "Nobody knows", Seen: seen("1", 0).Seen})
		b.editOf(who, func(p *model.Profile) { delete(p.Watched, "m3"); delete(p.Entries, "m3") }) // only the server still knows of it
		if p := b.profileOf(who).Plex; p.Servers[home].Shows["m3"].Rating != 10 || p.Unmatched != 1 || p.Problem == "" {
			t.Fatalf("%+v", p)
		}
		before := b.profileOf(who)
		b.ok(theirs(who, `{"do":"plex-disconnect"}`))
		check := func(when string) {
			t.Helper()
			for _, side := range model.Sides {
				a := b.ok(as(who, side, look))
				if !reflect.DeepEqual(a.State.Plex, fresh) {
					t.Errorf("%s, %s: %+v\nwant %+v", who, when, a.State.Plex, fresh)
				}
				if strings.Contains(a.raw, `"m3"`) {
					t.Errorf("%s, %s: the page got what is only kept for the next sign-in", who, when)
				}
			}
			if p := b.profileOf(who); !reflect.DeepEqual(p.Watched, before.Watched) || !reflect.DeepEqual(p.Entries, before.Entries) {
				t.Errorf("%s, %s: watched %v, answers %v", who, when, p.Watched, p.Entries)
			}
			files, _ := filepath.Glob(filepath.Join(b.dir, "profiles", "*"))
			for _, f := range files {
				if raw, _ := os.ReadFile(f); strings.Contains(string(raw), "SECRET") {
					t.Errorf("%s, %s: a key is left in %s", who, when, filepath.Base(f))
				}
			}
		}
		check("right after")
		b.start()
		b.keepServers()
		check("after a restart")

		// No code to be had: then too it is as for somebody new.
		b.plex.look = func(context.Context, string) error { return plex.Blocked }
		got := b.ok(theirs(who, `{"do":"plex-start"}`)).State.Plex
		if want := b.ok(theirs("p9", `{"do":"plex-start"}`)).State.Plex; who != "owner" && !reflect.DeepEqual(got, want) || got.Problem != "" {
			t.Errorf("%s: %+v\nwant %+v", who, got, want)
		}
	}
}

// The same account again changes nothing: neither what is still there, nor a film that was deleted meanwhile, nor an answer that was cleared.
func TestTheSameAccountAgain(t *testing.T) {
	b := setup(t)
	l := []plex.Show{seen("m3", 10), seen("m4", 0), seen("5", 7), seen("m8", 9), seen("m9", 4)}
	b.signIn("owner", "SECRET-1", l...)
	b.ok(onMovies(`{"do":"clear","id":"m8"}`))
	b.ok(onMovies(`{"do":"answer","id":"m9","answer":"loved"}`))
	b.ok(onMovies(`{"do":"note","id":"m3","text":"a spy"}`))
	before := b.profile()
	b.ok(`{"do":"plex-disconnect"}`)
	b.signIn("owner", "SECRET-1", append(slices.Clone(l[2:]), plex.Show{TMDB: "m3", Name: "Title m3", Total: 1, Seen: l[0].Seen, Rating: l[0].Rating, RatedAt: l[0].RatedAt})...) // without m4
	if p := b.profile(); !reflect.DeepEqual(p.Watched, before.Watched) || !reflect.DeepEqual(p.Entries, before.Entries) {
		t.Errorf("watched %v\nbefore %v\nanswers %v\nbefore %v", p.Watched, before.Watched, p.Entries, before.Entries)
	}
}

// A new sign-in may be another account, so no key of the old one is used again.
func TestANewSignInDropsTheOldKeys(t *testing.T) {
	b := setup(t)
	b.plex.addresses = []string{home, box}
	b.signedIn(map[string]model.Server{home: {Token: "old", ID: "machine", Way: home, Checked: noon, Shows: map[string]model.Rated{"3": {}}, Problem: "signin"}})
	b.ok(`{"do":"plex-start"}`)
	b.plex.token = "SECRET-new"
	b.plex.server = func(a string) (plex.Access, error) {
		if a == home {
			return plex.Access{ID: "machine"}, plex.Service
		}
		return plex.Access{}, plex.NoAccess
	}
	a := b.ok(`{"do":"plex-check"}`)
	if a.State.Plex.Code != "" || !a.State.Plex.Connected || problems(a) != "plex:32400 service, box.example.com:13400 access" {
		t.Errorf("%q, %+v", problems(a), a.State.Plex)
	}
	if s := b.profile().Plex.Servers[home]; s.Token != "" || s.ID != "machine" || len(s.Shows) != 1 || !s.Checked.Equal(noon) {
		t.Errorf("got %+v", s)
	}
}

func TestDisconnectLeavesNoKeyOnDisk(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "x", Token: "SECRET-account", Servers: map[string]model.Server{home: {Token: "SECRET-server", ID: "SECRET-id"}, box: {Token: "SECRET-box"}}}
	})
	b.ok(`{"do":"plex-disconnect"}`)
	files, _ := filepath.Glob(b.dir + "/profiles/*")
	for _, f := range files {
		if raw, _ := os.ReadFile(f); strings.Contains(string(raw), "SECRET") {
			t.Errorf("%s still holds a key", filepath.Base(f))
		}
	}
	if len(files) < 2 || b.profile().Entries["1"].Answer != model.Loved {
		t.Errorf("files %v, answers %v", files, b.profile().Entries)
	}
}

func TestDisconnectWhileACodeIsChecked(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.ok(`{"do":"plex-start"}`)
	b.plex.token = "SECRET"
	asked, answer := make(chan bool), make(chan bool)
	b.plex.check = func() { asked <- true; <-answer }
	var all sync.WaitGroup
	all.Go(func() { b.do(`{"do":"plex-check"}`) })
	<-asked
	b.ok(`{"do":"plex-disconnect"}`)
	answer <- true
	all.Wait()
	if s := b.ok(hello).State.Plex; s.Connected || s.Code != "" || b.profile().Plex.Token != "" {
		t.Errorf("signed in after Disconnect: %+v", s)
	}

	b.plex.check = nil
	b.ok(`{"do":"plex-start"}`)
	if s := b.ok(`{"do":"plex-check"}`).State.Plex; !s.Connected { // and the next code works
		t.Errorf("%+v", s)
	}
}

func TestDisconnectEndsTheReading(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) { p.Plex = model.Plex{ClientID: "x", Token: "SECRET"} })
	reading, ended := make(chan bool), make(chan bool)
	b.plex.read = func(ctx context.Context) { close(reading); <-ctx.Done(); close(ended) }
	b.work()
	<-reading
	b.ok(`{"do":"plex-disconnect"}`)
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("the server is still being read")
	}
	time.Sleep(20 * time.Millisecond)
	if p := b.profile().Plex; p.Problem != "" || p.Token != "" {
		t.Errorf("%+v", p)
	}
}

func TestEarlierRatingsWaitForYes(t *testing.T) {
	b := setup(t)
	b.early.w = &importer.Waiting{Rated: 1, Skipped: 1, Items: []importer.Item{{ID: "1", Name: "Show 01", Answer: model.Loved}, {ID: "888", Name: "Old", Answer: model.NotForMe}}, Left: []string{"Gone"}}
	b.shows.keep(b.shows.full["1"])
	b.work()
	a := b.until("the list", func(a answered) bool { return a.State.Import != nil })
	if len(a.State.Import.Items) != 2 || len(a.State.Answers) != 0 || !a.State.First || a.State.Shows["888"].Name != "Old" {
		t.Fatalf("%+v", a.State.Import)
	}
	a = b.ok(`{"do":"import-add"}`)
	if a.State.Import != nil || len(a.State.Answers) != 2 || a.State.First || b.early.done != 1 {
		t.Errorf("%+v, done %d", a.State.Answers, b.early.done)
	}
	b.until("picks from them", func(a answered) bool { return len(a.State.Day.Cards) == 2 })
}

// HolyArrs restarts the program when the Plex address is entered. What only a list told about shows is gone then, until
// the list is there again. The page must still get names, and clicks must still count.
func TestJustAfterARestart(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.day("2026-12-27", "50", "51")
	b.shows.explore = []string{"50", "51"}
	b.shows.block = make(chan struct{})
	b.work()
	if a := b.ok(`{"do":"answer","id":"51","answer":"want"}`); a.State.Answers["51"].Answer != "want" {
		t.Error("a card of today is unknown")
	}
	time.AfterFunc(50*time.Millisecond, func() { close(b.shows.block) })
	if a := b.ok(hello); a.State.Shows["50"].Name != "Show 50" {
		t.Errorf("the card has no name: %+v", a.State.Shows["50"])
	}
	b = setup(t) // and when HolyArrs doesn't answer at all, the page comes anyway
	b.loved("1")
	b.day("2026-12-27", "50")
	b.patience = 20 * time.Millisecond
	begin := time.Now()
	if b.ok(hello); time.Since(begin) > 300*time.Millisecond {
		t.Error("the page waited too long")
	}
}

func TestRestingShowsStayAway(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) { p.Rests["21"] = model.Rest{Until: noon.Add(time.Hour)} })
	asked := []string{}
	b.pick = func(p model.Profile, side string, k map[string]model.Show, c []model.Show) ([]model.Card, []model.Row) {
		asked = idsOf(c)
		return simplePick(p, side, k, c)
	}
	b.work()
	b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) == 1 && !a.State.Building })
	if !slices.Equal(asked, []string{"22"}) {
		t.Errorf("the engine was asked about %v", asked)
	}
}

// What was binged says as much as a rating: shows like it are worth a look, unless the person didn't like it after all.
func TestSimilarToBingedShows(t *testing.T) {
	b := setup(t)
	b.loved("1")
	for _, id := range []string{"2", "3", "4"} {
		b.shows.keep(b.shows.full[id])
	}
	b.edit(func(p *model.Profile) {
		p.Watched["2"] = model.Watched{Total: 10, Seen: 5, Binged: true}
		p.Watched["3"] = model.Watched{Total: 10, Seen: 10, Binged: true}
		p.Entries["3"] = model.Entry{Answer: model.Disliked, From: "page", At: noon}
		p.Watched["4"] = model.Watched{Total: 10, Seen: 5}
	})
	if got := b.candidates(b.profile(), "show"); !slices.Equal(got, []string{"22", "21", "23"}) { // 22 is similar to both
		t.Errorf("candidates %v", got)
	}
}

// On a new day HolyArrs may be so slow that there is nothing but questions. Picks that turn up later are offered.
func TestPicksThatComeLateAreOffered(t *testing.T) {
	b := setup(t)
	b.shows.keep(model.Show{TMDB: "9", Name: "Watched", Similar: []string{}})
	b.edit(func(p *model.Profile) {
		p.Watched["9"] = model.Watched{Total: 10, Seen: 10, Last: noon.AddDate(0, 0, -20)}
		p.Entries["1"] = model.Entry{Answer: model.Loved, From: "page", At: noon} // nothing is known about it yet
		for _, id := range []string{"40", "41", "42", "43"} {                     // and enough is known about the rest
			p.Entries[id] = model.Entry{Answer: model.Disliked, From: "page", At: noon}
		}
	})
	for _, id := range []string{"40", "41", "42", "43"} {
		b.shows.keep(b.shows.full[id])
	}
	one := b.shows.full["1"]
	delete(b.shows.full, "1")
	b.work()
	a := b.until("a day of questions", func(a answered) bool { return len(a.State.Day.Cards) > 0 && !a.State.Building })
	time.Sleep(60 * time.Millisecond) // several looks later
	if a = b.ok(hello); len(a.State.Day.Cards) != 1 || a.State.Day.Cards[0].Kind != "how" || a.State.Day.Fresh {
		t.Fatalf("cards %+v, fresh %v", a.State.Day.Cards, a.State.Day.Fresh)
	}
	b.shows.mu.Lock()
	b.shows.keep(one)
	b.shows.mu.Unlock()
	a = b.until("the offer", func(a answered) bool { return a.State.Day.Fresh })
	if len(a.State.Day.Cards) != 1 {
		t.Error("the day changed without a click")
	}
	b.ok(`{"do":"new-picks"}`)
	b.until("the picks", func(a answered) bool { return len(a.State.Day.Cards) == 3 && !a.State.Day.Fresh && !a.State.Building })
}

// For you counts as seen on the day that is on the screen, not on the one before.
func TestSeenIsWhatWasOnTheScreen(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.day("2026-12-26", "40")
	b.edit(func(p *model.Profile) { p.Shows.Day.Seen, p.Shows.Place.Tab = true, "mine" })
	b.work()
	b.ok(hello)
	if d := b.profile().Shows.Day; d.Date != "2026-12-27" || d.Seen {
		t.Errorf("opened on My shows: %s, seen %v", d.Date, d.Seen)
	}
	b.ok(`{"do":"place","quiet":true,"place":{"tab":"want"}}`)
	if b.profile().Shows.Day.Seen {
		t.Error("Want to watch isn't For you")
	}

	b = setup(t)
	b.loved("1")
	b.day("2026-12-26", "40")
	b.edit(func(p *model.Profile) { p.Shows.Day.Seen = true })
	old := b.profile()
	b.day("2026-12-27", "21")
	b.Store = &stale{Store: b.Store, old: &old} // the click read the profile just before the new day was saved
	if b.ok(`{"do":"place","quiet":true,"place":{"tab":"you"}}`); !b.profile().Shows.Day.Seen {
		t.Error("For you was on the screen, and the day doesn't know")
	}
}

// stale gives an old profile to the first who reads it.
type stale struct {
	Store
	old *model.Profile
}

func (s *stale) Read(who string) (model.Profile, error) {
	if p := s.old; p != nil {
		s.old = nil
		return *p, nil
	}
	return s.Store.Read(who)
}

// On the eighth day the posters of the week go to rest. Others have to stand in the rows the same day.
func TestRowsStayFullWhenPostersRest(t *testing.T) {
	b := setup(t)
	b.pick = func(p model.Profile, side string, k map[string]model.Show, c []model.Show) ([]model.Card, []model.Row) {
		cards, _ := simplePick(p, side, k, c)
		return cards, []model.Row{{Title: "More", Items: cards[:min(len(cards), 8)]}}
	}
	var all []string
	for i := 1; i <= 35; i += 2 { // 36 similar shows
		all = append(all, itoa(i))
	}
	b.loved(all...)
	b.edit(func(p *model.Profile) { p.Shows.Place.Tab = "you" })
	b.work()
	var before []string
	for day := 1; day <= 8; day++ {
		a := b.ok(hello)
		row := ids(a.State.Day.Rows[0].Items)
		if len(row) != 8 {
			t.Errorf("day %d: %d posters", day, len(row))
		}
		if day == 8 && slices.ContainsFunc(row, func(id string) bool { return slices.Contains(before, id) }) {
			t.Errorf("still the same posters: %v", row)
		}
		before = row
		b.pass(24 * time.Hour)
	}
}

func TestGatherLeavesTheProfileAlone(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.shows.keep(b.shows.full["2"])
	b.edit(func(p *model.Profile) {
		p.Watched["2"] = model.Watched{Total: 20, Seen: 9, Binged: true, Last: noon.AddDate(0, 0, -200)}
		p.Entries["3"] = model.Entry{Note: "only a note", From: "page", At: noon}
	})
	p := b.profile()
	if b.gather(p, "show"); !reflect.DeepEqual(p, b.profile()) {
		t.Error("the profile was changed")
	}
}

// A page that waits asks how things are again and again. That must not hand over hundreds of shows in an order that is
// out of date a moment later.
func TestFewShowsAreOnTheirWay(t *testing.T) {
	b := setup(t)
	var all []string
	for i := 1; i <= 35; i += 2 { // with 36 similar shows that nobody has fetched yet
		all = append(all, itoa(i))
	}
	b.loved(all...)
	b.work()
	for range 30 {
		b.ok(look)
		time.Sleep(time.Millisecond)
	}
	if n := b.shows.count(); n > 10 {
		t.Errorf("%d shows are on their way", n)
	}
	b.until("the rest, as they come in", func(answered) bool { b.shows.arrive(); return b.shows.count() >= 36 })
}

func (f *fakeShows) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.warmed) }

// Someone with many answers gets a first day from what little is known, and the offer of new picks once the best
// candidates have their details: not before, not without a click, and only once.
func TestTheOfferComesOnceAndWhenItIsWorthIt(t *testing.T) {
	b := setup(t)
	b.shows.full = map[string]model.Show{}
	var loved []string
	for i := 1; i <= 26; i++ { // with 20 similar shows each: 520 candidates, the lower numbers with the most links
		s := model.Show{TMDB: itoa(i), Name: "Loved " + itoa(i), Similar: []string{}}
		for k := range 20 {
			n := 1000 + i*20 + k
			if k < 6 {
				n = 1000 + (i*6+k)%60 // 60 shows that several loved ones share
			}
			s.Similar = append(s.Similar, itoa(n))
			b.shows.full[itoa(n)] = model.Show{TMDB: itoa(n), Name: "Similar " + itoa(n), Similar: []string{}}
		}
		b.shows.full[s.TMDB] = s
		loved = append(loved, s.TMDB)
	}
	b.loved(loved...)
	b.Pages.pick = func(p model.Profile, side string, k map[string]model.Show, c []model.Show) ([]model.Card, []model.Row) {
		full := slices.DeleteFunc(slices.Clone(c), func(s model.Show) bool { return s.Similar == nil })
		slices.Reverse(full) // so details make a difference
		return simplePick(p, side, k, append(full, slices.DeleteFunc(c, func(s model.Show) bool { return s.Similar != nil })...))
	}
	b.work()
	a := b.until("the first day", func(a answered) bool { return len(a.State.Day.Cards) > 0 && !a.State.Building })
	first := ids(a.State.Day.Cards)
	all := b.candidates(b.profile(), "show")
	if len(all) < 300 {
		t.Fatalf("only %d candidates", len(all))
	}
	for i, id := range all[:60] {
		if n, _ := strconv.Atoi(id); n >= 1060 {
			t.Fatalf("%s at place %d has one link, others have more", id, i)
		}
	}
	come := func(ids []string) {
		b.shows.mu.Lock()
		for _, id := range ids {
			b.shows.keep(b.shows.full[id])
		}
		b.shows.mu.Unlock()
		time.Sleep(40 * time.Millisecond) // several looks
	}
	come(all[300:]) // many, but not the ones that matter
	come(all[:90])
	if a = b.ok(look); a.State.Day.Fresh {
		t.Error("offered although a good part of the best is still missing")
	}
	come(all[90:145])
	a = b.until("the offer", func(a answered) bool { return a.State.Day.Fresh })
	if !slices.Equal(ids(a.State.Day.Cards), first) {
		t.Error("the picks changed without a click")
	}
	b.ok(`{"do":"new-picks"}`)
	b.until("new picks", func(a answered) bool { return !a.State.Building })
	come(all[145:300])
	if a = b.ok(look); a.State.Day.Fresh {
		t.Error("offered a second time")
	}
}

// The program can be started again before the details are there. The offer must still come.
func TestTheOfferSurvivesARestart(t *testing.T) {
	b := setup(t)
	b.loved("1", "2", "3")
	b.day("2026-12-27", "21", "22")
	b.work()
	time.Sleep(40 * time.Millisecond)
	if a := b.ok(look); a.State.Day.Fresh {
		t.Fatal("offered without anything new")
	}
	b.until("the offer", func(a answered) bool { b.shows.arrive(); return a.State.Day.Fresh })

	b = setup(t) // but a day that was made with all details is as good as it gets
	b.loved("1", "2", "3", "21", "22", "23", "24")
	for i := 21; i <= 60; i++ {
		b.shows.keep(b.shows.full[itoa(i)])
	}
	b.day("2026-12-27", "41", "42")
	b.work()
	time.Sleep(60 * time.Millisecond)
	if a := b.ok(look); a.State.Day.Fresh {
		t.Error("offered although everything was known")
	}
}

func TestQuestions(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.shows.keep(b.shows.full["5"])
	b.edit(func(p *model.Profile) {
		for i, id := range []string{"5", "6", "7"} {
			p.Watched[id] = model.Watched{Total: 10, Seen: 10, Last: noon.AddDate(0, 0, -20+i)}
		}
		p.Entries["5"] = model.Entry{Note: "only a note", From: "page", At: noon}
		p.Entries["7"] = model.Entry{Answer: model.Liked, From: "page", At: noon}
	})
	b.work()
	a := b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) > 0 && !a.State.Building })
	kinds := ""
	for _, c := range a.State.Day.Cards {
		kinds += c.TMDB + " " + c.Kind + ", "
	}
	if !strings.Contains(kinds, "6 how, ") || !strings.Contains(kinds, "5 how, ") || strings.Contains(kinds, "7 how") {
		t.Errorf("cards: %s", kinds)
	}
}

// A card asks "You stopped. What happened?" about a show, so the same page can't say that it was hard to stop watching.
func TestAStoppedShowIsNoReason(t *testing.T) {
	b := setup(t)
	for _, id := range []string{"1", "2", "3"} {
		b.shows.keep(b.shows.full[id])
	}
	b.edit(func(p *model.Profile) {
		p.Watched["1"] = model.Watched{Total: 20, Seen: 9, Binged: true, Last: noon.AddDate(0, 0, -200)} // stopped
		p.Watched["2"] = model.Watched{Total: 20, Seen: 9, Binged: true, Last: noon.AddDate(0, 0, -2)}   // still at it
		p.Watched["3"] = model.Watched{Total: 20, Seen: 20, Binged: true, Last: noon.AddDate(0, 0, -200)}
	})
	binged := map[string]bool{}
	b.pick = func(p model.Profile, side string, k map[string]model.Show, c []model.Show) ([]model.Card, []model.Row) {
		for id, w := range p.Watched {
			binged[id] = w.Binged
		}
		return nil, nil
	}
	g := b.gather(b.profile(), "show")
	if len(g.questions) != 2 || binged["1"] || !binged["2"] || !binged["3"] {
		t.Errorf("questions %v, binged %v", g.questions, binged)
	}
	if !b.profile().Watched["1"].Binged {
		t.Error("the profile itself was changed")
	}
}

// "Counts for your picks" may only be said when it does: a show without a rating weighs nothing, and so does its note.
func TestANoteThatCountsForNothing(t *testing.T) {
	b := setup(t)
	b.Pages.note = engine.ReadNote
	for _, id := range []string{"1", "2", "3"} {
		s := b.shows.full[id]
		s.Keywords = []string{"spy"}
		b.shows.full[id] = s
		b.shows.keep(s)
	}
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Watched["2"] = model.Watched{Total: 24, Seen: 5}
		p.Entries["3"] = model.Entry{Answer: model.Still, From: "page", At: noon}
	})
	for id, want := range map[string]int{"1": 1, "2": 0, "3": 0} {
		a := b.ok(`{"do":"note","id":"` + id + `","text":"a great spy story"}`)
		if len(a.Understood) != want || len(a.State.Answers[id].Understood) != want || a.State.Answers[id].Note == "" {
			t.Errorf("show %s: understood %v, %+v", id, a.Understood, a.State.Answers[id])
		}
	}
}

func TestSearch(t *testing.T) {
	b := setup(t)
	b.loved("1")
	a := b.ok(`{"do":"search","words":" nothing like it "}`)
	if len(a.Found) != 0 || a.Found == nil {
		t.Errorf("%v", a.Found)
	}
	a = b.ok(`{"do":"search","words":"Show 4"}`)
	want := []string{"40", "41", "42", "43", "44", "45", "46", "47", "48", "49"}
	a2 := b.ok(`{"do":"answer","id":"44","answer":"want"}`)
	for _, id := range want {
		if !slices.Contains(a.Found, id) || a.State.Shows[id].Name == "" || a2.State.Shows[id].Name == "" {
			t.Errorf("%s is missing: %v", id, a.Found)
		}
	}
	b.shows.block = make(chan struct{})
	b.patience = 20 * time.Millisecond
	if a := b.do(`{"do":"search","words":"Show"}`); a.OK || a.Say == "" {
		t.Error("no answer from HolyArrs, but found something")
	}
}

func TestOrderOfTheLists(t *testing.T) {
	b := setup(t)
	for id, s := range b.shows.full {
		b.shows.kept[id] = s
	}
	at := func(a model.Answer, h int) model.Entry {
		return model.Entry{Answer: a, At: noon.Add(time.Duration(h) * time.Hour), From: "page"}
	}
	entries := map[string]model.Entry{
		"1": at(model.Want, 1), "2": at(model.Want, 2), "3": at(model.Want, 0), "4": at(model.Want, 9), "5": at(model.NotForMe, 0), "6": at(model.Disliked, 0),
		"7": at(model.Dropped, 0), "8": at(model.Loved, 0), "9": at(model.Liked, 0), "10": at(model.Still, 0), "11": at("", 0)}
	watched := map[string]model.Watched{"4": {Total: 10, Seen: 9}, "10": {Total: 10, Seen: 4}, "12": {Total: 9, Seen: 9}, "13": {Total: 9}, "8": {Total: 3, Seen: 3}, "11": {Total: 9, Seen: 2}}
	b.edit(func(p *model.Profile) { p.Entries, p.Watched = entries, watched })
	b.shows.owned = map[string]bool{"3": true}
	b.work()
	a := b.until("the library", func(a answered) bool { return a.State.Shows["3"].Library })
	if want := []string{"3", "2", "1"}; !slices.Equal(a.State.Want, want) {
		t.Errorf("want %v, not %v", a.State.Want, want)
	}
	if mine := []string{"4", "10", "11", "12", "8", "9", "6", "7", "5"}; !slices.Equal(a.State.Mine, mine) {
		t.Errorf("mine %v, not %v", a.State.Mine, mine)
	}
}

// The state has exactly the fields of the example everyone builds against, with the same kinds of values.
func TestStateLooksLikeTheExample(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/state.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	_ = json.Unmarshal(raw, &want)
	b := setup(t)
	b.loved("1")
	b.work()
	b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) == 2 })
	a := b.ok(`{"do":"answer","id":"1","answer":"loved"}`)
	body := a.raw[strings.Index(a.raw, ",")+1 : len(a.raw)-2]
	var r struct{ State json.RawMessage }
	_ = json.Unmarshal([]byte(body), &r)
	_ = json.Unmarshal(r.State, &got)
	same := func(where string, w, g any) {
		wm, ok := w.(map[string]any)
		if !ok {
			if w != nil && reflect.TypeOf(w) != reflect.TypeOf(g) {
				t.Errorf("%s is %T, not %T", where, g, w)
			}
			return
		}
		gm, _ := g.(map[string]any)
		for k, v := range wm {
			if x, there := gm[k]; !there {
				t.Errorf("%s has no %s", where, k)
			} else if _, deeper := v.(map[string]any); !deeper && v != nil && reflect.TypeOf(v) != reflect.TypeOf(x) {
				t.Errorf("%s.%s is %T, not %T", where, k, x, v)
			}
		}
		for k := range gm {
			if _, there := wm[k]; !there {
				t.Errorf("%s has %s, the example hasn't", where, k)
			}
		}
	}
	first := func(v any) any {
		switch v := v.(type) {
		case []any:
			return v[0]
		case map[string]any:
			for _, x := range v {
				return x
			}
		}
		return nil
	}
	same("state", want, got)
	for _, k := range []string{"day", "place", "plex"} {
		same(k, want[k], got[k])
	}
	for _, k := range []string{"shows", "answers"} {
		same(k, first(want[k]), first(got[k]))
	}
	for _, k := range []string{"cards", "rows"} {
		same(k, first(want["day"].(map[string]any)[k]), first(got["day"].(map[string]any)[k]))
	}
}

func TestEverythingUsedIsInShows(t *testing.T) {
	b := setup(t)
	b.edit(func(p *model.Profile) {
		p.Shows.Day = model.Day{Date: "2026-12-27", Cards: []model.Card{{TMDB: "101", Kind: "pick", Because: []string{"102"}}}, Rows: []model.Row{{Items: []model.Card{{TMDB: "103", Because: []string{"104"}}}}, {}}, Skipped: map[string]bool{"105": true}}
		p.Entries["106"] = model.Entry{Answer: model.Want}
		p.Requested["107"] = "season 1"
		p.Shows.Place.Open = "108"
	})
	b.patience = 0 // nobody will bring the names
	a := b.ok(hello)
	for _, id := range []string{"101", "102", "103", "104", "105", "106", "107", "108"} {
		if a.State.Shows[id].ID != id {
			t.Errorf("%s is missing", id)
		}
	}
	if strings.Contains(a.raw, ":null") && strings.Count(a.raw, ":null") != 1 { // only import may be nothing
		t.Errorf("a list is null: %s", a.raw)
	}
}

func TestRecoveredProfileIsMentioned(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.loved("2")
	file := filepath.Join(b.dir, "profiles", "owner.json")
	raw, _ := os.ReadFile(file)
	if err := os.WriteFile(file, raw[:len(raw)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	b.start()
	first := click("n-1", hello)
	for range 2 { // the first answer may have been lost on the way
		if a := b.read("n-1", string(b.Serve(t.Context(), first).Body)); a.State.Notice != "app.recovered" || len(a.State.Answers) != 1 {
			t.Errorf("notice %q, %d answers", a.State.Notice, len(a.State.Answers))
		}
	}
	if n := b.ok(hello).State.Notice; n != "" || b.profile().Notice != "" {
		t.Errorf("%q is shown twice", n)
	}
}

func TestPlaceAndTheRest(t *testing.T) {
	b := setup(t)
	b.loved("1", "2")
	b.day("2026-12-27", "21", "22", "23")
	a := b.ok(`{"do":"place","quiet":true,"place":{"tab":"mine","filter":"loved","words":"a","open":"1","scroll":120,"rails":[4,0],"focus":"#mine [data-f=\"loved\"]"}}`)
	if strings.Contains(a.raw, "state") {
		t.Error("a quiet action got the state")
	}
	a = b.ok(`{"do":"requested","id":"21","what":"season 1"}`)
	if p := a.State.Place; p.Tab != "mine" || p.Scroll != 120 || p.Focus != `#mine [data-f="loved"]` || !slices.Equal(p.Rails, []int{4, 0}) || a.State.Requested["21"] != "season 1" {
		t.Errorf("%+v %v", p, a.State.Requested)
	}
	if a = b.ok(`{"do":"skip","id":"21"}`); !slices.Equal(a.State.Day.Skipped, []string{"21"}) || a.State.Day.Cur != 1 {
		t.Errorf("%+v", a.State.Day)
	}
	if a = b.ok(`{"do":"go","n":2}`); a.State.Day.Cur != 2 {
		t.Errorf("%+v", a.State.Day)
	}
	if a = b.ok(`{"do":"note","id":"1","text":"a great spy story"}`); !slices.Equal(a.Understood, []string{"spy"}) || !slices.Equal(a.State.Answers["1"].Understood, []string{"spy"}) || a.State.Answers["1"].Answer != "loved" {
		t.Errorf("%v %+v", a.Understood, a.State.Answers["1"])
	}
	if a = b.ok(`{"do":"clear","id":"1"}`); a.State.Answers["1"].Answer != "" || !a.State.Undo || a.State.Shows["1"].Name == "" {
		t.Errorf("%+v", a.State.Answers)
	}
	if a = b.ok(`{"do":"undo"}`); a.State.Answers["1"].Answer != "loved" || a.State.Undo {
		t.Errorf("%+v", a.State.Answers)
	}
	b.ok(`{"do":"undo"}`) // a second click finds nothing to undo
}

// Two tabs: the message in one names a show, and meanwhile something else was saved in the other.
func TestUndoOnlyWhatTheMessageNames(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.ok(`{"do":"answer","id":"21","answer":"want"}`)
	b.ok(`{"do":"answer","id":"22","answer":"not_for_me"}`)
	if a := b.do(`{"do":"undo","id":"21"}`); a.OK || a.Say != "line.undo_late" {
		t.Errorf("undone, or not said why: %q", a.Say)
	}
	if p := b.profile(); p.Entries["21"].Answer != model.Want || p.Entries["22"].Answer != model.NotForMe {
		t.Errorf("%+v", p.Entries)
	}
	if a := b.ok(`{"do":"undo","id":"22"}`); a.State.Answers["22"].Answer != "" || a.State.Answers["21"].Answer != model.Want {
		t.Errorf("%+v", a.State.Answers)
	}
	if b.do(`{"do":"undo","id":"22"}`).OK {
		t.Error("undone twice")
	}
	b.ok(`{"do":"undo"}`) // without a show it is about whatever was last
}

// The message with Undo comes back when the page opens itself anew, and only then.
func TestTheMessageSurvivesOnlyARenewal(t *testing.T) {
	const place = `{"do":"place","quiet":true,"again":true,"place":{"tab":"you","said":"Show 21 is on your list","about":"21"}}`
	b := setup(t)
	b.loved("1")
	b.ok(place)
	if p := b.ok(hello).State.Place; p.Said != "Show 21 is on your list" || p.About != "21" {
		t.Errorf("after a renewal: %+v", p)
	}
	b.ok(place)
	b.pass(2 * time.Minute)
	if p := b.ok(hello).State.Place; p.Said != "" || p.About != "" || p.Tab != "you" {
		t.Errorf("on a visit: %+v", p)
	}
}

func TestAClockThatWasAhead(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.day("2028-01-31", "40")
	b.work()
	if a := b.ok(hello); a.State.Building || len(a.State.Day.Cards) != 2 || b.profile().Shows.Day.Date != "2026-12-27" {
		t.Errorf("the day is still dated %s", b.profile().Shows.Day.Date)
	}
	b = setup(t) // but one or two days ahead is only a journey west
	b.loved("1")
	b.day("2026-12-28", "40")
	b.work()
	if a := b.ok(hello); len(a.State.Day.Cards) != 1 {
		t.Error("flying west made a new day")
	}
}

// HolyArrs can answer 404 for a show, for ever. Its answer must stay in the lists, where it can be changed.
// The page says "Rate a few more shows", so doing that has to help at once, also when the empty day is today's.
func TestARatingFillsAnEmptyDay(t *testing.T) {
	b := setup(t)
	b.loved("60") // no similar shows
	b.day("2026-12-27")
	b.shows.keep(b.shows.full["1"])
	b.work()
	if a := b.ok(hello); len(a.State.Day.Cards) != 0 {
		t.Fatal("the day isn't empty")
	}
	b.ok(`{"do":"answer","id":"1","answer":"loved"}`)
	b.until("picks", func(a answered) bool { return len(a.State.Day.Cards) == 2 })
}

// The card asks "How was it?", and meanwhile the answer comes from Plex. The queue goes on, without touching anything else.
func TestAnAnswerFromPlexMovesTheQueueOn(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Shows.Day = model.Day{Date: "2026-12-27", Cards: []model.Card{{TMDB: "5", Kind: "how"}, {TMDB: "6", Kind: "how"}, {TMDB: "21", Kind: "pick"}}, Skipped: map[string]bool{}}
		p.Watched["5"], p.Watched["6"] = model.Watched{Total: 10, Seen: 10}, model.Watched{Total: 10, Seen: 10}
		p.Plex = model.Plex{ClientID: "x", Token: "account"}
	})
	b.ok(`{"do":"answer","id":"1","answer":"liked"}`) // what Undo is for
	rate := func(ids ...string) {
		b.plex.apply = func(p *model.Profile) {
			for _, id := range ids {
				p.Entries[id] = model.Entry{Answer: model.Loved, From: "plex", At: noon}
			}
		}
		b.readPlex(t.Context(), store.Owner)
	}
	if rate("6"); b.profile().Shows.Day.Cur != 0 {
		t.Error("the queue moved although another card was answered")
	}
	rate("5")
	if p := b.profile(); p.Shows.Day.Cur != 2 || len(p.Shows.Day.Skipped) != 0 || len(p.Rests) != 0 || p.Undo == nil || p.Undo.TMDB != "1" {
		t.Errorf("cur %d, skipped %v, rests %v, undo %+v", p.Shows.Day.Cur, p.Shows.Day.Skipped, p.Rests, p.Undo)
	}
	b.ok(`{"do":"go","n":0}`) // the person looks at the answered card again
	if rate("5"); b.profile().Shows.Day.Cur != 0 {
		t.Error("the card was taken away while the person looked at it")
	}

	b.ok(`{"do":"go","n":2}`) // and the same for earlier ratings
	b.setWaiting(&importer.Waiting{Items: []importer.Item{{ID: "21", Name: "Show 21", Answer: model.Liked}}})
	if a := b.ok(`{"do":"import-add"}`); a.State.Day.Cur != 3 {
		t.Errorf("cur %d after the earlier ratings", a.State.Day.Cur)
	}
}

// Another Plex account, or a movie marked as not watched: then a card asks about something the person never saw. It keeps its
// place, because its small picture is on the screen, and the queue passes over it as over an answered one.
func TestPlexTakesBackWhatACardAsksAbout(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.details("m21", "m22", "m23", "m5", "m6")
	b.patience = 0
	watched := func(p *model.Profile, ids ...string) {
		clear(p.Watched)
		for _, id := range ids {
			p.Watched[id] = model.Watched{Total: 1, Seen: 1, Last: noon.AddDate(0, 0, -3)}
		}
	}
	b.edit(func(p *model.Profile) {
		watched(p, "m5", "m6")
		p.Movies.Met = true
		p.Movies.Day = model.Day{Date: "2026-12-27", Skipped: map[string]bool{}, Cards: []model.Card{{TMDB: "m5", Kind: "how"}, {TMDB: "m21", Kind: "pick"}, {TMDB: "m6", Kind: "how"}, {TMDB: "m22", Kind: "pick"}}}
		p.Plex = model.Plex{ClientID: "x", Token: "account"}
	})
	b.ok(`{"do":"answer","id":"1","answer":"liked"}`) // what Undo is for
	reads := func(ids ...string) model.Profile {
		b.plex.apply = func(p *model.Profile) { watched(p, ids...) }
		b.readPlex(t.Context(), store.Owner)
		return b.profile()
	}
	all := []string{"m5", "m21", "m6", "m22"}
	is := func(when string, p model.Profile, cur int) {
		t.Helper()
		if d := p.Movies.Day; d.Cur != cur || !slices.Equal(ids(d.Cards), all) || len(d.Skipped) != 0 || len(p.Rests) != 0 || p.Undo == nil || p.Undo.TMDB != "1" {
			t.Errorf("%s: card %d of %v, skipped %v, rests %v, undo %+v", when, d.Cur, ids(d.Cards), d.Skipped, p.Rests, p.Undo)
		}
	}
	is("a later one was taken back", reads("m5"), 0)
	is("the one that is up was taken back", reads(), 1)
	if a := b.ok(onMovies(`{"do":"skip","id":"m21"}`)); a.State.Day.Cur != 3 {
		t.Errorf("after the pick comes card %d", a.State.Day.Cur)
	}
	a := b.ok(onMovies(`{"do":"go","n":2}`)) // they press its small picture themselves
	if c := a.State.Day.Cards[2]; a.State.Day.Cur != 2 || c.TMDB != "m6" || c.Kind != "pick" || !slices.Equal(ids(a.State.Day.Cards), all) {
		t.Errorf("card %d, %+v", a.State.Day.Cur, c)
	}
	reads("m6")
	if c := b.ok(onMovies(look)).State.Day.Cards[2]; c.Kind != "how" {
		t.Errorf("watched after all, and nobody asks: %+v", c)
	}
}

func TestAShowNobodyKnowsStaysInTheLists(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.edit(func(p *model.Profile) {
		p.Entries["888"] = model.Entry{Answer: model.Liked, From: "import", At: noon}
		p.Entries["889"] = model.Entry{Answer: model.Want, From: "page", At: noon}
	})
	b.patience = 0
	a := b.ok(hello)
	// The page has a text for a show without a name.
	if x, there := a.State.Shows["889"]; !slices.Contains(a.State.Mine, "888") || a.State.Shows["888"].ID != "888" || !there || x.Name != "" {
		t.Errorf("mine %v, %+v", a.State.Mine, a.State.Shows["888"])
	}
}

// fullDisk can still be read.
type fullDisk struct{ Store }

func (fullDisk) Change(string, string, func(*model.Profile) error) (model.Profile, error) {
	return model.New(), errors.New("no space left on device")
}

func TestThePageOpensWithAFullDisk(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.day("2026-12-27", "21")
	b.edit(func(p *model.Profile) { p.Notice = "app.recovered" })
	b.Store = fullDisk{b.Store}
	if a := b.ok(`{"do":"state","zone":"Europe/Warsaw"}`); a.State.Notice != "app.recovered" || len(a.State.Day.Cards) != 1 {
		t.Errorf("notice %q, %d cards", a.State.Notice, len(a.State.Day.Cards))
	}
	if b.do(`{"do":"answer","id":"21","answer":"want"}`).OK {
		t.Error("an answer that wasn't saved is called saved")
	}
}

func TestTroubleOnDisk(t *testing.T) {
	b := setup(t)
	b.loved("1")
	file := filepath.Join(b.dir, "profiles", "owner.json")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o700); err != nil { // there, but nobody can read it
		t.Fatal(err)
	}
	b.start()
	if a := b.do(hello); a.OK || a.Say == "" {
		t.Error("said yes without a profile")
	}
}

func itoa(i int) string { raw, _ := json.Marshal(i); return string(raw) }
