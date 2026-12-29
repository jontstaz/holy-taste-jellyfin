package engine

import (
	"maps"
	"math"
	"slices"

	"taste/internal/model"
)

// How much themes and habits count beside also-liked links, which count 1. The first was chosen by cross-validation
// on one person's answers and earlier ratings. More on habits did even better there, but it also moves more picks of
// people who have none.
// The themes of the other side count half of a side's own, and less while little is rated there: half of that again with
// otherHalf titles. Nobody had answers on both sides when this was chosen, so it is careful, not proven.
const (
	themesCount = 0.25
	habitsCount = 8
	otherCount  = themesCount / 2
	otherHalf   = 20
)

// Score rates every candidate; higher is a better match.
func Score(t Taste, candidates []model.Show) map[string]float64 {
	words, links := parts(t, candidates)
	total := sum(words, links, habits(t, candidates))
	if t.Other != nil {
		// Its links lead nowhere here: a movie is never listed as similar to a show. On a scale of their own its themes
		// count the same however many titles are behind them.
		themes, _ := parts(*t.Other, candidates)
		level(themes)
		n := float64(t.Other.Rated)
		for i := range total {
			total[i] += otherCount * n / (n + otherHalf) * themes[i]
		}
	}
	out := make(map[string]float64, len(candidates))
	for i, c := range candidates {
		out[c.TMDB] = total[i]
	}
	return out
}

// sum brings themes and links to the same spread and adds everything up. The habits stay as small as they are, or what
// little a few answers say would count as much as a lot.
func sum(words, links, habits []float64) []float64 {
	level(words)
	level(links)
	out := make([]float64, len(words))
	for i := range out {
		out[i] = themesCount*words[i] + links[i] + habitsCount*habits[i]
	}
	return out
}

// parts rates every candidate by its themes, and by also-liked links in both directions.
func parts(t Taste, candidates []model.Show) (words, links []float64) {
	weight, linked := map[string]float64{}, map[string]float64{}
	for _, id := range slices.Sorted(maps.Keys(t.Signals)) { // a fixed order, so the sums are the same every time
		signal, note := t.Signals[id], t.Notes[id]
		mine := Words(t.Shows[id])
		size := math.Sqrt(float64(max(len(mine), 1)))
		for _, w := range mine {
			if _, named := note[w]; !named {
				weight[w] += signal / size
			}
		}
		for w, factor := range note { // also words the show's own keywords lack, such as "slow"
			weight[w] += signal * factor / size
		}
		for _, other := range unique(t.Shows[id].Similar) {
			linked[other] += signal
		}
	}
	words, links = make([]float64, len(candidates)), make([]float64, len(candidates))
	for i, c := range candidates {
		mine := Words(c)
		for _, w := range mine {
			words[i] += weight[w]
		}
		words[i] /= math.Sqrt(float64(max(len(mine), 1)))
		links[i] = linked[c.TMDB]
		for _, other := range unique(c.Similar) {
			links[i] += t.Signals[other]
		}
	}
	return words, links
}

// level brings x to mean 0 and spread 1. Without any spread everything becomes 0.
func level(x []float64) {
	mean, spread := 0.0, 0.0
	for _, v := range x {
		mean += v / float64(len(x))
	}
	for _, v := range x {
		spread += (v - mean) * (v - mean) / float64(len(x))
	}
	spread = math.Sqrt(spread)
	for i := range x {
		if spread < 1e-9 { // equal numbers can differ by a rounding error
			x[i] = 0
		} else {
			x[i] = (x[i] - mean) / spread
		}
	}
}
