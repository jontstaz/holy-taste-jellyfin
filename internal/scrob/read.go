package scrob

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/watch"
)

// Read asks every Scrob instance at once. One that can't be read has a Problem, and the others go on.
// A reading holds every movie and show this person watched or rated there, with what they watched and when.
func Read(ctx context.Context, id Identity, keys []Key) []media.Reading {
	out := make([]media.Reading, len(keys))
	var all sync.WaitGroup
	for i, k := range keys {
		all.Go(func() {
			out[i].Address = k.Address
			l, err := server(k.Address, k.Token)
			if err == nil {
				out[i].Shows, err = l.library(ctx)
			}
			if err != nil {
				if out[i].Err = tell(err); out[i].Err == media.Blocked {
					out[i].Err = media.Away // it answered when the code was approved, so it is allowed
				}
			}
		})
	}
	all.Wait()
	return out
}

// library reads what the person watched and how they rated it. A show's Total is how many episodes it has, when Scrob
// knows the show; a show that isn't in the collection keeps what was watched as its total.
func (l line) library(ctx context.Context) ([]media.Show, error) {
	var list []*media.Title
	byKey := map[string]*media.Title{}
	title := func(key, tmdb, name string, total int) *media.Title {
		if f := byKey[key]; f != nil {
			f.Total = max(f.Total, total)
			if f.Name == "" {
				f.Name = name
			}
			return f
		}
		f := media.NewTitle("", tmdb, name, total)
		byKey[key] = f
		list = append(list, f)
		return f
	}

	// The shows of the collection, for how many episodes they have and what they are called.
	var shows []showRow
	if err := getPages(ctx, l, pathShows, &shows); err != nil {
		return nil, err
	}
	totals, names := map[string]int{}, map[string]string{}
	for _, s := range shows {
		id := tmdbID("show", s.TMDB)
		if id == "" {
			continue
		}
		n := 0
		for _, season := range s.Seasons {
			if season.Number > 0 { // season 0 holds the specials
				n += int(season.Episodes)
			}
		}
		totals[id], names[id] = max(totals[id], n), cmp.Or(names[id], string(s.Title))
	}

	// What was watched: a play of a film or of an episode. The same episode may have been watched more than once.
	var events []event
	if err := getPages(ctx, l, pathHistory, &events); err != nil {
		return nil, err
	}
	unknown := map[int]int{} // how many episodes without a number came in one season
	for _, e := range events {
		if !e.Completed {
			continue
		}
		at := when(e.WatchedAt)
		switch string(e.Media.Type) {
		case "movie":
			tmdb := tmdbID("movie", e.Media.TMDB)
			f := title(cmp.Or(tmdb, "film:"+string(e.Media.Title)), tmdb, string(e.Media.Title), 1)
			f.Add("1/1", watch.Episode{Season: 1, Number: 1, At: at})
		case "episode":
			season, number := int(e.Media.Season), int(e.Media.Episode)
			if season < 1 { // specials are left out
				continue
			}
			tmdb := tmdbID("show", e.Media.ShowTMDB)
			name := cmp.Or(names[tmdb], string(e.Media.ShowTitle))
			f := title(cmp.Or(tmdb, "show:"+string(e.Media.ShowTitle)), tmdb, name, totals[tmdb])
			where := media.Place(season, number)
			if number == 0 {
				unknown[season]++
				where = fmt.Sprintf("%d/unknown %d", season, unknown[season])
			}
			f.Add(where, watch.Episode{Season: season, Number: number, At: at})
		}
	}

	// How the person rated films and shows. A season's own rating is not the show's, and an episode's can't be told
	// which show it belongs to here, so both are left out.
	var ratings struct {
		Results []ratingRow `json:"results"`
	}
	if err := l.get(ctx, pathRatings, &ratings); err != nil {
		return nil, err
	}
	for _, r := range ratings.Results {
		kind, total := "", 0
		switch string(r.Media.Type) {
		case "movie":
			kind, total = "movie", 1
		case "series":
			if r.Season != nil {
				continue
			}
			kind = "show"
		default:
			continue
		}
		if r.Rating <= 0 {
			continue
		}
		tmdb := tmdbID(kind, r.Media.TMDB)
		if tmdb == "" {
			continue
		}
		f := title(tmdb, tmdb, string(r.Media.Title), total)
		if rating := min(float64(r.Rating), 10); f.Rating == nil || when(r.RatedAt).After(f.RatedAt) {
			f.Rating, f.RatedAt = &rating, when(r.RatedAt)
		}
	}

	out := make([]media.Show, 0, len(list))
	for _, f := range media.Merge(list) {
		out = append(out, f.Finish())
	}
	return out, nil
}

// getPages goes through every page of a list, giving each result.
func getPages[T any](ctx context.Context, l line, path string, into *[]T) error {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	for page := 1; page <= 10000; page++ {
		var a listed[T]
		if err := l.get(ctx, fmt.Sprintf("%s%spage=%d&page_size=%d", path, sep, page, pageSize), &a); err != nil {
			return err
		}
		*into = append(*into, a.Results...)
		if len(a.Results) == 0 || page >= a.TotalPages {
			return nil
		}
	}
	return nil
}

// tmdbID makes our id of a title from its number at TMDB, or "" without one.
func tmdbID(kind string, n media.Number) string {
	if n <= 0 {
		return ""
	}
	if id := model.ID(kind, strconv.FormatInt(int64(n), 10)); model.IsID(id) {
		return id
	}
	return ""
}

// when reads a date Scrob gave. The dates it keeps are in UTC, and it may leave the zone out or write more digits
// than Go does.
func when(raw media.Text) time.Time {
	s := strings.TrimSpace(string(raw))
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05", time.DateOnly} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t
		}
	}
	return time.Time{}
}
