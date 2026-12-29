// Package importer brings in earlier ratings once, from a file the owner puts in the data folder.
package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"taste/internal/model"
)

// Item is one show from the file, with the answer it will become.
type Item struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Answer model.Answer `json:"answer"`
}

// Waiting is the list shown before anything counts.
type Waiting struct {
	Rated   int      `json:"rated"`
	Skipped int      `json:"skipped"`
	Items   []Item   `json:"items"`
	Left    []string `json:"left"` // names without an id, or without a usable rating
}

// line is one show as the file has it. The id may be a number, a text or null.
type line struct {
	Name     string          `json:"name"`
	IMDb     string          `json:"imdb"`
	TMDB     json.RawMessage `json:"tmdb"`
	Rating   float64         `json:"rating"`
	NotForMe bool            `json:"not_for_me"`
}

var number = regexp.MustCompile(`^[1-9][0-9]*$`)

// answer turns 1 to 10 into an answer, and gives "" for a rating that is missing or off the scale.
func (l line) answer() model.Answer {
	switch {
	case l.NotForMe:
		return model.NotForMe
	case l.Rating < 1 || l.Rating > 10:
		return ""
	case l.Rating >= 9:
		return model.Loved
	case l.Rating >= 6:
		return model.Liked
	}
	return model.Disliked
}

// Finder looks up a TMDB id.
type Finder interface {
	ByIMDb(ctx context.Context, imdb string) (string, error)
}

// Find reads import.json in dir. Nil without an error means there is no such file.
// It asks HolyArrs about every show without a TMDB id, so it can take a while: call it in the background and keep the
// list. If HolyArrs is away, that is an error, so no show is called missing only because of that.
func Find(ctx context.Context, dir string, f Finder) (*Waiting, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "import.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("importer: %w", err)
	}
	var lines []line
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil, fmt.Errorf("importer: %w", err)
	}
	w, seen := &Waiting{Items: []Item{}, Left: []string{}}, map[string]bool{}
	for _, l := range lines {
		a, id := l.answer(), strings.Trim(string(l.TMDB), `"`)
		if !number.MatchString(id) {
			id = ""
		}
		if a != "" && id == "" && l.IMDb != "" {
			if id, err = lookup(ctx, f, l.IMDb); err != nil {
				return nil, fmt.Errorf("importer: %w", err)
			}
		}
		if a == "" || id == "" {
			w.Left = append(w.Left, l.Name)
			continue
		}
		if seen[id] { // the same show twice: the first line counts
			continue
		}
		seen[id] = true
		w.Items = append(w.Items, Item{ID: id, Name: l.Name, Answer: a})
		if a == model.NotForMe {
			w.Skipped++
		} else {
			w.Rated++
		}
	}
	return w, nil
}

// sure is a show that HolyArrs certainly knows.
const sure = "tt0903747"

// lookup finds a TMDB id. Empty when there is none, or when it fails three times for this show while HolyArrs answers
// about another. An error means that HolyArrs is away.
func lookup(ctx context.Context, f Finder, imdb string) (string, error) {
	for range 3 {
		if id, err := f.ByIMDb(ctx, imdb); err == nil {
			return id, nil
		}
		if _, err := f.ByIMDb(ctx, sure); err != nil {
			return "", err
		}
	}
	return "", nil
}

// Add puts the list into the profile. Answers that are already there stay. What Undo would bring back gets the list
// too: Undo takes back only what the person did, and the file is read only once.
func Add(p *model.Profile, w *Waiting, now time.Time) {
	if w == nil {
		return
	}
	for _, i := range w.Items {
		with := func(e model.Entry) model.Entry {
			if e.Answer != "" {
				return e
			}
			return model.Entry{Answer: i.Answer, At: now, From: "import", Note: e.Note}
		}
		p.Entries[i.ID] = with(p.Entries[i.ID])
		if u := p.Undo; u != nil && u.TMDB == i.ID {
			var before model.Entry
			if u.Before != nil {
				before = *u.Before
			}
			before = with(before)
			u.Before = &before
		}
	}
}

// Done renames import.json to import.done.json, so it counts once. A file that is already gone is fine.
func Done(dir string) error {
	err := os.Rename(filepath.Join(dir, "import.json"), filepath.Join(dir, "import.done.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
