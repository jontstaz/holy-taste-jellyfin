package pages

import (
	"context"
	"slices"
	"strings"
	"time"

	"taste/internal/lang"
	"taste/internal/model"
	"taste/internal/queue"
	"taste/internal/store"
)

// hello answers a page that was opened, or that looks how things are. A new day starts only with a visit after the date
// has moved on, and only on the side that is visited. It is a visit too when someone comes back to a page that
// was left open. It is none when the page opened itself anew, such as for another language: that doesn't change the picks,
// also not after midnight, and doesn't read Plex again.
//
// A page that opens as somebody because of a key says so, see goesOn. A quiet one, or one that doesn't open, only says what
// some keys are to it, see hear. That is no visit.
func (s *Pages) hello(ctx context.Context, at seat, p model.Profile, a action) reply {
	if a.Taken != "" && (a.Quiet || !a.Open) {
		s.hear(strings.Fields(a.Taken), a.Open)
		return yes
	}
	if a.Taken != "" && !s.goesOn(ctx, at.who, a.Taken) {
		return no("who.again")
	}
	if a.Open {
		if s.gone(at.who) { // they joined after the names were asked for
			s.mu.Lock()
			s.at(store.Owner).othersAt = time.Time{}
			s.mu.Unlock()
			s.others(ctx)
		}
		s.remember(at.who, a.Looks)
	}
	zone, speaks, open := a.Zone, a.Speaks, a.Open
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
		zone = p.Zone
	}
	if !lang.Has(speaks) {
		speaks = p.Speaks
	}
	now := s.now()
	s.mu.Lock()
	visit := now.Sub(s.on(at).renewed) > time.Minute
	s.mu.Unlock()
	r := reply{ok: true, notice: p.Notice}
	old := visit && p.On(at.side).Place.Said != "" // a message from the last visit
	came := open && queue.Today(now, zone) != queue.Today(p.Opened, zone)
	if old || came || open && p.Side != at.side || zone != p.Zone || speaks != p.Speaks || p.Notice != "" {
		change := func(p *model.Profile) {
			if p.Zone, p.Speaks, p.Notice = zone, speaks, ""; open {
				p.Side = at.side
			}
			if came { // for the first time today
				p.Opened = now
				for _, side := range model.Sides { // the day begins with what to watch next, not in the middle of the whole list
					if place := &p.On(side).Place; place.Filter == "whole" {
						place.Filter, place.Scroll = "", 0
					}
				}
			}
			if place := &p.On(at.side).Place; old {
				place.Said, place.About = "", ""
			}
		}
		// When this can't be saved the page still opens: with a full disk there is a lot left to read.
		s.save(at.who, "", change)
		change(&p)
	}
	s.mu.Lock()
	s.opened = true
	one, m := s.at(at.who), s.on(at)
	again := m.built == m.asked && now.Sub(m.tried) > time.Minute // a try that found nothing isn't repeated at once
	newDay := again && (visit && open || empty(p.On(at.side).Day))
	plexToo := visit && now.Sub(one.plexTried) > 5*time.Minute && p.Plex.Token != "" && p.Plex.Problem != "plex.problem.signin"
	s.mu.Unlock()
	if plexToo {
		s.wantPlex(at.who)
	}
	wake(s.errand)
	cx, stop := context.WithTimeout(ctx, min(s.patience, 2*time.Second)) // what the page may wait for in all
	defer stop()
	if newDay && s.due(p, at.side) {
		s.ask(at, false)
		s.await(cx, at) // else yesterday's picks would be swapped under the person's hands
		if made, err := s.Store.Read(at.who); err == nil {
			p = made
		}
	}
	// Just after a start, shows that only a list told about have no name yet. The list comes first, so this is short.
	if slices.ContainsFunc(today(p, at.side), func(id string) bool { return s.details(id).Name == "" }) {
		select {
		case <-s.listed:
		case <-cx.Done():
		}
	}
	if visit {
		s.ahead(at, open)
	}
	if open {
		s.nameNow(cx, p, s.onPage(p, at))
		wake(s.naming)
	}
	s.onScreen(at, p.On(at.side).Place.Tab)
	return r
}

// onScreen notes that For you or the list is on the screen: only what was seen can count as left alone. It looks at the
// profile as it is now, because a new day may have been saved a moment ago.
func (s *Pages) onScreen(at seat, tab string) {
	if !slices.Contains([]string{"", "you", "want"}, tab) {
		return
	}
	see := func(p *model.Profile) bool {
		side := p.On(at.side)
		seen, there := &side.Day.Seen, !empty(side.Day)
		if tab == "want" {
			seen, there = &side.Next.Seen, len(side.Next.Cards) > 0
		}
		news := there && !*seen
		*seen = *seen || news
		return news
	}
	if p, err := s.Store.Read(at.who); err == nil && see(&p) {
		s.save(at.who, "", func(p *model.Profile) { see(p) })
	}
}

// place saves where the page was. That side is also the one to begin with next time.
func (s *Pages) place(at seat, a action) reply {
	if a.Place == nil || !fits(*a.Place) {
		return no("app.trouble")
	}
	if a.Again {
		s.mu.Lock()
		s.on(at).renewed = s.now()
		s.mu.Unlock()
	}
	over := false
	r := s.save(at.who, "", func(p *model.Profile) { p.Side, over = at.side, s.moveTo(p, at.side, *a.Place) })
	if over {
		s.ask(at, true) // they went on without a tap, and what they watched is enough for picks
	}
	if len(a.Place.Taps) > 0 {
		wake(s.warm) // the first picks come from the details of what was tapped
	}
	if a.Place.Tab != "" {
		s.onScreen(at, a.Place.Tab)
	}
	if a.Again {
		s.tell(at.who, a.Looks) // last, because the time begins now
	}
	return r
}

// fits keeps nonsense out of the saved place.
func fits(p model.Place) bool {
	return slices.Contains([]string{"", "you", "want", "mine", "first"}, p.Tab) && letters(p.Filter) <= 40 && letters(p.Words) <= 200 && letters(p.Focus) <= 200 && letters(p.Said) <= 500 && (p.Open == "" || model.IsID(p.Open)) && (p.About == "" || model.IsID(p.About)) && len(p.Rails) <= 50 && len(p.Taps) <= 100 && !slices.ContainsFunc(p.Taps, func(id string) bool { return !model.IsID(id) })
}
