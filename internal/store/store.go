// Package store keeps one profile per person on disk.
package store

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"taste/internal/model"
)

// Owner is the owner of the server. Everyone else is a Person.
const Owner = "owner"

// Person is what somebody with an account in HolyArrs is called here, such as "p12". A new name there changes nothing.
func Person(id int64) string { return "p" + strconv.FormatInt(id, 10) }

// IsPerson says whether who is Owner, or p and a number.
func IsPerson(who string) bool {
	id, err := strconv.ParseInt(strings.TrimPrefix(who, "p"), 10, 64)
	return who == Owner || err == nil && id > 0 && who == Person(id)
}

// keep is how many action ids are remembered, so that a repeat does nothing.
const keep = 500

// Store is safe for use from many goroutines.
type Store struct {
	dir    string
	mu     sync.Mutex
	people map[string]saved
}

// saved is a profile as it was written. Everyone decodes their own copy, so no map is ever shared.
type saved struct {
	raw     []byte
	unsaved bool // nothing is on disk yet
}

// Open reads the folder, making it when needed.
func Open(dir string) (*Store, error) {
	dir = filepath.Join(dir, "profiles")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir, people: map[string]saved{}}, nil
}

// People gives everyone who has a profile, the owner first, then by number.
func (s *Store) People() []string {
	var out []string
	files, _ := os.ReadDir(s.dir)
	for _, f := range files {
		if who, ok := strings.CutSuffix(f.Name(), ".json"); ok && IsPerson(who) { // not a copy or a damaged file
			out = append(out, who)
		}
	}
	number := func(who string) string { return strings.TrimPrefix(who, Owner) } // empty for the owner
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(len(number(a))-len(number(b)), strings.Compare(number(a), number(b)))
	})
	return out
}

// Read gives a copy that is safe to keep and change.
// When the profile and the copy before are both damaged, they are put aside and an empty profile says so in its Notice.
// A file that can't be read at all is an error, and stays as it is.
func (s *Store) Read(who string) (model.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now, err := s.load(who)
	if err != nil {
		return model.New(), err
	}
	return decode(now.raw)
}

// Change runs f on the profile and saves it, one change at a time. When op is not empty and was seen before, f is not run.
// When f or the saving fails nothing changed, and the profile comes back as it was. f must not call the store.
func (s *Store) Change(who, op string, f func(*model.Profile) error) (model.Profile, error) {
	return s.change(who, op, f, false)
}

// Forget is Change for taking a Plex key out for good: the copy before no longer holds it either.
func (s *Store) Forget(who, op string, f func(*model.Profile) error) (model.Profile, error) {
	return s.change(who, op, f, true)
}

func (s *Store) change(who, op string, f func(*model.Profile) error, forget bool) (model.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now, err := s.load(who)
	if err != nil {
		return model.New(), err
	}
	p, err := decode(now.raw)
	if err != nil || op != "" && slices.Contains(p.Done, op) {
		return p, err
	}
	next, err := s.apply(who, op, now, p, f, forget)
	if err != nil {
		p, _ = decode(now.raw)
		return p, err
	}
	s.people[who] = next
	return decode(next.raw)
}

// apply runs f on p and writes the result, with the profile before it as the copy. With forget the copy is the result too.
func (s *Store) apply(who, op string, now saved, p model.Profile, f func(*model.Profile) error, forget bool) (saved, error) {
	if err := f(&p); err != nil {
		return saved{}, err
	}
	if op != "" {
		p.Done = append(p.Done, op)
	}
	p.Done = p.Done[max(0, len(p.Done)-keep):]
	p.Format = model.Format // whatever f did
	raw, err := json.Marshal(p)
	if err != nil {
		return saved{}, err
	}
	// The copy is written from memory, never from the newest file: that one may be the damaged one.
	// Before the first save there is nothing to copy, and an empty copy would look like a recovery.
	if !now.unsaved {
		before := now.raw
		if forget {
			before = raw
		}
		if err := write(s.file(who)+".bak", before); err != nil {
			return saved{}, err
		}
	}
	if err := write(s.file(who), raw); err != nil {
		return saved{}, err
	}
	return saved{raw: raw}, nil
}

func (s *Store) file(who string) string { return filepath.Join(s.dir, who+".json") }

