package engine

import (
	"cmp"
	"maps"
	"slices"

	"taste/internal/model"
)

const (
	enoughVotes = 100 // fewer means hardly anyone knows it
	maxReasons  = 3
	fewest      = 2  // so many shared themes make a reason
	fewestOther = 3  // and so many with a title of the other side
	fill        = 20 // a day's cards: shows without details only fill up to so many picks, and the bar leaves as many

	enoughRaters = 500 // fewer people on IMDb say little
	good         = 8   // rated so there, a show needs nothing more
	fair         = 7   // from here on it has to fit better than half of the picks, and below better than nine of ten
)

// across is what a loved title of the other side counts as.
const across = "across"

// reason is a title of the person's own that may explain a pick.
type reason struct {
	id     string
	why    string // what it counts as: "loved", "liked", "binged" or across
	binged bool
	least  int // so many shared themes it takes
	signal float64
	like   map[string]bool // its similar shows
	keys   []string
}

// reasons are all titles of a side that may explain a pick there, by id, and then the loved ones of the other side.
func reasons(t Taste, p model.Profile) []reason {
	out := reasonsHere(t, p)
	if t.Other != nil {
		for _, r := range reasonsHere(*t.Other, p) {
			if r.why == "loved" {
				r.why, r.binged, r.least = across, false, fewestOther
				out = append(out, r)
			}
		}
	}
	return out
}

func reasonsHere(t Taste, p model.Profile) []reason {
	var out []reason
	for _, id := range slices.Sorted(maps.Keys(t.Signals)) {
		s, known := t.Shows[id]
		if !known || t.Signals[id] <= 0 {
			continue
		}
		r := reason{id: id, least: fewest, binged: p.Watched[id].Binged, signal: t.Signals[id], like: set(s.Similar), keys: Keys(s)}
		switch a := p.Entries[id].Answer; {
		case a == model.Loved || a == model.Liked:
			r.why = string(a)
		case r.binged:
			r.why = "binged"
		default:
			continue
		}
		out = append(out, r)
	}
	return out
}

// because gives the ids of the reasons that hold for c, best first, at most three.
// Two shared themes or one also-liked link make a reason, and three themes one from the other side. Genres don't.
func because(from []reason, c model.Show) []string {
	like, keys := set(c.Similar), set(Keys(c))
	type found struct {
		reason
		fit int
	}
	var hold []found
	for _, r := range from {
		fit := 0
		if r.like[c.TMDB] {
			fit += fewest
		}
		if like[r.id] {
			fit += fewest
		}
		for _, k := range r.keys {
			if keys[k] {
				fit++
			}
		}
		if fit >= r.least && r.id != c.TMDB {
			hold = append(hold, found{r, fit})
		}
	}
	slices.SortStableFunc(hold, func(a, b found) int {
		return cmp.Or(cmp.Compare(b.fit, a.fit), cmp.Compare(b.signal, a.signal))
	})
	var ids []string
	for _, h := range hold[:min(len(hold), maxReasons)] {
		ids = append(ids, h.id)
	}
	return ids
}

// explain gives the strongest kind of reason that holds for c. The other side only has a say when this one has none.
func explain(from []reason, c model.Show) (string, []string) {
	for _, why := range []string{"loved", "liked", "binged", across} {
		var some []reason
		for _, r := range from {
			if r.why == why {
				some = append(some, r)
			}
		}
		if ids := because(some, c); len(ids) > 0 {
			if why == across {
				why = "loved"
			}
			return why, ids
		}
	}
	return "", nil
}

// Reasons says why a title fits: "loved", "liked", "binged" or "", with at most three ids, best first. They are all of the
// other side when nothing on its own side is a reason.
func Reasons(t Taste, p model.Profile, c model.Show) (why string, because []string) {
	return explain(reasons(t, p), c)
}

// Picks gives the candidates worth showing, best first, each with its reason. Kind is always "pick".
// Of any five in a row at most two lead with the same show, as long as others are left to lead.
// Children's shows and movies come only to someone who loved or liked one on that side. For movies see also upNext.
// A bare show comes after all those with details, and only while there are fewer than a day's cards: nothing is known
// about its themes, and it may be one that hardly anyone has heard of. What people on IMDb say is a bar, see there.
// Neither Picks nor Rows knows the date: the caller leaves out resting shows before calling them.
func Picks(t Taste, p model.Profile, candidates []model.Show) []model.Card {
	from := reasons(t, p)
	kids := slices.ContainsFunc(from, func(r reason) bool { return r.why != "binged" && forKids(t.Shows[r.id]) }) // t.Shows has only this side
	var full, bare []model.Show
	seen := map[string]bool{}
	for _, c := range candidates {
		answered := p.Entries[c.TMDB].Answer != "" // an entry may hold only a note
		_, requested := p.Requested[c.TMDB]
		obscure := c.Similar != nil && c.Votes < enoughVotes // a bare show's votes aren't known yet, and its Similar is nil
		if !seen[c.TMDB] && !answered && !requested && !obscure && (kids || !forKids(c)) && !c.NeverAdd && p.Watched[c.TMDB].Seen == 0 && upNext(p, c) {
			seen[c.TMDB] = true
			if c.Similar == nil {
				bare = append(bare, c)
			} else {
				full = append(full, c)
			}
		}
	}
	picks := vary(bar(line(t, from, full), full, takesLow(t)), nil)
	if len(picks) < fill {
		picks = vary(line(t, from, bare), picks)
		picks = picks[:min(len(picks), fill)]
	}
	return picks
}

