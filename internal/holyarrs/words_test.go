package holyarrs

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"taste/internal/model"
)

// inPolish answers details as HolyArrs does for a page in Polish: the name and the description change, nothing else. 60059
// has no description in Polish, so the English one comes.
func inPolish(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-HolyArrs-Language") != "pl" {
		return false
	}
	switch id := strings.TrimPrefix(r.URL.Path, details); id {
	case "1396":
		return body(`{"tmdb_id":"1396","kind":"show","name":"Na złej drodze","overview":"Nauczyciel chemii.","genres":["Drama"],"keywords":["cancer"]}`)(w, r)
	case "60059":
		return body(`{"tmdb_id":"60059","kind":"show","name":"Zadzwoń do Saula","overview":"Six years before."}`)(w, r)
	case "7":
		return status(404)(w, r)
	}
	return status(502)(w, r)
}

func TestWordsAreKeptPerLanguage(t *testing.T) {
	s, dir := serve(t, inPolish), t.TempDir()
	c, k := client(s, dir)
	english, err := c.Show(t.Context(), "1396")
	if err != nil {
		t.Fatal(err)
	}
	if _, asked := c.Words("pl", "1396"); asked || s.count(details) != 1 {
		t.Fatal("looking asked HolyArrs")
	}
	list := []string{"1396", "60059", "7", "x", "../1"} // 7 is no show any more
	want := model.Words{Name: "Na złej drodze", Overview: "Nauczyciel chemii."}
	for _, when := range []string{"at first", "again", "after a restart"} {
		c.Translate(t.Context(), "pl", list)
		idle(t, c)
		if got, asked := c.Words("pl", "1396"); got != want || !asked {
			t.Errorf("%s: %+v %v", when, got, asked)
		}
		if got, asked := c.Words("pl", "7"); got != (model.Words{}) || !asked {
			t.Errorf("%s: a show that is gone: %+v %v", when, got, asked)
		}
		if n := s.count(details); n != 4 {
			t.Errorf("%s: %d calls instead of one for each show, %v", when, n, s.seen())
		}
		if when == "again" {
			c, k = client(s, dir)
		}
	}
	// The English details are what the picks are made from. They stay as they were, also on disk.
	if now, _ := c.Peek("1396"); now.Name != english.Name || now.Overview != english.Overview || len(now.Keywords) != len(english.Keywords) {
		t.Errorf("the English details changed: %+v", now)
	}
	if _, asked := c.Words("de", "1396"); asked {
		t.Error("Polish words count for German")
	}
	k.pass(31 * 24 * time.Hour)
	if got, asked := c.Words("pl", "1396"); got != want || asked {
		t.Errorf("after a month the old words do until there are new ones: %+v %v", got, asked)
	}
}

func TestNoWordsWhenHolyArrsIsAway(t *testing.T) {
	s, dir := serve(t, inPolish), t.TempDir()
	c, _ := client(s, dir)
	c.TranslateNow(t.Context(), "pl", []string{"1399"})
	if got, asked := c.Words("pl", "1399"); got != (model.Words{}) || asked {
		t.Errorf("%+v %v", got, asked)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "pl", "*")); len(files) != 0 {
		t.Errorf("kept something: %v", files)
	}
}

// What is about to be looked at doesn't wait for the pace, and ends when the time is up.
func TestTranslateNow(t *testing.T) {
	s := serve(t, inPolish)
	c, k := client(s, t.TempDir())
	c.TranslateNow(t.Context(), "pl", []string{"1396", "60059"})
	if a, _ := c.Words("pl", "1396"); a.Name == "" {
		t.Error("not there when it came back")
	}
	if b, _ := c.Words("pl", "60059"); b.Name != "Zadzwoń do Saula" {
		t.Errorf("%+v", b)
	}
	c.TranslateNow(t.Context(), "pl", []string{"1396"})
	if n := s.count(details); n != 2 || len(k.waits) != 0 {
		t.Errorf("%d calls, waited %v", n, k.waits)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	c.TranslateNow(ctx, "pl", []string{"7"})
	if _, asked := c.Words("pl", "7"); asked {
		t.Error("asked after the time was up")
	}
}

// A damaged file, or one that was cut off while saving, is as good as none.
func TestDamagedWords(t *testing.T) {
	s, dir := serve(t, inPolish), t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pl"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"1396.json": `{"name":`, "new-1": `{"name":"Half"`, "60059.txt": "{}"} {
		if err := os.WriteFile(filepath.Join(dir, "pl", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, _ := client(s, dir)
	c.TranslateNow(t.Context(), "pl", []string{"1396"})
	if got, asked := c.Words("pl", "1396"); got.Name != "Na złej drodze" || !asked {
		t.Errorf("%+v %v", got, asked)
	}
}

// Someone reads the names, and the IMDb ids can take minutes. So names never wait for a line of ids.
func TestNamesDontWaitForIDs(t *testing.T) {
	answered := make(chan struct{})
	s := serve(t, func(w http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "lookup") {
			<-answered
			return body(`{"shows":[]}`)(w, r)
		}
		return inPolish(w, r)
	})
	c, _ := client(s, t.TempDir())
	ids := []string{"1396", "60059"}
	for _, id := range ids {
		c.Show(t.Context(), id)
	}
	c.Identify(t.Context(), ids)
	until(t, "the first id is asked for", func() bool { return s.count("lookup") == 1 })
	c.Translate(t.Context(), "pl", ids)
	there := func() bool { _, asked := c.Words("pl", "60059"); return asked }
	for end := time.Now().Add(2 * time.Second); !there() && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	if !there() || s.count("lookup") != 1 {
		t.Errorf("named: %v, with %d ids asked for", there(), s.count("lookup"))
	}
	close(answered)
	idle(t, c)
}
