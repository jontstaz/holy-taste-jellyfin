// Package engine turns what a person did into picks, with reasons that are true.
package engine

import (
	"math"

	"taste/internal/model"
)

const (
	watched = 0.5 // what a title counts that was watched and not rated, or is on the list
	always  = 5   // so much all that were only watched may count together, however little is rated: ten of them
)

// Taste is what one person's titles on one side say about them. Notes holds, per title, a factor for some words:
// mostly its own Words, but "too slow" also counts when its keywords don't say slow. Said holds every answer that is a
// yes (loved, liked, want to watch) or a no, for the habits. Rated is how many titles have a verdict, a yes or a no.
// Other is the same for the other side, nil when nothing was answered or watched there.
type Taste struct {
	Signals map[string]float64
	Shows   map[string]model.Show
	Notes   map[string]map[string]float64
	Said    map[string]bool
	Rated   int
	Other   *Taste
}

// Signal is how much one show counts, for or against.
func Signal(e *model.Entry, w *model.Watched) float64 {
	var a model.Answer
	if e != nil {
		a = e.Answer
	}
	n := 0.0
	switch {
	case a == model.Loved:
		n = 3
	case a == model.Liked:
		n = 1
	case a.Rated():
		return -3 // watching a lot of it doesn't soften a no
	case a == model.Want, w != nil && w.Most():
		n = watched
	}
	if w != nil && w.Binged {
		n += 0.5
	}
	return n
}

// Read builds the Taste of a profile for one side, "show" or "movie", from the titles whose details are known. shows
// holds those of both sides.
func Read(p model.Profile, shows map[string]model.Show, side string) Taste {
	t := read(p, shows, side)
	for _, kind := range model.Sides {
		if kind == side {
			continue
		}
		if other := read(p, shows, kind); len(other.Signals) > 0 {
			t.Other = &other
		}
	}
	return t
}

// read gives what the titles of one side say by themselves. Those that were only watched never count more together than
// the rated ones, a no as much as a yes, or hundreds of them would drown out what the person really said.
func read(p model.Profile, shows map[string]model.Show, side string) Taste {
	t := Taste{Signals: map[string]float64{}, Shows: map[string]model.Show{}, Notes: map[string]map[string]float64{}, Said: map[string]bool{}}
	var unrated []string
	rated := 0.0
	add := func(id string) {
		if model.Kind(id) != side {
			return
		}
		if _, done := t.Signals[id]; done {
			return
		}
		var entry *model.Entry
		var seen *model.Watched
		if e, ok := p.Entries[id]; ok {
			entry = &e
		}
		if w, ok := p.Watched[id]; ok {
			seen = &w
		}
		t.Signals[id] = Signal(entry, seen)
		switch a := p.Entries[id].Answer; {
		case a.Rated():
			t.Rated++
			rated += math.Abs(Signal(entry, nil)) // without what a binge adds
		case a != model.Want && p.Watched[id].Most():
			unrated = append(unrated, id)
		}
		s, known := shows[id]
		if known {
			t.Shows[id] = s
		}
		if entry != nil {
			if a := entry.Answer; a.Rated() || a == model.Want {
				t.Said[id] = a == model.Loved || a == model.Liked || a == model.Want
			}
			if factors, _ := ReadNote(s, entry.Answer, entry.Note); len(factors) > 0 {
				t.Notes[id] = factors
			}
		}
	}
	for id := range p.Entries {
		add(id)
	}
	for id := range p.Watched {
		add(id)
	}
	share := min(1, max(rated, always)/(watched*float64(len(unrated))))
	for _, id := range unrated {
		t.Signals[id] -= watched * (1 - share)
	}
	return t
}
