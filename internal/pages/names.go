package pages

import (
	"context"
	"slices"
	"strings"
	"time"

	"taste/internal/lang"
	"taste/internal/model"
)

// Names and descriptions of shows come from HolyArrs in the language of the page, one more call for each show that is on
// it. Only state puts them in, on their way to the page. The picks and everything else here know the English ones only.

// speaks gives the language that names are wanted in, or "" when that is English.
func speaks(p model.Profile) string {
	if p.Speaks == "en" || !lang.Has(p.Speaks) {
		return ""
	}
	return p.Speaks
}

// onPage lists the titles on the page, those that are looked at first in front: the card that is up and its reasons lead,
// or the person's own shows when they were in another tab.
func (s *Pages) onPage(p model.Profile, at seat) []string {
	const some = 12 // of a search: about what fits on the screen
	ids, tab, first := onCards(p.On(at.side).Day), p.On(at.side).Place.Tab, s.first(p, at.side)
	s.mu.Lock()
	m := s.on(at)
	ids = append(append(ids, m.found[:min(some, len(m.found))]...), m.touched...)
	if first {
		ids = append(ids, choice(p, at.side, s.popular[at.side])...)
	}
	s.mu.Unlock()
	if own := s.own(p, at.side); tab == "mine" || tab == "want" {
		ids = append(own, ids...)
	} else {
		ids = append(ids, own...)
	}
	return inTurn(ids)
}

// onCards lists the titles of a day and their reasons, from the card that is up on.
func onCards(d model.Day) (ids []string) {
	cards := func(l []model.Card) {
		for _, c := range l {
			ids = append(append(ids, c.TMDB), c.Because...)
		}
	}
	cur := min(max(d.Cur, 0), len(d.Cards))
	cards(d.Cards[cur:])
	cards(d.Cards[:cur])
	for _, r := range d.Rows {
		cards(r.Items)
	}
	return ids
}

// nameless gives the titles of a list that HolyArrs can still be asked about, in the page's language.
func (s *Pages) nameless(p model.Profile, ids []string) (out []string) {
	l := speaks(p)
	if l == "" {
		return nil
	}
	sides := s.sides()
	for _, id := range ids {
		if _, asked := s.Shows.Words(l, id); !asked && slices.Contains(sides, model.Kind(id)) {
			out = append(out, id)
		}
	}
	return out
}

// nameNow gets the names of the first few shows of a list while someone waits. What isn't there in time comes in the background.
func (s *Pages) nameNow(ctx context.Context, p model.Profile, ids []string) {
	const few = 60
	if ids = s.nameless(p, ids); len(ids) > 0 {
		s.Shows.TranslateNow(ctx, speaks(p), ids[:min(few, len(ids))])
	}
}

// followNames gets the other names, a few at a time and for everyone in turn, so that the details and the ratings get
// their turn in between.
func (s *Pages) followNames(ctx context.Context) {
	const some = 12                 // for everybody together
	asked := map[string]time.Time{} // by language and title: one that got no answer waits for a while
	if !s.begun(ctx) {
		return
	}
	for {
		pause, now, wanted := 6*s.tick, s.now(), [][]string{}
		for _, at := range s.seats() {
			p, err := s.Store.Read(at.who)
			if err != nil {
				continue
			}
			var line []string
			for _, id := range s.nameless(p, s.onPage(p, at)) {
				key := speaks(p) + " " + id
				if at, before := asked[key]; !before || now.Sub(at) > 10*time.Minute {
					line = append(line, key)
				}
			}
			wanted = append(wanted, line)
		}
		lines := map[string][]string{} // by language
		for _, key := range top(some, inTurn(wanted...)) {
			asked[key] = now
			l, id, _ := strings.Cut(key, " ")
			lines[l] = append(lines[l], id)
			pause = s.tick / 2
		}
		for l, ids := range lines {
			s.Shows.Translate(ctx, l, ids)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.naming:
		case <-time.After(pause):
		}
	}
}
