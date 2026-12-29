package pages

import (
	"context"
	"log"
	"slices"
	"time"

	"taste/internal/model"
)

// runErrands keeps the lists up to date that HolyArrs has to be asked for: which sides there are, the library, extra
// candidates, well-known titles for a first visit, and earlier ratings.
func (s *Pages) runErrands(ctx context.Context) {
	var looked time.Time
	for round := 0; ; round++ {
		s.mu.Lock()
		opened := s.opened || round == 0
		s.opened = false
		s.mu.Unlock()
		if kinds, err := s.Shows.Parts(ctx); err == nil && len(kinds) > 0 {
			s.mu.Lock()
			s.kinds = kinds
			s.mu.Unlock()
		}
		for _, at := range s.seats() {
			if p, err := s.Store.Read(at.who); err == nil && (s.first(p, at.side) || few(p, at.side)) {
				s.wellKnown(ctx, at.side) // before the other lists: a new person is looking at an empty page
				wake(s.warm)
			}
		}
		s.lists(ctx, opened)
		if round == 0 {
			close(s.listed)
		}
		if now := s.now(); opened && now.Sub(looked) > time.Minute { // a page that waits asks every few seconds
			looked = now
			s.findEarlier(ctx)
		}
		wake(s.warm)
		select {
		case <-ctx.Done():
			return
		case <-s.errand:
		case <-time.After(6 * s.tick):
		}
	}
}

// begun waits until the first errands are done: before that nobody knows which sides there are.
func (s *Pages) begun(ctx context.Context) bool {
	select {
	case <-s.listed:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *Pages) lists(ctx context.Context, opened bool) {
	now := s.now()
	s.mu.Lock()
	library := now.Sub(s.ownedAt)
	s.mu.Unlock()
	if library > 30*time.Minute || opened && library > 5*time.Minute {
		if owned, err := s.Shows.Owned(ctx); err == nil {
			s.mu.Lock()
			s.owned, s.ownedAt = owned, now
			s.mu.Unlock()
		}
	}
	for _, kind := range s.sides() {
		s.mu.Lock()
		old := now.Sub(s.exploreAt[kind]) > 12*time.Hour
		s.mu.Unlock()
		if !old {
			continue
		}
		if l, err := s.Shows.Explore(ctx, kind); err == nil {
			s.mu.Lock()
			s.explore[kind], s.exploreAt[kind] = idsOf(l), now
			s.mu.Unlock()
		}
	}
}

func idsOf(l []model.Show) []string {
	out := []string{}
	for _, d := range l {
		out = append(out, d.TMDB)
	}
	return out
}

// wellKnown gets the well-known titles for the first visit to a side.
func (s *Pages) wellKnown(ctx context.Context, kind string) {
	s.mu.Lock()
	there := len(s.popular[kind]) > 0
	s.mu.Unlock()
	if there {
		return
	}
	l, err := s.Shows.WellKnown(ctx, kind)
	if err != nil {
		return
	}
	out := mix(l)
	s.mu.Lock()
	s.popular[kind] = out[:min(plenty, len(out))]
	s.mu.Unlock()
}

func (s *Pages) findEarlier(ctx context.Context) {
	s.mu.Lock()
	there := s.waiting != nil
	s.mu.Unlock()
	if there {
		return
	}
	w, err := s.Earlier.Find(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("could not read the earlier ratings: %v", err)
		}
		return
	}
	s.setWaiting(w)
}

// warmUp has details fetched ahead, so the next day is made from full ones. Only a few shows are on their way at any time:
// with each one that comes in it gets clearer which matter most, and HolyArrs allows 600 calls a minute in all.
func (s *Pages) warmUp(ctx context.Context) {
	const few = 10
	var line, sent []string // sent: on their way
	for round := 1; ; round++ {
		now := s.now()
		s.mu.Lock()
		late := map[string]bool{} // it won't come any more
		for _, id := range sent {
			late[id] = now.Sub(s.warmed[id]) > time.Minute
		}
		s.mu.Unlock()
		sent = slices.DeleteFunc(sent, func(id string) bool { return late[id] || s.details(id).Similar != nil })
		if n := min(few-len(sent), len(line)); n > 0 {
			s.Shows.Warm(ctx, line[:n])
			sent = append(sent, line[:n]...)
			line = line[n:]
		}
		var next <-chan time.Time
		if len(line) > 0 {
			next = time.After(s.tick / 5)
		}
		select {
		case <-ctx.Done():
			return
		case <-next:
			if round%5 == 0 {
				line = s.unwarmed(line)
			}
		case <-s.warm:
			line = s.unwarmed(line)
		}
	}
}

// detailsNow gets the details of a title someone just answered, past the line of all others: it may be one they only just
// found, and next they choose its seasons, or write a note that counts by its themes.
func (s *Pages) detailsNow(id string) {
	if s.details(id).Similar != nil {
		return
	}
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), s.patience)
		defer stop()
		_, _ = s.Shows.ShowNow(ctx, id)
	}()
}

// inTurn deals one title from each list after the other, each title once, so that a long list keeps no other waiting.
func inTurn(lists ...[]string) (out []string) {
	seen, lists := map[string]bool{}, slices.Clone(lists)
	for more := true; more; {
		more = false
		for i, l := range lists {
			for len(l) > 0 && seen[l[0]] {
				l = l[1:]
			}
			if len(l) > 0 {
				seen[l[0]], more = true, true
				out, l = append(out, l[0]), l[1:]
			}
			lists[i] = l
		}
	}
	return out
}

// unwarmed lists the titles to fetch, for everyone in turn: the ones on the page, then those that say most about the
// person, the best candidates, and the rest of both, which can be a thousand; bare ones first.
// line is what hasn't been handed over from the last list.
func (s *Pages) unwarmed(line []string) []string {
	var wanted, there [][]string // what has its details takes nobody's turn from what hasn't
	for _, at := range s.seats() {
		if p, err := s.Store.Read(at.who); err == nil {
			own, next := s.needed(p, at.side), s.candidates(p, at.side)
			var bare, full []string
			for _, id := range slices.Concat(today(p, at.side), top(vital, own), top(best, next), own, next) {
				if s.details(id).Similar == nil {
					bare = append(bare, id)
				} else {
					full = append(full, id)
				}
			}
			wanted, there = append(wanted, bare), append(there, full)
		}
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range line { // still waiting, so not fetched
		delete(s.warmed, id)
	}
	pass := func(ids []string, rest time.Duration) (out []string) {
		for _, id := range ids {
			if at, ok := s.warmed[id]; !ok || now.Sub(at) > rest {
				s.warmed[id] = now
				out = append(out, id)
			}
		}
		return out
	}
	return append(pass(inTurn(wanted...), 10*time.Minute), pass(inTurn(there...), 24*time.Hour)...) // full ones may be a month old
}

// needed lists the titles a side's picks are made from. On a first visit that is what was tapped, then what is on the screen.
func (s *Pages) needed(p model.Profile, side string) []string {
	own := s.own(p, side)
	if !s.first(p, side) {
		return own
	}
	s.mu.Lock()
	l := choice(p, side, s.popular[side])
	s.mu.Unlock()
	return slices.Concat(p.On(side).Place.Taps, l[:min(screen, len(l))], own)
}
