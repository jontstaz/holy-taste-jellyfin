package pages

import (
	"slices"
	"testing"
	"time"

	"taste/internal/model"
)

func (f *fakeShows) asks() []string { f.mu.Lock(); defer f.mu.Unlock(); return slices.Clone(f.named) }

// details puts the full details of shows at hand, as after a while.
func (b *bench) details(ids ...string) {
	b.shows.mu.Lock()
	defer b.shows.mu.Unlock()
	for _, id := range ids {
		b.shows.keep(b.shows.full[id])
	}
}

func TestScoresReachThePageAndThePicks(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.details("21", "22")
	b.shows.imdb = map[string]string{"1": "tt1", "21": "tt21"}
	b.rates.all = map[string]float64{"tt1": 9.5, "tt21": 6.4}
	b.work()
	a := b.until("the scores", func(a answered) bool { return a.State.Shows["1"].IMDb > 0 && a.State.Shows["21"].IMDb > 0 })
	if x, y, z := a.State.Shows["1"], a.State.Shows["21"], a.State.Shows["22"]; x.IMDb != 9.5 || y.IMDb != 6.4 || y.Raters != 1000 || z.IMDb != 0 || z.Raters != 0 {
		t.Errorf("%+v\n%+v\n%+v", x, y, z)
	}
	var got []model.Show
	b.pick = func(_ model.Profile, _ string, _ map[string]model.Show, candidates []model.Show) ([]model.Card, []model.Row) {
		got = candidates
		return nil, nil
	}
	b.gather(b.profile(), "show")
	if i := slices.IndexFunc(got, func(s model.Show) bool { return s.TMDB == "21" }); i < 0 || got[i].Rating != 6.4 || got[i].Raters != 1000 {
		t.Errorf("the picks are made without the scores: %+v", got)
	}
}

// Only what can be seen, or is likely to be a pick soon, is asked for, and in this order.
func TestWhoseScoreIsAskedFor(t *testing.T) {
	b := setup(t)
	one := model.Show{TMDB: "1", Name: "Loved", Similar: []string{}}
	for i := 1000; i < 1200; i++ {
		b.shows.full[itoa(i)] = model.Show{TMDB: itoa(i), Name: "Similar", Similar: []string{}}
		one.Similar = append(one.Similar, itoa(i))
	}
	b.shows.full["1"] = one
	b.loved("1")
	b.day("2026-12-27", "50", "51")
	b.edit(func(p *model.Profile) {
		p.Entries["40"] = model.Entry{Answer: model.Want, From: "page", At: noon}
		p.Entries["41"] = model.Entry{Answer: model.Disliked, From: "page", At: noon}
	})
	b.details("50", "40", "41") // 51 has none yet
	b.details(one.Similar...)
	b.work()
	b.until("all are asked for", func(answered) bool { return slices.Contains(b.shows.asks(), "41") })
	time.Sleep(40 * time.Millisecond) // several rounds more
	got := b.shows.asks()
	want := slices.Concat([]string{"50", "40"}, one.Similar[:best], []string{"1", "41"})
	if !slices.Equal(got, want) { // each once, although HolyArrs knows no id
		t.Errorf("%d asked for: %v ... %v", len(got), got[:4], got[len(got)-4:])
	}
	b.pass(11 * time.Minute) // perhaps HolyArrs only didn't answer
	b.until("another try", func(answered) bool { return len(b.shows.asks()) > len(want) })
}

// While the picks still wait for the details of shows, those come first.
func TestDetailsComeBeforeScores(t *testing.T) {
	b := setup(t)
	b.loved("1", "2", "3", "4", "5") // similar to 21 to 26
	b.day("2026-12-27", "50")
	b.details("50")
	asked, had := map[string]time.Time{}, map[seat]int{}
	for i := 21; i <= 25; i++ { // one comes in with each round, and with 25 nearly all are there
		if got := b.shows.asks(); i > 21 && !slices.Equal(got, []string{"50"}) { // the cards don't wait
			t.Fatalf("%v were asked for before the details of %d", got, i)
		}
		b.details(itoa(i))
		if !b.rate(t.Context(), noon, asked, had) {
			t.Error("nothing is missing?")
		}
	}
	if got := b.shows.asks(); len(got) != 11 {
		t.Errorf("then asked for %v", got)
	}
	if b.rate(t.Context(), noon, asked, had) || len(b.shows.asks()) != 11 {
		t.Error("asked twice")
	}
}

// Some details may never come. The scores of the other shows do all the same.
func TestScoresComeWithoutAllDetails(t *testing.T) {
	b := setup(t)
	b.loved("1", "2", "3")
	b.work()
	b.until("the ids", func(answered) bool { return len(b.shows.asks()) == 3 })
}

func TestNoScoresBeforeTheFirstAnswer(t *testing.T) {
	b := setup(t)
	b.shows.known = []string{"1", "2", "3"}
	b.details("1", "2", "3")
	b.work()
	time.Sleep(50 * time.Millisecond)
	if got := b.shows.asks(); len(got) > 0 {
		t.Errorf("asked for %v", got)
	}
}

// Someone new answers, and gets picks. Their scores don't wait for the next look half a minute later.
func TestScoresFollowANewDay(t *testing.T) {
	b := setup(t)
	b.shows.known = []string{"1"}
	b.shows.imdb = map[string]string{"21": "tt21"}
	b.rates.all = map[string]float64{"tt21": 8.1}
	b.details("1")
	b.tick = 150 * time.Millisecond // so the slow look comes after 0.9 seconds
	b.work()
	b.until("the page knows a show", func(a answered) bool { return a.State.First && len(b.shows.asks()) == 0 })
	time.Sleep(200 * time.Millisecond)
	begin := time.Now()
	b.ok(`{"do":"first","loved":["1"]}`)
	b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.Building })
	b.details("21")
	b.until("the score", func(a answered) bool { return a.State.Shows["21"].IMDb == 8.1 })
	if d := time.Since(begin); d > 600*time.Millisecond {
		t.Errorf("it took %v", d)
	}
}
