package pages

import (
	"cmp"
	"context"
	"errors"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"taste/internal/model"
	"taste/internal/queue"
	"taste/internal/watch"
)

const (
	budget = 6 * time.Second // for details a new day can't do without; the first picks must be there within 10
	best   = 150             // candidates: with the details of so many, a day is about as good as it gets
	full   = 20              // cards in a day, as in the queue
	vital  = 60              // titles of one sort that a new day waits for. These calls go past the pace of all others, so they are few
)

// due says whether a new date has begun since a side's day was made. Flying west doesn't bring a new day, but a day from
// far ahead was made while the clock was wrong.
func (s *Pages) due(p model.Profile, side string) bool {
	return !s.first(p, side) && s.past(p, p.On(side).Day.Date)
}

// past says whether something made on that date is from another day.
func (s *Pages) past(p model.Profile, date string) bool {
	now := s.now()
	return queue.Today(now, p.Zone) > date || queue.Today(now.AddDate(0, 0, 2), p.Zone) < date
}

// ask wishes for a new day. force also replaces today's.
func (s *Pages) ask(at seat, force bool) {
	s.mu.Lock()
	s.wishes++
	m := s.on(at)
	m.asked = s.wishes
	m.force = m.force || force
	s.mu.Unlock()
	wake(s.build)
}

// wish takes the oldest wish for a day that isn't being made already. n is its number, and 0 when there is none.
func (s *Pages) wish(busy map[seat]bool) (at seat, n int, force bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for who, one := range s.people {
		for side, m := range one.sides {
			if m.built < m.asked && !busy[seat{who, side}] && (n == 0 || m.asked < n) {
				at, n, force = seat{who, side}, m.asked, m.force
			}
		}
	}
	if n > 0 {
		s.on(at).force = false
	}
	return at, n, force
}

func (s *Pages) building(at seat) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.on(at)
	return m.built < m.asked
}

// await waits until that day is not being made any more.
func (s *Pages) await(ctx context.Context, at seat) {
	for {
		s.mu.Lock()
		m, made := s.on(at), s.made
		done := m.built == m.asked
		s.mu.Unlock()
		if done {
			return
		}
		select {
		case <-made:
		case <-ctx.Done():
			return
		}
	}
}

// moveOn does a change that doesn't come from the page. When it answers a card that is showing, or takes back what that asks
// about, the queue goes on. The card keeps its place in the day, so that no small picture moves. One that was answered before
// stays: the person went back to it.
func moveOn(p *model.Profile, change func()) {
	up := map[string]string{} // the card of each side
	for _, side := range model.Sides {
		up[side] = queue.Showing(p, side)
	}
	change()
	undo := p.Undo
	for side, id := range up {
		if id != "" && queue.Showing(p, side) == "" {
			queue.Skip(p, id) // it needs nothing any more, so this only moves on
		}
	}
	p.Undo = undo
}

// news says that picks made now would be different. A side without any gets them at once. Else the person is offered new ones.
func (s *Pages) news(who string, sides ...string) {
	var none []string
	s.save(who, "", func(p *model.Profile) {
		none = nil
		for _, side := range sides {
			if d := &p.On(side).Day; empty(*d) {
				d.Fresh = false
				none = append(none, side)
			} else {
				d.Fresh = true
			}
		}
	})
	for _, side := range none {
		s.ask(seat{who, side}, true)
	}
}

// outlook is how much was known when a day was made, and since.
type outlook struct {
	early     bool // too little
	had, last int
	since     time.Time
	weighed   int // see picksCameLate
}

