package engine

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"taste/internal/model"
)

// someone is a made-up person. They turn down most of what isn't in Takes, and what isn't named there is all the same to them.
type someone struct {
	Name  string
	Takes struct {
		From, To, Seasons int
		Rating            float64
		Animated          *bool
	}
}

func (w someone) cares() bool { return w.Takes != someone{}.Takes }

func (w someone) fits(s model.Show) bool {
	t := w.Takes
	return s.Year >= t.From && (t.To == 0 || s.Year <= t.To) && (t.Seasons == 0 || s.Seasons <= t.Seasons) && s.Rating >= t.Rating &&
		(t.Animated == nil || slices.Contains(s.Genres, "Animation") == *t.Animated)
}

func withHabits(t *testing.T) []someone {
	t.Helper()
	var all []someone
	readJSON(t, "../../testdata/habits.json", &all)
	return all
}

// madeUp gives n shows of all kinds, each linked to some of the others.
func madeUp(r *rand.Rand, name string, n int, others []model.Show) []model.Show {
	var out []model.Show
	for i := range n {
		s := model.Show{TMDB: fmt.Sprint(name, i), Kind: "show", Name: fmt.Sprint(name, i), Year: 1960 + r.IntN(66), Seasons: 1 + r.IntN(12), Genres: []string{"Drama"},
			Similar: []string{}, Votes: 1000, Rating: 5.5 + float64(r.IntN(38))/10, Raters: 5000}
		if r.IntN(4) == 0 {
			s.Genres = append(s.Genres, "Animation")
		}
		for range 5 {
			s.Keywords = append(s.Keywords, "theme"+string(rune('a'+r.IntN(26))))
		}
		for range min(5, len(others)) {
			s.Similar = append(s.Similar, others[r.IntN(len(others))].TMDB)
		}
		out = append(out, s)
	}
	return out
}

// asked lets a person answer n shows, and gives 400 more to pick from.
func (w someone) asked(seed, n int) (model.Profile, Taste, []model.Show) {
	r := rand.New(rand.NewPCG(uint64(seed), uint64(n)))
	mine := madeUp(r, "known", n, nil)
	p, known := model.New(), byID(mine...)
	for _, s := range mine {
		yes := 0.6
		if w.cares() {
			yes = 0.1
			if w.fits(s) {
				yes = 0.85
			}
		}
		a := []model.Answer{model.Disliked, model.Dropped, model.NotForMe}[r.IntN(3)]
		if r.Float64() < yes {
			a = []model.Answer{model.Loved, model.Liked, model.Want}[r.IntN(3)]
		}
		p.Entries[s.TMDB] = model.Entry{Answer: a}
	}
	return p, Read(p, known, "show"), madeUp(r, "new", 400, mine)
}

// first gives the first 40 picks, and those there would be if nothing was known about habits.
func first(p model.Profile, t Taste, candidates []model.Show) (with, without []string) {
	plain := t
	plain.Said = nil
	with, without = ids(Picks(t, p, candidates)), ids(Picks(plain, p, candidates))
	return with[:min(40, len(with))], without[:min(40, len(without))]
}

func same(a, b []string) (n int) {
	for _, id := range a {
		if slices.Contains(b, id) {
			n++
		}
	}
	return n
}

const evenings = 20 // so many times each made-up person is asked, about other shows each time

// each does the same with all the made-up people, side by side.
func each(t *testing.T, do func(*testing.T, someone)) {
	for _, w := range withHabits(t) {
		t.Run(w.Name, func(t *testing.T) {
			t.Parallel()
			do(t, w)
		})
	}
}

func TestPicksFollowAHabit(t *testing.T) {
	each(t, func(t *testing.T, w someone) {
		if !w.cares() {
			return
		}
		for _, c := range []struct {
			answers    int
			less, most float64 // how much of what doesn't fit is left, against without habits, and at most of all 40
		}{{40, 0.85, 1}, {150, 0.25, 0.12}} {
			before, after := 0, 0
			for seed := range evenings {
				p, taste, candidates := w.asked(seed, c.answers)
				unfit := func(l []string) (n int) {
					for _, s := range candidates {
						if slices.Contains(l, s.TMDB) && !w.fits(s) {
							n++
						}
					}
					return n
				}
				with, without := first(p, taste, candidates)
				before, after = before+unfit(without), after+unfit(with)
			}
			t.Logf("%s, %d answers: %.1f of 40 don't fit, %.1f without habits", w.Name, c.answers, float64(after)/evenings, float64(before)/evenings)
			if float64(after) > c.less*float64(before) || float64(after) > c.most*40*evenings {
				t.Errorf("%s, %d answers: too many picks don't fit", w.Name, c.answers)
			}
		}
	})
}

// Who has no habit gets nearly the same picks as if there was no such thing.
func TestWithoutAHabitLittleChanges(t *testing.T) {
	who := withHabits(t)
	who = slices.DeleteFunc(who, someone.cares)
	for _, n := range []int{20, 40, 80, 150, 400} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			t.Parallel()
			const often = 3 * evenings // chance has a say here, so more of them
			sum := 0
			for seed := range often {
				with, without := first(who[0].asked(seed, n))
				sum += same(with, without)
			}
			t.Logf("%d answers: %.1f of 40 are the same", n, float64(sum)/often)
			if sum < 36*often {
				t.Errorf("%d answers: too much changed", n)
			}
		})
	}
}

