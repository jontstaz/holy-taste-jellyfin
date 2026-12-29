// Package imdb knows how people on IMDb rate shows. IMDb puts all ratings into one file and renews it every day, free for
// personal, non-commercial use. The addon fetches that file now and then and looks shows up in it, so IMDb never learns which.
package imdb

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	name  = "title.ratings.tsv.gz" // at IMDb, and in the data folder
	week  = 7 * 24 * time.Hour
	limit = 64 << 20 // it has about 9 MB
)

type score struct {
	rating float64
	raters int
}

// Ratings is safe for use from many goroutines.
type Ratings struct {
	base, file string
	http       *http.Client
	now        func() time.Time

	mu    sync.Mutex
	known map[string]score // what was looked up, also in vain
	from  time.Time        // the time of the file it was looked up in
}

// New keeps the file in dir. base is where it comes from.
func New(dir, base string) *Ratings {
	return &Ratings{base: strings.TrimRight(base, "/"), file: filepath.Join(dir, name), now: time.Now, known: map[string]score{},
		http: &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DisableCompression: true, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}} // no other host
}

// Work keeps the file no older than a week, until ctx ends. When fetching fails it tries again an hour later.
func (r *Ratings) Work(ctx context.Context) {
	for failed := false; ; {
		err := r.refresh(ctx)
		if err != nil && !failed && ctx.Err() == nil {
			log.Printf("could not get the IMDb ratings: %v", err) // once, not every hour
		}
		failed = err != nil
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

// refresh fetches the file when there is none, or when it is a week old. Its errors hold no address, so they can be logged.
func (r *Ratings) refresh(ctx context.Context) error {
	if i, err := os.Stat(r.file); err == nil && r.now().Sub(i.ModTime()).Abs() < week { // a clock that was far ahead must not keep it for years
		return nil
	}
	ctx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	q, err := http.NewRequestWithContext(ctx, "GET", r.base+"/"+name, nil)
	if err != nil {
		return errors.New("the address is not one")
	}
	res, err := r.http.Do(q)
	if err != nil {
		return errors.New("IMDb did not answer")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("IMDb answered %d", res.StatusCode)
	}
	f, err := os.OpenFile(r.file+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return errors.New("the data folder can't be written to")
	}
	some := false
	err = read(io.TeeReader(io.LimitReader(res.Body, limit), f), func([]byte, score) bool { some = true; return true })
	if e := f.Close(); err == nil && e != nil || err == nil && !some {
		err = errors.New("the file could not be saved whole")
	}
	if err == nil {
		err = os.Rename(f.Name(), r.file)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return errors.New("the file with the ratings did not come through whole")
	}
	return nil
}

// Learn looks up the IMDb ids that weren't looked up before, all of them in one pass over the file. In a new file it looks
// up again what it knows. Without a file it does nothing.
func (r *Ratings) Learn(ids []string) {
	f, err := os.Open(r.file)
	if err != nil {
		return
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil {
		return
	}
	want := map[string]score{}
	r.mu.Lock()
	newer := !i.ModTime().Equal(r.from)
	for _, id := range ids {
		if _, there := r.known[id]; id != "" && !there {
			want[id] = score{}
		}
	}
	if newer {
		for id := range r.known {
			want[id] = score{}
		}
	}
	r.mu.Unlock()
	if len(want) == 0 {
		return
	}
	left := len(want)
	err = read(f, func(id []byte, s score) bool {
		if _, wanted := want[string(id)]; wanted {
			want[string(id)] = s
			left--
		}
		return left > 0
	})
	if err != nil {
		_ = os.Remove(r.file) // damaged, so Work fetches it anew. What was found before the damage is good
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.from = i.ModTime()
	for id, s := range want {
		if _, there := r.known[id]; err == nil || !there || s.raters > 0 {
			r.known[id] = s
		}
	}
}

// Of gives the rating from 1 to 10 of an IMDb id and how many people gave one. 0 and 0 when it isn't known.
func (r *Ratings) Of(id string) (rating float64, raters int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.known[id]
	return s.rating, s.raters
}

// read goes through the file line by line, as long as each says so. It holds one line at a time.
func read(from io.Reader, each func(id []byte, s score) bool) error {
	z, err := gzip.NewReader(from)
	if err != nil {
		return err
	}
	lines := bufio.NewScanner(z)
	if !lines.Scan() || strings.TrimSpace(lines.Text()) != "tconst\taverageRating\tnumVotes" {
		return errors.New("not the list of ratings")
	}
	for lines.Scan() {
		id, rest, _ := bytes.Cut(lines.Bytes(), []byte("\t"))
		rating, raters, ok := bytes.Cut(rest, []byte("\t"))
		if !ok || !bytes.HasPrefix(id, []byte("tt")) {
			continue
		}
		var s score
		var e1, e2 error
		s.rating, e1 = strconv.ParseFloat(string(rating), 64)
		s.raters, e2 = strconv.Atoi(string(raters))
		if e1 != nil || e2 != nil || s.rating < 1 || s.rating > 10 || s.raters < 1 {
			continue
		}
		if !each(id, s) {
			return nil
		}
	}
	return lines.Err()
}
