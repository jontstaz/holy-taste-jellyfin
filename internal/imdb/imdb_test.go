package imdb

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const header = "tconst\taverageRating\tnumVotes\n"

func zipped(text string) []byte {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	w.Write([]byte(text))
	w.Close()
	return b.Bytes()
}

// site is a pretend IMDb.
type site struct {
	*httptest.Server
	asked  atomic.Int32
	answer atomic.Value // of func(w http.ResponseWriter)
}

func serve(t *testing.T, raw []byte) *site {
	s := &site{}
	s.answer.Store(func(w http.ResponseWriter) { w.Write(raw) })
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asked.Add(1)
		if r.URL.Path != "/title.ratings.tsv.gz" {
			t.Errorf("asked for %s", r.URL.Path)
		}
		s.answer.Load().(func(http.ResponseWriter))(w)
	}))
	t.Cleanup(s.Close)
	return s
}

// open begins at a fixed moment, and the clock moves by hand.
func open(dir string, s *site, after time.Duration) *Ratings {
	r := New(dir, s.URL+"/")
	r.now = func() time.Time { return time.Now().Add(after) }
	return r
}

func check(t *testing.T, r *Ratings, id string, score float64, raters int) {
	t.Helper()
	if a, b := r.Of(id); a != score || b != raters {
		t.Errorf("%s: %v from %d, want %v from %d", id, a, b, score, raters)
	}
}

func TestLooksUpManyAtOnce(t *testing.T) {
	s := serve(t, zipped(header+"tt0000001\t5.7\t2100\ntt0903747\t9.5\t2300000\ntt10001870\t8.5\t90\n"))
	r := open(t.TempDir(), s, 0)
	r.Learn([]string{"tt0903747"}) // nothing is there yet, and that is no trouble
	check(t, r, "tt0903747", 0, 0)
	if err := r.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.Learn([]string{"tt0903747", "tt10001870", "tt0000009", ""})
	check(t, r, "tt0903747", 9.5, 2300000)
	check(t, r, "tt10001870", 8.5, 90)
	check(t, r, "tt0000009", 0, 0) // nobody rated it
	check(t, r, "tt0000001", 0, 0) // nobody asked
	check(t, r, "", 0, 0)
	r.Learn([]string{"tt0000001"}) // the others stay
	check(t, r, "tt0000001", 5.7, 2100)
	check(t, r, "tt0903747", 9.5, 2300000)
}

func TestFetchedAtMostOnceAWeek(t *testing.T) {
	const day = 24 * time.Hour
	s, dir := serve(t, zipped(header+"tt1\t8.0\t900\n")), t.TempDir()
	for _, c := range []struct {
		after time.Duration
		want  int32
	}{{0, 1}, {0, 1}, {6 * day, 1}, {8 * day, 2}} { // each time the program was started again
		if err := open(dir, s, c.after).refresh(t.Context()); err != nil || s.asked.Load() != c.want {
			t.Errorf("after %v: asked %d times, want %d (%v)", c.after, s.asked.Load(), c.want, err)
		}
	}
	// The file is from the future: the clock was wrong when it came.
	if err := open(dir, s, -400*day).refresh(t.Context()); err != nil || s.asked.Load() != 3 {
		t.Errorf("a file from next year is kept for years (%v)", err)
	}
}

