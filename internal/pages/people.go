package pages

import (
	"cmp"
	"context"
	"log"
	"maps"
	"slices"
	"time"

	"taste/internal/hook"
	"taste/internal/importer"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// seat is one person on one side of the page. A day, the wishes for it and a search belong to one.
type seat struct{ who, side string }

// person is what is kept in memory about someone. What has to last is in their profile.
type person struct {
	sides  map[string]*memory
	hidden []string // the sides HolyArrs hides from them, by its last word; never changed in place

	pin          *plex.Pin
	codes        *codeSet          // Quick Connect codes that wait in Jellyfin servers, while someone types them there
	lookedJ      map[string]string // what was wrong with each Jellyfin address when a code was asked for; never changed in place
	jfWanted     bool              // Jellyfin is to be read as soon as possible
	jfTried      time.Time         // when Jellyfin was read last, or should have been
	stopJellyfin func()            // ends the reading of Jellyfin that is under way, if any
	jfReading    bool              // their Jellyfin is being read, or is next in line
	scrobCodes   *scrobCodeSet     // codes that wait in Scrob instances, while someone approves them
	lookedS      map[string]string // what was wrong with each Scrob address when a code was asked for; never changed in place
	scrobWanted  bool              // Scrob is to be read as soon as possible
	scrobTried   time.Time         // when Scrob was read last, or should have been
	stopScrob    func()            // ends the reading of Scrob that is under way, if any
	scrobReading bool              // their Scrob is being read, or is next in line
	looked       map[string]string // what was wrong with each Plex address when a code was asked for; never changed in place
	plexWanted   bool              // Plex is to be read as soon as possible
	plexTried    time.Time         // when Plex was read last, or should have been
	stopReading  func()            // ends the reading that is under way, if any
	unread       bool              // their profile couldn't be read, and the log says so already
	reading      bool              // their Plex is being read, or is next in line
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
		one = &person{sides: map[string]*memory{}, stopReading: func() {}, stopJellyfin: func() {}, stopScrob: func() {}}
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

// sidesOf gives the sides someone may see, and there may be none. After a start nobody has any hidden until they come: all
// that can happen before is that picks are made which they don't get to see.
func (s *Pages) sidesOf(who string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	hidden := s.at(who).hidden
	return slices.DeleteFunc(slices.Clone(s.kinds), func(side string) bool { return slices.Contains(hidden, side) })
}

// hidden gives the sides HolyArrs hides from someone.
func (s *Pages) hidden(who string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.at(who).hidden
}

// looking gives the person HolyArrs says is looking, see whose, and notes what it hides from them.
func (s *Pages) looking(v hook.Viewer) string {
	who := whose(v)
	if who == "" {
		return ""
	}
	hidden := slices.DeleteFunc(slices.Clone(model.Sides), func(side string) bool { return !slices.Contains(v.Hidden, side+"s") }) // it says shows and movies here
	s.mu.Lock()
	defer s.mu.Unlock()
	s.at(who).hidden = hidden
	return who
}

// whose gives the person HolyArrs says is looking, or "" when it doesn't say.
func whose(v hook.Viewer) string {
	switch {
	case v.ID <= 0:
		return ""
	case v.Owner:
		return store.Owner
	}
	return store.Person(v.ID)
}

// off says that a side is switched off in HolyArrs. For someone it is hidden from it is the same.
var off = map[string]string{"show": "line.search_off", "movie": "line.search_off.movie"}

// seated gives an action to who sent it, and says why it can't be done, if it can't: not without a person, or it could land
// in anyone's answers, and not on a side that is hidden from them. An action that leaves the side open, as the first one of
// a page does, gets the one looked at last.
func (s *Pages) seated(a *action, who string) (say string) {
	if a.Who = who; who == "" {
		return "app.trouble"
	}
	if a.Side == "" {
		p, _ := s.Store.Read(a.Who) // when it can't be read, nothing is done anyway
		sides := s.sidesOf(who)
		if a.Side = cmp.Or(p.Side, "show"); !slices.Contains(sides, a.Side) && len(sides) > 0 {
			a.Side = sides[0]
		}
	}
	if !slices.Contains(model.Sides, a.Side) {
		return "app.trouble"
	}
	if slices.Contains(s.hidden(who), a.Side) {
		return off[a.Side]
	}
	return ""
}

const lately = 14 * 24 * time.Hour

// active gives those who opened the page in the last 14 days, the last one first. Only they are kept up to date in the
// background, and not those whose account is gone. A profile from before visits were written down counts too. Before anyone
// came it is the owner, so that the lists for the first visit are there early.
func (s *Pages) active() []string {
	s.mu.Lock()
	left := maps.Clone(s.left)
	s.mu.Unlock()
	people := slices.DeleteFunc(s.Store.People(), func(who string) bool { return left[who] })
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

// whoLeft asks HolyArrs for the accounts there are, and notes who has a profile but no account any more. Their Plex and
// Jellyfin sign-ins go then. Their answers stay: an account that is only switched off isn't named either, and may come back. When HolyArrs
// doesn't answer, what it said before stays.
func (s *Pages) whoLeft(ctx context.Context) {
	cx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	there, err := s.Shows.Users(cx)
	if err != nil {
		return
	}
	left := map[string]bool{}
	for _, who := range s.Store.People() {
		if who != store.Owner && !slices.ContainsFunc(there, func(a model.Account) bool { return store.Person(a.ID) == who }) {
			left[who] = true
		}
	}
	s.mu.Lock()
	s.left = left
	s.mu.Unlock()
	for who := range maps.Clone(left) { // whoever opens the page meanwhile is taken out of it
		if p, err := s.Store.Read(who); err == nil && (p.Plex.Token != "" || jellyfinConnected(p.Jellyfin) || scrobConnected(p.Scrob)) {
			s.disconnect("", who)
			s.disconnectJellyfin("", who)
			s.disconnectScrob("", who)
		}
	}
}

// seats gives every side of everyone who is active, without those hidden from them.
func (s *Pages) seats() (out []seat) {
	for _, who := range s.active() {
		for _, side := range s.sidesOf(who) {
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
