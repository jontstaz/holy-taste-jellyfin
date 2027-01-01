// Package media holds what the readers of media servers have in common: what a server said, what can go wrong, and how
// that changes a person's profile. Plex and Jellyfin are the two kinds.
package media

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"taste/internal/model"
	"taste/internal/watch"
)

// Reading is what one server said, or a Problem.
type Reading struct {
	Address string
	Shows   []Show
	Err     error
}

// Show is one title on a server, with what this person did. A movie is a title with one episode. TMDB is its id, see
// model.ID, or nothing when the server doesn't know the number.
type Show struct {
	TMDB, Name string
	Total      int
	Seen       []watch.Episode
	Rating     *float64 // 0 to 10
	RatedAt    time.Time

	Left bool // it was on a server that is away or no longer has it, and only its rating is known
}

// Problem is what went wrong, for one server. Every error from a reader is one of these. The page has a text for each:
// <prefix>.is.<problem> and <prefix>.fix.<problem>.
type Problem string

const (
	SignIn   Problem = "signin"   // the sign-in ran out, or stopped working
	Service  Problem = "service"  // plex.tv gives no answer for now
	Away     Problem = "away"     // the server gives no answer for now
	Blocked  Problem = "blocked"  // HolyArrs let nothing through: the name and port aren't allowed, lead nowhere, or nothing answers there. It doesn't say which
	Unusable Problem = "unusable" // no address, or one that HolyArrs never lets an addon go to
	Other    Problem = "other"    // something answers, but it isn't that kind of server
	HTTPS    Problem = "https"    // something answers, but not with an https that can be trusted
	NoAccess Problem = "access"   // the account can't use the server there
	Secure   Problem = "secure"   // the server isn't at home, and its secure address can't be reached: most likely it isn't allowed yet
	Unsafe   Problem = "unsafe"   // the server isn't at home and has no secure address
	Lost     Problem = "lost"     // Plex named the server, HolyArrs lets us go there, and nothing answers at any of its addresses
	Quick    Problem = "quick"    // Jellyfin's Quick Connect is turned off there
)

func (p Problem) Error() string { return string(p) }

// Source says which kind of server readings come from: the From values of the answers they make, and the first part of
// the text keys for what went wrong there.
type Source struct {
	From, Episodes string // the From of answers from a title itself, and from its episodes
	Prefix         string // "plex", "jellyfin" or "scrob"
}

var (
	Plex     = Source{From: "plex", Episodes: "plex_episodes", Prefix: "plex"}
	Jellyfin = Source{From: "jellyfin", Episodes: "jellyfin_episodes", Prefix: "jellyfin"}
	Scrob    = Source{From: "scrob", Episodes: "scrob_episodes", Prefix: "scrob"}
)

// isOther says whether from is the From of an answer that another kind of media server made.
func (s Source) isOther(from string) bool {
	switch from {
	case "", "page", "import", "first_visit", s.From, s.Episodes:
		return false
	}
	return true
}

// Keep is the part of a profile that one kind of media server keeps: its servers, and what reading them said as a whole.
type Keep struct {
	Servers   *map[string]model.Server
	Checked   *time.Time
	Unmatched *int
	Problem   *string
}

