package plex

import (
	"maps"
	"math"
	"slices"
	"time"

	"taste/internal/model"
	"taste/internal/watch"
)

const (
	fromShow     = "plex"
	fromEpisodes = "plex_episodes"
)

// Apply puts what the servers say into the profile. read has all of them, in the order of the setting, also those that could
// not be read. Watched on one of them is watched. Ratings given on the page stay.
// What Plex no longer mentions stays too: many people delete a title once they have watched it.
// One that is still there with nothing watched on any server was unmarked, so its count goes.
// Movies are kept more carefully, because one server may still have a film that was watched on another and deleted there. What
// that one said last goes on counting, and nothing is taken back before a server that was read had something to say about it.
func Apply(p *model.Profile, read []Reading, now time.Time) {
	zone, err := time.LoadLocation(p.Zone)
	if err != nil {
		zone = time.UTC
	}
	if p.Plex.Servers == nil {
		p.Plex.Servers = map[string]model.Server{}
	}
	var all []*found
	there, blank := map[string]bool{}, false // titles on a server that was read; and whether one is away and nobody knows what it had
	known := map[string]bool{}               // titles watched or rated on one of those servers when it was read before
	for _, r := range read {
		s := p.Plex.Servers[r.Address]
		if s.Problem = ""; r.Err != nil {
			s.Problem = r.Err.Error()
			for id, had := range s.Shows {
				all = append(all, gone(id, had))
			}
			blank = blank || s.Shows == nil && !s.Checked.IsZero()
		} else {
			before, here := s.Shows, map[string]bool{}
			s.Checked, s.Unmatched, s.Shows = now, 0, map[string]model.Rated{}
			p.Plex.Checked = now
			for _, x := range r.Shows {
				switch mine := len(x.Seen) > 0 || x.Rating != nil; {
				case x.TMDB == "" && mine:
					s.Unmatched++
				case mine:
					had := model.Rated{At: x.RatedAt}
					if x.Rating != nil {
						had.Rating = *x.Rating
					}
					s.Shows[x.TMDB] = had
				}
				if x.TMDB != "" {
					there[x.TMDB], here[x.TMDB] = true, true
					all = append(all, x.open())
				}
			}
			for id, had := range before {
				if known[id] = true; model.Kind(id) == "movie" && !here[id] {
					s.Shows[id] = had
					all = append(all, gone(id, had))
				}
			}
		}
		p.Plex.Servers[r.Address] = s
	}
	for _, s := range p.Plex.Servers {
		if s.Gone {
			for id, had := range s.Shows {
				all = append(all, gone(id, had))
			}
		}
	}
	for _, f := range merge(all) {
		if !there[f.TMDB] {
			continue
		}
		s := f.finish()
		s.left = s.left || blank || model.Kind(s.TMDB) == "movie" && !known[s.TMDB]
		if w := watch.Sum(s.Total, s.Seen, zone); len(s.Seen) > 0 {
			if old := p.Watched[s.TMDB]; s.left { // nobody can tell which episodes were seen on the other one
				w.Total, w.Seen, w.Binged = max(w.Total, old.Total), max(w.Seen, old.Seen), w.Binged || old.Binged
				if old.Last.After(w.Last) {
					w.Last = old.Last
				}
				if old.Played.After(w.Played) {
					w.Played = old.Played
				}
			}
			p.Watched[s.TMDB] = w
		} else if !s.left {
			delete(p.Watched, s.TMDB)
		}
		if s.left && s.Rating == nil { // episodes may be rated there
			continue
		}
		if p.Undo != nil && p.Undo.TMDB == s.TMDB {
			rateBefore(p, s, now)
		}
		rate(p, s, now)
	}
	p.Plex.Unmatched, p.Plex.Problem = 0, problems(p.Plex.Servers, read)
	for _, s := range p.Plex.Servers {
		p.Plex.Unmatched += s.Unmatched
	}
}

// gone is a title that a server had and says nothing about now.
func gone(id string, had model.Rated) *found {
	s := Show{TMDB: id, RatedAt: had.At, left: true}
	if had.Rating > 0 {
		s.Rating = &had.Rating
	}
	return s.open()
}

// problems says in one text key what is wrong. The page has the details for each server.
func problems(servers map[string]model.Server, read []Reading) string {
	var wrong []Problem
	n := 0
	for _, s := range servers {
		if !s.Gone {
			n++
		}
	}
	for _, r := range read {
		if s := servers[r.Address]; s.Problem != "" {
			wrong = append(wrong, Problem(s.Problem))
		}
	}
	switch {
	case len(wrong) == 0:
		return ""
	case len(wrong) < n:
		return "plex.problem.some"
	case slices.Contains(wrong, SignIn):
		return "plex.problem.signin"
	case wrong[0] == Lost:
		return "plex.problem.away"
	case slices.Contains([]Problem{Away, Service, Blocked, Secure}, wrong[0]):
		return "plex.problem." + string(wrong[0])
	}
	return "plex.problem.address"
}

// rateBefore gives the entry that Undo would bring back the same news, as if the person had not done that last thing.
func rateBefore(p *model.Profile, s Show, now time.Time) {
	was := model.New()
	was.PlexSaid = maps.Clone(p.PlexSaid)
	if p.Undo.Before != nil {
		was.Entries[s.TMDB] = *p.Undo.Before
	}
	rate(&was, s, now)
	p.Undo.Before = nil
	if e, ok := was.Entries[s.TMDB]; ok {
		p.Undo.Before = &e
	}
}

// rate changes an answer only on news, which is a rating other than the last one Plex gave. So an answer cleared on the page
// stays cleared. News replaces everything but a rating given on the page: being on the list is no rating, and ratings brought in
// or tapped on the first visit are older. A note stays whatever happens to its answer.
func rate(p *model.Profile, s Show, now time.Time) {
	old := p.Entries[s.TMDB]
	ours := old.From == fromShow || old.From == fromEpisodes
	next := model.Entry{At: s.RatedAt, From: fromShow, Note: old.Note}
	var rating float64
	sum, n := 0.0, 0.0
	for _, e := range s.Seen {
		if e.Rating > 0 {
			sum, n = sum+e.Rating, n+1
		}
	}
	if s.Rating != nil {
		rating = *s.Rating
	} else if n >= 3 {
		rating, next.At, next.From = math.Round(sum/n), time.Time{}, fromEpisodes
	} else {
		delete(p.PlexSaid, s.TMDB)
		if ours && old.Note != "" {
			p.Entries[s.TMDB] = model.Entry{At: old.At, From: "page", Note: old.Note}
		} else if ours {
			delete(p.Entries, s.TMDB)
		}
		return
	}
	last, known := p.PlexSaid[s.TMDB]
	p.PlexSaid[s.TMDB] = rating
	if known && last == rating || old.Answer.Rated() && old.From == "page" {
		return
	}
	if next.Answer = band(rating); next.At.IsZero() {
		next.At = now
	}
	p.Entries[s.TMDB] = next
}

// band turns 0 to 10 into an answer. An average between two bands goes to the nearer whole number.
func band(rating float64) model.Answer {
	switch r := math.Round(rating); {
	case r >= 9:
		return model.Loved
	case r >= 6:
		return model.Liked
	}
	return model.Disliked
}
