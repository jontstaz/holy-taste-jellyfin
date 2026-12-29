package engine

import (
	"slices"
	"strings"
	"testing"

	"taste/internal/lang"
	"taste/internal/model"
)

func TestKeys(t *testing.T) {
	s := model.Show{Genres: []string{"Crime"}, Keywords: []string{
		"Spacecraft", "space travel", "distant  planet", "London, England", "adoring", "based on novel or book", "heist", "comedy", "heist"}}
	if got, want := Keys(s), []string{"space", "heist"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// A row name has to fit every show under it. These real ones once stood under a funny name, or in the wrong place.
func TestRowNamesFit(t *testing.T) {
	shows, _ := readShows(t, "../../testdata/shows")
	named := map[string]map[string]bool{}
	for _, s := range shows {
		if len(s.Keywords) > 0 { // there are two called The Office, one of them bare
			named[s.Name] = rowNames(s)
		}
	}
	for title, l := range map[string]struct{ in, out []string }{
		"rows.theme.workplace_comedy":     {[]string{"The Office", "Cheers", "Scrubs"}, []string{"House", "Grey's Anatomy"}},
		"rows.theme.dysfunctional_family": {[]string{"Modern Family", "Arrested Development"}, []string{"The Americans", "Killjoys"}},
		"rows.theme.small_town":           {[]string{"That '70s Show"}, []string{"Frasier"}},
	} {
		for _, name := range l.in {
			if !named[name][title] {
				t.Errorf("%s isn't under %q", name, title)
			}
		}
		for _, name := range l.out {
			if named[name] == nil || named[name][title] {
				t.Errorf("%s is under %q", name, title)
			}
		}
	}
	// Each of these can stand on a serious show, or on one about something else.
	for _, k := range []string{"boss", "office", "satire", "stand-up comedian", "sibling relationship", "doctor"} {
		if got := rowNames(model.Show{Keywords: []string{k}}); len(got) > 0 {
			t.Errorf("%q alone gives %v", k, got)
		}
	}
}

// Every line of themes.json can take effect, and most row names fit shows that really exist.
func TestThemeFile(t *testing.T) {
	for from, to := range themes.Merge {
		if _, again := themes.Merge[to]; again || noise[to] || noise[from] || from == to {
			t.Errorf("merge %q to %q can't work", from, to)
		}
	}
	rows, texts := map[string]bool{}, lang.All()
	for k, row := range themes.Rows {
		if key(k) != k {
			t.Errorf("no show can have the theme %q", k)
		}
		if texts[themeRow+row] == "" {
			t.Errorf("the row %q has no name", row)
		}
		rows[row] = true
	}
	for k := range texts {
		if row, ok := strings.CutPrefix(k, themeRow); ok && !rows[row] {
			t.Errorf("%s names a row that can't be", k)
		}
	}
	if n := len(rows); n < 55 || n > 90 {
		t.Errorf("%d row names", n)
	}
	for w, words := range themes.Too {
		if texts[less+w] == "" {
			t.Errorf("there are no words for %s%s", less, w)
		}
		if !slices.Contains(words, w) {
			t.Errorf("too %s doesn't count %s itself", w, w)
		}
	}
	all, _, _ := everything(t)
	found := map[string]bool{}
	for _, s := range all {
		for _, k := range Keys(s) {
			if row := themes.Rows[k]; row != "" {
				found[row] = true
			}
		}
	}
	t.Logf("%d row names, %d fit the example titles", len(rows), len(found))
	if len(found)*3 < len(rows)*2 {
		t.Errorf("only %d of %d row names fit the example titles", len(found), len(rows))
	}
}

// What many movies share either names a row, or it is noise.
func TestMovieThemesHaveNames(t *testing.T) {
	movies, _ := readShows(t, "../../testdata/movies")
	count := map[string]int{}
	for _, s := range movies {
		for _, k := range Keys(s) {
			if count[k]++; count[k] == 4 && themes.Rows[k] == "" {
				t.Errorf("%q names no row", k)
			}
		}
	}
}

// How a movie was made, its last seconds, or that there is a fight in it: nothing of that is a reason for another one.
func TestMovieNoise(t *testing.T) {
	same := []string{"aftercreditsstinger", "duringcreditsstinger", "3d animation", "pixar", "woman director", "computer", "fight", "shootout", "allegory"}
	p := answered(map[string]model.Answer{"m1": model.Loved})
	if why, _ := Reasons(Read(p, byID(movie("m1", same)), "movie"), p, movie("m2", same)); why != "" {
		t.Error("noise is a reason")
	}
}
