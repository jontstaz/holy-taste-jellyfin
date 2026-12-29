// Package queue decides what a person sees today, and what comes next. Each side has a day of its own; the side of a
// single title follows from its id.
package queue

import (
	"maps"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // the place addons run in may have no list of time zones

	"taste/internal/model"
)

const (
	most    = 20 // cards a day
	set     = 5  // cards in a set
	passes  = 3  // so many skips or ignored days, then a rest
	rowDays = 7  // so many days in the rows, then a rest
	rest    = 30 // days
)

// Enough is how many other picks have to be left for posters to rest.
const Enough = 20

// Today is the person's calendar date, like 2026-12-27. An unknown zone counts as UTC.
func Today(now time.Time, zone string) string { return now.In(place(zone)).Format(time.DateOnly) }

func place(zone string) *time.Location {
	l, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}
	return l
}

// Leave counts what a side's day before today left without an answer, so the titles that rest from today on are known. Call it
// on a copy of the profile, then choose from what doesn't rest. First with posters true. When it says that some rest for
// having been a poster too long, and fewer than Enough picks are left, call it with false on a fresh copy and choose
// again: then none of those rest. Build follows the same rule by itself, on the saved profile.
func Leave(p *model.Profile, side string, now time.Time, posters bool) (some bool) {
	p.Rests = maps.Clone(p.Rests) // a copy of a profile shares it
	for id, r := range p.Rests {
		switch { // RowDays stays full while a title rests as a poster
		case model.Kind(id) != side || r.RowDays < rowDays || r.Until.IsZero():
			continue
		case !now.Before(r.Until):
			delete(p.Rests, id)
		case !posters:
			r.Until = time.Time{}
			p.Rests[id] = r
		default:
			some = true
		}
	}
	d, today := &p.On(side).Day, Today(now, p.Zone)
	if d.Date == today || !d.Seen {
		return some
	}
	d.Seen = false // so nothing is counted twice
	from := midnight(p, today)
	if c := showing(p, d); c.TMDB != "" && !d.Skipped[c.TMDB] {
		pass(p, c.TMDB, from)
	}
	counted := map[string]bool{}
	for _, row := range d.Rows {
		for _, c := range row.Items {
			if counted[c.TMDB] || answered(p, c, d.Date) {
				continue
			}
			counted[c.TMDB] = true
			r := p.Rests[c.TMDB]
			if now.Before(r.Until) {
				continue
			}
			if r.RowDays = min(r.RowDays+1, rowDays); r.RowDays == rowDays && posters {
				r.Until, some = from.AddDate(0, 0, rest), true
			}
			p.Rests[c.TMDB] = r
		}
	}
	return some
}

// Untrue says whether a card asks about something this person hasn't watched.
func Untrue(p *model.Profile, c model.Card) bool {
	return c.Kind != "pick" && p.Watched[c.TMDB].Seen == 0
}

// Showing is the title a person has before them on a side, if its card still waits for an answer.
func Showing(p *model.Profile, side string) string { return showing(p, &p.On(side).Day).TMDB }

// showing is the card a person had before them, if it still waits for an answer.
func showing(p *model.Profile, d *model.Day) model.Card {
	if d.Cur < len(d.Cards) && !answered(p, d.Cards[d.Cur], d.Date) {
		return d.Cards[d.Cur]
	}
	return model.Card{}
}

// Build makes the cards and rows of a side's new day. Without picks and rows, questions alone make a new day.
// When there is nothing new to show at all, yesterday's stay.
func Build(p *model.Profile, side string, picks []model.Card, rows []model.Row, questions []model.Card, now time.Time) {
	d := &p.On(side).Day
	old, today, left := *d, Today(now, p.Zone), ""
	// fit leaves out what was answered and what rests.
	fit := func(in []model.Card, rests map[string]model.Rest) []model.Card {
		return slices.DeleteFunc(slices.Clone(in), func(c model.Card) bool {
			return answered(p, c, today) || now.Before(rests[c.TMDB].Until)
		})
	}
	if len(picks)+len(rows) == 0 && (old.Date == today || len(fit(questions, p.Rests)) == 0) {
		d.Fresh = false // or its button would stay, and never do anything
		return
	}
	if old.Date != today && old.Seen {
		left = showing(p, d).TMDB
	}
	counted := *p
	Leave(&counted, side, now, true)
	Leave(p, side, now, len(fit(picks, counted.Rests)) >= Enough)
	if p.Undo != nil && model.Kind(p.Undo.TMDB) == side {
		p.Undo.Cur = -1 // that place is gone
	}
	*d = model.Day{Date: today, Cards: []model.Card{}, Rows: []model.Row{}, Skipped: map[string]bool{}, Seen: old.Seen && old.Date == today}

	// The untouched come first, then those passed before, the least often first. What was passed on the last day goes
	// behind them, and the card that was left alone goes last.
	turn := func(c model.Card) int {
		n := p.Rests[c.TMDB].Passed
		switch {
		case c.TMDB == left:
			return 2*passes + n
		case old.Skipped[c.TMDB]:
			return passes + n
		}
		return n
	}
	line := func(in []model.Card) []model.Card {
		out := fit(in, p.Rests)
		slices.SortStableFunc(out, func(a, b model.Card) int { return turn(a) - turn(b) })
		return out
	}
	suggest, ask := spread(line(picks), turn), line(questions)
	for asked := 0; len(d.Cards) < most; {
		n, from := len(d.Cards)%set, &suggest
		if n == 0 {
			asked = 0
		}
		if len(suggest) == 0 || (n == 2 || n == 4) && len(ask) > 0 {
			from = &ask
			asked++
		}
		if len(*from) == 0 || asked > 2 {
			break
		}
		d.Cards = append(d.Cards, (*from)[0])
		*from = (*from)[1:]
	}
	for _, r := range rows {
		if r.Items = fit(r.Items, p.Rests); len(r.Items) > 0 {
			d.Rows = append(d.Rows, r)
		}
	}
}

