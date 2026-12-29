package engine

import (
	"maps"
	"math"
	"slices"

	"taste/internal/model"
)

// A habit is what someone takes or turns down whatever a show is about, such as old ones or long ones. None is assumed:
// each is learned from the person's own answers, and who has none gets none. It moves picks up or down, but it never is a
// reason and nobody sees it. What was only watched doesn't count: that is always a yes, and there is no no to go with it.
//
// Tried and left out: how many people rated a show. It told the shows someone had seen from those they hadn't, but not the
// ones they want to watch from the ones they don't. The language couldn't be judged, all 68 shows it is known for were in English.

const (
	pull   = 4  // a share of yes is pulled to the person's average, as if so many more answers were there
	tooFew = 10 // that many answers say nothing yet
)

// looks are what a habit can be about, as a number, and how far apart two shows are that hardly have to do with each other.
var looks = []struct {
	of   func(model.Show) (x float64, known bool)
	near float64
}{
	{func(s model.Show) (float64, bool) { return float64(s.Year), s.Year > 0 }, 6},
	{func(s model.Show) (float64, bool) { return s.Rating, s.Raters >= enoughRaters }, 0.5},
	{func(s model.Show) (float64, bool) { return math.Log1p(float64(s.Seasons)), s.Seasons > 0 }, 0.4},
	{func(s model.Show) (float64, bool) { // animated or not: 1 or 0, and those are far apart
		if slices.Contains(s.Genres, "Animation") {
			return 1, true
		}
		return 0, len(s.Genres) > 0
	}, 0.3},
	{func(s model.Show) (float64, bool) { return float64(s.Minutes), s.Minutes > 0 }, 25}, // a movie has these instead of seasons
}

// habits says for every candidate how much more often than on average this person takes shows like it, as a share: 0.1 is
// one in ten more. It is 0 as long as nothing is sure.
func habits(t Taste, candidates []model.Show) []float64 {
	out := make([]float64, len(candidates))
	for _, look := range looks {
		count := map[float64]*answers{}
		for id, yes := range t.Said {
			x, known := look.of(t.Shows[id])
			if !known {
				continue
			}
			if count[x] == nil {
				count[x] = &answers{x: x}
			}
			if yes {
				count[x].yes++
			} else {
				count[x].no++
			}
		}
		h := habit{near: look.near}
		for _, x := range slices.Sorted(maps.Keys(count)) { // a fixed order, so the sums are the same every time
			h.said = append(h.said, *count[x])
			h.yes += count[x].yes
			h.no += count[x].no
		}
		trust := h.trust()
		if trust == 0 {
			continue
		}
		for i, c := range candidates {
			if x, known := look.of(c); known {
				yes, all := h.around(x)
				out[i] += trust * lean(yes, all, h.yes/(h.yes+h.no))
			}
		}
	}
	return out
}

// answers are those to all shows with the same x, such as the same year.
type answers struct{ x, yes, no float64 }

type habit struct {
	said    []answers
	yes, no float64 // of all
	near    float64
}

// around counts the answers near x: those at x itself fully, the others less the further away they are.
func (h habit) around(x float64) (yes, all float64) {
	for _, a := range h.said {
		d := (x - a.x) / h.near
		w := math.Exp(-d * d)
		yes += w * a.yes
		all += w * (a.yes + a.no)
	}
	return yes, all
}

// lean is a share of yes, pulled to the average, less that average.
func lean(yes, all, average float64) float64 { return (yes+pull*average)/(all+pull) - average }

// trust is from 0 to 1. A habit is trusted as far as it foretells each of the person's answers from all the others more
// surely than chance does, and only once there are enough of both yes and no.
func (h habit) trust() float64 {
	few := 2 * min(h.yes, h.no)
	if few <= tooFew {
		return 0
	}
	n := h.yes + h.no
	var ss, sw, ww float64 // sums over all answers of what the habit says and what the answer was, both against the average
	for _, a := range h.said {
		yes, all := h.around(a.x)
		for was, times := range []float64{a.no, a.yes} {
			was := float64(was) // 1 is a yes
			average := (h.yes - was) / (n - 1)
			says, was := lean(yes-was, all-1, average), was-average // without this answer itself
			ss, sw, ww = ss+times*says*says, sw+times*says*was, ww+times*was*was
		}
	}
	if sw < 1e-9 { // it foretells nothing, or the wrong thing
		return 0
	}
	// How many standard errors the slope of a line through these points is above 0. By chance it is 1.5 or more for one
	// person in fifteen, and 2.5 or more for hardly anyone.
	sure := sw * math.Sqrt((n-1)/max(ss*ww-sw*sw, 0))
	return min(max(sure-1.5, 0), 1) * (few - tooFew) / (few + 2*tooFew) // the last part is half at 40 answers, 20 of them yes
}
