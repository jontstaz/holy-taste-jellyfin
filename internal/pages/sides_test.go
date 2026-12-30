package pages

import (
	"context"
	"log"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"taste/internal/holyarrs"
	"taste/internal/hook"
	"taste/internal/importer"
	"taste/internal/lang"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// films makes one of the owner's titles on each side loved, with a day of today on both.
func films(t *testing.T) *bench {
	b := setup(t)
	b.loved("1", "m1")
	for _, side := range model.Sides { // so that no page waits for names
		for i := 21; i <= 25; i++ {
			b.shows.keep(b.shows.full[model.ID(side, itoa(i))])
		}
	}
	b.edit(func(p *model.Profile) {
		for _, side := range model.Sides {
			card := func(n string) model.Card { return model.Card{TMDB: model.ID(side, n), Kind: "pick"} }
			p.On(side).Day = model.Day{Date: "2026-12-27", Cards: []model.Card{card("21"), card("22"), card("23")}, Rows: []model.Row{{Key: "rows.binge", Items: []model.Card{card("24"), card("25")}}}, Skipped: map[string]bool{}}
		}
	})
	return b
}

func theirs(who, action string) string      { return as(who, "show", action) }
func onMovies(action string) string         { return as(store.Owner, "movie", action) }
func keysOf[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func TestTwoPeopleKeepTheirOwn(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.plex.token = "SECRET-1"
	b.setWaiting(&importer.Waiting{Items: []importer.Item{{ID: "7", Name: "Show 07", Answer: model.Liked}}})
	for _, id := range []string{"2", "3", "4", "5"} {
		b.shows.keep(b.shows.full[id])
	}
	b.ok(`{"do":"answer","id":"2","answer":"want"}`)
	b.ok(`{"do":"note","id":"1","text":"a spy"}`)
	b.ok(`{"do":"language","language":"pl"}`)
	b.ok(`{"do":"place","place":{"tab":"mine","words":"mine alone"}}`)
	b.ok(theirs("p2", hello))
	b.ok(theirs("p2", `{"do":"answer","id":"2","answer":"not_for_me"}`))
	b.ok(theirs("p2", `{"do":"answer","id":"3","answer":"want"}`))
	b.ok(theirs("p2", `{"do":"note","id":"3","text":"their note"}`))
	b.ok(theirs("p2", `{"do":"requested","id":"4","what":"all"}`))
	b.ok(theirs("p2", `{"do":"search","words":"Show 05"}`))
	code := b.ok(theirs("p2", `{"do":"plex-start"}`))

	a := b.ok(look)
	if a.State.Who != "owner" || !a.State.Owner || a.State.Import == nil {
		t.Errorf("%q, owner %v, import %v", a.State.Who, a.State.Owner, a.State.Import)
	}
	if !slices.Equal(keysOf(a.State.Answers), []string{"1", "2"}) || !slices.Equal(a.State.Want, []string{"2"}) || a.State.Answers["1"].Note != "a spy" || len(a.State.Requested) != 0 || a.State.Plex.Code != "" || a.State.Place.Words != "mine alone" {
		t.Errorf("the owner's: %+v, want %v, requested %v, code %q", a.State.Answers, a.State.Want, a.State.Requested, a.State.Plex.Code)
	}
	for _, id := range []string{"3", "4", "5"} {
		if _, there := a.State.Shows[id]; there {
			t.Errorf("the owner got %s of someone else", id)
		}
	}
	two := b.ok(theirs("p2", look))
	if two.State.Who != "p2" || two.State.Owner || two.State.Import != nil {
		t.Errorf("%q, owner %v, import %v", two.State.Who, two.State.Owner, two.State.Import)
	}
	if !slices.Equal(keysOf(two.State.Answers), []string{"2", "3"}) || !slices.Equal(two.State.Want, []string{"3"}) || two.State.Answers["2"].Answer != "not_for_me" || two.State.Requested["4"] != "all" || code.State.Plex.Code == "" || two.State.Plex.Code == "" || two.State.Place.Words != "" {
		t.Errorf("theirs: %+v, want %v, requested %v, code %q", two.State.Answers, two.State.Want, two.State.Requested, two.State.Plex.Code)
	}

	// The code is typed: it signs in the one who asked for it.
	if a := b.ok(theirs("p2", `{"do":"plex-check"}`)); !a.State.Plex.Connected {
		t.Error("not connected")
	}
	if b.ok(look).State.Plex.Connected || b.profile().Plex.Token != "" || b.profileOf("p2").Plex.Token == "" {
		t.Error("the owner was signed in with another one's code")
	}
	if p := b.profileOf("p2"); p.Language != "" || b.profile().Language != "pl" {
		t.Errorf("language %q", p.Language)
	}
	if a := b.do(theirs("p2", `{"do":"import-add"}`)); a.OK {
		t.Error("someone else added the owner's earlier ratings")
	}
	if a := b.do(theirs("p2", `{"do":"undo","id":"1"}`)); a.OK {
		t.Error("undid something of the owner")
	}
	b.ok(theirs("p2", `{"do":"plex-disconnect"}`))
	if p := b.profile(); len(p.Entries) != 2 {
		t.Errorf("%v", p.Entries)
	}
}

func TestSidesHaveTheirOwnDay(t *testing.T) {
	b := films(t)
	b.work()
	b.until("quiet", func(a answered) bool { return !a.State.Building })
	was := b.profile().Shows.Day
	for _, action := range []string{`{"do":"go","n":1}`, `{"do":"skip","id":"m22"}`, `{"do":"undo","id":"m22"}`, `{"do":"skip","id":"m22"}`, `{"do":"new-picks"}`} {
		a := b.ok(onMovies(action))
		if a.State.Side != "movie" || a.State.Mine[0] != "m1" || len(a.State.Mine) != 1 {
			t.Fatalf("%s: side %q, mine %v", action, a.State.Side, a.State.Mine)
		}
		if now := b.profile().Shows.Day; !reflect.DeepEqual(now, was) {
			t.Errorf("%s changed the day of shows: %+v", action, now)
		}
	}
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(3 * time.Millisecond) {
		if a := b.ok(onMovies(look)); !a.State.Building {
			if len(a.State.Day.Cards) != 2 || a.State.Day.Cur != 0 { // m21 and m22 are similar to m1
				t.Errorf("%+v", a.State.Day)
			}
			break
		} else if time.Now().After(end) {
			t.Fatal("no new picks")
		}
	}
	if now := b.profile().Shows.Day; !reflect.DeepEqual(now, was) {
		t.Errorf("new picks for movies changed the day of shows: %+v", now)
	}
	movies := b.profile().Movies.Day
	b.ok(`{"do":"go","n":2}`)
	b.ok(`{"do":"skip","id":"23"}`)
	if b.ok(`{"do":"new-picks"}`); !reflect.DeepEqual(b.profile().Movies.Day, movies) {
		t.Error("the day of movies changed")
	}
}

func TestSwitchingStartsThatSidesDay(t *testing.T) {
	b := films(t)
	b.work()
	b.ok(hello)
	b.ok(onMovies(hello))
	b.pass(14 * time.Hour) // past midnight
	// The page opens itself anew on shows, and right after that the person goes to movies.
	b.ok(`{"do":"place","again":true,"quiet":true,"place":{"tab":"you"}}`)
	b.ok(hello)
	a := b.ok(onMovies(hello))
	if p := b.profile(); p.Movies.Day.Date != "2026-12-28" || p.Shows.Day.Date != "2026-12-27" || a.State.Day.Date != "2026-12-28" {
		t.Errorf("movies %s, shows %s", p.Movies.Day.Date, p.Shows.Day.Date)
	}
	if b.profile().Side != "movie" {
		t.Error("the side isn't remembered")
	}
}

// The first thing a page asks is without a side: it gets the one looked at last.
func TestTheSideLookedAtLast(t *testing.T) {
	b := films(t)
	first := strings.Replace(as("owner", "", hello), `"side":"",`, "", 1)
	if a := b.ok(first); a.State.Side != "show" || !slices.Equal(a.State.Sides, []string{"show", "movie"}) {
		t.Errorf("side %q of %v", a.State.Side, a.State.Sides)
	}
	b.ok(onMovies(`{"do":"place","quiet":true,"place":{"tab":"want"}}`))
	b.ok(`{"do":"state","zone":"Europe/Warsaw"}`) // another tab only looks how things are
	if a := b.ok(first); a.State.Side != "movie" || a.State.Place.Tab != "want" {
		t.Errorf("side %q, tab %q", a.State.Side, a.State.Place.Tab)
	}
	b.Pages.mu.Lock()
	b.kinds = []string{"show"} // Movies was switched off
	b.Pages.mu.Unlock()
	if a := b.ok(first); a.State.Side != "show" {
		t.Errorf("side %q", a.State.Side)
	}
}

func TestUndoFindsItsSide(t *testing.T) {
	b := films(t)
	b.edit(func(p *model.Profile) { p.Movies.Day.Date = "2026-12-26" })
	b.work()
	b.ok(`{"do":"answer","id":"21","answer":"loved"}`)
	if a := b.ok(onMovies(hello)); a.State.Day.Date != "2026-12-27" || a.State.Side != "movie" || !a.State.Undo {
		t.Fatalf("%+v", a.State.Day)
	}
	movies := b.profile().Movies.Day
	b.ok(onMovies(`{"do":"undo","id":"21"}`))
	p := b.profile()
	if _, there := p.Entries["21"]; there || p.Shows.Day.Cur != 0 || !reflect.DeepEqual(p.Movies.Day, movies) {
		t.Errorf("answers %v, card %d", p.Entries, p.Shows.Day.Cur)
	}
}

func TestReasonsFromTheOtherSide(t *testing.T) {
	b := films(t)
	b.shows.full["m603"] = model.Show{TMDB: "m603", Kind: "movie", Name: "A film", Minutes: 136, Similar: []string{}}
	b.shows.keep(b.shows.full["m603"])
	b.edit(func(p *model.Profile) {
		p.Shows.Day.Cards[0].Why, p.Shows.Day.Cards[0].Because = "loved", []string{"m603", "1"}
		p.Entries["m603"] = model.Entry{Answer: model.Loved, At: noon, From: "page", Note: "a spy"}
		p.Entries["m30"] = model.Entry{Answer: model.Want, At: noon, From: "page"}
		p.Watched["m31"] = model.Watched{Total: 1, Seen: 1}
		p.Requested["m603"], p.Requested["m30"], p.Requested["30"] = "all", "all", "1,2"
	})
	a := b.ok(look)
	if s := a.State.Shows["m603"]; s.Name != "A film" || s.Kind != "movie" || s.Minutes != 136 || a.State.Answers["m603"].Answer != "loved" || a.State.Answers["m603"].Note != "a spy" {
		t.Errorf("%+v, %+v", s, a.State.Answers["m603"])
	}
	if !slices.Equal(a.State.Mine, []string{"1"}) || len(a.State.Want) != 0 || !slices.Equal(keysOf(a.State.Requested), []string{"30"}) {
		t.Errorf("mine %v, want %v, requested %v", a.State.Mine, a.State.Want, a.State.Requested)
	}
	for _, id := range []string{"m1", "m30", "m31", "m21", "m24"} { // nothing names these
		if _, there := a.State.Shows[id]; there {
			t.Errorf("%s is in the state of shows", id)
		}
	}
	if len(a.State.Answers) != 2 {
		t.Errorf("%v", a.State.Answers)
	}
	m := b.ok(onMovies(look))
	if !slices.Equal(m.State.Mine, []string{"m31", "m603", "m1"}) || !slices.Equal(m.State.Want, []string{"m30"}) || !slices.Equal(keysOf(m.State.Requested), []string{"m30", "m603"}) || m.State.Shows["1"].ID != "" {
		t.Errorf("mine %v, want %v, requested %v", m.State.Mine, m.State.Want, m.State.Requested)
	}
}

func TestSameNumberTwoTitles(t *testing.T) {
	b := setup(t)
	b.shows.full["1396"] = model.Show{TMDB: "1396", Kind: "show", Name: "A show", Similar: []string{}}
	b.shows.full["m1396"] = model.Show{TMDB: "m1396", Kind: "movie", Name: "A film", Similar: []string{}}
	b.shows.keep(b.shows.full["1396"])
	b.shows.keep(b.shows.full["m1396"])
	b.ok(`{"do":"answer","id":"1396","answer":"loved"}`)
	b.ok(onMovies(`{"do":"answer","id":"m1396","answer":"not_for_me"}`))
	if p := b.profile(); len(p.Entries) != 2 || p.Entries["1396"].Answer != model.Loved || p.Entries["m1396"].Answer != model.NotForMe {
		t.Errorf("%+v", p.Entries)
	}
	b.edit(func(p *model.Profile) { p.Shows.Day.Cards = []model.Card{{TMDB: "1396", Because: []string{"m1396"}}} })
	a := b.ok(look)
	if a.State.Shows["1396"].Name != "A show" || a.State.Shows["m1396"].Name != "A film" || a.State.Answers["1396"].Answer != "loved" || a.State.Answers["m1396"].Answer != "not_for_me" || !slices.Equal(a.State.Mine, []string{"1396"}) {
		t.Errorf("%+v\n%+v\n%v", a.State.Shows, a.State.Answers, a.State.Mine)
	}
}

// HolyArrs doesn't say who is looking, or the click is for no side.
func TestWithoutANameNothingHappens(t *testing.T) {
	b := films(t)
	files := func() map[string]string {
		all := map[string]string{}
		l, _ := filepath.Glob(filepath.Join(b.dir, "profiles", "*"))
		for _, f := range l {
			text, _ := os.ReadFile(f)
			all[f] = string(text)
		}
		return all
	}
	before := files()
	n := 0
	refused := func(viewer hook.Viewer, action string) {
		n++
		op := "old-" + itoa(n)
		a := b.read(op, string(b.Serve(t.Context(), raw(op, action), viewer).Body))
		if a.OK || a.Say != "app.trouble" || strings.Contains(a.raw, "state") {
			t.Errorf("%+v, %s: %.200s", viewer, action, a.raw)
		}
	}
	for _, action := range []string{`{"do":"answer","id":"21","answer":"loved"}`, `{"do":"skip","id":"21"}`, `{"do":"new-picks"}`, `{"do":"plex-disconnect"}`, hello, `{"do":"place","quiet":true,"place":{"tab":"want"}}`} {
		for _, viewer := range []hook.Viewer{{}, {Owner: true}, {ID: -2}} {
			refused(viewer, as("owner", "show", action)) // whatever the page says itself
		}
		refused(hook.Viewer{ID: 1, Owner: true}, as("owner", "both", action))
	}
	if !reflect.DeepEqual(files(), before) {
		t.Error("a file was changed or made")
	}
}

func TestOnlyTheRecentAreActive(t *testing.T) {
	b := setup(t)
	if l := b.active(); !slices.Equal(l, []string{"owner"}) {
		t.Errorf("before anyone came: %v", l) // so that the lists for the first visit are there early
	}
	for who, days := range map[string]int{"owner": 13, "p2": 15, "p12": 1} {
		b.editOf(who, func(p *model.Profile) { p.Opened = noon.AddDate(0, 0, -days) })
	}
	if l := b.active(); !slices.Equal(l, []string{"p12", "owner"}) {
		t.Errorf("%v", l)
	}
	b.ok(theirs("p2", look))
	if l := b.active(); !slices.Equal(l, []string{"p12", "owner"}) {
		t.Errorf("only looking counted as a visit: %v", l)
	}
	b.ok(theirs("p2", hello))
	if l := b.active(); !slices.Equal(l, []string{"p2", "p12", "owner"}) {
		t.Errorf("%v", l)
	}
	b.pass(time.Hour) // written at most once a day
	if b.ok(theirs("p2", hello)); !b.profileOf("p2").Opened.Equal(noon) {
		t.Error("written twice in a day")
	}
	b.editOf("p3", func(p *model.Profile) {}) // someone who never opened the page
	if l := b.active(); !slices.Equal(l, []string{"p2", "p12", "owner", "p3"}) {
		t.Errorf("%v", l)
	}
}

func TestOneBadFileHarmsNobodyElse(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.editOf("p2", func(p *model.Profile) { p.Entries["2"] = model.Entry{Answer: model.Loved, At: noon} })
	file := filepath.Join(b.dir, "profiles", "p2.json")
	if err := os.Rename(file, file+".away"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o700); err != nil { // can't be read, also not by root
		t.Fatal(err)
	}
	var said strings.Builder
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	b.start()
	stop := b.workUntil()
	a := b.until("the owner's day", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.Building })
	if !slices.Equal(ids(a.State.Day.Cards), []string{"21", "22"}) {
		t.Errorf("%v", ids(a.State.Day.Cards))
	}
	if a := b.do(theirs("p2", hello)); a.OK || a.Say != "app.trouble" {
		t.Errorf("%.200s", a.raw)
	}
	b.until("something is fetched for the owner", func(answered) bool { // a moment after the day is there
		b.shows.mu.Lock()
		defer b.shows.mu.Unlock()
		return slices.Contains(b.shows.warmed, "21")
	})
	stop()
	if n := strings.Count(said.String(), "nothing is done for this person"); n != 1 {
		t.Errorf("said %d times:\n%s", n, said.String())
	}
}

// What Plex says about both sides at once moves both queues on, and one person's reading isn't another's.
func TestPlexAnswersOnBothSides(t *testing.T) {
	b := films(t)
	b.editOf("p2", func(p *model.Profile) { p.Plex.Token = "SECRET-2" })
	b.edit(func(p *model.Profile) { p.Plex.Token = "SECRET-1" })
	b.plex.apply = func(p *model.Profile) {
		p.Entries["21"], p.Entries["m21"] = model.Entry{Answer: model.Liked, From: "plex"}, model.Entry{Answer: model.Liked, From: "plex"}
	}
	b.plex.shows = []plex.Show{{TMDB: "m40", Name: "A film", Total: 1}}
	b.readPlex(t.Context(), "p2")
	if p := b.profile(); p.Shows.Day.Cur != 0 || p.Movies.Day.Cur != 0 || len(p.Watched) != 0 {
		t.Errorf("the owner has what someone else's Plex said: %+v", p.Watched)
	}
	b.readPlex(t.Context(), store.Owner)
	if p := b.profile(); p.Shows.Day.Cur != 1 || p.Movies.Day.Cur != 1 || !p.Shows.Day.Fresh || !p.Movies.Day.Fresh {
		t.Errorf("shows %+v\nmovies %+v", p.Shows.Day, p.Movies.Day)
	}
}

// The library is one list with both kinds in it.
func TestLibraryIsOfItsKind(t *testing.T) {
	b := setup(t)
	b.owned = map[string]bool{"40": true, "m40": true, "m41": true}
	b.explore = map[string][]string{"show": {"50"}, "movie": {"m50"}}
	if l := b.candidates(b.profile(), "show"); !slices.Equal(l, []string{"50", "40"}) {
		t.Errorf("shows: %v", l)
	}
	if l := b.candidates(b.profile(), "movie"); !slices.Equal(l, []string{"m50", "m40", "m41"}) {
		t.Errorf("movies: %v", l)
	}
}

// offShows has a part switched off, and says so when it is asked.
type offShows struct{ *fakeShows }

func (offShows) Search(context.Context, string, string) ([]model.Show, error) {
	return nil, holyarrs.ErrOff
}

func TestASearchOnASideThatIsOff(t *testing.T) {
	b := setup(t)
	b.loved("1", "m1")
	b.Pages.Shows = offShows{b.shows}
	for side, want := range map[string]string{"show": "line.search_off", "movie": "line.search_off.movie"} {
		if a := b.do(as(store.Owner, side, `{"do":"search","words":"matrix"}`)); a.OK || a.Say != want || lang.All()[a.Say] == "" {
			t.Errorf("%s: %q", side, a.Say)
		}
	}
}
