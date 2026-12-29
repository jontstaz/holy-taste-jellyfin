package importer_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"taste/internal/importer"
	"taste/internal/model"
	"taste/internal/queue"
)

var now = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

type finder struct {
	ids   map[string]string
	err   error          // for every show
	bad   map[string]int // how often a lookup fails before it works
	asked []string
}

func (f *finder) ByIMDb(_ context.Context, imdb string) (string, error) {
	f.asked = append(f.asked, imdb)
	if f.bad[imdb] > 0 {
		f.bad[imdb]--
		return "", errors.New("failed")
	}
	return f.ids[imdb], f.err
}

func folder(t *testing.T, list string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "import.json"), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func find(t *testing.T, list string, f *finder) *importer.Waiting {
	t.Helper()
	w, err := importer.Find(context.Background(), folder(t, list), f)
	if err != nil || w == nil {
		t.Fatalf("got %v, %v", w, err)
	}
	return w
}

// Finding the file only makes a list. Nothing in the folder changes, and nothing counts before Add.
func TestImportWaitsForYes(t *testing.T) {
	list := `[{"name":"A","tvmaze":1,"imdb":"tt1","tmdb":11,"rating":9},{"name":"B","tvmaze":2,"imdb":"tt2","tmdb":"12","rating":6.5},{"name":"C","tvmaze":3,"imdb":"tt3","tmdb":13,"not_for_me":true}]`
	dir, f := folder(t, list), &finder{}
	w, err := importer.Find(context.Background(), dir, f)
	if err != nil {
		t.Fatal(err)
	}
	want := &importer.Waiting{Rated: 2, Skipped: 1, Left: []string{}, Items: []importer.Item{
		{ID: "11", Name: "A", Answer: model.Loved}, {ID: "12", Name: "B", Answer: model.Liked}, {ID: "13", Name: "C", Answer: model.NotForMe}}}
	if !reflect.DeepEqual(w, want) {
		t.Fatalf("got %+v", w)
	}
	if len(f.asked) != 0 {
		t.Errorf("looked up %d shows that have an id", len(f.asked))
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "import.json")); err != nil || string(raw) != list {
		t.Errorf("the file changed: %v", err)
	}
}

func TestImportNeverReplaces(t *testing.T) {
	w := find(t, `[{"name":"A","imdb":"tt1","tmdb":11,"rating":10},{"name":"B","imdb":"tt2","tmdb":12,"rating":3},{"name":"C","imdb":"tt3","tmdb":13,"rating":8}]`, &finder{})
	p, before := model.New(), model.Entry{Answer: model.Disliked, At: now.Add(-time.Hour), From: "page", Note: "slow"}
	p.Entries["11"] = before
	p.Entries["13"] = model.Entry{From: "page", Note: "only a note"}
	importer.Add(&p, w, now)
	if p.Entries["11"] != before {
		t.Errorf("replaced: %+v", p.Entries["11"])
	}
	if got, want := p.Entries["12"], (model.Entry{Answer: model.Disliked, At: now, From: "import"}); got != want {
		t.Errorf("got %+v", got)
	}
	if got, want := p.Entries["13"], (model.Entry{Answer: model.Liked, At: now, From: "import", Note: "only a note"}); got != want {
		t.Errorf("a note without an answer: %+v", got)
	}
}

func TestImportFindsMissingIds(t *testing.T) {
	f := &finder{ids: map[string]string{"tt1": "11"}}
	w := find(t, `[{"name":"A","imdb":"tt1","tmdb":null,"rating":9.5},{"name":"B","imdb":"tt2","tmdb":null,"rating":7},{"name":"C","imdb":"","tmdb":null,"not_for_me":true}]`, f)
	if !reflect.DeepEqual(w.Items, []importer.Item{{ID: "11", Name: "A", Answer: model.Loved}}) || w.Rated != 1 || w.Skipped != 0 {
		t.Errorf("got %+v", w)
	}
	if !reflect.DeepEqual(w.Left, []string{"B", "C"}) {
		t.Errorf("left out: %v", w.Left)
	}
	if !reflect.DeepEqual(f.asked, []string{"tt1", "tt2"}) {
		t.Errorf("asked for %v", f.asked)
	}
}

// When HolyArrs is away nobody knows whether a show exists, so nothing is called missing.
func TestImportTriesAgainLater(t *testing.T) {
	dir, away := folder(t, `[{"name":"A","imdb":"tt1","tmdb":null,"rating":9}]`), errors.New("away")
	if w, err := importer.Find(context.Background(), dir, &finder{err: away}); w != nil || !errors.Is(err, away) {
		t.Errorf("got %v, %v", w, err)
	}
}

