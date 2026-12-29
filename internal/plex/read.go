package plex

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"taste/internal/model"
	"taste/internal/watch"
)

// found is one title while it is being put together.
type found struct {
	Show
	key      string                   // to ask for its seasons with; empty for a movie
	episodes map[string]watch.Episode // by season and number, so an episode in two libraries counts once
}

// Read asks every server at once. One that can't be read has a Problem, and the others go on.
// A reading holds every show and movie on the server, also those with nothing watched or rated, because that is how Apply learns
// that a rating was taken away. Such a show's Total may include specials when nobody watched it on any of the servers.
func Read(ctx context.Context, id Identity, keys []Key) []Reading {
	out, lines, lists := make([]Reading, len(keys)), make([]line, len(keys)), make([][]*found, len(keys))
	each := func(f func(i int) error) {
		var all sync.WaitGroup
		for i := range keys {
			if out[i].Err != nil {
				continue
			}
			all.Go(func() {
				err := f(i)
				if err == nil {
					return
				}
				if out[i].Err = tell(err); out[i].Err == Blocked {
					out[i].Err = Away // it answered when its token was looked up, so it is allowed
				}
			})
		}
		all.Wait()
	}
	each(func(i int) (err error) {
		out[i].Address = keys[i].Address
		if lines[i], err = server(keys[i].Way, id, keys[i].Token); err == nil {
			lists[i], err = lines[i].library(ctx)
		}
		return err
	})
	seen := map[string]bool{}
	for _, f := range slices.Concat(lists...) {
		if len(f.episodes) > 0 {
			seen[f.TMDB] = f.TMDB != ""
		}
	}
	each(func(i int) error { return lines[i].totals(ctx, lists[i], seen) })
	for i := range out {
		if out[i].Err != nil {
			continue
		}
		for _, f := range merge(lists[i]) {
			out[i].Shows = append(out[i].Shows, f.finish())
		}
	}
	return out
}