func TestTenAnswersSwingNothing(t *testing.T) {
	each(t, func(t *testing.T, w someone) {
		sum, some := 0, 0
		for seed := range evenings {
			with, without := first(w.asked(seed, 10))
			if some += len(with); !slices.Equal(with, without) {
				t.Fatal("ten answers changed the picks")
			}
			sum += same(first(w.asked(seed, 20)))
		}
		if some == 0 {
			t.Error("ten answers never gave a pick")
		}
		if sum < 32*evenings { // however clear the habit is
			t.Errorf("twenty answers changed %.1f of 40", 40-float64(sum)/evenings)
		}
	})
	// Not even when all five old ones were turned down and all five new ones loved.
	mine, p := map[string]model.Show{}, model.New()
	for i := range 10 {
		s := show(fmt.Sprint(i), nil)
		s.Year, p.Entries[s.TMDB] = 1970, model.Entry{Answer: model.NotForMe}
		if i%2 == 0 {
			s.Year, p.Entries[s.TMDB] = 2020, model.Entry{Answer: model.Loved}
		}
		mine[s.TMDB] = s
	}
	old, young := show("old", nil), show("young", nil)
	old.Year, young.Year = 1970, 2020
	if got := habits(Read(p, mine, "show"), []model.Show{old, young}); got[0] != 0 || got[1] != 0 {
		t.Errorf("%v", got)
	}
	// Many yeses and hardly a no say as little.
	for i := range 200 {
		s := show(fmt.Sprint("later", i), nil)
		s.Year, p.Entries[s.TMDB], mine[s.TMDB] = 2020, model.Entry{Answer: model.Liked}, s
	}
	if got := habits(Read(p, mine, "show"), []model.Show{old, young}); got[0] != 0 || got[1] != 0 {
		t.Errorf("with 205 yeses and 5 noes: %v", got)
	}
}

// What isn't known about a show speaks neither for nor against it.
func TestUnknownSaysNothing(t *testing.T) {
	for _, w := range withHabits(t) {
		_, taste, _ := w.asked(1, 150)
		few := show("few", nil)
		few.Raters, few.Year, few.Seasons, few.Genres = enoughRaters-1, 0, 0, nil
		if got := habits(taste, []model.Show{{TMDB: "bare", Name: "Bare"}, few}); got[0] != 0 || got[1] != 0 {
			t.Errorf("%s: %v", w.Name, got)
		}
	}
}

// A habit moves picks, but why a show is one stays about shows, and stays true.
func TestAHabitIsNoReason(t *testing.T) {
	for _, w := range withHabits(t) {
		p, taste, candidates := w.asked(1, 150)
		all := byID(candidates...)
		for id, s := range taste.Shows {
			all[id] = s
		}
		picks := Picks(taste, p, candidates)
		checkPicks(t, p, all, picks)
		checkVariety(t, picks)
		plain := taste
		plain.Said = nil
		for _, c := range picks {
			why, because := Reasons(taste, p, all[c.TMDB])
			if w, b := Reasons(plain, p, all[c.TMDB]); w != why || !slices.Equal(b, because) {
				t.Fatal("a habit changed a reason")
			}
		}
	}
}

// Someone who takes shows under 7 as gladly as others gets them like those rated 7 to 7.9: when they fit better than half.
func TestTheBarFollowsThePerson(t *testing.T) {
	for _, c := range []struct {
		name            string
		lowYes, lowNo   int
		highYes, highNo int
		want            bool
	}{
		{"nobody asked", 0, 0, 20, 20, false},
		{"loves them", 12, 2, 20, 20, true},
		{"loves them as much as others", 8, 4, 17, 10, true}, // and the three yeses ranked begins with
		{"a few only", 9, 0, 20, 20, false},
		{"takes them less than others", 8, 8, 30, 10, false},
		{"turns them down", 2, 12, 20, 20, false},
		{"turns down nearly everything", 3, 9, 0, 40, false},
	} {
		p, mine, all := ranked(100)
		add := func(n int, rating float64, a model.Answer) {
			for range n {
				s := show(fmt.Sprint("known", len(mine)), nil)
				s.Rating = rating
				mine[s.TMDB], p.Entries[s.TMDB] = s, model.Entry{Answer: a}
			}
		}
		add(c.lowYes, 6.3, model.Liked)
		add(c.lowNo, 6.3, model.NotForMe)
		add(c.highYes, 8.4, model.Liked)
		add(c.highNo, 8.4, model.NotForMe)
		taste := Read(p, mine, "show")
		plain := taste
		plain.Said = nil // a habit would also change the places
		inLine := line(plain, reasons(plain, p), all)
		all[30].Rating, all[90].Rating = 6.3, 6.3
		got := map[string]bool{}
		for _, card := range bar(inLine, all, takesLow(taste)) {
			got[card.TMDB] = true
		}
		if got["c30"] != c.want || got["c90"] {
			t.Errorf("%s: place 31 is picked: %v, place 91: %v", c.name, got["c30"], got["c90"])
		}
	}
}

func TestOnlyLowOnesTurnedDown(t *testing.T) {
	taste := Taste{Shows: map[string]model.Show{}, Said: map[string]bool{}}
	for i := range 12 {
		s := show(fmt.Sprint(i), nil)
		s.Rating, taste.Said[s.TMDB] = 6.3, false
		taste.Shows[s.TMDB] = s
	}
	if takesLow(taste) {
		t.Error("twelve noes to shows under 7 and nothing else count as liking them")
	}
}

func TestManyAnswersAreQuick(t *testing.T) {
	p, taste, candidates := withHabits(t)[0].asked(1, 1500)
	begun := time.Now()
	habits(taste, candidates)
	alone := time.Since(begun)
	Picks(taste, p, candidates)
	t.Logf("habits %v, all picks %v", alone, time.Since(begun)-alone)
	if alone > 200*time.Millisecond {
		t.Errorf("1,500 answers and 400 candidates took %v", alone)
	}
}
