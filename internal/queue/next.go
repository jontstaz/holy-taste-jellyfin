package queue

import (
	"cmp"
	"slices"
	"time"

	"taste/internal/model"
)

const (
	ignored = 7  // so many days on screen without anything done, then a title makes room for the next one
	away    = 14 // days
)

// Waits says whether a title is on the list to watch. What is mostly watched has left it.
func Waits(p *model.Profile, id string) bool {
	return p.Entries[id].Answer == model.Want && !p.Watched[id].Most()
}

// Next gives the cards of what to watch next on a side, in the order of model.NextKinds: of each kind the first whose
// title is still on the list. A later one took its place when it was taken off, and steps back when it returns.
func Next(p *model.Profile, side string) []model.Card {
	var out []model.Card
	for _, c := range p.On(side).Next.Cards {
		taken := func(o model.Card) bool { return o.Kind == c.Kind || o.TMDB == c.TMDB }
		if Waits(p, c.TMDB) && !slices.ContainsFunc(out, taken) {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b model.Card) int {
		return cmp.Compare(slices.Index(model.NextKinds, a.Kind), slices.Index(model.NextKinds, b.Kind))
	})
	return out
}

// Turn begins a new day of what to watch next, with every place free. What was on screen the day before, and wasn't
// requested, counts as left alone. After the seventh time it rests. It stays on the list all the while.
func Turn(p *model.Profile, side string, now time.Time) {
	n, today, rests := &p.On(side).Next, Today(now, p.Zone), map[string]model.Rest{}
	for id, r := range n.Rests {
		if Waits(p, id) && (r.Until.IsZero() || now.Before(r.Until)) {
			rests[id] = r
		}
	}
	if n.Seen {
		for _, c := range Next(p, side) {
			if p.Requested[c.TMDB] != "" {
				continue
			}
			r := rests[c.TMDB]
			if r.Passed++; r.Passed >= ignored {
				r = model.Rest{Until: midnight(p, today).AddDate(0, 0, away)}
			}
			rests[c.TMDB] = r
		}
	}
	*n = model.Next{Date: today, Rests: rests}
}
