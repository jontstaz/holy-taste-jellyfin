package holyarrs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"taste/internal/model"
)

const (
	keepFor = 30 * 24 * time.Hour
	pace    = time.Second / 5 // between two calls of Warm: HolyArrs allows 600 a minute, and the page needs them too
	halfway = "new-"          // how the name of a file begins until it is whole
)

// item is a title in one of HolyArrs' lists, in the similar titles of another one, or in a series of films.
type item struct {
	TMDB      string   `json:"tmdb_id"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Year      int      `json:"year"`
	Overview  string   `json:"overview"`
	Poster    string   `json:"poster"`
	Backdrop  string   `json:"backdrop"`
	Genres    []string `json:"genres"`
	InLibrary bool     `json:"in_library"`
}

// titleID makes the id of a title HolyArrs named, and says whether it is one at all.
func titleID(kind, number string) (string, bool) {
	id := model.ID(kind, number)
	return id, model.IsID(id) && model.Kind(id) == kind
}

func (i item) show(id string) model.Show {
	return model.Show{TMDB: id, Kind: model.Kind(id), Name: i.Name, Year: i.Year, Overview: i.Overview, Poster: i.Poster, Backdrop: i.Backdrop, Genres: i.Genres, InLibrary: i.InLibrary}
}

// answer is one title's details. A kept file holds the same, plus the time and what is told. There, TMDB is the title's id.
type answer struct {
	item
	At       time.Time `json:"kept_at"`
	Keywords []string  `json:"keywords"`
	Votes    int       `json:"votes"`
	NeverAdd bool      `json:"never_add"`
	Seasons  []struct {
		Number int `json:"number"`
	} `json:"seasons"`
	Similar []item `json:"similar"`
	Partial bool   `json:"partial,omitempty"` // its source is away, so this is only what the library knows

	// Only for movies.
	Minutes    int    `json:"runtime_minutes,omitempty"`
	Status     string `json:"status,omitempty"`
	Collection *struct {
		Parts []item `json:"parts"`
	} `json:"collection,omitempty"`

	told
}

// kept is a full show in memory.
type kept struct {
	at   time.Time
	show model.Show
	told told
}

// Show gives the details of one title, kept on disk for 30 days. An older copy is better than an error. When it has to ask
// it may wait for room, see room.
func (c *Client) Show(ctx context.Context, tmdb string) (model.Show, error) {
	if !model.IsID(tmdb) {
		return model.Show{}, errors.New("not a title's id")
	}
	old, fresh := c.copyOf(tmdb)
	if fresh {
		return own(old.show), nil
	}
	var s model.Show
	var err error
	if ctx.Value(awaited{}) == nil {
		err = c.await(ctx)
	}
	if err == nil {
		s, err = c.fetch(ctx, tmdb)
	}
	if err != nil && old.show.TMDB != "" {
		return own(old.show), nil
	}
	return s, err
}

// ShowNow is Show for the one title someone just did something with: it never waits for room.
func (c *Client) ShowNow(ctx context.Context, tmdb string) (model.Show, error) {
	return c.Show(context.WithValue(ctx, awaited{}, true), tmdb)
}

// about is the path to a title's details.
func about(id string) string {
	return "/api/v1/metadata/" + model.Kind(id) + "/" + model.Number(id)
}

// fetch asks for the details of one title and keeps them.
func (c *Client) fetch(ctx context.Context, id string) (model.Show, error) {
	var a answer
	if err := c.get(ctx, about(id), &a); err != nil {
		return model.Show{}, err
	}
	if a.Name == "" || a.Partial {
		return model.Show{}, errors.New("HolyArrs sent no details, or only a part of them")
	}
	a.TMDB, a.At = id, c.now()
	c.disk.Lock()
	defer c.disk.Unlock()
	c.mu.Lock()
	old := c.kept[id]
	a.told = old.told
	if a.Collection == nil {
		a.Series = old.show.Series
	}
	if old.show.IMDb == "" && !c.fresh(old) { // a known one never changes. A missing one is asked for again, once a month
		a.IMDb = nil
	}
	s := c.keep(a)
	c.mu.Unlock()
	c.save(a)
	return own(s), nil
}

// Peek looks only at the kept copies. A show that was never fetched, but was in a list or similar to a fetched one,
// comes back bare: name, year, pictures and perhaps the description. A bare show has Votes 0, no Keywords and a nil
// Similar; a full one never has a nil Similar.
func (c *Client) Peek(tmdb string) (model.Show, bool) {
	if k, _ := c.copyOf(tmdb); k.show.TMDB != "" {
		return own(k.show), true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.bare[tmdb]
	return own(s), ok
}

// Warm fetches details in the background, in order, at most 2 at once (1 while a page is being used) and 5 a second, and
// returns at once.
func (c *Client) Warm(ctx context.Context, ids []string) {
	var line []string // what no Warm has in its line yet, so lines don't pile up while HolyArrs hangs
	c.mu.Lock()
	for _, id := range ids {
		if !c.warming[id] {
			c.warming[id] = true
			line = append(line, id)
		}
	}
	c.mu.Unlock()
	if len(line) == 0 {
		return
	}
	done := func(ids ...string) {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, id := range ids {
			delete(c.warming, id)
		}
	}
	go func() {
		for i, id := range line {
			if _, fresh := c.copyOf(id); fresh {
				done(id)
				continue
			}
			if c.turn(ctx) != nil {
				done(line[i:]...)
				return
			}
			go func() {
				c.Show(ctx, id)
				done(id)
				<-c.warm
			}()
		}
	}()
}

// turn waits until one more call may be made in the background, and takes a place in warm for it. The caller frees that. A
// page that was opened meanwhile gets the place first.
func (c *Client) turn(ctx context.Context) error {
	for {
		select {
		case c.warm <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		if err := c.waitTurn(ctx); err != nil {
			<-c.warm
			return err
		}
		c.mu.Lock()
		page := c.waits
		c.waits = false
		c.mu.Unlock()
		if !page {
			return nil
		}
		go c.sit()
	}
}

// waitTurn keeps all calls of Warm together to one pace. Time without calls isn't saved up. The more the pages need, the
// slower it is, down to a third: one person alone changes nothing yet. And it waits for room, see there.
func (c *Client) waitTurn(ctx context.Context) error {
	for {
		c.mu.Lock()
		now := c.now()
		wait, busy := c.room(now, background)
		full := wait > 0
		if full {
			wait = min(wait, again)
		} else {
			if c.next.Before(now) {
				c.next = now
			}
			wait = c.next.Sub(now)
			c.next = c.next.Add(pace * time.Duration(min(max(20, busy), 60)) / 20)
		}
		c.mu.Unlock()
		if wait > 0 {
			if err := c.sleep(ctx, wait); err != nil {
				return err
			}
		}
		if !full {
			return nil
		}
	}
}

// Owned gives the ids of the shows and movies in the library.
func (c *Client) Owned(ctx context.Context) (map[string]bool, error) {
	var a struct {
		Items []struct {
			Kind  string `json:"kind"`
			TMDB  string `json:"tmdb"`
			State string `json:"state"`
		} `json:"items"`
	}
	if err := c.get(ctx, "/api/v1/titles/owned", &a); err != nil {
		return nil, err
	}
	owned := map[string]bool{}
	for _, i := range a.Items {
		if id, ok := titleID(i.Kind, i.TMDB); ok && i.State == "owned" {
			owned[id] = true
		}
	}
	return owned, nil
}

// Search looks titles of one kind up by name. The results carry name, year, poster, backdrop and InLibrary, not keywords.
func (c *Client) Search(ctx context.Context, kind, words string) ([]model.Show, error) {
	words = strings.TrimSpace(words)
	if words == "" {
		return nil, nil
	}
	hits, err := c.lookup(context.WithValue(ctx, awaited{}, true), kind, words)
	if err != nil {
		return nil, err
	}
	var found []item
	for _, h := range hits {
		h.TMDB, h.Kind, h.InLibrary = h.IDs.TMDB, kind, h.TitleID > 0
		found = append(found, h.item)
	}
	return c.list(found), nil
}

// hit is a title HolyArrs found. Only for a number does it say the IMDb id, and whether a movie is in a series.
type hit struct {
	item
	IDs struct {
		TMDB string `json:"tmdb"`
		IMDb string `json:"imdb"`
	} `json:"ids"`
	TitleID    int       `json:"title_id"`
	Known      bool      `json:"collection_known"`
	Collection *struct{} `json:"collection"`
}

// lookup finds titles of one kind by name, or by a number such as tmdb:603.
func (c *Client) lookup(ctx context.Context, kind, term string) ([]hit, error) {
	var a struct {
		Shows  []hit `json:"shows"`
		Movies []hit `json:"movies"`
	}
	err := c.get(ctx, lookups(kind)+url.QueryEscape(term), &a)
	if kind == "movie" {
		return a.Movies, err
	}
	return a.Shows, err
}

// lookups is the path for that, up to what to look for.
func lookups(kind string) string {
	if kind == "movie" {
		return "/api/v1/titles/lookup?term="
	}
	return "/api/v1/shows/lookup?term="
}

// WellKnown gives more than 100 titles of one kind most people have heard of: the best known of today first, then those of each decade.
// Older ones need fewer votes, because fewer people voted on them. Movies get about twice as many votes as shows.
func (c *Client) WellKnown(ctx context.Context, kind string) ([]model.Show, error) {
	queries := []struct {
		votes int
		years string
	}{
		{5000, ""},
		{1500, "&from=2020-01-01"},
		{2000, "&from=2010-01-01&to=2019-12-31"},
		{1000, "&from=2000-01-01&to=2009-12-31"},
		{500, "&from=1990-01-01&to=1999-12-31"},
		{300, "&to=1989-12-31"},
	}
	found, errs := make([][]item, len(queries)), make([]error, len(queries))
	var all sync.WaitGroup
	for i, q := range queries {
		if kind == "movie" {
			q.votes *= 2
		}
		all.Go(func() {
			found[i], errs[i] = c.catalog(ctx, kind, fmt.Sprintf("sort=popular&votes=%d%s", q.votes, q.years), 2)
		})
	}
	all.Wait()
	if l := c.list(slices.Concat(found...)); len(l) > 0 {
		return l, nil
	}
	return nil, errors.Join(errs...)
}

// Explore gives about 60 well-rated titles of one kind as extra candidates.
func (c *Client) Explore(ctx context.Context, kind string) ([]model.Show, error) {
	l, err := c.catalog(ctx, kind, "sort=score&votes=500", 3)
	return c.list(l), err
}

// ByIMDb finds the id of a show. Empty when there is none.
func (c *Client) ByIMDb(ctx context.Context, imdb string) (string, error) {
	if !strings.HasPrefix(imdb, "tt") {
		return "", nil
	}
	found, err := c.Search(ctx, "show", "imdb:"+imdb)
	if err != nil || len(found) == 0 {
		return "", err
	}
	return found[0].TMDB, nil
}

// catalog reads up to n pages. When a later page fails, the earlier ones are still good.
func (c *Client) catalog(ctx context.Context, kind, query string, n int) ([]item, error) {
	var all []item
	for page := 1; page > 0 && n > 0; n-- {
		var a struct {
			Items []item `json:"items"`
			Next  int    `json:"next"`
		}
		if err := c.get(ctx, "/api/v1/explore/catalog?type="+kind+"s&"+query+"&page="+strconv.Itoa(page), &a); err != nil {
			if len(all) == 0 {
				return nil, err
			}
			break
		}
		all, page = append(all, a.Items...), a.Next
	}
	return all, nil
}

// get asks for one thing. When HolyArrs says it is too often, it tries again for a minute, because HolyArrs counts by the minute.
// Its errors name no show and no address, so they can be logged.
func (c *Client) get(ctx context.Context, path string, into any) error {
	begun := c.now()
	for wait := 2 * time.Second; ; wait = min(2*wait, 5*time.Second) {
		code, err := c.try(ctx, path, into)
		left := time.Minute - c.now().Sub(begun)
		switch {
		case err == nil && code < 300:
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		case code == 429 && left > 0:
			if err := c.sleep(ctx, min(wait, left)); err != nil {
				return err
			}
		case code == 0:
			return errors.New("HolyArrs did not answer")
		case code < 300:
			return errors.New("HolyArrs' answer could not be read")
		case code == 409:
			return ErrOff
		default:
			return refused(code)
		}
	}
}

// refused is the status HolyArrs answered instead.
type refused int

func (r refused) Error() string { return fmt.Sprintf("HolyArrs answered %d", int(r)) }

// try makes one call, with at most 3 open at once. Its place is free again before anyone waits.
func (c *Client) try(ctx context.Context, path string, into any) (int, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	cx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	return c.Do(cx, "GET", path, nil, into)
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// list turns items into shows, each once, and remembers them for Peek.
func (c *Client) list(items []item) []model.Show {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []model.Show
	seen := map[string]bool{}
	for _, i := range items {
		if id, ok := c.remember(i); ok && !seen[id] {
			seen[id] = true
			out = append(out, own(i.show(id)))
		}
	}
	return out
}

// remember keeps a bare show for Peek. It gives its id, and whether it is a usable show at all. The caller holds mu.
func (c *Client) remember(i item) (string, bool) {
	id, ok := titleID(i.Kind, i.TMDB)
	if !ok || i.Name == "" {
		return "", false
	}
	if i.Overview != "" || c.bare[id].Overview == "" { // similar titles come without a description
		c.bare[id] = i.show(id)
	}
	return id, true
}

// keep puts a full show into memory, and what it tells about similar ones. The caller holds mu.
func (c *Client) keep(a answer) model.Show {
	s := a.show(a.TMDB)
	s.Keywords, s.Votes, s.NeverAdd = a.Keywords, a.Votes, a.NeverAdd
	for _, n := range a.Seasons {
		if n.Number > 0 {
			s.Seasons++
		}
	}
	s.Similar = []string{} // never nil, see Peek
	for _, i := range a.Similar {
		if id, ok := c.remember(i); ok && !slices.Contains(s.Similar, id) {
			s.Similar = append(s.Similar, id)
		}
	}
	if a.IMDb != nil {
		s.IMDb = *a.IMDb
	}
	if s.Kind == "movie" {
		s.Minutes, s.Soon, s.Series = a.Minutes, soon(a), c.series(a)
		s.Unsure = unsure(s, a.told)
	}
	c.kept[s.TMDB] = kept{a.At, s, a.told}
	return s
}

// copyOf gives the kept copy, if any, and whether it is new enough.
func (c *Client) copyOf(id string) (kept, bool) {
	c.load.Do(c.read)
	c.mu.Lock()
	defer c.mu.Unlock()
	k := c.kept[id]
	return k, c.fresh(k)
}

// fresh says whether a kept copy is new enough. A clock that was far ahead must not keep one for years.
func (c *Client) fresh(k kept) bool { return c.now().Sub(k.at).Abs() < keepFor }

// read loads the kept files, once. A file that can't be read is fetched again when it is needed.
func (c *Client) read() {
	if c.dir == "" {
		return
	}
	files, _ := os.ReadDir(c.dir)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range files {
		if strings.HasPrefix(f.Name(), halfway) { // stopped while saving
			_ = os.Remove(filepath.Join(c.dir, f.Name()))
			continue
		}
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !model.IsID(id) {
			continue
		}
		var a answer
		raw, err := os.ReadFile(filepath.Join(c.dir, f.Name()))
		if err == nil && json.Unmarshal(raw, &a) == nil && a.TMDB == id && a.Name != "" {
			c.keep(a)
		}
	}
}

// save writes one show to disk. When that fails the show is still in memory, and is fetched again after a restart.
func (c *Client) save(a answer) { c.put("", a.TMDB, a) }

// put writes one file, in the folder of a language if there is one, in one step.
func (c *Client) put(lang, tmdb string, v any) {
	if c.dir == "" {
		return
	}
	dir := filepath.Join(c.dir, lang)
	raw, err := json.Marshal(v)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, halfway+"*")
	if err != nil {
		return
	}
	_, err = f.Write(raw)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, tmdb+".json"))
	}
	if err != nil {
		os.Remove(f.Name())
	}
}

// own copies the lists, so that nobody changes the kept ones.
func own(s model.Show) model.Show {
	s.Genres, s.Keywords, s.Similar, s.Series = slices.Clone(s.Genres), slices.Clone(s.Keywords), slices.Clone(s.Similar), slices.Clone(s.Series)
	return s
}