// buildDays makes the days, those of different people and sides next to each other: one that needs hundreds of details
// must not keep the others waiting. A day made while too little was known is offered anew, once, when enough is.
func (s *Pages) buildDays(ctx context.Context) {
	days := map[seat]*outlook{}
	busy, done := map[seat]bool{}, make(chan seat) // whose day is being made: until then the outlook belongs to that
	var all sync.WaitGroup
	defer all.Wait()
	know := func(at seat) *outlook {
		if days[at] == nil {
			days[at] = &outlook{}
			s.judge(at, days[at])
		}
		return days[at]
	}
	for _, at := range s.seats() {
		know(at) // details only ever get more, so what is missing now was also missing when today was made
	}
	for {
		pause := 6 * s.tick
		for at, o := range days {
			if !busy[at] && o.early {
				pause = s.tick
			}
		}
		select {
		case <-ctx.Done():
			return
		case at := <-done:
			delete(busy, at)
		case <-s.build:
		case <-time.After(pause):
			seats := s.seats()
			maps.DeleteFunc(days, func(at seat, _ *outlook) bool { return !slices.Contains(seats, at) }) // who stays away is no reason to hurry
			for _, at := range seats {
				if !busy[at] {
					s.lookAgain(at, know(at))
				}
			}
		}
		for at, n, force := s.wish(busy); n > 0; at, n, force = s.wish(busy) {
			o := know(at)
			busy[at] = true
			all.Go(func() {
				made, thin := s.makeDay(ctx, at, force)
				if made {
					s.judge(at, o)
				}
				if thin {
					all.Go(func() { s.catchUp(ctx, at) })
				}
				s.mu.Lock()
				m := s.on(at)
				m.built, m.tried = n, s.now()
				close(s.made)
				s.made = make(chan struct{})
				s.mu.Unlock()
				wake(s.warm)
				wake(s.scores)
				select {
				case done <- at:
				case <-ctx.Done():
				}
			})
		}
	}
}

// makeDay makes one day. When it stays empty while the details of the best candidates are on their way, it is tried again
// for a minute: a movie is never picked without them, and until then nobody can say that nothing fits. A thin one, see
// buildDay, is tried again for ten seconds. It says whether the day is thin all the same.
func (s *Pages) makeDay(ctx context.Context, at seat, force bool) (made, thin bool) {
	fetch, short := true, false
	for try := range 24 {
		p, err := s.Store.Read(at.who)
		all := err != nil || s.ready(p, at.side) // before the try, because they go on coming in
		tried, again := s.buildDay(ctx, at, force, fetch)
		if !tried {
			break
		}
		made, fetch, short = true, again && try < 3, short || again
		if p, err = s.Store.Read(at.who); !again && (all || err != nil || !empty(p.On(at.side).Day)) {
			break
		}
		wake(s.warm)
		select {
		case <-ctx.Done():
		case <-time.After(s.tick / 2):
		}
	}
	p, err := s.Store.Read(at.who)
	return made, short && err == nil && picked(p.On(at.side).Day) < full/2
}

// catchUp gets the details that a thin day was missing, as soon as there is room, for a minute. Then lookAgain offers new
// picks.
func (s *Pages) catchUp(ctx context.Context, at seat) {
	for range 12 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.tick):
		}
		p, err := s.Store.Read(at.who)
		if err != nil {
			return
		}
		cx, stop := context.WithTimeout(ctx, budget)
		short := s.fetch(cx, top(vital/2, s.candidates(p, at.side)))
		stop()
		if !short {
			return
		}
	}
}

// judge notes how much is known for a side's day now.
func (s *Pages) judge(at seat, o *outlook) {
	o.since = s.now()
	if p, err := s.Store.Read(at.who); err == nil {
		have, all := s.detailed(p, at.side)
		o.early, o.had, o.last = have*10 < all*9, have, have
	}
}

// lookAgain offers new picks when more is known than when the day was made.
func (s *Pages) lookAgain(at seat, o *outlook) {
	if s.picksCameLate(at, &o.weighed) {
		s.news(at.who, at.side)
	}
	p, err := s.Store.Read(at.who)
	if err == nil && s.first(p, at.side) {
		o.early = false // no day is made there yet, and the first one is judged anew
	}
	if !o.early || err != nil {
		return
	}
	d := p.On(at.side).Day
	have, all := s.detailed(p, at.side)
	enough := have*10 >= all*9 || have > o.had && s.now().Sub(o.since) > 10*time.Minute // some details may never come
	if !enough && have > o.last && !empty(d) && picked(d) < full/2 {                    // a thin day needn't wait for nearly all
		enough = len(s.gather(p, at.side).picks) >= full/2
	}
	if enough {
		if o.early = false; empty(d) || s.differs(p, at.side) {
			s.news(at.who, at.side)
		}
	} else if have > o.last && empty(d) {
		s.ask(at, true)
	}
	o.last = have
}

