package engine

import (
	"maps"
	"strings"
	"testing"

	"taste/internal/model"
)

// before is what one person got when the addon knew shows only. The file with it was written by the engine of that time, from
// the people and shows below. A line of Picks is the id, the kind of reason and the reasons, one of Rows its name, the
// show that name speaks of, if any, and what is in it.
type before struct {
	Name        string
	Picks, Rows []string
}

// watcher is someone whose picks are compared: all shows are known, and those without an answer are the candidates.
type watcher struct {
	name  string
	p     model.Profile
	shows map[string]model.Show
}

// asBefore are the picks and rows for shows of all these people.
func asBefore(all []watcher) []before {
	var out []before
	for _, w := range all {
		taste := Read(w.p, w.shows, "show")
		picks := Picks(taste, w.p, sorted(w.shows))
		b := before{Name: w.name}
		for _, c := range picks {
			b.Picks = append(b.Picks, strings.Join(append([]string{c.TMDB, c.Why}, c.Because...), " "))
		}
		for _, r := range Rows(taste, w.p, picks, w.shows) {
			b.Rows = append(b.Rows, strings.Join(append([]string{r.Key, r.Show}, ids(r.Items)...), " "))
		}
		out = append(out, b)
	}
	return out
}

// differ counts the places at which two lists aren't the same.
func differ(a, b []string) (n int) {
	for i := range max(len(a), len(b)) {
		if i >= len(a) || i >= len(b) || a[i] != b[i] {
			n++
		}
	}
	return n
}

// testPeople are the made-up people, each as they are, and once more with details for every show and a few watched ones.
func testPeople(t *testing.T) []watcher {
	shows, _ := readShows(t, "../../testdata/shows")
	var out []watcher
	for _, who := range people(t) {
		maps.DeleteFunc(who.Answers, func(id string, _ model.Answer) bool { return model.Kind(id) == "movie" })
		out = append(out, watcher{who.Name, answered(who.Answers), shows})
		p, n := answered(who.Answers), 0
		for _, s := range sorted(shows) {
			if len(s.Keywords) > 0 && who.Answers[s.TMDB] == "" && n < 8 {
				p.Watched[s.TMDB] = model.Watched{Total: 10, Seen: 10, Binged: n < 3}
				n++
			}
		}
		out = append(out, watcher{who.Name + ", watched", p, detailed(shows)})
	}
	return out
}

// Without answers about movies nothing changes for shows.
func TestShowsAreAsBefore(t *testing.T) {
	var want []before
	readJSON(t, "../../testdata/picks-shows-only.json", &want)
	got := asBefore(testPeople(t))
	if len(got) != len(want) {
		t.Fatalf("%d people, not %d", len(got), len(want))
	}
	for i, b := range want {
		if n, r := differ(got[i].Picks, b.Picks), differ(got[i].Rows, b.Rows); n+r > 0 || len(b.Picks) == 0 {
			t.Errorf("%s: %d of %d picks and %d of %d rows differ", b.Name, n, len(b.Picks), r, len(b.Rows))
		}
	}
}
