package pages

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var jpeg = append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte("x"), 996)...)

type tmdb struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	code  int
	body  []byte
	slow  time.Duration
}

func pictures(t *testing.T) *tmdb {
	s := &tmdb{code: 200, body: jpeg}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.URL.Path)
		code, body, slow := s.code, s.body, s.slow
		s.mu.Unlock()
		time.Sleep(slow)
		w.WriteHeader(code)
		w.Write(body)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *tmdb) set(code int, body []byte) { s.mu.Lock(); s.code, s.body = code, body; s.mu.Unlock() }

// pics gets pictures as the page does: what came for each, nil for a picture there isn't. What is left out can be had later.
func (b *bench) pics(size string, names ...string) map[string]*string {
	b.t.Helper()
	key := "pics/" + size + "/" + strings.Join(names, "~")
	f := b.Serve(b.t.Context(), key+".js")
	body, ok := strings.CutPrefix(string(f.Body), `taste.reply("`+key+`",`)
	got := map[string]*string{}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(body, ");")), &got); f.Status != 200 || !ok || err != nil {
		b.t.Fatalf("%d %v %.200s", f.Status, err, f.Body)
	}
	return got
}

var jpegData = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)

func TestImageNames(t *testing.T) {
	b, s := setup(t), pictures(t)
	b.images = newImages(t.TempDir(), s.URL+"/t/p", 1<<20)
	for size, names := range map[string][]string{"w185": {"abc.jpg"}, "w342": {"Ab9.jpg", "b.jpg"}, "w780": {"x.jpg"}, "w1280": {"y_-.png"}} {
		got := b.pics(size, names...)
		for _, n := range names {
			if got[n] == nil || *got[n] != jpegData {
				t.Errorf("%s/%s did not come", size, n)
			}
		}
	}
	if !slices.Contains(s.asked, "/t/p/w185/abc.jpg") || len(s.asked) != 5 {
		t.Errorf("asked for %v", s.asked)
	}
	many := strings.TrimSuffix(strings.Repeat("a.jpg~", 25), "~")
	for _, p := range []string{"pics/w500/abc.jpg.js", "pics/original/abc.jpg.js", "pics/w185/../abc.jpg.js", "pics/w185/..%2fabc.jpg.js", "pics/w185/a/b.jpg.js", "pics/w185/abc.svg.js", "pics/w185/.jpg.js", "pics/w185/http://x.jpg.js", "pics/w185/abc.jpg", "pics/w185/abc.jpg.js\n", "pics/w185/a@evil.jpg.js",
		"pics/w185/a.jpg~.js", "pics/w185/~a.jpg.js", "pics/w185/a.jpg~../b.jpg.js", "pics/w185/.js", "pics/", "pics/w185/" + many + ".js", "i/w185/abc.jpg", `pics/w185/a.jpg");alert(1)//.js`} {
		if f := b.Serve(t.Context(), p); f.Status != 404 {
			t.Errorf("%q: %d", p, f.Status)
		}
	}
	if len(s.asked) != 5 {
		t.Errorf("asked for %v", s.asked)
	}
}

func TestImageCacheStaysSmall(t *testing.T) {
	b, s, dir := setup(t), pictures(t), t.TempDir()
	b.images = newImages(dir, s.URL, 10*1000)
	get := func(i int) {
		t.Helper()
		if n := fmt.Sprintf("p%d.jpg", i); b.pics("w185", n)[n] == nil {
			t.Fatal("no picture")
		}
	}
	disk := func() (n int64) {
		l, _ := filepath.Glob(dir + "/*")
		for _, p := range l {
			i, _ := os.Stat(p)
			n += i.Size()
		}
		return n
	}
	for i := range 10 {
		get(i)
		time.Sleep(10 * time.Millisecond) // file times are coarse
	}
	get(0)                                    // used again, so it is no longer the oldest
	time.Sleep(10 * time.Millisecond)         // file times are coarse
	b.images = newImages(dir, s.URL, 10*1000) // a restart keeps the order
	get(10)
	get(11)
	if n := disk(); n != 10*1000 {
		t.Errorf("%d bytes on disk", n)
	}
	n := len(s.asked)
	for _, i := range []int{0, 3, 9, 10, 11} {
		get(i)
	}
	if len(s.asked) != n {
		t.Errorf("fetched again: %v", s.asked[n:])
	}
	get(1)
	if len(s.asked) != n+1 {
		t.Error("the least recently used one is still there")
	}
	if b.images = newImages(dir, s.URL, 3000); disk() > 3000 {
		t.Errorf("%d bytes on disk after a smaller limit", disk())
	}
}

func TestOnlyPicturesAreKept(t *testing.T) {
	b, s, dir := setup(t), pictures(t), t.TempDir()
	b.images = newImages(dir, s.URL, 1<<20)
	s.set(404, nil)
	if got, there := b.pics("w185", "a.jpg")["a.jpg"]; got != nil || !there {
		t.Error("the page isn't told that there is no such picture")
	}
	s.set(200, []byte("<html>sign in to this network</html>"))
	if b.pics("w185", "a.jpg")["a.jpg"] != nil {
		t.Error("a web page is no picture")
	}
	s.set(200, jpeg)
	if b.pics("w185", "a.jpg")["a.jpg"] == nil {
		t.Error("a miss was remembered")
	}
}

// With TMDB away, pictures must not keep the page's clicks waiting.
func TestPicturesAwayDontHoldUpTheRest(t *testing.T) {
	b, s := setup(t), pictures(t)
	b.images = newImages(t.TempDir(), s.URL, 1<<20)
	b.images.wait = 30 * time.Millisecond
	s.mu.Lock()
	s.slow = 200 * time.Millisecond
	s.mu.Unlock()
	begin := time.Now()
	for i := range 40 {
		if got := b.pics("w185", fmt.Sprintf("p%d.jpg", i), fmt.Sprintf("q%d.jpg", i)); len(got) != 0 {
			t.Fatal("the page is told something about a picture nobody could ask for")
		}
	}
	if d := time.Since(begin); d > 150*time.Millisecond {
		t.Errorf("80 pictures held things up for %v", d)
	}
}

// Sixteen pictures that nobody has yet come side by side, not one after the other.
func TestPicturesOfOneFileComeTogether(t *testing.T) {
	b, s := setup(t), pictures(t)
	b.images = newImages(t.TempDir(), s.URL, 1<<20)
	s.slow = 40 * time.Millisecond
	var names []string
	for i := range 16 {
		names = append(names, fmt.Sprintf("p%d.jpg", i))
	}
	begin := time.Now()
	if got := b.pics("w342", names...); len(got) != 16 {
		t.Errorf("%d pictures", len(got))
	}
	if d := time.Since(begin); d > 300*time.Millisecond {
		t.Errorf("took %v", d)
	}
}