// Apply puts what the servers of one kind say into the profile. read has all of them, in the order of the setting, also
// those that could not be read. Watched on one of them is watched. Ratings given on the page stay.
// What a server no longer mentions stays too: many people delete a title once they have watched it.
// One that is still there with nothing watched on any server was unmarked, so its count goes.
// Movies are kept more carefully, because one server may still have a film that was watched on another and deleted there.
// What that one said last goes on counting, and nothing is taken back before a server that was read had something to say
// about it.
// What one kind of source says is kept in its own part of p.WatchedBy, and p.Watched is all of them joined: a title
// watched on any of them is watched, with as many episodes as the most of them saw. So Plex, Jellyfin and Scrob can be
// read beside each other, in any order.
// said remembers the last rating these servers gave for a title, whether or not it became the answer. Only a rating that
// differs from it is news. A title that another kind of source answered is left alone.
func Apply(p *model.Profile, k Keep, said map[string]float64, src Source, read []Reading, now time.Time) {
	zone, err := time.LoadLocation(p.Zone)
	if err != nil {
		zone = time.UTC
	}
	servers := *k.Servers
	if servers == nil {
		servers = map[string]model.Server{}
	}
	*k.Servers = servers
	var all []*Title
	there, blank := map[string]bool{}, false // titles on a server that was read; and whether one is away and nobody knows what it had
	known := map[string]bool{}               // titles watched or rated on one of those servers when it was read before
	for _, r := range read {
		s := servers[r.Address]
		if s.Problem = ""; r.Err != nil {
			s.Problem = r.Err.Error()
			for id, had := range s.Shows {
				all = append(all, gone(id, had))
			}
			blank = blank || s.Shows == nil && !s.Checked.IsZero()
		} else {
			before, here := s.Shows, map[string]bool{}
			s.Checked, s.Unmatched, s.Shows = now, 0, map[string]model.Rated{}
			*k.Checked = now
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
					all = append(all, x.Open())
				}
			}
			for id, had := range before {
				if known[id] = true; model.Kind(id) == "movie" && !here[id] {
					s.Shows[id] = had
					all = append(all, gone(id, had))
				}
			}
		}
		servers[r.Address] = s
	}
	for _, s := range servers {
		if s.Gone {
			for id, had := range s.Shows {
				all = append(all, gone(id, had))
			}
		}
	}
	// mine is what this kind of source said last of each title, so that it can be joined with what the others said.
	mine := p.WatchedBy[src.Prefix]
	if mine == nil {
		mine = map[string]model.Watched{}
		if p.WatchedBy == nil {
			p.WatchedBy = map[string]map[string]model.Watched{}
		}
		p.WatchedBy[src.Prefix] = mine
	}
	for _, f := range Merge(all) {
		if !there[f.TMDB] {
			continue
		}
		s := f.Finish()
		s.Left = s.Left || blank || model.Kind(s.TMDB) == "movie" && !known[s.TMDB]
		w, seen := watch.Sum(s.Total, s.Seen, zone), len(s.Seen) > 0
		switch {
		case seen:
			if s.Left { // nobody can tell which episodes were seen on the other one, or this profile was kept before kinds were
				old, had := mine[s.TMDB]
				if !had && len(p.WatchedBy) == 1 { // kept apart: what was watched stays
					old = p.Watched[s.TMDB]
				}
				w = joined(w, old)
			}
			mine[s.TMDB] = w
		case s.Left:
			// Nobody can tell what it had: what this kind of source said last stands, and p.Watched with it.
		default:
			delete(mine, s.TMDB)
		}
		if seen || !s.Left {
			if all, any := everyWatched(p.WatchedBy, s.TMDB); any {
				p.Watched[s.TMDB] = all
			} else {
				delete(p.Watched, s.TMDB)
			}
		}
		if s.Left && s.Rating == nil { // episodes may be rated there
			continue
		}
		if p.Undo != nil && p.Undo.TMDB == s.TMDB {
			rateBefore(p, said, src, s, now)
		}
		rate(p, said, src, s, now)
	}
	*k.Unmatched, *k.Problem = 0, problems(servers, read, src.Prefix)
	for _, s := range servers {
		*k.Unmatched += s.Unmatched
	}
}

// joined is two records of one title put together: as many episodes as the most of them saw, and the latest day any of
// them watched.
func joined(a, b model.Watched) model.Watched {
	a.Total, a.Seen, a.Binged = max(a.Total, b.Total), max(a.Seen, b.Seen), a.Binged || b.Binged
	if b.Last.After(a.Last) {
		a.Last = b.Last
	}
	if b.Played.After(a.Played) {
		a.Played = b.Played
	}
	return a
}

// everyWatched puts together what each kind of source said last of one title. It says whether any of them has it.
func everyWatched(by map[string]map[string]model.Watched, id string) (w model.Watched, any bool) {
	for _, mine := range by {
		other, ok := mine[id]
		if !ok {
			continue
		}
		w, any = joined(w, other), true
	}
	return w, any
}

// gone is a title that a server had and says nothing about now.
func gone(id string, had model.Rated) *Title {
	s := Show{TMDB: id, RatedAt: had.At, Left: true}
	if had.Rating > 0 {
		s.Rating = &had.Rating
	}
	return s.Open()
}

// problems says in one text key what is wrong. The page has the details for each server.
func problems(servers map[string]model.Server, read []Reading, prefix string) string {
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
		return prefix + ".problem.some"
	case slices.Contains(wrong, SignIn):
		return prefix + ".problem.signin"
	case wrong[0] == Lost:
		return prefix + ".problem.away"
	case slices.Contains([]Problem{Away, Service, Blocked, Secure, Quick}, wrong[0]):
		return prefix + ".problem." + string(wrong[0])
	}
	return prefix + ".problem.address"
}

