package pages

import (
	"cmp"
	"log"
	"slices"
	"time"

	"taste/internal/importer"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// seat is one person on one side of the page. A day, the wishes for it and a search belong to one.
type seat struct{ who, side string }

// person is what is kept in memory about someone. What has to last is in their profile.
type person struct {
	sides map[string]*memory

	pin         *plex.Pin
	looked      map[string]string // what was wrong with each Plex address when a code was asked for; never changed in place
	plexWanted  bool              // Plex is to be read as soon as possible
	plexTried   time.Time         // when Plex was read last, or should have been
	stopReading func()            // ends the reading that is under way, if any
	unread      bool              // their profile couldn't be read, and the log says so already
	reading     bool              // their Plex is being read, or is next in line

	told     []*told              // their pages that are about to open themselves anew
	seenIn   map[string]time.Time // the browsers they said their name in, by what each looks like
	language *string              // their own choice of one, once it was looked up

	others   []account // only with the owner: everyone else on the server, see Pages.others
	othersAt time.Time
}

// memory is what is kept about one side of one person.
type memory struct {
	asked, built int // the number of the last wish for a day, and of the one that was tried last
	force        bool
	tried        time.Time
	renewed      time.Time // when the page last said that it opens itself anew
	found        []string  // the last search
	touched      []string  // titles acted on lately
}

// at gives what is kept about someone. The caller holds mu.
func (s *Pages) at(who string) *person {
	one := s.people[who]
	if one == nil {
		one = &person{sides: map[string]*memory{}, stopReading: func() {}, seenIn: map[string]time.Time{}}
		s.people[who] = one
	}
	return one
}

// on gives what is kept about one side of someone. The caller holds mu.
func (s *Pages) on(at seat) *memory {
	one := s.at(at.who)
	if one.sides[at.side] == nil {
		one.sides[at.side] = &memory{}
	}
	return one.sides[at.side]
}

// sides gives the parts HolyArrs has switched on, shows first.
func (s *Pages) sides() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kinds
}

// seated says whether an action tells who sent it: without that nothing may happen, or it could land in anyone's answers.
// An action that leaves the side open, as the first one of a page does, gets the one looked at last.
func (s *Pages) seated(a *action) bool {
	if !store.IsPerson(a.Who) {
		return false
	}
	if a.Side == "" {
		p, _ := s.Store.Read(a.Who) // when it can't be read, nothing is done anyway
		if a.Side = cmp.Or(p.Side, "show"); !slices.Contains(s.sides(), a.Side) {
			a.Side = s.sides()[0]
		}
	}
	return slices.Contains(model.Sides, a.Side)
}

const lately = 14 * 24 * time.Hour

// active gives those who opened the page in the last 14 days, the last one first. Only they are kept up to date in the
// background, and not those whose account is gone. A profile from before visits were written down counts too. Before anyone
// came it is the owner, so that the lists for the first visit are there early.
func (s *Pages) active() []string {
	people := slices.DeleteFunc(s.Store.People(), s.gone)
	if len(people) == 0 {
		return []string{store.Owner}
	}
	opened, now := map[string]time.Time{}, s.now()
	for _, who := range people {
		p, err := s.Store.Read(who)
		s.mu.Lock()
		said := s.at(who).unread
		s.at(who).unread = err != nil
		s.mu.Unlock()
		if err != nil {
			if !said {
				log.Printf("a profile could not be read, so nothing is done for this person: %v", err)
			}
			continue
		}
		if p.Opened.IsZero() || now.Sub(p.Opened) < lately {
			opened[who] = p.Opened
		}
	}
	people = slices.DeleteFunc(people, func(who string) bool { _, ok := opened[who]; return !ok })
	slices.SortStableFunc(people, func(a, b string) int { return opened[b].Compare(opened[a]) })
	return people
}

// seats gives every side of everyone who is active.
func (s *Pages) seats() (out []seat) {
	sides := s.sides()
	for _, who := range s.active() {
		for _, side := range sides {
			out = append(out, seat{who, side})
		}
	}
	return out
}

// importFor gives the earlier ratings that wait, if any. The file with them is the owner's.
func (s *Pages) importFor(who string) *importer.Waiting {
	if who != store.Owner {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.waiting
}

func (s *Pages) addEarlier(op, who string, now time.Time) reply {
	w := s.importFor(who)
	if w == nil {
		return no("app.trouble")
	}
	r := s.save(who, op, func(p *model.Profile) { moveOn(p, func() { s.Earlier.Add(p, w, now) }) })
	if !r.ok {
		return r
	}
	if err := s.Earlier.Done(); err != nil {
		log.Printf("could not put the earlier ratings away: %v", err) // adding them again changes nothing
	}
	s.setWaiting(nil)
	s.news(who, "show") // the file holds shows only
	return r
}

func (s *Pages) setWaiting(w *importer.Waiting) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waiting = w
	if w != nil {
		for _, i := range w.Items {
			s.names[i.ID] = i.Name
		}
	}
}
