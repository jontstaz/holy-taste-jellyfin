package pages

import (
	"context"
	"slices"
	"time"

	"taste/internal/model"
)

// Ratings knows how people on IMDb rate shows, by the ids they have there: an *imdb.Ratings.
type Ratings interface {
	Work(ctx context.Context)
	Learn(ids []string)
	Of(id string) (rating float64, raters int)
}

// followRatings finds out how the shows that matter are rated on IMDb. It looks often for a while after a new day was made
// and while some are missing, else now and then.
func (s *Pages) followRatings(ctx context.Context) {
	asked, had := map[string]time.Time{}, map[seat]int{}
	if !s.begun(ctx) {
		return
	}
	busy := s.now()
	for {
		now := s.now()
		if s.rate(ctx, now, asked, had) {
			busy = now
		}
		pause := 6 * s.tick
		if now.Sub(busy) < time.Minute {
			pause = s.tick / 2
		}
		select {
		case <-ctx.Done():
			return
		case <-s.scores:
			busy = s.now()
		case <-time.After(pause):
		}
	}
}

// rate is one round for everybody. HolyArrs has to be asked for the IMDb id of each title, and that shares its pace with
// the details. So all but the day's cards wait until the details that make good picks are there, or no more came since the
// last round: had is how many there were. asked holds when an id was asked for. It says whether some ids are still missing.
// The same call tells whether a movie belongs to a series, so an unsure one is handed over although its id is known.
func (s *Pages) rate(ctx context.Context, now time.Time, asked map[string]time.Time, had map[seat]int) (missing bool) {
	const some = 12       // as many as fit between two rounds
	var wanted [][]string // for each side of everyone
	var known []string
	for _, at := range s.seats() {
		p, err := s.Store.Read(at.who)
		if err != nil || s.first(p, at.side) {
			continue
		}
		have, all := s.detailed(p, at.side)
		last, before := had[at]
		ready := have*10 >= all*9 || before && have == last
		had[at] = have
		var line []string
		for i, id := range s.rated(p, at.side) {
			d := s.details(id)
			if d.IMDb != "" {
				known = append(known, d.IMDb)
				if !d.Unsure {
					continue
				}
			}
			if when, before := asked[id]; d.Similar == nil || before && now.Sub(when) < 10*time.Minute {
				continue
			}
			missing = true
			if ready || i < len(p.On(at.side).Day.Cards) {
				line = append(line, id)
			}
		}
		wanted = append(wanted, line)
	}
	s.Ratings.Learn(known)
	if line := top(some, inTurn(wanted...)); len(line) > 0 {
		for _, id := range line {
			asked[id] = now
		}
		s.Shows.Identify(ctx, line)
	}
	return missing
}

// rated lists the titles of a side whose rating matters: those on For you with the cards first, the list to watch, the best candidates, then My shows.
func (s *Pages) rated(p model.Profile, side string) []string {
	mine := s.own(p, side)
	list := slices.DeleteFunc(slices.Clone(mine), func(id string) bool { return p.Entries[id].Answer != model.Want })
	return inTurn(slices.Concat(today(p, side), list, top(best, s.candidates(p, side)), mine))
}
