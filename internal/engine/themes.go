package engine

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"

	"taste/internal/model"
)

//go:embed themes.json
var themesFile []byte

// themes is themes.json. Merge brings keywords for the same thing together. Noise says nothing about a show.
// Rows gives a theme its row, whose name is the text rows.theme.<row>; several may share one. Too lists what counts against after "too <word>" in a note.
var themes = func() (t struct {
	Merge map[string]string
	Noise []string
	Rows  map[string]string
	Too   map[string][]string
}) {
	if err := json.Unmarshal(themesFile, &t); err != nil {
		panic("engine: themes.json: " + err.Error())
	}
	return t
}()

const (
	themeRow = "rows.theme." // the texts with the names of the rows
	less     = "note.less."  // the texts for what counts against after "too <word>"
)

var noise = set(themes.Noise)

// stop are words that say nothing in a keyword.
var stop = set(strings.Fields("based on or the of a and in novel book tv series new to show by"))

func set(l []string) map[string]bool {
	m := make(map[string]bool, len(l))
	for _, x := range l {
		m[x] = true
	}
	return m
}

// unique gives l sorted, each once.
func unique(l []string) []string { return slices.Compact(slices.Sorted(slices.Values(l))) }

// Words are a show's themes for scoring: "g:<genre>" and "w:<word>". They are the plain words, neither merged nor without
// noise as in Keys: in the hidden-pair test on real ratings, merging or dropping any of them found the loved show less often.
func Words(s model.Show) []string {
	var out []string
	for _, g := range s.Genres {
		out = append(out, "g:"+g)
	}
	for _, k := range s.Keywords {
		out = append(out, wordsOf(k)...)
	}
	return unique(out)
}

// wordsOf are the "w:<word>" of one keyword.
func wordsOf(keyword string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(keyword), func(r rune) bool { return r < 'a' || r > 'z' }) {
		if len(w) > 2 && !stop[w] {
			out = append(out, "w:"+w)
		}
	}
	return out
}

// Keys are a show's themes for reasons and row names: whole keywords, merged, without noise, without genres.
func Keys(s model.Show) []string {
	var out []string
	for _, k := range s.Keywords {
		if k = key(k); k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// key is the theme a keyword stands for, or "" for noise. A comma means a place, such as "london, england".
func key(keyword string) string {
	k := strings.Join(strings.Fields(strings.ToLower(keyword)), " ")
	if noise[k] || strings.Contains(k, ",") {
		return ""
	}
	if to, ok := themes.Merge[k]; ok {
		return to
	}
	return k
}
