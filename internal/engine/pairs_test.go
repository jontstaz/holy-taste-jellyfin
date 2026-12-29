package engine

import (
	"maps"
	"slices"
	"sync"
	"testing"

	"taste/internal/model"
)

// pairs says for every pair of a good show and another one how often the good one won: 1, 0, or 0.5 for a tie.
type pairs struct {
	yes, no []string
	won     map[[2]string]float64
}

// share is how often the good one wins among the shows that count. 0.5 is a coin toss.
func (p pairs) share(counts func(id string) bool) float64 {
	won, all := 0.0, 0.0
	for _, y := range p.yes {
		for _, n := range p.no {
			if counts(y) && counts(n) {
				won, all = won+p.won[[2]string{y, n}], all+1
			}
		}
	}
	return won / all
}

func anyShow(string) bool { return true }

// hiddenPairs takes one good show and one other out of the taste and asks which scores higher.
func hiddenPairs(taste Taste, good func(id string) bool) pairs {
	out := pairs{won: map[[2]string]float64{}}
	for _, id := range slices.Sorted(maps.Keys(taste.Signals)) {
		if good(id) {
			out.yes = append(out.yes, id)
		} else {
			out.no = append(out.no, id)
		}
	}
	size := 2 * len(out.yes) * len(out.no)
	words, links, lean := make([]float64, size), make([]float64, size), make([]float64, size) // good and other take turns
	var all sync.WaitGroup
	for i, y := range out.yes {
		all.Go(func() {
			at := 2 * i * len(out.no)
			for _, n := range out.no {
				left := Taste{Signals: maps.Clone(taste.Signals), Shows: taste.Shows, Notes: taste.Notes, Said: maps.Clone(taste.Said)}
				for _, id := range []string{y, n} {
					delete(left.Signals, id)
					delete(left.Said, id)
				}
				two := []model.Show{taste.Shows[y], taste.Shows[n]}
				w, l := parts(left, two)
				copy(words[at:], w)
				copy(links[at:], l)
				copy(lean[at:], habits(left, two))
				at += 2
			}
		})
	}
	all.Wait()
	total, at := sum(words, links, lean), 0
	for _, y := range out.yes {
		for _, n := range out.no {
			won := 0.0
			switch {
			case total[at] > total[at+1]:
				won = 1
			case total[at] == total[at+1]:
				won = 0.5
			}
			out.won[[2]string{y, n}], at = won, at+2
		}
	}
	return out
}

func TestHiddenPairs(t *testing.T) {
	shows, _ := readShows(t, "../../testdata/shows")
	all := people(t)
	sum := 0.0
	for _, who := range all {
		got := hiddenPairs(Read(answered(who.Answers), shows, "show"), func(id string) bool { return who.Answers[id] == model.Loved }).share(anyShow)
		t.Logf("%s: %.3f", who.Name, got)
		if got < 0.62 {
			t.Errorf("%s: %.3f is below 0.62", who.Name, got)
		}
		sum += got
	}
	t.Logf("all: %.3f", sum/float64(len(all)))
}
