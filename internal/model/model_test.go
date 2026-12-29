package model_test

import (
	"testing"

	"taste/internal/model"
)

func TestID(t *testing.T) {
	for _, c := range []struct{ kind, number, id string }{{"show", "1396", "1396"}, {"movie", "603", "m603"}, {"movie", "1396", "m1396"}} {
		if id := model.ID(c.kind, c.number); id != c.id || model.Kind(id) != c.kind || model.Number(id) != c.number || !model.IsID(id) {
			t.Errorf("%s %s: %s, back %s %s, an id: %v", c.kind, c.number, id, model.Kind(id), model.Number(id), model.IsID(id))
		}
	}
	for _, id := range []string{"", "0", "m", "m0", "x5", "m603/..", "1396 ", "mm603", "-5", "007", "m007", "M603", "1234567890123", "m1234567890123", "1396\n", "tt0903747"} {
		if model.IsID(id) {
			t.Errorf("%q was taken as an id", id)
		}
	}
}

func TestOn(t *testing.T) {
	p := model.New()
	p.On("movie").Place.Tab, p.On("show").Place.Tab = "want", "mine"
	if p.Movies.Place.Tab != "want" || p.Shows.Place.Tab != "mine" {
		t.Errorf("%+v, %+v", p.Shows.Place, p.Movies.Place)
	}
}
