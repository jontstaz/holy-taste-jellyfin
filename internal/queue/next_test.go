package queue_test

import (
	"slices"
	"testing"

	"taste/internal/model"
	"taste/internal/queue"
)

func listed(titles ...string) *model.Profile {
	p := model.New()
	p.Zone = zone
	for _, id := range titles {
		p.Entries[id] = model.Entry{Answer: model.Want}
	}
	return &p
}

func TestNextGivesTheFirstOfEachKindThatStillWaits(t *testing.T) {
	p := listed("1", "2", "3", "4")
	p.Shows.Next.Cards = []model.Card{{TMDB: "1", Kind: "best"}, {TMDB: "2", Kind: "waiting"}, {TMDB: "3", Kind: "same"}, {TMDB: "4", Kind: "best"}}
	see := func(what string, want ...string) {
		t.Helper()
		if got := ids(queue.Next(p, "show")); !slices.Equal(got, want) {
			t.Errorf("%s: %v, not %v", what, got, want)
		}
	}
	see("all", "1", "3", "2")
	queue.Clear(p, "1")
	see("the best is off the list", "4", "3", "2")
	queue.Undo(p)
	see("and back", "1", "3", "2")
	p.Watched["3"] = model.Watched{Total: 10, Seen: 9}
	see("one was watched", "1", "2")
	p.Entries["1"] = model.Entry{Answer: model.Loved}
	p.Shows.Next.Cards = append(p.Shows.Next.Cards, model.Card{TMDB: "4", Kind: "change"})
	see("a title has only one place", "4", "2")
	if len(queue.Next(p, "movie")) != 0 {
		t.Error("the other side has some too")
	}
}

func TestLeftAloneForAWeekMakesRoom(t *testing.T) {
	p := listed("1", "2", "3")
	p.Requested["2"] = "all"
	begin := func(day int, seen bool) {
		queue.Turn(p, "show", evening(day))
		p.Shows.Next.Cards = []model.Card{{TMDB: "1", Kind: "best"}, {TMDB: "2", Kind: "same"}}
		p.Shows.Next.Seen = seen
	}
	rests := func(day int) bool { return evening(day).Before(p.Shows.Next.Rests["1"].Until) }
	begin(1, false) // nobody looked
	for day := 2; day <= 8; day++ {
		begin(day, true)
		if rests(day) {
			t.Fatalf("day %d is too early", day)
		}
	}
	begin(9, true)
	if !rests(9) || !rests(22) || rests(23) {
		t.Errorf("it rests until %v", p.Shows.Next.Rests["1"].Until)
	}
	if _, there := p.Shows.Next.Rests["2"]; there {
		t.Error("what was requested wasn't left alone")
	}
	if p.Shows.Next.Date != queue.Today(evening(9), zone) || len(p.Rests) != 0 {
		t.Errorf("date %s, rests of the picks %v", p.Shows.Next.Date, p.Rests)
	}
	p.Shows.Next.Seen = false
	if queue.Turn(p, "show", evening(23)); len(p.Shows.Next.Rests) != 0 {
		t.Errorf("the rest is over, and it begins anew: %v", p.Shows.Next.Rests)
	}
}

func TestARestEndsWithTheList(t *testing.T) {
	p := listed("1")
	p.Shows.Next.Rests = map[string]model.Rest{"1": {Until: evening(20)}, "2": {Passed: 3}}
	queue.Turn(p, "show", evening(2))
	if r := p.Shows.Next.Rests; len(r) != 1 || !r["1"].Until.Equal(evening(20)) {
		t.Errorf("%v", r)
	}
	if n := p.Movies.Next; n.Date != "" {
		t.Error("the other side began a day too")
	}
}