// One show that HolyArrs fails on, while it answers about others, doesn't keep the rest from being offered.
func TestImportOneFailedLookup(t *testing.T) {
	list := `[{"name":"A","imdb":"tt1","tmdb":null,"rating":9},{"name":"bad","imdb":"tt2","tmdb":null,"rating":9},{"name":"C","imdb":"tt3","tmdb":null,"rating":7},{"name":"D","tmdb":14,"rating":3}]`
	f := &finder{ids: map[string]string{"tt1": "11", "tt2": "12", "tt3": "13"}, bad: map[string]int{"tt2": 1000}}
	w := find(t, list, f)
	if !reflect.DeepEqual(w.Items, []importer.Item{{ID: "11", Name: "A", Answer: model.Loved}, {ID: "13", Name: "C", Answer: model.Liked}, {ID: "14", Name: "D", Answer: model.Disliked}}) || !reflect.DeepEqual(w.Left, []string{"bad"}) {
		t.Errorf("got %+v", w)
	}
	if len(f.asked) > 10 {
		t.Errorf("%d lookups for three shows", len(f.asked))
	}
	f.bad["tt2"] = 1 // only a hiccup
	if w := find(t, list, f); len(w.Items) != 4 || len(w.Left) != 0 {
		t.Errorf("after a hiccup: %+v", w)
	}
}

// Undo takes back what the person did, and nothing of what the file brought.
func TestImportOutlivesUndo(t *testing.T) {
	w := find(t, `[{"name":"A","tmdb":11,"rating":10}]`, &finder{})
	brought := model.Entry{Answer: model.Loved, At: now, From: "import"}
	mine := model.Entry{Answer: model.Disliked, At: now.Add(-time.Hour), From: "page"}
	for _, c := range []struct {
		name string
		now  *model.Entry // when the list comes in
		undo model.Undo
		want model.Entry // after Undo
	}{
		{"skipped", nil, model.Undo{TMDB: "11", Cur: -1}, brought},
		{"answered", &mine, model.Undo{TMDB: "11", Cur: -1}, brought},
		{"cleared", nil, model.Undo{TMDB: "11", Cur: -1, Before: &mine}, mine},
	} {
		p := model.New()
		if c.now != nil {
			p.Entries["11"] = *c.now
		}
		p.Undo = &c.undo
		importer.Add(&p, w, now)
		if c.now != nil && p.Entries["11"] != *c.now {
			t.Errorf("%s: replaced by %+v", c.name, p.Entries["11"])
		}
		queue.Undo(&p)
		if p.Entries["11"] != c.want {
			t.Errorf("%s: after Undo %+v", c.name, p.Entries["11"])
		}
	}
	p := model.New()
	p.Undo = &model.Undo{TMDB: "99", Cur: -1}
	importer.Add(&p, w, now)
	if p.Undo.Before != nil {
		t.Error("changed Undo for another show")
	}
}

func TestImportOnce(t *testing.T) {
	dir := folder(t, `[{"name":"A","imdb":"tt1","tmdb":11,"rating":9}]`)
	for range 2 {
		if err := importer.Done(dir); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "import.done.json")); err != nil {
		t.Error(err)
	}
	w, err := importer.Find(context.Background(), dir, &finder{})
	if w != nil || err != nil {
		t.Errorf("got %v, %v", w, err)
	}
	p := model.New()
	importer.Add(&p, w, now)
	if len(p.Entries) != 0 {
		t.Error("added something without a list")
	}
}

func TestImportScale(t *testing.T) {
	w := find(t, `[{"name":"a","tmdb":1,"rating":10},{"name":"b","tmdb":2,"rating":9},{"name":"c","tmdb":3,"rating":8.5},{"name":"d","tmdb":4,"rating":6},{"name":"e","tmdb":5,"rating":5.5},{"name":"f","tmdb":6,"rating":1}]`, &finder{})
	want := []model.Answer{model.Loved, model.Loved, model.Liked, model.Liked, model.Disliked, model.Disliked}
	for i, a := range want {
		if w.Items[i].Answer != a {
			t.Errorf("%s: got %s, want %s", w.Items[i].Name, w.Items[i].Answer, a)
		}
	}
}

// Slips in a file made by hand: no rating, one off the scale, an id that is no id, and one show twice.
func TestImportOddLines(t *testing.T) {
	w := find(t, `[{"name":"none","tmdb":1},{"name":"zero","tmdb":2,"rating":0},{"name":"eleven","tmdb":3,"rating":11},{"name":"bad id","tmdb":"../x","rating":9},{"name":"A","tmdb":4,"rating":9},{"name":"A again","tmdb":4,"rating":2}]`, &finder{})
	if !reflect.DeepEqual(w.Items, []importer.Item{{ID: "4", Name: "A", Answer: model.Loved}}) || w.Rated != 1 {
		t.Errorf("got %+v", w)
	}
	if !reflect.DeepEqual(w.Left, []string{"none", "zero", "eleven", "bad id"}) {
		t.Errorf("left out: %v", w.Left)
	}
	if w, err := importer.Find(context.Background(), folder(t, `{"not":"a list"`), &finder{}); w != nil || err == nil {
		t.Errorf("a broken file: %v, %v", w, err)
	}
}