// rateBefore gives the entry that Undo would bring back the same news, as if the person had not done that last thing.
func rateBefore(p *model.Profile, said map[string]float64, src Source, s Show, now time.Time) {
	was := model.New()
	was.PlexSaid = maps.Clone(said)
	if p.Undo.Before != nil {
		was.Entries[s.TMDB] = *p.Undo.Before
	}
	rate(&was, was.PlexSaid, src, s, now)
	p.Undo.Before = nil
	if e, ok := was.Entries[s.TMDB]; ok {
		p.Undo.Before = &e
	}
}

// rate changes an answer only on news, which is a rating other than the last one these servers gave. So an answer cleared
// on the page stays cleared. News replaces everything but a rating given on the page: being on the list is no rating, and
// ratings brought in or tapped on the first visit are older. A note stays whatever happens to its answer.
// An answer that the other kind of media server gave stays too: the first server to rate a title decides for it.
func rate(p *model.Profile, said map[string]float64, src Source, s Show, now time.Time) {
	old := p.Entries[s.TMDB]
	ours := old.From == src.From || old.From == src.Episodes
	next := model.Entry{At: s.RatedAt, From: src.From, Note: old.Note}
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
		rating, next.At, next.From = math.Round(sum/n), time.Time{}, src.Episodes
	} else {
		delete(said, s.TMDB)
		if ours && old.Note != "" {
			p.Entries[s.TMDB] = model.Entry{At: old.At, From: "page", Note: old.Note}
		} else if ours {
			delete(p.Entries, s.TMDB)
		}
		return
	}
	last, known := said[s.TMDB]
	said[s.TMDB] = rating
	if known && last == rating || old.Answer.Rated() && (old.From == "page" || src.isOther(old.From)) {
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

// Title is one show or movie while what its servers said about it is put together.
type Title struct {
	Show
	Key      string                   // the server's own name for it, to ask for its seasons; empty for a movie
	Episodes map[string]watch.Episode // by season and number, so an episode in two libraries counts once
}

// NewTitle starts one.
func NewTitle(key, tmdb, name string, total int) *Title {
	return &Title{Key: key, Episodes: map[string]watch.Episode{}, Show: Show{TMDB: tmdb, Name: name, Total: total}}
}

// Merge makes one title of those with the same id, such as one in HD and one in 4K, or on two servers. Names are never
// compared. Without any dates the rating that comes first in the list wins.
func Merge(list []*Title) []*Title {
	byID := map[string]*Title{}
	return slices.DeleteFunc(list, func(f *Title) bool {
		first := byID[f.TMDB]
		if f.TMDB == "" || first == nil {
			byID[f.TMDB] = f
			return false
		}
		first.Total = max(first.Total, f.Total)
		if f.Rating != nil && (first.Rating == nil || f.RatedAt.After(first.RatedAt)) {
			first.Rating, first.RatedAt = f.Rating, f.RatedAt
		}
		first.Left = first.Left || f.Left
		for place, e := range f.Episodes {
			first.Add(place, e)
		}
		return true
	})
}

// Add keeps the newest of two copies of an episode, and a rating from either.
func (f *Title) Add(place string, e watch.Episode) {
	if old, ok := f.Episodes[place]; ok {
		if old.At.After(e.At) {
			old, e = e, old
		}
		if e.Rating == 0 {
			e.Rating = old.Rating
		}
	}
	f.Episodes[place] = e
}

// Finish gives the title as a reading has it.
func (f *Title) Finish() Show {
	f.Seen = slices.SortedFunc(maps.Values(f.Episodes), func(a, b watch.Episode) int {
		return cmp.Or(a.At.Compare(b.At), a.Season-b.Season, a.Number-b.Number)
	})
	f.Total = max(f.Total, len(f.Seen))
	return f.Show
}

// Open is the opposite of Finish, so that a show can be joined with the same one on another server. Episodes without a
// number can't be told apart, so the first on one server is taken for the first on the other.
func (s Show) Open() *Title {
	f, unknown := &Title{Show: s, Episodes: map[string]watch.Episode{}}, map[int]int{}
	for _, e := range s.Seen {
		place := episodePlace(e, unknown)
		f.Add(place, e)
	}
	return f
}

// episodePlace is where an episode stands: its season and number, or for one without a number the number it comes in.
func episodePlace(e watch.Episode, unknown map[int]int) string {
	if e.Number == 0 {
		unknown[e.Season]++
		return fmt.Sprintf("%d/unknown %d", e.Season, unknown[e.Season])
	}
	return Place(e.Season, e.Number)
}

// Place is where an episode stands, for a reader that puts its titles together itself: its season and number.
func Place(season, number int) string { return fmt.Sprintf("%d/%d", season, number) }