// differs says whether a day made now would have a card that today's has not, or a poster of a title that isn't there at
// all. When some were answered since, the next ones would take their places: that alone is nothing new.
func (s *Pages) differs(p model.Profile, side string) bool {
	d, there, now := p.On(side).Day, today(p, side), s.gather(p, side)
	free := full - len(d.Cards)
	for _, c := range d.Cards {
		if c.Kind == "pick" && p.Entries[c.TMDB].Answer == "" {
			free++
		}
	}
	missing := func(in []string) func(model.Card) bool {
		return func(c model.Card) bool { return !slices.Contains(in, c.TMDB) }
	}
	return slices.ContainsFunc(now.picks[:min(free, len(now.picks))], missing(there[:len(d.Cards)])) ||
		slices.ContainsFunc(now.rows, func(r model.Row) bool { return slices.ContainsFunc(r.Items, missing(there)) })
}

// detailed counts the titles that matter most for a side's day and have their details: the person's own, and the best candidates.
func (s *Pages) detailed(p model.Profile, side string) (have, all int) {
	ids := append(s.own(p, side), top(best, s.candidates(p, side))...)
	return len(ids) - s.unread(ids), len(ids)
}

// ready says whether the details of nearly all of the best candidates are there.
func (s *Pages) ready(p model.Profile, side string) bool {
	ids := top(best, s.candidates(p, side))
	return 10*s.unread(ids) <= len(ids)
}

func top(n int, ids []string) []string { return ids[:min(n, len(ids))] }

// picked counts the picks of a day, on its cards and in its rows. Without any it has nothing but questions, if that.
func picked(d model.Day) int {
	ids := map[string]bool{}
	for _, c := range d.Cards {
		if c.Kind == "pick" {
			ids[c.TMDB] = true
		}
	}
	for _, r := range d.Rows {
		for _, c := range r.Items {
			ids[c.TMDB] = true
		}
	}
	return len(ids)
}

// few says whether a side has fewer than three answers: then there is hardly anything to pick from.
func few(p model.Profile, side string) bool {
	n := 0
	for id, e := range p.Entries {
		if model.Kind(id) == side && e.Answer != "" {
			n++
		}
	}
	return n < 3
}

// picksCameLate says whether today has nothing but questions although there would be picks now. weighed is how much was
// known at the last look: with nothing new since, there is no need to look closer.
func (s *Pages) picksCameLate(at seat, weighed *int) bool {
	p, err := s.Store.Read(at.who)
	d := p.On(at.side).Day
	if err != nil || empty(d) || d.Fresh || picked(d) > 0 || s.due(p, at.side) {
		return false
	}
	ids := append(s.own(p, at.side), s.candidates(p, at.side)...)
	known := 2*len(ids) - s.unread(ids)
	if known == *weighed {
		return false
	}
	*weighed = known
	now := s.gather(p, at.side)
	return len(now.picks)+len(now.rows) > 0
}

// unread counts the titles without details. Until those are there, a title is bare: Similar is nil.
func (s *Pages) unread(ids []string) (n int) {
	for _, id := range ids {
		if s.details(id).Similar == nil {
			n++
		}
	}
	return n
}