// line gives the shows that have a reason, best first.
func line(t Taste, from []reason, open []model.Show) []model.Card {
	score := Score(t, open)
	slices.SortStableFunc(open, func(a, b model.Show) int { return cmp.Compare(score[b.TMDB], score[a.TMDB]) })
	var left []model.Card
	led, turn := map[string]int{}, map[string]int{}
	for _, c := range open {
		if why, ids := explain(from, c); why != "" {
			left = append(left, model.Card{TMDB: c.TMDB, Kind: "pick", Why: why, Because: ids})
			led[ids[0]]++
			turn[c.TMDB] = led[ids[0]]
		}
	}
	// With equal scores, as on a first visit, the shows that lead take turns.
	slices.SortStableFunc(left, func(a, b model.Card) int {
		return cmp.Or(cmp.Compare(score[b.TMDB], score[a.TMDB]), cmp.Compare(turn[a.TMDB], turn[b.TMDB]))
	})
	return left
}

// takesLow says whether this person clearly takes shows under 7: they answered ten or more, most of them with a yes, and no
// less often than all others.
func takesLow(t Taste) bool {
	var low, rest answers
	for id, yes := range t.Said {
		s, of := t.Shows[id], &rest
		if s.Raters < enoughRaters {
			continue
		}
		if s.Rating < fair {
			of = &low
		}
		if yes {
			of.yes++
		} else {
			of.no++
		}
	}
	return low.yes+low.no >= 10 && low.yes > low.no && low.yes*(rest.yes+rest.no) >= rest.yes*(low.yes+low.no)
}

// bar leaves out shows that people on IMDb don't rate well, unless they fit this person very well. The better a show is
// rated, the less it has to fit. With low, shows under 7 are treated like those up to 7.9. The order stays: only a habit
// of the person's own, see there, makes the rating move a show. When too few are left, the ones that fit best come back.
func bar(line []model.Card, shows []model.Show, low bool) []model.Card {
	known := map[string]model.Show{}
	for _, s := range shows {
		known[s.TMDB] = s
	}
	keep, n := make([]bool, len(line)), 0
	for i, c := range line {
		switch s := known[c.TMDB]; {
		case s.Raters >= enoughRaters && s.Rating >= good:
			keep[i] = true
		case s.Raters >= enoughRaters && s.Rating < fair && !low:
			keep[i] = 10*i < len(line) && c.Why == "loved" && len(c.Because) > 1
		default: // also when nothing is known, or too little
			keep[i] = 2*i < len(line)
		}
		if keep[i] {
			n++
		}
	}
	var out []model.Card
	for i, c := range line {
		if !keep[i] && n < fill {
			keep[i] = true
			n++
		}
		if keep[i] {
			out = append(out, c)
		}
	}
	return out
}

// vary puts what is left behind the picks that are there already, so that no show leads too often.
func vary(left, picks []model.Card) []model.Card {
	for len(left) > 0 {
		may := func(id string) bool { // lead once more
			same := 0
			for _, before := range picks[max(len(picks)-4, 0):] {
				if before.Because[0] == id {
					same++
				}
			}
			return same < 2
		}
		next := slices.IndexFunc(left, func(c model.Card) bool { return slices.ContainsFunc(c.Because, may) })
		next = max(next, 0) // no other reason is left, so go on with the best
		c := left[next]
		// A show with several reasons leads with one that may. Else a worse one with a single reason would take its place.
		if i := slices.IndexFunc(c.Because, may); i > 0 {
			c.Because = slices.Concat(c.Because[i:i+1], c.Because[:i], c.Because[i+1:])
		}
		picks = append(picks, c)
		left = slices.Delete(left, next, next+1)
	}
	return picks
}

// forKids says whether it is made for children. Movies have no genre for that: there it takes these two together.
func forKids(s model.Show) bool {
	if model.Kind(s.TMDB) == "movie" {
		return slices.Contains(s.Genres, "Family") && slices.Contains(s.Genres, "Animation")
	}
	return slices.Contains(s.Genres, "Kids")
}

// upNext says whether a movie can be watched next: it is out, and the first film of its series that this person hasn't
// seen or rated. When that one can't be picked, none of the later ones takes its place, and after "Not for me" to any
// film of a series no other comes. A bare movie has to wait for its details: it may be part three. Shows always can.
func upNext(p model.Profile, c model.Show) bool {
	if model.Kind(c.TMDB) != "movie" {
		return true
	}
	if c.Similar == nil || c.Soon || c.Unsure || slices.ContainsFunc(c.Series, func(id string) bool { return p.Entries[id].Answer == model.NotForMe }) {
		return false
	}
	first := slices.IndexFunc(c.Series, func(id string) bool { return p.Watched[id].Seen == 0 && !p.Entries[id].Answer.Rated() })
	return first < 0 || c.Series[first] == c.TMDB
}