func TestTheOldFileStaysWhenTheFetchFails(t *testing.T) {
	good := zipped(header + "tt1\t8.0\t900\n")
	s, dir := serve(t, good), t.TempDir()
	if err := open(dir, s, 0).refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	later := 8 * 24 * time.Hour
	for what, answer := range map[string]func(http.ResponseWriter){
		"refused":       func(w http.ResponseWriter) { w.WriteHeader(403) },
		"another page":  func(w http.ResponseWriter) { fmt.Fprint(w, "<html>Sign in to this network</html>") },
		"half of it":    func(w http.ResponseWriter) { w.Write(good[:len(good)-9]) },
		"cut off":       func(w http.ResponseWriter) { w.Header().Set("Content-Length", "999"); w.Write(good) },
		"another list":  func(w http.ResponseWriter) { w.Write(zipped("tconst\ttitleType\ntt1\tmovie\n")) },
		"an empty list": func(w http.ResponseWriter) { w.Write(zipped(header)) },
		"nothing":       func(http.ResponseWriter) {},
		"somewhere else": func(w http.ResponseWriter) {
			w.Header().Set("Location", s.URL+"/title.ratings.tsv.gz")
			w.WriteHeader(302)
		},
		"no answer, at all": func(http.ResponseWriter) { panic(http.ErrAbortHandler) },
	} {
		before := s.asked.Load()
		s.answer.Store(answer)
		r := open(dir, s, later)
		err := r.refresh(t.Context())
		if err == nil {
			t.Errorf("%s: called a success", what)
			continue
		}
		if text := err.Error(); strings.Contains(text, "127.0.0.1") || strings.Contains(text, dir) {
			t.Errorf("%s: tells too much: %s", what, text)
		}
		if n := s.asked.Load() - before; n != 1 {
			t.Errorf("%s: asked %d times", what, n)
		}
		r.Learn([]string{"tt1"})
		check(t, r, "tt1", 8, 900)
		if l, _ := os.ReadDir(dir); len(l) != 1 {
			t.Errorf("%s: %d files are left", what, len(l))
		}
	}
	s.answer.Store(func(w http.ResponseWriter) { w.Write(zipped(header + "tt1\t7.9\t950\n")) })
	r := open(dir, s, later)
	r.Learn([]string{"tt1"})
	if err := r.refresh(t.Context()); err != nil { // no week has to pass after a failure
		t.Fatal(err)
	}
	r.Learn([]string{"tt2"}) // a new file: what is known is looked up again too
	check(t, r, "tt1", 7.9, 950)
}

func TestADamagedFileIsFetchedAgain(t *testing.T) {
	good := zipped(header + "tt1\t8.0\t900\ntt2\t7.0\t900\n")
	s, dir := serve(t, good), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), good[:len(good)-12], 0o600); err != nil {
		t.Fatal(err)
	}
	r := open(dir, s, 0)
	r.Learn([]string{"tt9"})
	if err := r.refresh(t.Context()); err != nil || s.asked.Load() != 1 {
		t.Fatalf("asked %d times (%v)", s.asked.Load(), err)
	}
	r.Learn([]string{"tt2"})
	check(t, r, "tt2", 7, 900)
}

func TestOddLinesAreLeftOut(t *testing.T) {
	s := serve(t, zipped(header+"\n\ttt1\ntt1\ntt2\t8.0\ntt3\tx\t900\ntt4\t8.0\tmany\ntt5\t11.0\t900\ntt6\t8.0\t-5\ntt7\t8.1\t700\r\ntt8\t8.2\t800"))
	r := open(t.TempDir(), s, 0)
	if err := r.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.Learn([]string{"tt1", "tt2", "tt3", "tt4", "tt5", "tt6", "tt7", "tt8"})
	for _, id := range []string{"tt1", "tt2", "tt3", "tt4", "tt5", "tt6"} {
		check(t, r, id, 0, 0)
	}
	check(t, r, "tt7", 8.1, 700)
	check(t, r, "tt8", 8.2, 800)
}

// The real list has 1.6 million lines, and the addon may use little memory: neither fetching nor looking up may hold it.
func TestTheListIsNeverHeldInMemory(t *testing.T) {
	var text strings.Builder
	text.WriteString(header)
	const lines = 300_000
	for i := range lines {
		fmt.Fprintf(&text, "tt%07d\t7.%d\t%d\n", i, i%10, i)
	}
	s := serve(t, zipped(text.String()))
	r := open(t.TempDir(), s, 0)
	var ids []string
	for i := range 500 {
		ids = append(ids, fmt.Sprintf("tt%07d", lines-1-i*7))
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := r.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.Learn(ids)
	runtime.ReadMemStats(&after)
	if used := (after.TotalAlloc - before.TotalAlloc) >> 20; used > 3 { // all that was ever taken, the pretend IMDb's part included
		t.Errorf("%d MB for %d lines", used, lines)
	}
	check(t, r, ids[499], 7+float64((lines-1-499*7)%10)/10, lines-1-499*7)
}

func TestWorkFetchesAndEnds(t *testing.T) {
	s := serve(t, zipped(header+"tt1\t8.0\t900\n"))
	r := open(t.TempDir(), s, 0)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan bool)
	go func() { r.Work(ctx); close(done) }()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		if r.Learn([]string{"tt1"}); time.Now().After(end) {
			t.Fatal("never fetched")
		}
		if _, n := r.Of("tt1"); n == 900 {
			break
		}
	}
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("does not end")
	}
	if n := s.asked.Load(); n != 1 {
		t.Errorf("asked %d times", n)
	}
}