// load gives the profile from memory, or from disk the first time.
func (s *Store) load(who string) (saved, error) {
	if now, ok := s.people[who]; ok {
		return now, nil
	}
	if !IsPerson(who) {
		return saved{}, errors.New("not a person's id")
	}
	var now saved
	p, err := read(s.file(who))
	missing := errors.Is(err, fs.ErrNotExist)
	if missing || errors.Is(err, errDamaged) {
		p, err = read(s.file(who) + ".bak")
		none := errors.Is(err, fs.ErrNotExist)
		switch {
		case err == nil:
			p.Notice = "app.recovered"
		case missing && none:
			p, now.unsaved, err = model.New(), true, nil
		case none || errors.Is(err, errDamaged):
			p, err = s.startFresh(who)
		}
	}
	if err != nil {
		return saved{}, err
	}
	if now.raw, err = json.Marshal(p); err != nil {
		return saved{}, err
	}
	s.people[who] = now
	return now, nil
}

// startFresh puts the damaged files aside, without the Plex tokens, and saves an empty profile that says so.
// The files are copied first and replaced last. Stopped anywhere, the next start still finds the damage or the notice.
func (s *Store) startFresh(who string) (model.Profile, error) {
	file, aside := s.file(who), s.file(fmt.Sprintf("%s.damaged-%d", who, time.Now().Unix()))
	for _, end := range []string{"", ".bak"} {
		raw, err := os.ReadFile(file + end)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil {
			err = write(aside+end, withoutTokens(raw))
		}
		if err != nil {
			return model.Profile{}, err
		}
	}
	p := model.New()
	p.Notice = "app.lost"
	raw, err := json.Marshal(p)
	if err != nil {
		return model.Profile{}, err
	}
	if err := write(file, raw); err != nil {
		return model.Profile{}, err
	}
	_ = os.Remove(file + ".bak") // if it stays, the next change writes over it
	return p, nil
}

var token = regexp.MustCompile(`"((?:server_)?token)"\s*:\s*"(?:[^"\\]|\\.)*"?`)

// withoutTokens empties the Plex tokens in a damaged file, which nobody could sign out of. The rest is kept for a repair.
func withoutTokens(raw []byte) []byte {
	var all map[string]json.RawMessage
	if json.Unmarshal(raw, &all) != nil {
		return token.ReplaceAll(raw, []byte(`"$1":""`))
	}
	for _, kind := range []string{"plex", "jellyfin", "scrob"} {
		var one map[string]json.RawMessage
		if json.Unmarshal(all[kind], &one) != nil {
			continue
		}
		for _, k := range []string{"token", "server_token"} {
			if _, ok := one[k]; ok {
				one[k] = json.RawMessage(`""`)
			}
		}
		delete(one, "servers")           // each holds a token, and the server tells the rest again
		all[kind], _ = json.Marshal(one) // it was just read, so it can be written
	}
	raw, _ = json.Marshal(all)
	return raw
}

// errDamaged stands in for the JSON error, which could quote what is in the file.
var errDamaged = errors.New("not a whole profile")

// read gives the profile in a file.
func read(file string) (model.Profile, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return model.Profile{}, err
	}
	return decode(raw)
}

// decode gives a profile with every map ready. What can't be, such as a show without an id in a file edited by hand, is
// left out: one such thing would blank the page.
func decode(raw []byte) (model.Profile, error) {
	var p model.Profile
	if json.Unmarshal(raw, &p) != nil {
		return model.New(), errDamaged
	}
	ready(&p.Entries)
	ready(&p.Watched)
	ready(&p.Rests)
	ready(&p.Requested)
	ready(&p.PlexSaid)
	ready(&p.JellyfinSaid)
	ready(&p.ScrobSaid)
	for kind, m := range p.WatchedBy {
		ready(&m)
		if len(m) == 0 {
			delete(p.WatchedBy, kind)
		} else {
			p.WatchedBy[kind] = m
		}
	}
	for _, side := range model.Sides {
		d := &p.On(side).Day
		ready(&d.Skipped)
		d.Cur = max(d.Cur, 0)
		d.Cards = titles(d.Cards)
		p.On(side).Next.Cards = titles(p.On(side).Next.Cards)
		for i, r := range d.Rows {
			d.Rows[i].Items = titles(r.Items)
		}
	}
	return p, nil
}

// ready makes a missing map, and keeps only what belongs to a title.
func ready[V any](m *map[string]V) {
	if *m == nil {
		*m = map[string]V{}
	}
	maps.DeleteFunc(*m, func(id string, _ V) bool { return !model.IsID(id) })
}

func titles(l []model.Card) []model.Card {
	return slices.DeleteFunc(l, func(c model.Card) bool { return !model.IsID(c.TMDB) })
}

// write puts raw in place in one step, so the file is always either the old one or the new one.
func write(file string, raw []byte) error {
	f, err := os.OpenFile(file+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(file+".tmp", file)
	}
	if err != nil {
		_ = os.Remove(file + ".tmp")
		return err
	}
	// Makes the rename last through a power loss. Not every file system can do it, and the file is in place already.
	if d, err := os.Open(filepath.Dir(file)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