// library lists the shows and movies. The totals of shows still include specials.
func (l line) library(ctx context.Context) ([]*found, error) {
	var a answer
	if err := l.get(ctx, pathSections, -1, &a); err != nil {
		return nil, err
	}
	var list []*found
	byKey := map[text]*found{}
	for _, s := range a.Container.Sections {
		movies := s.Type == movieSection && !slices.Contains(homeVideos, s.Agent)
		if !movies && s.Type != showSection || s.Key == "" {
			continue
		}
		key, path := url.PathEscape(string(s.Key)), pathShows
		if movies {
			path = pathMovies
		}
		err := l.all(ctx, fmt.Sprintf(path, key), func(it item) {
			if it.Key == "" || byKey[it.Key] != nil {
				return
			}
			f := &found{key: string(it.Key), episodes: map[string]watch.Episode{}, Show: Show{TMDB: it.id(string(s.Type)), Name: string(it.Title), Total: int(it.Episodes)}}
			if movies {
				f.key, f.Total = "", 1
			}
			if movies && it.Views >= 1 {
				f.add("1/1", watch.Episode{Season: 1, Number: 1, At: when(it.Last)})
			}
			if it.Rating > 0 {
				r := float64(it.Rating)
				f.Rating, f.RatedAt = &r, when(it.RatedAt)
			}
			byKey[it.Key] = f
			list = append(list, f)
		})
		if err != nil {
			return nil, err
		}
		if movies {
			continue
		}
		err = l.all(ctx, fmt.Sprintf(pathEpisodes, key), func(it item) {
			f := byKey[it.ShowKey]
			if f == nil || it.Season < 1 || it.Views < 1 { // season 0 holds the specials
				return
			}
			place := "key " + string(it.Key)
			if it.Index > 0 {
				place = fmt.Sprintf("%d/%d", int(it.Season), int(it.Index))
			}
			f.add(place, watch.Episode{Season: int(it.Season), Number: int(it.Index), At: when(it.Last), Minutes: int(it.Length / 60000), Rating: float64(it.Rating)})
		})
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

// totals counts the episodes again without the specials, for shows with something watched here or, by TMDB id, elsewhere.
func (l line) totals(ctx context.Context, list []*found, seen map[string]bool) error {
	cx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var all sync.WaitGroup
	var without atomic.Int32
	for _, f := range list {
		if f.key == "" || len(f.episodes) == 0 && !seen[f.TMDB] {
			continue
		}
		all.Go(func() {
			n := 0
			err := l.all(cx, fmt.Sprintf(pathSeasons, url.PathEscape(f.key)), func(it item) {
				if it.Index > 0 {
					n += int(it.Episodes)
				}
			})
			var bad failed
			if errors.As(err, &bad) && bad.status > 0 && bad.problem != SignIn {
				without.Add(1) // an answer came, only not for this show, so keep the total with specials
			} else if err != nil {
				stop(err)
			} else if n > 0 {
				f.Total = n
			}
		})
	}
	all.Wait()
	if n := without.Load(); n > 0 {
		log.Printf("plex: no list of seasons for %d shows", n)
	}
	return context.Cause(cx)
}

// merge makes one title of those with the same id, such as one in HD and one in 4K, or on two servers. Names are never
// compared. Without any dates the rating that comes first in the list wins.
func merge(list []*found) []*found {
	byID := map[string]*found{}
	return slices.DeleteFunc(list, func(f *found) bool {
		first := byID[f.TMDB]
		if f.TMDB == "" || first == nil {
			byID[f.TMDB] = f
			return false
		}
		first.Total = max(first.Total, f.Total)
		if f.Rating != nil && (first.Rating == nil || f.RatedAt.After(first.RatedAt)) {
			first.Rating, first.RatedAt = f.Rating, f.RatedAt
		}
		first.left = first.left || f.left
		for place, e := range f.episodes {
			first.add(place, e)
		}
		return true
	})
}

// add keeps the newest of two copies of an episode, and a rating from either.
func (f *found) add(place string, e watch.Episode) {
	if old, ok := f.episodes[place]; ok {
		if old.At.After(e.At) {
			old, e = e, old
		}
		if e.Rating == 0 {
			e.Rating = old.Rating
		}
	}
	f.episodes[place] = e
}

func (f *found) finish() Show {
	f.Seen = slices.SortedFunc(maps.Values(f.episodes), func(a, b watch.Episode) int {
		return cmp.Or(a.At.Compare(b.At), a.Season-b.Season, a.Number-b.Number)
	})
	f.Total = max(f.Total, len(f.Seen))
	return f.Show
}

// open is the opposite of finish, so that a show can be joined with the same one on another server. Episodes without a
// number can't be told apart, so the first on one server is taken for the first on the other.
func (s Show) open() *found {
	f, unknown := &found{Show: s, episodes: map[string]watch.Episode{}}, map[int]int{}
	for _, e := range s.Seen {
		place := fmt.Sprintf("%d/%d", e.Season, e.Number)
		if e.Number == 0 {
			unknown[e.Season]++
			place = fmt.Sprintf("%d/unknown %d", e.Season, unknown[e.Season])
		}
		f.add(place, e)
	}
	return f
}

var tmdbID = regexp.MustCompile(`^(?:tmdb|com\.plexapp\.agents\.themoviedb)://([0-9]+)`)

// id makes the title's id from its number at TMDB, or "" without one. Titles matched the old way carry it in their own address.
func (it item) id(kind string) string {
	for _, g := range append(it.Guids, guid{it.Guid}) {
		if m := tmdbID.FindStringSubmatch(string(g.ID)); m != nil {
			if id := model.ID(kind, strings.TrimLeft(m[1], "0")); model.IsID(id) {
				return id
			}
		}
	}
	return ""
}

// when gives no time for a number that can't be a date in seconds. A year above 9999 can't even be saved.
func when(seconds number) time.Time {
	if seconds < 1 || seconds > 1e11 {
		return time.Time{}
	}
	return time.Unix(int64(seconds), 0)
}
