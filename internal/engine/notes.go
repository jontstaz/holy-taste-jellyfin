package engine

import (
	"slices"
	"strings"
	"unicode"

	"taste/internal/model"
)

// ReadNote finds what a note says about a show's themes, and what to tell the person: a theme, as it stands in the note,
// or a text key for what counts against. Only English is understood.
// A theme named in the note counts double. "Too slow" makes slow count against, whatever the answer was.
// A note counts only together with a rating or "Want to watch", so without one nothing is understood.
func ReadNote(s model.Show, a model.Answer, note string) (factors map[string]float64, understood []string) {
	if !a.Rated() && a != model.Want {
		return nil, nil
	}
	said := split(note)
	var against []string
	for i, w := range said[:max(len(said)-1, 0)] {
		next := said[i+1]
		if w != "too" || themes.Too[next] == nil {
			continue
		}
		said[i+1] = "" // it names no theme
		if (i == 0 || !negates(said[i-1])) && !slices.Contains(against, next) {
			against = append(against, next)
		}
	}
	factors = map[string]float64{}
	for _, keyword := range s.Keywords {
		k := key(keyword)
		if k == "" {
			continue
		}
		wrote := names(said, keyword)
		if !wrote && !names(said, k) {
			continue
		}
		words := wordsOf(k)
		if wrote {
			words = append(words, wordsOf(keyword)...)
		}
		if len(words) == 0 { // scoring knows no numbers, so "1980s" can't count
			continue
		}
		if !slices.Contains(understood, k) {
			understood = append(understood, k)
		}
		for _, w := range words {
			factors[w] = 2
		}
	}
	factor := -2.0
	if Signal(&model.Entry{Answer: a}, nil) < 0 {
		factor = 2 // the show itself already counts against
	}
	for _, word := range against {
		understood = append(understood, less+word)
		for _, w := range themes.Too[word] {
			factors["w:"+w] = factor
		}
	}
	if len(understood) == 0 {
		return nil, nil
	}
	return factors, understood
}

func negates(w string) bool { return w == "not" || w == "never" || strings.HasSuffix(w, "n't") }

// split gives the words of a text in small letters, apostrophes kept.
func split(s string) []string {
	return strings.FieldsFunc(strings.ToLower(strings.ReplaceAll(s, "’", "'")), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
}

// names says whether the words of a theme stand next to each other in a note, plurals included.
func names(said []string, theme string) bool {
	want := split(theme)
	for i := 0; len(want) > 0 && i+len(want) <= len(said); i++ {
		if slices.EqualFunc(said[i:i+len(want)], want, func(a, b string) bool { return single(a) == single(b) }) {
			return true
		}
	}
	return false
}

// single makes "spies" and "spy", "aliens" and "alien" the same.
func single(w string) string {
	if s, ok := strings.CutSuffix(w, "ies"); ok {
		return s + "y"
	}
	return strings.TrimSuffix(w, "s")
}
