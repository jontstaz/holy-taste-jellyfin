// Package watch reads what a person watched. It knows nothing about air dates or missing episodes.
package watch

import (
	"slices"
	"time"

	"taste/internal/model"
)

const day = 24 * time.Hour

// Episode is one watched episode. Season is above 0: specials are left out before they get here.
type Episode struct {
	Season, Number int // Number is 0 when unknown
	At             time.Time
	Minutes        int     // 0 when unknown
	Rating         float64 // 0 to 10, 0 for none
}

// Sum turns the watched episodes of one show into what the rest of the addon needs.
func Sum(total int, seen []Episode, zone *time.Location) model.Watched {
	w := model.Watched{Total: total, Seen: len(seen)}
	if len(seen) == 0 {
		return w
	}
	if zone == nil {
		zone = time.UTC
	}
	seen = slices.Clone(seen)
	slices.SortFunc(seen, func(a, b Episode) int { return a.At.Compare(b.At) })
	w.Last = seen[len(seen)-1].At
	perDay, days := map[time.Time]int{}, 0
	for i, e := range seen {
		if e.At.IsZero() || i > 0 && marked(seen[i-1], e) || i+1 < len(seen) && marked(e, seen[i+1]) {
			continue
		}
		w.Played = e.At
		at := e.At.In(zone)
		y, m, d := at.Date()
		if at.Hour() < 5 { // a day runs from 05:00 to 05:00
			d--
		}
		key := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		if perDay[key]++; perDay[key] == 3 {
			days++
		}
	}
	w.Binged = days >= 2
	return w
}

// marked says whether two episodes follow each other faster than anyone could play the second, so they were marked by hand.
func marked(a, b Episode) bool {
	least := 10 * time.Minute
	if b.Minutes > 0 {
		least = time.Duration(b.Minutes) * time.Minute * 6 / 10
	}
	return b.At.Sub(a.At) < least
}

// Ask says which question about a show fits now: "how", "what" or "".
func Ask(w model.Watched, e *model.Entry, now time.Time) string {
	if e != nil && e.Answer.Rated() {
		return ""
	}
	ask, quiet, since := "what", 60*day, w.Last
	if w.Most() {
		ask, quiet = "how", 14*day
	} else if w.Seen < 2 {
		return ""
	}
	// "Still watching" buys two months, unless they watched more since.
	if e != nil && e.Answer == model.Still && !e.At.Before(w.Last) {
		quiet, since = 60*day, e.At
	}
	if now.Sub(since) < quiet {
		return ""
	}
	return ask
}

// AskMovie says whether to ask how a movie was: "how" or "". It is time from the day after it was watched, by the
// person's own calendar, and at once when nobody knows the day.
func AskMovie(w model.Watched, e *model.Entry, now time.Time, zone *time.Location) string {
	if w.Seen == 0 || e != nil && e.Answer.Rated() {
		return ""
	}
	if zone == nil {
		zone = time.UTC
	}
	if !w.Last.IsZero() && now.In(zone).Format(time.DateOnly) <= w.Last.In(zone).Format(time.DateOnly) {
		return ""
	}
	return "how"
}