// spread keeps at most two of any five picks from leading with the same show. The engine did so too, but some have moved
// since. What was passed on the last day never comes forward for it.
func spread(line []model.Card, turn func(model.Card) int) []model.Card {
	lead := func(c model.Card) string { return strings.Join(c.Because[:min(1, len(c.Because))], "") }
	var out []model.Card
	for len(line) > 0 && len(out) < most {
		next := slices.IndexFunc(line, func(c model.Card) bool {
			same := 0
			for _, before := range out[max(len(out)-4, 0):] {
				if lead(before) == lead(c) {
					same++
				}
			}
			return same < 2 || lead(c) == ""
		})
		if next < 0 || turn(line[next])/passes != turn(line[0])/passes {
			next = 0
		}
		out = append(out, line[next])
		line = slices.Delete(line, next, next+1)
	}
	return out
}

// Answer saves an answer given on the page and moves on when it was the current card.
func Answer(p *model.Profile, tmdb string, a model.Answer, now time.Time) {
	remember(p, tmdb)
	p.Entries[tmdb] = model.Entry{Answer: a, At: now, From: "page", Note: p.Entries[tmdb].Note}
	if current(p, tmdb) {
		move(p, day(p, tmdb))
	}
}

// Skip passes the current card of its side. It does nothing for any other card.
func Skip(p *model.Profile, tmdb string) {
	if !current(p, tmdb) {
		return
	}
	remember(p, tmdb)
	if d := day(p, tmdb); open(p, d, d.Cards[d.Cur]) {
		pass(p, tmdb, midnight(p, d.Date).AddDate(0, 0, 1))
		skipped := map[string]bool{tmdb: true} // a new map, because Undo holds the old one
		maps.Copy(skipped, d.Skipped)
		d.Skipped = skipped
	}
	move(p, day(p, tmdb))
}

// Clear removes an answer, and the note with it.
func Clear(p *model.Profile, tmdb string) {
	if _, ok := p.Entries[tmdb]; ok {
		remember(p, tmdb)
		delete(p.Entries, tmdb)
	}
}

// Undo takes back the last Answer, Skip or Clear.
func Undo(p *model.Profile) {
	u := p.Undo
	if u == nil {
		return
	}
	p.Undo = nil
	if u.Before != nil {
		p.Entries[u.TMDB] = *u.Before
	} else {
		delete(p.Entries, u.TMDB)
	}
	if u.Rest != (model.Rest{}) {
		p.Rests[u.TMDB] = u.Rest
	} else {
		delete(p.Rests, u.TMDB)
	}
	if u.Cur >= 0 {
		d := day(p, u.TMDB)
		d.Cur, d.Skipped = u.Cur, u.Skipped
	}
}

// Go shows card i of a side's day.
func Go(p *model.Profile, side string, i int) {
	if d := &p.On(side).Day; i >= 0 && i < len(d.Cards) {
		d.Cur = i
	}
}

// day is the day a title belongs to.
func day(p *model.Profile, tmdb string) *model.Day { return &p.On(model.Kind(tmdb)).Day }

// remember keeps what Undo needs. Cur stays -1 unless the queue moves: then Undo must not move it either.
func remember(p *model.Profile, tmdb string) {
	p.Undo = &model.Undo{TMDB: tmdb, Cur: -1, Skipped: day(p, tmdb).Skipped, Rest: p.Rests[tmdb]}
	if e, ok := p.Entries[tmdb]; ok {
		p.Undo.Before = &e
	}
}

// move goes to the next open card: on in the set, back in the set, the sets after it, then the ones before.
func move(p *model.Profile, d *model.Day) {
	p.Undo.Cur = d.Cur
	start, all := d.Cur/set*set, len(d.Cards)
	for _, part := range [][2]int{{d.Cur + 1, start + set}, {start, d.Cur}, {start + set, all}, {0, start}} {
		for i := part[0]; i < min(part[1], all); i++ {
			if open(p, d, d.Cards[i]) {
				d.Cur = i
				return
			}
		}
	}
	d.Cur = all
}

func current(p *model.Profile, tmdb string) bool {
	d := day(p, tmdb)
	return d.Cur < len(d.Cards) && d.Cards[d.Cur].TMDB == tmdb
}

func open(p *model.Profile, d *model.Day, c model.Card) bool {
	return !answered(p, c, d.Date) && !d.Skipped[c.TMDB]
}

// answered says whether a card of the given day needs nothing more. A question can be about a show that was put on the list,
// or called "still watching", long ago. So only a rating, or an answer from the day itself, settles a question. The day
// before counts too, because further west the same moment has an earlier date. A question about something that isn't watched
// any more, because Plex took it back, needs no answer either.
func answered(p *model.Profile, c model.Card, date string) bool {
	e := p.Entries[c.TMDB]
	return Untrue(p, c) || e.Answer.Rated() || e.Answer != "" && (c.Kind == "pick" || Today(e.At.AddDate(0, 0, 1), p.Zone) >= date)
}

// pass counts that a card was skipped or left alone. After the third time the show rests from the given day.
func pass(p *model.Profile, tmdb string, from time.Time) {
	r := p.Rests[tmdb]
	if r.Passed++; r.Passed >= passes {
		r = model.Rest{Until: from.AddDate(0, 0, rest)}
	}
	p.Rests[tmdb] = r
}

// midnight is when a date starts for this person.
func midnight(p *model.Profile, date string) time.Time {
	t, _ := time.ParseInLocation(time.DateOnly, date, place(p.Zone))
	return t
}
