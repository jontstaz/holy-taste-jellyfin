package engine

import (
	"fmt"
	"slices"
	"testing"

	"taste/internal/model"
)

// ranked gives n shows that loved show 1 leads to, the best match first: "c0", "c1" and so on.
func ranked(n int) (model.Profile, map[string]model.Show, []model.Show) {
	p := answered(map[string]model.Answer{"1": model.Loved, "2": model.Loved, "3": model.Liked})
	words := []string{}
	for i := range n {
		words = append(words, fmt.Sprintf("word %d", i))
	}
	var out []model.Show
	for i := range n { // the more words they share, the better they fit
		s := show(fmt.Sprint("c", i), words[:n-i], "1")
		s.Genres = nil
		out = append(out, s)
	}
	one := show("1", words)
	one.Genres = nil
	return p, byID(one, show("2", nil), show("3", nil)), out
}

func picked(p model.Profile, mine map[string]model.Show, candidates []model.Show) map[string]bool {
	out := map[string]bool{}
	for _, c := range Picks(Read(p, mine, "show"), p, candidates) {
		out[c.TMDB] = true
	}
	return out
}

func TestWhatPeopleOnIMDbSayIsABar(t *testing.T) {
	const n = 100
	for _, c := range []struct {
		name   string
		rating float64
		raters int
		last   int // the last place at which such a show still is a pick
	}{
		{"8 and up", 8, 500, 99},
		{"8 and up, much rated", 9.3, 2_000_000, 99},
		{"under 8", 7.9, 2_000_000, 49},
		{"7", 7, 500, 49},
		{"under 7", 6.9, 500, -1}, // one loved show as a reason is too little
		{"hardly anyone rated it, high", 9.9, 499, 49},
		{"hardly anyone rated it, low", 2.5, 499, 49},
		{"not known", 0, 0, 49},
	} {
		for _, library := range []bool{false, true} { // one that is there already has to clear the same bar
			for _, at := range []int{0, 9, 10, 49, 50, 99} {
				p, mine, all := ranked(n)
				all[at].Rating, all[at].Raters, all[at].InLibrary = c.rating, c.raters, library
				if got := picked(p, mine, all); got[all[at].TMDB] != (at <= c.last) || len(got) < n-1 {
					t.Errorf("%s, library %v, place %d of %d: picked %v, %d picks", c.name, library, at+1, n, got[all[at].TMDB], len(got))
				}
			}
		}
	}
}

func TestUnderSevenNeedsTwoLovedShowsAndTheBestTenth(t *testing.T) {
	for _, c := range []struct {
		other string // the second reason
		at    int
		want  bool
	}{{"2", 0, true}, {"2", 9, true}, {"2", 10, false}, {"3", 0, false}, {"", 0, false}} {
		p, mine, all := ranked(100)
		all[c.at].Rating = 6.2
		for i := range all { // each has it, so the places stay
			if c.other != "" {
				all[i].Similar = append(all[i].Similar, c.other)
			}
		}
		if got := picked(p, mine, all)[all[c.at].TMDB]; got != c.want {
			t.Errorf("second reason %q, place %d: picked %v", c.other, c.at+1, got)
		}
	}
	// Two that were only liked don't make up for it, however well the show fits.
	p, mine, all := ranked(100)
	p.Entries["1"], p.Entries["2"] = model.Entry{Answer: model.Liked}, model.Entry{Answer: model.Liked}
	all[0].Rating, all[0].Similar = 6.2, []string{"1", "2", "3"}
	if picked(p, mine, all)["c0"] {
		t.Error("liked shows count like loved ones")
	}
}

// With few picks left the bar gives way for the best matches first, so that nobody gets an empty page.
func TestTheBarGivesWayWhenPicksRunOut(t *testing.T) {
	for _, c := range []struct{ n, good, want int }{{100, 0, 20}, {30, 0, 20}, {12, 0, 12}, {100, 15, 20}, {100, 25, 25}} {
		p, mine, all := ranked(c.n)
		for i := range all {
			if i < c.n-c.good { // the good ones fit least
				all[i].Rating = 5.5
			}
		}
		got := Picks(Read(p, mine, "show"), p, all)
		if len(got) != c.want {
			t.Errorf("%+v: %d picks", c, len(got))
		}
		for i := range all {
			if in := slices.Contains(ids(got), all[i].TMDB); in != (i >= c.n-c.good || i < c.want-c.good) {
				t.Errorf("%+v: place %d is picked: %v", c, i+1, in)
			}
		}
	}
}

// A score opens or shuts the door. Without a habit it never moves a show up or down.
func TestTheScoreChangesNoOrder(t *testing.T) {
	p, mine, all := ranked(100)
	before := Score(Read(p, mine, "show"), all)
	for i := range all {
		all[i].Rating, all[i].Raters = 5+float64(i*7%50)/10, 100+i*37%900
	}
	last := -1
	for _, id := range ids(Picks(Read(p, mine, "show"), p, all)) {
		at := slices.IndexFunc(all, func(s model.Show) bool { return s.TMDB == id })
		if at <= last {
			t.Errorf("place %d comes after place %d", at+1, last+1)
		}
		last = at
	}
	for id, x := range Score(Read(p, mine, "show"), all) {
		if x != before[id] {
			t.Fatal("a score from IMDb changed how well a show fits")
		}
	}
}
