package pages

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"taste/internal/model"
)

// first says whether the first visit to a side is still to come or under way: nothing was answered there yet. While its
// posters are up, what Plex tells doesn't end it: the place says "first" then, until the person goes on. Once it is over
// it comes back only for someone who opens the list again, see offer.
func (s *Pages) first(p model.Profile, side string) bool {
	here := p.On(side)
	choosing := here.Place.Tab == "first"
	if here.Met { // a place that names taps which are saved by now was on its way before that
		return choosing && !slices.ContainsFunc(here.Place.Taps, func(id string) bool { return p.Entries[id].From == "first_visit" })
	}
	for id, e := range p.Entries {
		if model.Kind(id) == side && e.Answer != "" && !(choosing && fromServer(e.From)) {
			return false
		}
	}
	return true
}

// fromServer says whether an answer came in from a media server, Plex or Jellyfin.
func fromServer(from string) bool {
	return slices.Contains([]string{"plex", "plex_episodes", "jellyfin", "jellyfin_episodes", "scrob", "scrob_episodes"}, from)
}

// offer says whether the page offers the list of the first visit again, because a side has too little to go on. With fewer
// than five picks that is when the cards are through: the next day would bring the same ones. With none it is not before the
// details of the candidates are there, because until then picks may still come. But when a day was tried for as long as
// makeDay does and is still empty, nobody has to wait any longer.
func (s *Pages) offer(p model.Profile, side string, tried bool) bool {
	d := p.On(side).Day
	n := picked(d)
	if !few(p, side) || n >= 5 || s.first(p, side) || len(s.candidates(p, side)) == 0 {
		return false
	}
	if n > 0 {
		return d.Cur >= len(d.Cards)
	}
	return tried && empty(d) || s.ready(p, side)
}

// moveTo saves the place on a side. When the person leaves the posters of the first visit without a tap, that ends it, and
// it says whether a day is wanted now: not after they only looked at the list again.
func (s *Pages) moveTo(p *model.Profile, side string, to model.Place) (over bool) {
	here := p.On(side)
	if here.Place.Tab == "first" && to.Tab != "first" && s.first(*p, side) {
		over, here.Met = !here.Met || empty(here.Day), true
	}
	here.Place = to
	return over
}

func (s *Pages) firstTaps(op string, at seat, p model.Profile, ids []string, now time.Time) reply {
	if len(ids) == 0 || len(ids) > 100 || slices.ContainsFunc(ids, func(id string) bool { return !s.known(p, id) }) {
		return no("app.trouble")
	}
	r := s.save(at.who, op, func(p *model.Profile) {
		for _, id := range ids {
			p.Entries[id] = model.Entry{Answer: model.Loved, At: now, From: "first_visit", Note: p.Entries[id].Note}
		}
		here := p.On(at.side)
		here.Met, here.Place.Tab, here.Place.Taps = true, "", nil
	})
	if r.ok {
		s.ask(at, true)
	}
	return r
}

const (
	history = 24  // titles from the person's own history to choose from
	screen  = 24  // titles the first visit begins with
	plenty  = 144 // well-known titles to choose from, a dozen at a time
)

// choice gives the titles to choose from on the first visit to a side: those that were watched, the most watched first, then well-known
// ones. What Plex has a rating for is answered already.
func choice(p model.Profile, side string, known []string) []string {
	var out []string
	for id, w := range p.Watched {
		if model.Kind(id) == side && w.Seen > 0 && p.Entries[id].Answer == "" {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		x, y := p.Watched[a], p.Watched[b]
		return cmp.Or(y.Seen-x.Seen, y.Last.Compare(x.Last), strings.Compare(a, b))
	})
	out = out[:min(history, len(out))]
	for _, id := range known {
		if p.Entries[id].Answer == "" && p.Watched[id].Seen == 0 {
			out = append(out, id)
		}
	}
	return out
}

// mix puts the best known shows first, but in every dozen at most 3 of one kind and 4 of one decade, as long as there are others.
func mix(l []model.Show) (out []string) {
	kind := func(d model.Show) string { return strings.Join(d.Genres[:min(1, len(d.Genres))], "") }
	for l = slices.Clone(l); len(l) > 0; {
		kinds, decades := map[string]int{}, map[int]int{}
		for range min(12, len(l)) {
			other := func(d model.Show) bool { return kind(d) == "" || kinds[kind(d)] < 3 }
			i := slices.IndexFunc(l, func(d model.Show) bool { return other(d) && decades[d.Year/10] < 4 })
			if i < 0 {
				i = max(0, slices.IndexFunc(l, other))
			}
			kinds[kind(l[i])]++
			decades[l[i].Year/10]++
			out, l = append(out, l[i].TMDB), slices.Delete(l, i, i+1)
		}
	}
	return out
}
