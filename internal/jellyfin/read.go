package jellyfin

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/watch"
)

// Read asks every server at once. One that can't be read has a Problem, and the others go on.
// A reading holds every movie and show the person may see, also those with nothing watched or liked, because that is how
// Apply learns that a rating was taken away.
func Read(ctx context.Context, id Identity, keys []Key) []media.Reading {
	out := make([]media.Reading, len(keys))
	var all sync.WaitGroup
	for i, k := range keys {
		all.Go(func() {
			out[i].Address = k.Address
			l, err := server(k.Address, id, k.Token)
			if err == nil {
				out[i].Shows, err = l.library(ctx, k.User)
			}
			if err != nil {
				if out[i].Err = tell(err); out[i].Err == media.Blocked {
					out[i].Err = media.Away // it answered when the code was typed, so it is allowed
				}
			}
		})
	}
	all.Wait()
	return out
}

// library reads the movies, series and episodes the person may see. A show's Total is its episodes without the specials.
func (l line) library(ctx context.Context, user string) ([]media.Show, error) {
	var series, episodes, movies []item
	for _, one := range []struct {
		kind string
		into *[]item
	}{{"Series", &series}, {"Episode", &episodes}, {"Movie", &movies}} {
		if err := l.items(ctx, user, one.kind, one.into); err != nil {
			return nil, err
		}
	}
	var list []*media.Title
	byID := map[string]*media.Title{} // by Jellyfin's own id of a series
	for _, it := range series {
		f := media.NewTitle(string(it.ID), it.tmdb("show"), string(it.Name), 0)
		f.Rating = it.UserData.rating()
		byID[string(it.ID)] = f
		list = append(list, f)
	}
	for _, it := range episodes {
		season := int(it.ParentIndexNumber)
		if season < 1 { // season 0 holds the specials
			continue
		}
		f := byID[string(it.SeriesID)]
		if f == nil { // a series the list didn't have; what was watched in it still counts
			f = media.NewTitle(string(it.SeriesID), "", string(it.SeriesName), 0)
			byID[string(it.SeriesID)] = f
			list = append(list, f)
		}
		f.Total++
		u := it.UserData
		if u == nil || !u.Played {
			continue
		}
		e := watch.Episode{Season: season, Number: int(it.IndexNumber), At: when(u.LastPlayedDate), Minutes: int(it.RunTimeTicks / 600e6)}
		if r := u.rating(); r != nil {
			e.Rating = *r
		}
		f.Add(media.Place(season, int(it.IndexNumber)), e)
	}
	for _, it := range movies {
		f := media.NewTitle("", it.tmdb("movie"), string(it.Name), 1)
		if u := it.UserData; u != nil {
			if u.Played {
				f.Add("1/1", watch.Episode{Season: 1, Number: 1, At: when(u.LastPlayedDate)})
			}
			f.Rating = u.rating()
		}
		list = append(list, f)
	}
	out := make([]media.Show, 0, len(list))
	for _, f := range media.Merge(list) {
		out = append(out, f.Finish())
	}
	return out, nil
}

// items asks for every item of one kind that the person may see, a page at a time.
func (l line) items(ctx context.Context, user, kind string, into *[]item) error {
	if user == "" {
		return media.Failed{Problem: SignIn, Why: "no user to read for"}
	}
	for from := 0; ; {
		var a listed
		path := pathItems + "&userId=" + query(user) + "&IncludeItemTypes=" + kind + "&StartIndex=" + strconv.Itoa(from) + "&Limit=" + strconv.Itoa(pageSize)
		if err := l.get(ctx, path, &a); err != nil {
			return err
		}
		*into = append(*into, a.Items...)
		from += len(a.Items)
		total := int(a.TotalRecordCount)
		if len(a.Items) == 0 || total > 0 && from >= total || total == 0 && len(a.Items) != pageSize {
			return nil
		}
	}
}

// tmdb makes the title's id from its number at TMDB, or "" without one.
func (it item) tmdb(kind string) string {
	for k, v := range it.ProviderIds {
		if !strings.EqualFold(k, "tmdb") {
			continue
		}
		if id := model.ID(kind, strings.TrimLeft(string(v), "0")); model.IsID(id) {
			return id
		}
	}
	return ""
}

// rating gives the person's own verdict on an item, from 1 to 10: a number when Jellyfin has one, else a favourite at the
// top, and a like or a dislike below it. Jellyfin has no stars like Plex has; the heart is what people give.
func (u *userData) rating() *float64 {
	if u == nil {
		return nil
	}
	var r float64
	switch {
	case u.Rating != nil && *u.Rating > 0:
		r = min(float64(*u.Rating), 10)
	case u.IsFavorite:
		r = 10
	case u.Likes != nil:
		if *u.Likes {
			r = 8
		} else {
			r = 4
		}
	default:
		return nil
	}
	return &r
}

// when reads a date Jellyfin gave: more digits than Go writes, and sometimes without a zone.
func when(raw media.Text) time.Time {
	s := strings.TrimSpace(string(raw))
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t
		}
	}
	return time.Time{}
}
