package pages

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"taste/internal/model"
	"taste/internal/plex"
)

const choosing = `{"do":"place","place":{"tab":"first","filter":"24","taps":%s}}`

func offered(a answered) (out []string) {
	for _, id := range popular(a) {
		out = append(out, id.(string))
	}
	return out
}

// While someone chooses what they loved, Plex may tell what they watched. That comes first then, and the first visit goes on.
func TestWhatWasWatchedComesFirst(t *testing.T) {
	b := setup(t)
	b.shows.known = []string{"1", "2", "3", "4", "5", "6"}
	b.work()
	b.until("well-known shows", func(a answered) bool { return len(popular(a)) == 6 })
	b.ok(fmt.Sprintf(choosing, `["5"]`))
	b.plex.mu.Lock()
	b.plex.token = "SECRET"
	b.plex.shows = []plex.Show{{TMDB: "3", Name: "Show 03", Total: 8}, {TMDB: "777", Name: "Rare", Total: 60}, {TMDB: "2", Name: "Show 02", Total: 9}, {TMDB: "40", Name: "Show 40", Total: 8}}
	b.plex.apply = func(p *model.Profile) { p.Entries["2"] = model.Entry{Answer: model.Loved, From: "plex", At: noon} }
	b.plex.mu.Unlock()
	b.ok(`{"do":"plex-start"}`)
	b.ok(`{"do":"plex-check"}`)
	a := b.until("reading", func(a answered) bool { return a.State.Plex.Checked != "" })
	if want := []string{"777", "3", "40", "1", "4", "5", "6"}; !a.State.First || !slices.Equal(offered(a), want) {
		t.Errorf("first %v, %v instead of %v", a.State.First, offered(a), want)
	}
	if a.State.Shows["777"].Name != "Rare" || a.State.Shows["777"].Seen != 60 || !slices.Equal(a.State.Place.Taps, []string{"5"}) {
		t.Errorf("%+v, taps %v", a.State.Shows["777"], a.State.Place.Taps)
	}
	if len(a.State.Day.Cards) > 0 {
		t.Error("picks were made while the person was still choosing")
	}

	// Going on without a tap: Plex gave something to go on, so the picks are made at once.
	b.shows.arrive()
	b.gate.Lock()
	b.ok(`{"do":"place","place":{"tab":""}}`)
	a = b.ok(look)
	b.gate.Unlock()
	if a.State.First || !a.State.Building || strings.Contains(a.raw, `"popular"`) {
		t.Errorf("first %v, building %v", a.State.First, a.State.Building)
	}
	b.until("the first picks", func(a answered) bool { b.shows.arrive(); return !a.State.Building && a.State.Day.Date != "" })
}

func TestTheFirstVisitEnds(t *testing.T) {
	watched := func(p *model.Profile) { p.Watched["3"] = model.Watched{Total: 8, Seen: 8, Last: noon} }
	met := func(more func(p *model.Profile)) func(p *model.Profile) {
		return func(p *model.Profile) { p.Shows.Met = true; more(p) }
	}
	rated := func(from string) func(p *model.Profile) {
		return func(p *model.Profile) { p.Entries["3"] = model.Entry{Answer: model.Loved, From: from, At: noon} }
	}
	for name, c := range map[string]struct {
		tab    string
		change func(p *model.Profile)
		first  bool
	}{
		"nothing yet":                       {"", func(*model.Profile) {}, true},
		"watched, never saw the posters":    {"", watched, true},
		"watched, choosing":                 {"first", watched, true},
		"watched, went on":                  {"you", met(watched), false},
		"rated in Plex, choosing":           {"first", rated("plex"), true},
		"episodes rated in Plex, choosing":  {"first", rated("plex_episodes"), true},
		"rated in Plex, went on":            {"you", rated("plex"), false},
		"tapped and saved":                  {"first", rated("first_visit"), false},
		"earlier ratings were added":        {"first", rated("import"), false},
		"rated on the page, in another tab": {"first", rated("page"), false},
		"rated on the other side":           {"", func(p *model.Profile) { p.Entries["m3"] = model.Entry{Answer: model.Loved, From: "page", At: noon} }, true},
		"took back the only answer":         {"you", met(func(*model.Profile) {}), false},
		"choosing again":                    {"first", met(rated("page")), true},
		"a late place after the taps were saved": {"first", met(func(p *model.Profile) {
			rated("first_visit")(p)
			p.Shows.Place.Taps = []string{"3"}
		}), false},
	} {
		p := model.New()
		p.Shows.Place.Tab = c.tab
		if c.change(&p); (&Pages{}).first(p, "show") != c.first {
			t.Errorf("%s: first is %v", name, !c.first)
		}
	}
}

