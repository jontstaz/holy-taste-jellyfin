package engine

import (
	"maps"
	"slices"
	"testing"

	"taste/internal/model"
)

func TestNotes(t *testing.T) {
	s := model.Show{TMDB: "1", Keywords: []string{"spy", "female spy", "central intelligence agency (cia)", "dark comedy", "alien", "miniseries", "1980s"}}
	for _, c := range []struct {
		answer     model.Answer
		note       string
		understood []string
		factors    map[string]float64
	}{
		{model.Loved, "great spy story", []string{"spy"}, map[string]float64{"w:spy": 2}},
		{model.Loved, "Great SPIES!", []string{"spy"}, map[string]float64{"w:spy": 2}},
		{model.Loved, "a female spy", []string{"spy"}, map[string]float64{"w:spy": 2, "w:female": 2}},
		{model.Loved, "The CIA and the aliens", []string{"cia", "alien"}, map[string]float64{"w:cia": 2, "w:alien": 2}},
		{model.Liked, "too slow in the middle", []string{"note.less.slow"}, map[string]float64{"w:slow": -2, "w:meditative": -2}},
		{model.Disliked, "Too slow.", []string{"note.less.slow"}, map[string]float64{"w:slow": 2, "w:meditative": 2}},
		{model.Loved, "a bit too slow, but what a spy", []string{"spy", "note.less.slow"}, map[string]float64{"w:spy": 2, "w:slow": -2, "w:meditative": -2}},
		{model.Want, "great spy story", []string{"spy"}, map[string]float64{"w:spy": 2}},
		// These count for nothing, so nothing is claimed.
		{"", "great spy story, too slow", nil, nil},
		{model.Still, "great spy story, too slow", nil, nil},
		{model.Loved, "I loved the 1980s feel", nil, nil},
		{model.Loved, "too long and too predictable", nil, nil},
		{model.Loved, "not too slow", nil, nil},
		{model.Loved, "It wasn't too slow", nil, nil},
		{model.Loved, "It wasn’t too slow", nil, nil},
		{model.Loved, "too good", nil, nil},
		{model.Loved, "way too", nil, nil},
		{model.Loved, "I spied a dark thing in this miniseries", nil, nil},
		{model.Loved, "ok", nil, nil},
		{model.Loved, "", nil, nil},
		{model.Loved, "Świetny klimat, ale trochę za wolny w środku", nil, nil},
		{model.Loved, "とても良い 🙂 <b>", nil, nil},
	} {
		factors, understood := ReadNote(s, c.answer, c.note)
		if !slices.Equal(understood, c.understood) || !maps.Equal(factors, c.factors) {
			t.Errorf("%q: %v %v, want %v %v", c.note, understood, factors, c.understood, c.factors)
		}
	}
}
