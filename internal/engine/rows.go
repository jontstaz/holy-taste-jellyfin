package engine

import (
	"cmp"
	"maps"
	"slices"

	"taste/internal/model"
)

const (
	maxRows  = 6
	fewRows  = 3 // with fewer, "More like" rows are added
	minItems = 4
	maxItems = 20
)

// Rows groups picks into named rows. A title is in one row only. While none can be named after a theme of this side's own
// titles, the other side's themes give the names. "More like" speaks only of titles of this side.
func Rows(t Taste, p model.Profile, picks []model.Card, shows map[string]model.Show) []model.Row {
	var rows []model.Row
	used := map[string]bool{}
	// add makes a row of the unused cards that fit, best first.
	add := func(row model.Row, from []model.Card, most int, fits func(model.Card) bool) {
		var items []model.Card
		for _, c := range from {
			if len(items) < most && !used[c.TMDB] && fits(c) {
				items = append(items, c)
			}
		}
		if len(items) < minItems {
			return
		}
		for _, c := range items {
			used[c.TMDB] = true
		}
		row.Items = items
		rows = append(rows, row)
	}

	// The binge row chooses first, or the others could leave it empty. It takes half of what fits and is shown last.
	binge := bingeCards(t, p, picks, shows)
	half := min(max(len(binge)/2, minItems), maxItems)
	if len(binge) >= 2*minItems { // every second one, because the best are the day's cards already
		for i := range len(binge) / 2 {
			binge[i] = binge[2*i+1]
		}
	}
	add(model.Row{Key: "rows.binge"}, binge, half, func(model.Card) bool { return true })
	last := rows
	rows = nil

	named := map[string]map[string]bool{} // by pick
	for _, c := range picks {
		named[c.TMDB] = rowNames(shows[c.TMDB])
	}
	themed := func(t Taste) {
		for _, name := range strongest(t) {
			if len(rows)+len(last) < maxRows {
				add(model.Row{Key: name}, picks, maxItems, func(c model.Card) bool { return named[c.TMDB][name] })
			}
		}
	}
	themed(t)
	if len(rows) == 0 && t.Other != nil {
		themed(*t.Other)
	}
	for _, id := range leaders(t, picks) {
		if len(rows)+len(last) < fewRows {
			add(model.Row{Key: "rows.more_like", Show: id}, picks, maxItems, func(c model.Card) bool { return slices.Contains(c.Because, id) })
		}
	}
	return append(rows, last...)
}

// bingeCards gives the picks close to a binged show, with the binged shows as their reason.
// There are none before three shows were binged.
func bingeCards(t Taste, p model.Profile, picks []model.Card, shows map[string]model.Show) []model.Card {
	binged := slices.DeleteFunc(reasons(t, p), func(r reason) bool { return !r.binged })
	if len(binged) < 3 {
		return nil
	}
	var out []model.Card
	for _, c := range picks {
		s := shows[c.TMDB]
		s.TMDB = c.TMDB // so links work even when nothing else is known
		if ids := because(binged, s); len(ids) > 0 {
			c.Why, c.Because = "binged", ids
			out = append(out, c)
		}
	}
	return out
}

// rowNames are the text keys of the rows a show fits in.
func rowNames(s model.Show) map[string]bool {
	out := map[string]bool{}
	for _, k := range Keys(s) {
		if row := themes.Rows[k]; row != "" {
			out[themeRow+row] = true
		}
	}
	return out
}

// strongest gives the row names that fit the person's shows, best first. What they disliked counts against a name.
func strongest(t Taste) []string {
	weight := map[string]float64{}
	for _, id := range slices.Sorted(maps.Keys(t.Shows)) { // a fixed order, so the sums are the same every time
		for name := range rowNames(t.Shows[id]) {
			weight[name] += t.Signals[id]
		}
	}
	return best(weight)
}

// leaders gives the titles of this side that explain picks, the most loved first, then those behind the best picks.
func leaders(t Taste, picks []model.Card) []string {
	var ids []string
	for _, c := range picks {
		for _, id := range c.Because {
			if model.Kind(id) == model.Kind(c.TMDB) && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(t.Signals[b], t.Signals[a]) })
	return ids
}

// best gives the keys with a weight above 0, heaviest first, then by name.
func best(weight map[string]float64) []string {
	keys := slices.DeleteFunc(slices.Sorted(maps.Keys(weight)), func(k string) bool { return weight[k] <= 0 })
	slices.SortStableFunc(keys, func(a, b string) int { return cmp.Compare(weight[b], weight[a]) })
	return keys
}