// buildDay makes the day from what is known now, when it is time or force says so. With fetch it first gets the details
// that matter most. When time runs out before they are all there, as when many people begin at once, a day with hardly any
// picks is thin. Then it isn't kept: the next try can do better.
func (s *Pages) buildDay(ctx context.Context, at seat, force, fetch bool) (tried, thin bool) {
	p, err := s.Store.Read(at.who)
	if err != nil {
		log.Printf("no new picks: %v", err)
		return false, false
	}
	if !slices.Contains(s.sidesOf(at.who), at.side) || s.first(p, at.side) || !force && !s.due(p, at.side) {
		return false, false
	}
	cx, stop := context.WithTimeout(ctx, budget)
	defer stop()
	own, short := s.own(p, at.side), false
	if fetch {
		s.fetch(cx, top(vital, own))
	}
	select {
	case <-s.listed:
	case <-cx.Done():
	}
	if fetch && few(p, at.side) { // the other side leads then
		for _, side := range s.sides() {
			if side != at.side {
				s.fetch(cx, top(vital, s.own(p, side)))
			}
		}
	}
	if fetch && (at.side == "movie" || len(own) == 0 || pull(p, own[0]) == 0) { // a movie is no pick without details, and neither is a show that only movies speak for
		next := top(vital, s.candidates(p, at.side))
		few := top(vital/2, next)
		quick, enough := context.WithTimeout(cx, 2*time.Second)
		short = s.fetch(cx, few)        // enough for a day
		s.fetch(quick, next[len(few):]) // better picks, unless HolyArrs is slow or busy
		enough()
	}
	if ctx.Err() != nil {
		return false, false
	}
	// The queue first counts what was left without an answer, so that the shows that rest from today on aren't chosen.
	var day gathered
	now := s.now()
	for posters := true; ; posters = false {
		counted := p
		some := queue.Leave(&counted, at.side, now, posters)
		if day = s.gather(counted, at.side); !some || len(day.picks) >= queue.Enough {
			break
		}
	}
	if short && len(day.picks) < full/2 {
		return true, true
	}
	// Names that came after the day was up would stay English until the next visit.
	next := p
	next.On(at.side).Day = model.Day{Cards: slices.Concat(day.questions, day.picks[:min(full, len(day.picks))]), Rows: day.rows}
	names, enough := context.WithTimeout(ctx, 2*time.Second)
	defer enough()
	s.nameNow(names, next, inTurn(onCards(next.On(at.side).Day)))
	s.save(at.who, "", func(p *model.Profile) {
		queue.Build(p, at.side, day.picks, day.rows, day.questions, now)
		p.On(at.side).Met = true
	})
	return true, false
}

// gathered is what a day can be made of.
type gathered struct {
	picks, questions []model.Card
	rows             []model.Row
}

// weigh gives a profile as the engine needs it, the person's own titles of both sides, because each side also tells
// something about the other, and what to ask about on one side.
func (s *Pages) weigh(p model.Profile, side string) (read model.Profile, known map[string]model.Show, questions []model.Card) {
	p.Entries, p.Watched = maps.Clone(p.Entries), maps.Clone(p.Watched) // both are changed below, for the engine only
	known = map[string]model.Show{}
	for _, id := range slices.Concat(s.own(p, "show"), s.own(p, "movie")) {
		if d := s.details(id); d.Name != "" {
			known[id] = d
		}
	}
	maps.DeleteFunc(p.Entries, func(_ string, e model.Entry) bool { return e.Answer == "" }) // only a note
	questions = ask(p, side, known, s.now())
	for _, q := range questions {
		if w := p.Watched[q.TMDB]; q.Kind == "what" { // the page says they stopped, so it can't say they couldn't
			w.Binged = false
			p.Watched[q.TMDB] = w
		}
	}
	return p, known, questions
}

// gather finds picks, rows and questions for one side with what is known now.
func (s *Pages) gather(p model.Profile, side string) (g gathered) {
	p, known, questions := s.weigh(p, side)
	g.questions = questions
	var candidates []model.Show
	for _, id := range s.candidates(p, side) {
		if d := s.details(id); d.Name != "" {
			candidates = append(candidates, d)
		}
	}
	g.picks, g.rows = s.pick(p, side, known, candidates)
	return g
}

// ask finds what to ask about titles of a side that were watched, the last watched first.
func ask(p model.Profile, side string, known map[string]model.Show, now time.Time) []model.Card {
	var out []model.Card
	zone, err := time.LoadLocation(p.Zone)
	if err != nil {
		zone = time.UTC
	}
	for id, w := range p.Watched {
		if model.Kind(id) != side {
			continue
		}
		var e *model.Entry
		if x, ok := p.Entries[id]; ok {
			e = &x
		}
		kind := ""
		if side == "movie" {
			kind = watch.AskMovie(w, e, now, zone)
		} else {
			kind = watch.Ask(w, e, now)
		}
		if kind != "" && known[id].Name != "" {
			out = append(out, model.Card{TMDB: id, Kind: kind})
		}
	}
	slices.SortFunc(out, func(a, b model.Card) int {
		return cmp.Or(p.Watched[b.TMDB].Last.Compare(p.Watched[a.TMDB].Last), strings.Compare(a.TMDB, b.TMDB))
	})
	return out
}

