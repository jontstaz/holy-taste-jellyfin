package engine

import (
	"maps"
	"math"
	"slices"
	"testing"

	"taste/internal/model"
)

func TestSignal(t *testing.T) {
	entry := func(a model.Answer) *model.Entry { return &model.Entry{Answer: a} }
	seen := func(n, total int, binged bool) *model.Watched {
		return &model.Watched{Seen: n, Total: total, Binged: binged}
	}
	for _, c := range []struct {
		name string
		e    *model.Entry
		w    *model.Watched
		want float64
	}{
		{"loved", entry(model.Loved), nil, 3},
		{"liked", entry(model.Liked), nil, 1},
		{"disliked", entry(model.Disliked), nil, -3},
		{"dropped", entry(model.Dropped), nil, -3},
		{"not for me", entry(model.NotForMe), nil, -3},
		{"want", entry(model.Want), nil, 0.5},
		{"still", entry(model.Still), nil, 0},
		{"nothing", nil, nil, 0},
		{"15 of 16", nil, seen(15, 16, false), 0.5},
		{"15 of 16, binged", nil, seen(15, 16, true), 1},
		{"5 of 16", nil, seen(5, 16, false), 0},
		{"5 of 16, binged", nil, seen(5, 16, true), 0.5},
		{"loved and binged", entry(model.Loved), seen(16, 16, true), 3.5},
		{"disliked and binged", entry(model.Disliked), seen(16, 16, true), -3},
		{"loved, 5 of 177", entry(model.Loved), seen(5, 177, false), 3},
		{"liked, all seen", entry(model.Liked), seen(16, 16, false), 1},
		{"on the list, all seen", entry(model.Want), seen(16, 16, false), 0.5},
	} {
		if got := Signal(c.e, c.w); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRead(t *testing.T) {
	spy := model.Show{TMDB: "1", Name: "One", Keywords: []string{"spy"}}
	p := model.New()
	p.Entries["1"] = model.Entry{Answer: model.Loved, Note: "great spy story"}
	p.Entries["2"] = model.Entry{Answer: model.Disliked}
	p.Watched["1"] = model.Watched{Total: 10, Seen: 10, Binged: true}
	p.Watched["3"] = model.Watched{Total: 10, Seen: 10}
	shows := byID(spy, model.Show{TMDB: "3", Name: "Three"}, model.Show{TMDB: "9", Name: "Unknown to the person"})
	got := Read(p, shows, "show")
	if want := map[string]float64{"1": 3.5, "2": -3, "3": 0.5}; !maps.Equal(got.Signals, want) {
		t.Errorf("signals %v, want %v", got.Signals, want)
	}
	if have := slices.Sorted(maps.Keys(got.Shows)); !slices.Equal(have, []string{"1", "3"}) {
		t.Errorf("shows %v", have)
	}
	if len(got.Notes) != 1 || got.Notes["1"]["w:spy"] != 2 {
		t.Errorf("notes %v", got.Notes)
	}
}

func TestWords(t *testing.T) {
	s := model.Show{Genres: []string{"Crime"}, Keywords: []string{"Based on novel or book", "ex-spy", "female spy", "mi5", "artificial intelligence (a.i.)"}}
	if got, want := Words(s), []string{"g:Crime", "w:artificial", "w:female", "w:intelligence", "w:spy"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestLikedSpiesBringSpies(t *testing.T) {
	shows, _ := readShows(t, "../../testdata/shows")
	who, all := people(t)[0], groups(t)
	var candidates []model.Show
	for _, g := range all {
		for _, id := range g {
			if who.Answers[id] == "" {
				candidates = append(candidates, shows[id])
			}
		}
	}
	got := Score(Read(answered(who.Answers), shows, "show"), candidates)
	compared := 0
	for _, spy := range all["spies"] {
		for _, sitcom := range all["sitcoms"] {
			if who.Answers[spy] == "" && who.Answers[sitcom] == "" {
				compared++
				if got[spy] <= got[sitcom] {
					t.Errorf("%s (%.2f) is not above %s (%.2f)", shows[spy].Name, got[spy], shows[sitcom].Name, got[sitcom])
				}
			}
		}
	}
	if compared == 0 {
		t.Fatal("nothing was compared")
	}
}

func TestOneShowTheme(t *testing.T) {
	loved := Taste{Signals: map[string]float64{"1": 3}, Shows: byID(model.Show{TMDB: "1", Genres: []string{"Crime"}, Keywords: []string{"spy"}})}
	bare := model.Show{TMDB: "2", Name: "Two"}
	if got := Score(loved, []model.Show{bare}); got["2"] != 0 {
		t.Errorf("a show nothing is known about scores %v", got["2"])
	}
	if got := Score(loved, []model.Show{bare, {TMDB: "3", Keywords: []string{"spy"}}}); math.IsNaN(got["2"]) || got["3"] <= got["2"] {
		t.Errorf("scores %v", got)
	}
	if got := Score(Taste{}, []model.Show{bare, {TMDB: "3"}}); got["2"] != 0 || got["3"] != 0 {
		t.Errorf("without any taste: %v", got)
	}
	if got := Score(loved, nil); len(got) != 0 {
		t.Errorf("without candidates: %v", got)
	}
}

// Both directions of a link count, and what was disliked pulls down.
func TestLinks(t *testing.T) {
	taste := Taste{
		Signals: map[string]float64{"1": 3, "2": -3},
		Shows:   byID(model.Show{TMDB: "1", Similar: []string{"both", "one", "one"}}, model.Show{TMDB: "2", Similar: []string{"bad"}}),
	}
	got := Score(taste, []model.Show{{TMDB: "both", Similar: []string{"1"}}, {TMDB: "one"}, {TMDB: "none"}, {TMDB: "bad"}})
	if !(got["both"] > got["one"] && got["one"] > got["none"] && got["none"] > got["bad"]) {
		t.Errorf("%v", got)
	}
}

func TestNoteDoublesItsTheme(t *testing.T) {
	taste := Taste{
		Signals: map[string]float64{"1": 3},
		Shows:   byID(model.Show{TMDB: "1", Keywords: []string{"spy", "london"}}),
	}
	candidates := []model.Show{{TMDB: "spy", Keywords: []string{"spy"}}, {TMDB: "london", Keywords: []string{"london"}}, {TMDB: "none"}}
	before := Score(taste, candidates)
	taste.Notes = map[string]map[string]float64{"1": {"w:spy": 2}}
	after := Score(taste, candidates)
	if before["spy"] != before["london"] || after["spy"] <= after["london"] {
		t.Errorf("before %v, after %v", before, after)
	}
}

// "Too slow" counts even when nothing in the show's own keywords says slow.
func TestNoteCountsAgainst(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Liked, "2": model.Disliked})
	for _, id := range []string{"1", "2"} {
		e := p.Entries[id]
		e.Note = "too slow"
		p.Entries[id] = e
		got := Score(Read(model.Profile{Entries: map[string]model.Entry{id: e}}, byID(model.Show{TMDB: id, Keywords: []string{"spy"}}), "show"),
			[]model.Show{{TMDB: "slow", Keywords: []string{"slow burn"}}, {TMDB: "none"}})
		if got["slow"] >= got["none"] {
			t.Errorf("%s: %v", e.Answer, got)
		}
	}
}

func TestScoreIsTheSameEveryTime(t *testing.T) {
	shows, _ := readShows(t, "../../testdata/shows")
	taste := Read(answered(people(t)[1].Answers), shows, "show")
	candidates := slices.Collect(maps.Values(shows))
	slices.SortFunc(candidates, func(a, b model.Show) int { return len(a.Similar) - len(b.Similar) })
	first := Score(taste, candidates)
	for range 20 {
		if !maps.Equal(first, Score(taste, candidates)) {
			t.Fatal("the same taste gave another score")
		}
	}
}

// Each side is read by itself, with the other one beside it.
func TestReadOneSide(t *testing.T) {
	p := answered(map[string]model.Answer{"1396": model.Loved, "m1396": model.NotForMe, "m11": model.Want})
	p.Watched = map[string]model.Watched{"m603": {Total: 1, Seen: 1}}
	shows := byID(show("1396", nil), movie("m1396", nil), movie("m603", nil))
	check := func(name string, got *Taste, signals map[string]float64, rated, known, said int) {
		if got == nil || !maps.Equal(got.Signals, signals) || got.Rated != rated || len(got.Shows) != known || len(got.Said) != said {
			t.Errorf("%s: %+v", name, got)
		}
	}
	one, two := map[string]float64{"1396": 3}, map[string]float64{"m1396": -3, "m603": 0.5, "m11": 0.5}
	onShows, onMovies := Read(p, shows, "show"), Read(p, shows, "movie")
	check("shows", &onShows, one, 1, 1, 1)
	check("movies beside shows", onShows.Other, two, 1, 2, 2)
	check("movies", &onMovies, two, 1, 2, 2)
	check("shows beside movies", onMovies.Other, one, 1, 1, 1)
	delete(p.Entries, "1396")
	if got := Read(p, shows, "movie"); got.Other != nil {
		t.Errorf("nothing is known about shows, and there is %+v", got.Other)
	}
}
