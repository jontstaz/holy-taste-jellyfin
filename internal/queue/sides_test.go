package queue_test

import (
	"reflect"
	"testing"

	"taste/internal/model"
	"taste/internal/queue"
)

func movies(n int) []model.Card { return cards("pick", "m", n) }

// Nothing done on one side reaches the day or the rests of the other.
func TestSidesAreApart(t *testing.T) {
	p := person()
	build(p, picks(3), nil, nil, evening(1))
	queue.Build(p, "movie", movies(4), []model.Row{row("m8", "m9")}, nil, evening(1))
	p.Movies.Day.Seen = true
	queue.Go(p, "movie", 2)
	queue.Skip(p, "m2")
	p.Rests["mx"] = model.Rest{RowDays: 7, Until: evening(20)} // rests as a poster
	p.Rests["mold"] = model.Rest{RowDays: 7, Until: evening(3)}
	was := copyOf(t, p)

	queue.Go(p, "show", 1)
	queue.Skip(p, "p1")
	queue.Skip(p, "p1") // no longer the current one
	queue.Answer(p, "p2", model.Loved, evening(1))
	queue.Skip(p, "m1") // not the current one of its side
	if queue.Leave(p, "show", evening(5), false) {
		t.Error("a movie's rest was counted as a show's")
	}
	build(p, picks(9), []model.Row{row("a", "b")}, nil, evening(5)) // fewer than 20 picks: no poster of a show rests
	if now := copyOf(t, p); !reflect.DeepEqual(now.Movies, was.Movies) || !reflect.DeepEqual(now.Rests["mx"], was.Rests["mx"]) || now.Rests["mold"].RowDays != 7 {
		t.Errorf("%+v\nwas %+v\nrests %+v", now.Movies, was.Movies, now.Rests)
	}
	expect(t, "movies", ids(p.Movies.Day.Cards), []string{"m0", "m1", "m2", "m3"})
	expect(t, "the movie showing", p.Movies.Day.Cur, 3)
	expect(t, "movies in the rows weren't left alone yet", p.Rests["m8"].RowDays, 0)
}

// Undo finds its side by the title, also when the other side got a new day since.
func TestUndoOnItsOwnSide(t *testing.T) {
	p := person()
	build(p, picks(3), nil, nil, evening(1))
	queue.Answer(p, "p0", model.Loved, evening(1))
	queue.Build(p, "movie", movies(3), nil, nil, evening(1))
	queue.Go(p, "movie", 1)
	queue.Undo(p)
	expect(t, "the show's card is back", showing(p), "p0")
	expect(t, "the movie's place", p.Movies.Day.Cur, 1)
	expect(t, "answers", len(p.Entries), 0)

	queue.Skip(p, "m1")
	build(p, picks(3), nil, nil, evening(2))
	queue.Go(p, "show", 2)
	queue.Undo(p)
	expect(t, "the movie is back", p.Movies.Day.Cur, 1)
	expect(t, "and no longer skipped", len(p.Movies.Day.Skipped), 0)
	expect(t, "the show's place", p.Shows.Day.Cur, 2)

	queue.Skip(p, "m1")
	queue.Build(p, "movie", movies(3), nil, nil, evening(2)) // its own side: that place is gone
	at := p.Movies.Day.Cur
	queue.Undo(p)
	expect(t, "a new day of movies stays where it is", p.Movies.Day.Cur, at)
}
