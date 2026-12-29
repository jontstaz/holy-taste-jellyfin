package pages

import (
	"maps"
	"reflect"
	"slices"
	"time"

	"taste/internal/engine"
	"taste/internal/model"
	"taste/internal/queue"
)

// So many titles on a list are easy to choose from. Only with more the page says what to watch next.
const fewToWatch = 5

// nextCard is a card of what to watch next.
type nextCard struct {
	model.Card
	Since string `json:"since"` // when its title came on the list
}

// toWatch gives the list of a side, the best match first, with what the engine knows about the person.
func (s *Pages) toWatch(p model.Profile, side string) (model.Profile, engine.Taste, []model.Show) {
	p, known, _ := s.weigh(p, side)
	s.mu.Lock()
	owned := s.owned
	s.mu.Unlock()
	var list []model.Show
	for _, id := range slices.Sorted(maps.Keys(p.Entries)) {
		if model.Kind(id) != side || !queue.Waits(&p, id) {
			continue
		}
		d := s.details(id)
		if owned != nil {
			d.InLibrary = owned[id] // newer than the kept details
		}
		list = append(list, d)
	}
	t := engine.Read(p, known, side)
	return p, t, engine.ByMatch(t, p, list)
}

// ahead sees to what to watch next. A new day begins with a visit, as it does for the picks. In between only what is free
// gets a title, because the list grew, or one left it. The page shows that when the person comes back to the tab.
func (s *Pages) ahead(at seat, visit bool) {
	p, err := s.Store.Read(at.who)
	if err != nil {
		return // whoever needs the profile says so
	}
	was := p.On(at.side).Next
	if s.plan(&p, at.side, visit); !reflect.DeepEqual(was, p.On(at.side).Next) {
		s.save(at.who, "", func(p *model.Profile) { s.plan(p, at.side, visit) })
	}
}

func (s *Pages) plan(p *model.Profile, side string, visit bool) {
	n, now := &p.On(side).Next, s.now()
	read, t, list := s.toWatch(*p, side)
	if len(list) <= fewToWatch {
		*n = model.Next{Rests: n.Rests}
		return
	}
	if n.Date == "" || visit && s.past(*p, n.Date) {
		queue.Turn(p, side, now)
	}
	open := slices.DeleteFunc(slices.Clone(list), func(c model.Show) bool {
		return p.Requested[c.TMDB] != "" && !c.InLibrary || now.Before(n.Rests[c.TMDB].Until)
	})
	have := queue.Next(p, side)
	for _, c := range engine.Next(t, read, open, have, now) {
		if !slices.ContainsFunc(have, func(h model.Card) bool { return h.Kind == c.Kind }) {
			n.Cards = append(n.Cards, c)
		}
	}
}

// listOf gives the list for the page, in the library first and then the best match first, and what to watch next.
func (s *Pages) listOf(p model.Profile, side string) (want []string, next []nextCard) {
	_, _, all := s.toWatch(p, side)
	want, next = []string{}, []nextCard{}
	for _, here := range []bool{true, false} {
		for _, d := range all {
			if d.InLibrary == here {
				want = append(want, d.TMDB)
			}
		}
	}
	if len(want) > fewToWatch {
		for _, c := range queue.Next(&p, side) {
			c.Because = list(c.Because)
			next = append(next, nextCard{c, p.Entries[c.TMDB].At.Format(time.RFC3339)})
		}
	}
	return want, next
}
