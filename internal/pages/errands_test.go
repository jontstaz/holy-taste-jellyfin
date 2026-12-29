package pages

import (
	"slices"
	"testing"
	"time"

	"taste/internal/model"
)

// Someone with 70 answered shows comes back, and movies are new to them. HolyArrs gives 5 details a second. test/page/details.mjs
// tries the same with the real program, only with fewer shows.
func TestDetailsOfManyShowsComeInOrder(t *testing.T) {
	b := setup(t)
	own := some("show", 1001, 1070)
	for i, id := range own { // each is similar to 12 others, and to some of the next one's: 422 in all
		s := model.Show{TMDB: id, Kind: "show", Name: "Own", Similar: some("show", 2001+6*i, 2012+6*i)}
		for _, x := range s.Similar {
			b.shows.full[x] = model.Show{TMDB: x, Kind: "show", Name: "Similar", Similar: []string{}}
		}
		b.shows.full[id] = s
	}
	b.loved(own[:30]...)
	b.say("owner", model.Liked, true, own[30:]...)
	b.explore["movie"] = some("movie", 1, 60)
	cards := some("show", 2001, 2020)
	b.day("2026-12-27", cards...)

	candidates := b.candidates(b.profile(), "show")
	if len(candidates) != 426 {
		t.Fatalf("%d candidates", len(candidates))
	}
	var o outlook
	b.judge(ownersShows, &o)
	fetched := map[string]int{} // of each side
	asked, had := map[string]time.Time{}, map[seat]int{}
	line, begun := b.unwarmed(nil), b.clock()
	for n := 1; !b.profile().Shows.Day.Fresh; n++ {
		if len(line) == 0 || n > 400 {
			t.Fatalf("no offer after %d details", n)
		}
		id := line[0]
		line = line[1:]
		b.details(id)
		fetched[model.Kind(id)]++
		if d := fetched["show"] - fetched["movie"]; fetched["movie"] < 60 && (d < -1 || d > 1) {
			t.Fatalf("%v after %d: one side waits for the other", fetched, n)
		}
		if i := slices.Index(candidates, id); i >= best && !slices.Contains(cards, id) {
			t.Fatalf("number %d of the candidates came before the best were there", i+1)
		}
		b.pass(time.Second / 5)
		if n%10 == 0 {
			line = b.unwarmed(line)
		}
		if n%12 == 0 {
			b.rate(t.Context(), b.clock(), asked, had)
			if got := b.shows.asks(); slices.ContainsFunc(got, func(id string) bool { return !slices.Contains(cards, id) }) {
				t.Fatalf("after %d details, IMDb ids of more than the cards were asked for: %v", n, got)
			}
		}
		if n%25 == 0 {
			b.lookAgain(ownersShows, &o)
		}
	}
	if took := b.clock().Sub(begun); took < 35*time.Second || took > 45*time.Second { // 128 of 150 shows and 60 movies
		t.Errorf("the offer came after %v", took)
	}
}

// Someone who finds a title, puts it on the list and requests it wants to choose its seasons, and a note about it counts by
// its themes. That can't wait until the details of everything else are there.
func TestWhatWasJustFoundGetsItsDetailsAtOnce(t *testing.T) {
	b := setup(t)
	b.ok(`{"do":"search","words":"Show 44"}`)
	b.ok(`{"do":"answer","id":"44","answer":"want"}`)
	for end := time.Now().Add(2 * time.Second); b.Pages.details("44").Similar == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("its details never came, although nothing runs in the background here")
		}
	}
	b.shows.mu.Lock()
	asked := b.shows.asked
	if !slices.Equal(b.shows.first, []string{"44"}) {
		t.Errorf("only %v went before all others", b.shows.first)
	}
	b.shows.mu.Unlock()
	b.ok(`{"do":"answer","id":"44","answer":"loved"}`)
	time.Sleep(10 * time.Millisecond)
	b.shows.mu.Lock()
	defer b.shows.mu.Unlock()
	if b.shows.asked != asked {
		t.Error("asked for details that are there")
	}
}