// own gives the titles of a side this person did something with, those that say most first.
func (s *Pages) own(p model.Profile, side string) []string {
	var out []string
	for id, e := range p.Entries {
		if model.Kind(id) == side && e.Answer != "" {
			out = append(out, id)
		}
	}
	for id, w := range p.Watched {
		if model.Kind(id) == side && p.Entries[id].Answer == "" && w.Seen > 0 {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(pull(p, b)-pull(p, a), p.Watched[b].Last.Compare(p.Watched[a].Last), strings.Compare(a, b))
	})
	return out
}

// fetch gets missing details, as many as fit in the time, and says whether that was too short for all.
func (s *Pages) fetch(ctx context.Context, ids []string) bool {
	var short atomic.Bool
	line := make(chan string)
	var all sync.WaitGroup
	for range 3 {
		all.Go(func() {
			for id := range line {
				if _, err := s.Shows.Show(ctx, id); errors.Is(err, context.DeadlineExceeded) {
					short.Store(true)
				}
			}
		})
	}
	for _, id := range ids {
		if ctx.Err() == nil && s.details(id).Similar == nil {
			line <- id
		}
	}
	close(line)
	all.Wait()
	return short.Load() || ctx.Err() != nil
}

// bingedShow says whether the person couldn't stop watching a show and never said they didn't like it.
func bingedShow(p model.Profile, id string) bool {
	a := p.Entries[id].Answer
	return p.Watched[id].Binged && a != model.Disliked && a != model.Dropped && a != model.NotForMe
}

// pull says how much a title counts for those that are similar to it.
func pull(p model.Profile, id string) int {
	switch a := p.Entries[id].Answer; {
	case a == model.Loved:
		return 1000
	case a == model.Liked || bingedShow(p, id):
		return 1
	}
	return 0
}

// candidates gives what could be picked on a side: titles similar to loved, liked and binged ones, those linked to the most loved ones first,
// then the well-rated ones, then what is in the library. While there are only few answers, well-known ones come last. Of a
// series of films the next one stands for all. Nothing that was answered, watched, or passed over too often.
func (s *Pages) candidates(p model.Profile, side string) []string {
	links := map[string]int{}
	for _, id := range s.own(p, side) {
		if n := pull(p, id); n > 0 {
			for _, x := range s.details(id).Similar {
				links[x] += n
			}
		}
	}
	out := slices.SortedFunc(maps.Keys(links), func(a, b string) int { return cmp.Or(links[b]-links[a], strings.Compare(a, b)) })
	known := few(p, side) && !s.first(p, side) // nobody needs them while the person is still choosing
	s.mu.Lock()
	out = slices.Concat(out, s.explore[side], slices.Sorted(maps.Keys(s.owned)))
	if known {
		out = append(out, s.popular[side]...)
	}
	s.mu.Unlock()
	if side == "movie" { // before any is left out: a film that rests holds back those after it
		for i, id := range out {
			out[i] = s.upNext(p, id)
		}
	}
	seen, now := map[string]bool{}, s.now()
	return slices.DeleteFunc(out, func(id string) bool {
		again := seen[id]
		seen[id] = true
		return again || model.Kind(id) != side || p.Entries[id].Answer != "" || p.Watched[id].Seen > 0 || now.Before(p.Rests[id].Until)
	})
}

// upNext gives the first film of a movie's series that this person hasn't seen or rated, by the same rule as the engine's.
// It is the movie itself when there is no series, or nobody knows of one yet.
func (s *Pages) upNext(p model.Profile, id string) string {
	series := s.details(id).Series
	if i := slices.IndexFunc(series, func(x string) bool { return p.Watched[x].Seen == 0 && !p.Entries[x].Answer.Rated() }); i >= 0 {
		return series[i]
	}
	return id
}