// A show found by searching is in no list, but the page needs it when it opens anew.
func TestTappedShowsStayInTheState(t *testing.T) {
	b := setup(t)
	b.shows.known = []string{"1", "2"}
	b.work()
	b.until("well-known shows", func(a answered) bool { return len(popular(a)) == 2 })
	b.ok(`{"do":"search","words":"Show 33"}`)
	b.ok(fmt.Sprintf(choosing, `["33"]`))
	a := b.ok(`{"do":"search","words":"Show 44"}`)
	if a.State.Shows["33"].Name != "Show 33" {
		t.Errorf("%+v", a.State.Shows["33"])
	}
	b.until("its details", func(answered) bool {
		b.shows.mu.Lock()
		defer b.shows.mu.Unlock()
		return slices.Contains(b.shows.warmed, "33")
	})
}

// Details are for the first picks: what was tapped matters most, then what is on the screen, and the many others not at all.
func TestDetailsForTheFirstVisit(t *testing.T) {
	b := setup(t)
	for i := 1; i <= 50; i++ {
		b.popular["show"] = append(b.popular["show"], itoa(i))
	}
	b.edit(func(p *model.Profile) {
		p.Shows.Place = model.Place{Tab: "first", Taps: []string{"45"}}
		p.Watched["60"] = model.Watched{Total: 9, Seen: 9, Last: noon}
	})
	if line := b.unwarmed(nil); len(line) != 25 || !slices.Equal(line[:3], []string{"45", "60", "1"}) || slices.Contains(line, "30") {
		t.Errorf("%v", line)
	}
}

func TestEveryDozenIsVaried(t *testing.T) {
	var l []model.Show
	for i := range 150 { // as HolyArrs gives them: long stretches of one kind and one decade
		l = append(l, model.Show{TMDB: itoa(i + 1), Genres: []string{[]string{"Drama", "Drama", "Drama", "Comedy", "Crime", "Family"}[i/25], "Other"}, Year: 2020 - i/30*10})
	}
	got := mix(l)
	if len(got) != 150 || got[0] != "1" || len(slices.Compact(slices.Sorted(slices.Values(got)))) != 150 {
		t.Fatalf("%d shows: %v", len(got), got)
	}
	for n := 0; n < 36; n += 12 {
		kinds, decades := map[string]int{}, map[int]int{}
		for _, id := range got[n : n+12] {
			i := slices.IndexFunc(l, func(d model.Show) bool { return d.TMDB == id })
			kinds[l[i].Genres[0]]++
			decades[l[i].Year]++
		}
		if len(kinds) < 4 || len(decades) < 3 {
			t.Errorf("from %d on: %v, %v", n, kinds, decades)
		}
		for k, v := range kinds {
			if v > 3 {
				t.Errorf("from %d on: %d of %s", n, v, k)
			}
		}
	}
	if same := mix([]model.Show{{TMDB: "1", Year: 2001}, {TMDB: "2", Year: 2002}, {TMDB: "3", Year: 2003}, {TMDB: "4", Year: 2004}, {TMDB: "5", Year: 2005}}); !slices.Equal(same, []string{"1", "2", "3", "4", "5"}) {
		t.Errorf("without a choice the order stays: %v", same)
	}
}
