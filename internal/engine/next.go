package engine

import (
	"cmp"
	"slices"
	"time"

	"taste/internal/model"
)

const (
	recently = 60 * 24 * time.Hour // what was watched in that time was watched lately
	aWhile   = 30 * 24 * time.Hour // whatever is on the list for so long is waiting
)

// ByMatch gives the titles of a person's list, the best match first. Of those that match the same the last added is first.
func ByMatch(t Taste, p model.Profile, list []model.Show) []model.Show {
	score := Score(t, list)
	return slices.SortedFunc(slices.Values(list), func(a, b model.Show) int {
		return cmp.Or(cmp.Compare(score[b.TMDB], score[a.TMDB]), p.Entries[b.TMDB].At.Compare(p.Entries[a.TMDB].At), cmp.Compare(a.TMDB, b.TMDB))
	})
}

// Next chooses what someone could watch next from their list: at most one title of each Kind, and none without a true reason.
//
//	best     the best match that has a reason
//	same     like something they watched lately, which Because names; the last watched comes first
//	change   a change from most of what they watched lately; Because names the last three of those
//	waiting  on the list for a month or more, the oldest first
//
// list is what may be chosen, the best match first. have are the cards that keep their places, whatever fits by now. What
// is in the library goes first everywhere but in best: that can be watched tonight.
func Next(t Taste, p model.Profile, list []model.Show, have []model.Card, now time.Time) []model.Card {
	var out []model.Card
	lately := watchedLately(t, p, now)
	for _, kind := range model.NextKinds {
		if i := slices.IndexFunc(have, func(c model.Card) bool { return c.Kind == kind }); i >= 0 {
			out = append(out, have[i])
			continue
		}
		open := slices.DeleteFunc(slices.Clone(list), func(s model.Show) bool { // what has a place already, also a later one
			return slices.ContainsFunc(slices.Concat(out, have), func(c model.Card) bool { return c.TMDB == s.TMDB })
		})
		var c model.Card
		switch kind {
		case "best":
			c = bestMatch(reasons(t, p), open)
		case "same":
			c = likeLately(p, open, lately)
		case "change":
			var placed []model.Show
			for _, c := range slices.Concat(out, have) {
				placed = append(placed, t.Shows[c.TMDB])
			}
			c = unlikeLately(open, lately, placed)
		case "waiting":
			c = waitsLongest(p, open, now)
		}
		if c.TMDB != "" {
			c.Kind = kind
			out = append(out, c)
		}
	}
	return out
}

func bestMatch(from []reason, open []model.Show) model.Card {
	for _, c := range open {
		if why, ids := explain(from, c); why != "" {
			return model.Card{TMDB: c.TMDB, Why: why, Because: ids}
		}
	}
	return model.Card{}
}

func likeLately(p model.Profile, open, lately []model.Show) model.Card {
	for _, some := range byPlace(open) {
		for _, seen := range lately {
			if a := p.Entries[seen.TMDB].Answer; a.Rated() && a != model.Loved && a != model.Liked {
				continue
			}
			if i := slices.IndexFunc(some, func(c model.Show) bool { return near(seen, c) }); i >= 0 {
				return model.Card{TMDB: some[i].TMDB, Because: []string{seen.TMDB}}
			}
		}
	}
	return model.Card{}
}

// unlikeLately takes what is like the fewest of the titles watched lately, and like none of those that have a place already.
func unlikeLately(open, lately, placed []model.Show) model.Card {
	lately = slices.DeleteFunc(slices.Clone(lately), func(s model.Show) bool { return len(s.Genres) == 0 }) // nobody can tell
	for _, some := range byPlace(open) {
		var card model.Card
		fewest := (len(lately) + 1) / 2 // like half of them is no change
		for _, c := range some {
			if slices.ContainsFunc(placed, func(s model.Show) bool { return near(s, c) }) {
				continue
			}
			var from []string
			for _, seen := range lately {
				if !near(seen, c) && apart(seen, c) {
					from = append(from, seen.TMDB)
				}
			}
			if alike := len(lately) - len(from); alike < fewest {
				fewest, card = alike, model.Card{TMDB: c.TMDB, Because: from[:min(maxReasons, len(from))]}
			}
		}
		if card.TMDB != "" {
			return card
		}
	}
	return model.Card{}
}

func waitsLongest(p model.Profile, open []model.Show, now time.Time) model.Card {
	for _, some := range byPlace(open) {
		some = slices.DeleteFunc(some, func(c model.Show) bool { return now.Sub(p.Entries[c.TMDB].At) < aWhile })
		slices.SortStableFunc(some, func(a, b model.Show) int { return p.Entries[a.TMDB].At.Compare(p.Entries[b.TMDB].At) })
		if len(some) > 0 {
			return model.Card{TMDB: some[0].TMDB}
		}
	}
	return model.Card{}
}

// byPlace gives what is in the library, then what isn't, each in the order of list.
func byPlace(list []model.Show) [2][]model.Show {
	var out [2][]model.Show
	for _, s := range list {
		if s.InLibrary {
			out[0] = append(out[0], s)
		} else {
			out[1] = append(out[1], s)
		}
	}
	return out
}

// watchedLately gives the titles of this side that were really watched in the last two months, the last one first, as far
// as anything is known about them.
func watchedLately(t Taste, p model.Profile, now time.Time) []model.Show {
	var out []model.Show
	for id, s := range t.Shows {
		if at := p.Watched[id].Played; !at.IsZero() && now.Sub(at) < recently && s.Similar != nil {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b model.Show) int {
		return cmp.Or(p.Watched[b.TMDB].Played.Compare(p.Watched[a.TMDB].Played), cmp.Compare(a.TMDB, b.TMDB))
	})
	return out
}

// near says whether two titles are alike, by the same rule as for the reasons of a pick.
func near(a, b model.Show) bool {
	return len(because([]reason{{id: a.TMDB, least: fewest, like: set(a.Similar), keys: Keys(a)}}, b)) > 0
}

// apart says whether two titles are known to share no genre. Nearly every show is a drama too, so that counts only for one
// that is nothing else.
func apart(a, b model.Show) bool {
	kinds := func(s model.Show) []string {
		if some := slices.DeleteFunc(slices.Clone(s.Genres), func(g string) bool { return g == "Drama" }); len(some) > 0 {
			return some
		}
		return s.Genres
	}
	one, other := kinds(a), set(kinds(b))
	return len(one) > 0 && len(other) > 0 && !slices.ContainsFunc(one, func(g string) bool { return other[g] })
}
