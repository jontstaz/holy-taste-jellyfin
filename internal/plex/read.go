package plex

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/watch"
)

// Read asks every server at once. One that can't be read has a Problem, and the others go on.
// A reading holds every show and movie on the server, also those with nothing watched or rated, because that is how Apply learns
// that a rating was taken away. Such a show's Total may include specials when nobody watched it on any of the servers.
func Read(ctx context.Context, id Identity, keys []Key) []Reading {
	out, lines, lists := make([]Reading, len(keys)), make([]line, len(keys)), make([][]*media.Title, len(keys))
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
		if len(f.Episodes) > 0 {
			seen[f.TMDB] = f.TMDB != ""
		}
	}
	each(func(i int) error { return lines[i].totals(ctx, lists[i], seen) })
	for i := range out {
		if out[i].Err != nil {
			continue
		}
		for _, f := range media.Merge(lists[i]) {
			out[i].Shows = append(out[i].Shows, f.Finish())
		}
	}
	return out
}

// library lists the shows and movies. The totals of shows still include specials.
func (l line) library(ctx context.Context) ([]*media.Title, error) {
	var a answer
	if err := l.get(ctx, pathSections, -1, &a); err != nil {
		return nil, err
	}
	var list []*media.Title
	byKey := map[text]*media.Title{}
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
			f := media.NewTitle(string(it.Key), it.id(string(s.Type)), string(it.Title), int(it.Episodes))
			if movies {
				f.Key, f.Total = "", 1
			}
			if movies && it.Views >= 1 {
				f.Add("1/1", watch.Episode{Season: 1, Number: 1, At: when(it.Last)})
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
				place = media.Place(int(it.Season), int(it.Index))
			}
			f.Add(place, watch.Episode{Season: int(it.Season), Number: int(it.Index), At: when(it.Last), Minutes: int(it.Length / 60000), Rating: float64(it.Rating)})
		})
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

// totals counts the episodes again without the specials, for shows with something watched here or, by TMDB id, elsewhere.
func (l line) totals(ctx context.Context, list []*media.Title, seen map[string]bool) error {
	cx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var all sync.WaitGroup
	var without atomic.Int32
	for _, f := range list {
		if f.Key == "" || len(f.Episodes) == 0 && !seen[f.TMDB] {
			continue
		}
		all.Go(func() {
			n := 0
			err := l.all(cx, fmt.Sprintf(pathSeasons, url.PathEscape(f.Key)), func(it item) {
				if it.Index > 0 {
					n += int(it.Episodes)
				}
			})
			var bad media.Failed
			if errors.As(err, &bad) && bad.Status > 0 && bad.Problem != SignIn {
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
