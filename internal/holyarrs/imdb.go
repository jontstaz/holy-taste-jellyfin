package holyarrs

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"taste/internal/model"
)

var imdbID = regexp.MustCompile(`\Att[0-9]{1,12}\z`)

// Identify finds the IMDb ids of titles in the background, in order, one at a time and in step with Warm, and returns at
// once. The id is kept with the title's details, so one without those is left out. So is one that was asked about before:
// HolyArrs may know none. The same lookup says whether a movie is in a series, so an unsure one is asked about once a day
// until that is known.
func (c *Client) Identify(ctx context.Context, ids []string) {
	const mark = "imdb " // before the ids in warming, where Warm has its own
	open := func(id string) bool {
		k, _ := c.copyOf(id)
		return k.show.TMDB != "" && (k.told.IMDb == nil || k.show.Unsure && c.dayAfter(k.told.Asked))
	}
	var line []string
	for _, id := range ids {
		if !open(id) {
			continue
		}
		c.mu.Lock()
		if !c.warming[mark+id] {
			c.warming[mark+id] = true
			line = append(line, id)
		}
		c.mu.Unlock()
	}
	if len(line) == 0 {
		return
	}
	go func() {
		c.finding <- struct{}{}
		defer func() { <-c.finding }()
		for _, id := range line {
			if ctx.Err() == nil {
				c.identify(ctx, id)
			}
			c.mu.Lock()
			delete(c.warming, mark+id)
			c.mu.Unlock()
		}
	}()
}

// dayAfter says whether a day has passed since then.
func (c *Client) dayAfter(then time.Time) bool { return c.now().Sub(then).Abs() >= 24*time.Hour }

// identify looks one title up and keeps what that says. When HolyArrs doesn't answer, nothing is kept. The details
// of a movie that stays unsure are asked for again: HolyArrs may be able to read its series by now.
func (c *Client) identify(ctx context.Context, id string) {
	if c.turn(ctx) != nil {
		return
	}
	defer func() { <-c.warm }()
	hits, err := c.lookup(ctx, model.Kind(id), "tmdb:"+model.Number(id))
	if err != nil {
		return
	}
	if s := c.learn(id, hits); s.Unsure && c.waitTurn(ctx) == nil {
		_, _ = c.fetch(ctx, id)
	}
}

// learn keeps what a lookup said about a title.
func (c *Client) learn(id string, hits []hit) model.Show {
	c.disk.Lock()
	defer c.disk.Unlock()
	c.mu.Lock()
	k := c.kept[id]
	found, movie, late := "", model.Kind(id) == "movie", c.dayAfter(k.told.Asked)
	for _, h := range hits {
		if h.IDs.TMDB != model.Number(id) {
			continue
		}
		if imdbID.MatchString(h.IDs.IMDb) {
			found = h.IDs.IMDb
		}
		if in := h.Collection != nil; movie && (in || h.Known) {
			k.told.InSeries = &in
		} else if movie && late {
			k.told.Vague++
		}
	}
	if found != "" || k.told.IMDb == nil {
		k.show.IMDb, k.told.IMDb = found, &found
	}
	if movie {
		k.told.Asked = c.now()
		k.show.Unsure = unsure(k.show, k.told)
	}
	c.kept[id] = k
	c.mu.Unlock()
	if c.dir == "" {
		return k.show
	}
	var full answer
	raw, err := os.ReadFile(filepath.Join(c.dir, id+".json"))
	if err == nil && json.Unmarshal(raw, &full) == nil && full.TMDB == id {
		full.told = k.told
		c.save(full)
	}
	return k.show
}
