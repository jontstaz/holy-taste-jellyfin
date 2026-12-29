package pages

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/store"
)

// some gives titles of a kind by their numbers.
func some(kind string, from, to int) (ids []string) {
	for i := from; i <= to; i++ {
		ids = append(ids, model.ID(kind, itoa(i)))
	}
	return ids
}

func TestMovieQuestions(t *testing.T) {
	b := setup(t)
	b.say(store.Owner, model.Loved, true, some("movie", 1, 19)...) // similar to 20 others
	b.edit(func(p *model.Profile) {
		for i, id := range some("movie", 1000, 1299) { // the first one was watched today
			p.Watched[id] = model.Watched{Total: 1, Seen: 1, Last: noon.Add(-time.Hour).AddDate(0, 0, -i)}
			b.names[id] = "Film " + id
		}
		p.Watched["m2000"] = model.Watched{Total: 1, Seen: 1} // marked as watched, without a date
		b.names["m2000"] = "Undated"
	})
	b.work()
	a := b.untilOn(ownersMovies, "the day", func(a answered) bool { return len(a.State.Day.Cards) > 0 && !a.State.Building })
	var asked []string
	for i, c := range a.State.Day.Cards {
		if c.Kind == "how" {
			asked = append(asked, c.TMDB)
		} else if c.Kind != "pick" {
			t.Errorf("card %d is %q", i, c.Kind)
		}
		if set := asked[max(0, len(asked)-3):]; i%5 == 4 && len(asked) > (i+1)/5*2 {
			t.Errorf("more than two in the set that ends with card %d: %v", i, set)
		}
	}
	if len(a.State.Day.Cards) != 20 || !slices.Equal(asked, some("movie", 1001, 1008)) {
		t.Errorf("%d cards, asked about %v", len(a.State.Day.Cards), asked)
	}

	// Without a date it is asked about like any other, only later.
	b.edit(func(p *model.Profile) {
		for _, id := range some("movie", 1000, 1299) {
			delete(p.Watched, id)
		}
	})
	if g := b.gather(b.profile(), "movie"); !slices.Equal(ids(g.questions), []string{"m2000"}) || g.questions[0].Kind != "how" {
		t.Errorf("%+v", g.questions)
	}
}

// The date is that of the person, not that of the machine.
func TestAMovieOfLastNight(t *testing.T) {
	b := setup(t)
	b.details("m1")
	b.edit(func(p *model.Profile) {
		p.Watched["m1"] = model.Watched{Total: 1, Seen: 1, Last: time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)}
	})
	p := b.profile() // it is noon on the 27th
	if g := b.gather(p, "movie"); len(g.questions) != 0 {
		t.Error("asked about on the same day")
	}
	if p.Zone = "Pacific/Auckland"; len(b.gather(p, "movie").questions) != 1 { // watched at 22:00, and it is 1:00
		t.Error("not asked about on the next day")
	}
}

func TestFirstTimeOnASide(t *testing.T) {
	b := setup(t)
	b.shows.known = []string{"m1", "m2", "m3"}
	b.loved("1")
	b.edit(func(p *model.Profile) {
		for i, id := range []string{"m3", "m30", "m31"} {
			p.Watched[id] = model.Watched{Total: 1, Seen: 1, Last: noon.AddDate(0, 0, -5+i)}
		}
	})
	b.work()
	b.until("the day of shows", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.First && !a.State.Building })
	was := b.profile().Shows
	a := b.untilOn(ownersMovies, "well-known movies", func(a answered) bool { return len(popular(a)) == 5 })
	if want := []string{"m31", "m30", "m3", "m1", "m2"}; !a.State.First || a.State.Offer || !slices.Equal(offered(a), want) { // the last watched first
		t.Errorf("first %v, offer %v, %v instead of %v", a.State.First, a.State.Offer, offered(a), want)
	}
	if b.profile().Movies.Met || len(a.State.Day.Cards) > 0 {
		t.Error("it is over before it began")
	}

	// They go on without a tap. The first steps before the posters don't count as that.
	b.ok(onMovies(`{"do":"place","quiet":true,"place":{"tab":""}}`))
	if a = b.ok(onMovies(look)); !a.State.First {
		t.Error("over before the posters were up")
	}
	b.ok(onMovies(`{"do":"place","quiet":true,"place":{"tab":"first","filter":"24"}}`))
	b.ok(onMovies(`{"do":"place","quiet":true,"place":{"tab":"you"}}`))
	a = b.untilOn(ownersMovies, "what there is to ask", func(a answered) bool { return len(a.State.Day.Cards) > 0 && !a.State.Building })
	if a.State.First || (a.State.Popular != nil) != a.State.Offer || a.State.Day.Cards[0].TMDB != "m31" || a.State.Day.Cards[0].Kind != "how" || !b.profile().Movies.Met {
		t.Errorf("first %v, met %v, %+v", a.State.First, b.profile().Movies.Met, a.State.Day.Cards)
	}
	if now := b.profile().Shows; fmt.Sprint(now) != fmt.Sprint(was) {
		t.Errorf("the side of shows changed:\n%+v\n%+v", now, was)
	}
	b.start()
	b.edit(func(p *model.Profile) { clear(p.Watched) })
	if a = b.ok(onMovies(look)); a.State.First {
		t.Error("it came back")
	}
}

// Whoever has answers on a side was there, also when the last one is taken back.
func TestTakingBackTheOnlyAnswer(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.work()
	b.until("the day", func(a answered) bool { return len(a.State.Day.Cards) == 2 && !a.State.Building })
	if a := b.ok(`{"do":"clear","id":"1"}`); a.State.First || len(a.State.Day.Cards) != 2 {
		t.Errorf("first %v, %d cards", a.State.First, len(a.State.Day.Cards))
	}
}

func TestFewAnswersMayUseTheWellKnown(t *testing.T) {
	b := setup(t)
	b.owned = map[string]bool{"m45": true}
	b.explore["movie"], b.popular["movie"] = []string{"m50"}, []string{"m1", "m50", "m51", "m52"}
	b.say(store.Owner, model.Loved, true, some("show", 1, 9)...) // the other side doesn't count
	b.say(store.Owner, model.Liked, true, "m1")
	b.say(store.Owner, model.NotForMe, true, "m52")
	if l := b.candidates(b.profile(), "movie"); !slices.Equal(l, []string{"m21", "m22", "m50", "m45", "m51"}) {
		t.Errorf("two answers: %v", l) // similar ones, well-rated ones, the library, and last what everybody knows
	}
	b.say(store.Owner, model.Want, true, "m2")
	if l := b.candidates(b.profile(), "movie"); slices.Contains(l, "m51") || !slices.Contains(l, "m45") {
		t.Errorf("three answers: %v", l)
	}
}

func TestNoPicksOfferTheListAgain(t *testing.T) {
	b := setup(t)
	b.shows.known = []string{"m40", "m41", "m2"} // none of them is similar to 60
	b.say(store.Owner, model.Loved, true, "m60")
	b.edit(func(p *model.Profile) { // so there is a question, but no pick
		p.Watched["m59"], b.names["m59"] = model.Watched{Total: 1, Seen: 1}, "Film 59"
	})
	b.work()
	a := b.untilOn(ownersMovies, "a day without picks", func(a answered) bool { return len(a.State.Day.Cards) == 1 && !a.State.Building })
	list := []string{"m59", "m40", "m41", "m2"}
	if !a.State.Offer || a.State.First || !slices.Equal(offered(a), list) { // the list comes along, so that it opens at once
		t.Errorf("offer %v, first %v, %v", a.State.Offer, a.State.First, offered(a))
	}
	for _, id := range list {
		if a.State.Shows[id].ID != id {
			t.Errorf("%s is on the list, but not in shows", id)
		}
	}
	b.gate.Lock() // new picks are wanted, and take their time
	if a = b.ok(onMovies(`{"do":"new-picks"}`)); !a.State.Building || a.State.Offer || a.State.Popular != nil {
		t.Errorf("while a day is made: building %v, offer %v, %v", a.State.Building, a.State.Offer, offered(a))
	}
	b.gate.Unlock()
	b.untilOn(ownersMovies, "the offer again", func(a answered) bool { return !a.State.Building && a.State.Offer })
	if b.ok(look).State.Offer {
		t.Error("offered on the side of shows, where the first visit is still to come")
	}

	// They open the list again: it is there as on the first visit, also when the page opens itself anew.
	choose := onMovies(`{"do":"place","place":{"tab":"first"}}`)
	if a = b.ok(choose); !a.State.First || a.State.Offer || !slices.Equal(offered(a), list) {
		t.Errorf("first %v, offer %v, %v", a.State.First, a.State.Offer, offered(a))
	}
	b.ok(onMovies(`{"do":"skip","id":"m59"}`))
	if a = b.ok(onMovies(`{"do":"place","place":{"tab":"you"}}`)); a.State.First || !a.State.Offer || a.State.Building {
		t.Errorf("back without a tap: first %v, offer %v, building %v", a.State.First, a.State.Offer, a.State.Building)
	}
	time.Sleep(30 * time.Millisecond)
	if now := b.profile().Movies.Day; now.Cur != 1 || !now.Skipped["m59"] { // a day made anew would begin at the first card
		t.Errorf("nothing was tapped, but the day is another: %+v", now)
	}

	// This time they tap one, and a place that was on its way before arrives late.
	b.ok(choose)
	b.shows.arrive()
	b.details("m2")
	b.ok(onMovies(`{"do":"first","loved":["m2"]}`))
	b.ok(onMovies(`{"do":"place","quiet":true,"place":{"tab":"first","taps":["m2"]}}`))
	a = b.untilOn(ownersMovies, "picks", func(a answered) bool { return len(a.State.Day.Rows) > 0 && !a.State.Building })
	if a.State.Offer || a.State.First {
		t.Errorf("offer %v, first %v", a.State.Offer, a.State.First)
	}
	b.edit(func(p *model.Profile) { p.Movies.Day.Cards, p.Movies.Day.Rows = nil, nil })
	if !b.offer(b.profile(), "movie", false) {
		t.Error("two answers and an empty day")
	}
	b.say(store.Owner, model.Disliked, false, "m50")
	if b.offer(b.profile(), "movie", false) {
		t.Error("three answers are enough to go on")
	}
}

// When several people begin at once, the details of the candidates can take minutes. Whoever got no picks by then isn't left
// without a way to go on.
func TestTheListIsOfferedWhenDetailsDontCome(t *testing.T) {
	b := setup(t)
	b.shows.known = some("movie", 101, 120)
	for _, id := range b.shows.known {
		b.shows.full[id] = model.Show{TMDB: id, Kind: "movie", Name: "Film " + id} // bare, however often it is asked for
	}
	b.say(store.Owner, model.Loved, true, "1")
	b.work()
	b.ok(onMovies(`{"do":"place","place":{"tab":"first"}}`))
	if a := b.ok(onMovies(`{"do":"place","place":{"tab":"you"}}`)); !a.State.Building || a.State.Offer {
		t.Errorf("building %v, offer %v", a.State.Building, a.State.Offer)
	}
	b.untilOn(ownersMovies, "the offer", func(a answered) bool { return a.State.Offer && !a.State.Building && len(offered(a)) == 20 })
}

func TestTheFirstFilmStandsInForTheSeries(t *testing.T) {
	b := setup(t)
	series := some("movie", 101, 103)
	for _, id := range series {
		b.shows.full[id] = model.Show{TMDB: id, Kind: "movie", Name: "Part " + id, Similar: []string{}, Series: series}
	}
	b.shows.full["m1"] = model.Show{TMDB: "m1", Kind: "movie", Name: "Loved", Similar: []string{"m103", "m30", "m102"}}
	b.say(store.Owner, model.Loved, true, "m1")
	if l := b.candidates(b.profile(), "movie"); !slices.Equal(l, []string{"m102", "m103", "m30"}) {
		t.Errorf("nothing is known about them yet: %v", l)
	}
	b.details("m102", "m103")
	if l := b.candidates(b.profile(), "movie"); !slices.Equal(l, []string{"m101", "m30"}) {
		t.Errorf("part one, in their place and once: %v", l)
	}
	if line := b.unwarmed(nil); !slices.Contains(line, "m101") {
		t.Errorf("its details aren't asked for: %v", line)
	}
	b.edit(func(p *model.Profile) { p.Watched["m101"] = model.Watched{Total: 1, Seen: 1, Last: noon} })
	if l := b.candidates(b.profile(), "movie"); !slices.Equal(l, []string{"m102", "m30"}) {
		t.Errorf("part one was seen: %v", l)
	}
	b.say(store.Owner, model.Liked, false, "m102")
	b.edit(func(p *model.Profile) { p.Rests["m103"] = model.Rest{Until: noon.Add(time.Hour)} })
	if l := b.candidates(b.profile(), "movie"); !slices.Equal(l, []string{"m30"}) {
		t.Errorf("part three rests: %v", l)
	}
}

func TestAPartThatIsOffHasNoSide(t *testing.T) {
	b := setup(t)
	b.shows.parts = []string{"show"}
	b.shows.known, b.shows.explore = []string{"1", "m1"}, []string{"50", "m50"}
	b.inPolish()
	b.say(store.Owner, model.Loved, true, "1", "m2") // from a time when it was on
	b.edit(func(p *model.Profile) {
		p.Speaks = "pl"
		p.Watched["m3"] = model.Watched{Total: 1, Seen: 1, Last: noon.AddDate(0, 0, -3)}
	})
	h := b.line()
	b.work()
	hi := as(store.Owner, "show", polishHello)
	b.until("the day", func(answered) bool { a := b.ok(hi); return len(a.State.Day.Cards) > 0 && !a.State.Building })
	b.shows.arrive()
	b.until("the ids", func(answered) bool { return slices.Contains(b.shows.asks(), "1") })
	if a := b.ok(hi); !slices.Equal(a.State.Sides, []string{"show"}) {
		t.Errorf("sides %v", a.State.Sides)
	}
	b.ok(onMovies(hello)) // a page that is still open there
	time.Sleep(50 * time.Millisecond)
	quiet := func(when string) {
		t.Helper()
		b.shows.mu.Lock()
		warmed, now := slices.Clone(b.shows.warmed), slices.Clone(b.shows.now)
		b.shows.mu.Unlock()
		for what, l := range map[string][]string{"details": append(h.seen(&h.fetched), warmed...), "ids": b.shows.asks(), "names": h.seen(&h.names), "names at once": now, "lists": h.seen(&h.lists)} {
			if i := slices.IndexFunc(l, func(x string) bool { return x == "movie" || strings.HasPrefix(x, "m") || strings.HasPrefix(x, "pl m") }); i >= 0 {
				t.Errorf("%s: %s of a movie were asked for: %v", when, what, l[i])
			}
		}
	}
	quiet("switched off")

	// A failed call changes nothing.
	h.set(func() { h.away, h.parted = true, 0 })
	soon(t, "more calls", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.parted > 2 })
	if l := b.sides(); !slices.Equal(l, []string{"show"}) {
		t.Errorf("sides %v", l)
	}
	quiet("without an answer")

	h.set(func() { h.away = false; b.shows.parts = model.Sides })
	soon(t, "movies are on again", func() bool { return len(b.sides()) == 2 && slices.Contains(h.seen(&h.lists), "movie") })
}

func TestTwoPeopleStartAtOnce(t *testing.T) {
	b := setup(t)
	b.inPolish()
	for _, id := range some("movie", 1000, 1999) {
		b.shows.full[id] = model.Show{TMDB: id, Kind: "movie", Name: "Film " + id, Similar: []string{}}
		b.shows.polish[id] = model.Words{Name: "Film po polsku"}
	}
	b.editOf("p2", func(p *model.Profile) { // came first, with a thousand watched movies
		p.Opened, p.Speaks, p.Movies.Met = noon.Add(time.Minute), "pl", true
		for i, id := range some("movie", 1000, 1999) {
			p.Watched[id] = model.Watched{Total: 1, Seen: 1, Last: noon.Add(-time.Duration(i) * time.Hour)}
		}
	})
	b.say("p3", model.Loved, false, "m1", "m2", "m3")
	b.editOf("p3", func(p *model.Profile) { p.Opened, p.Speaks = noon, "pl" })

	mine := func(id string) bool { return len(id) <= len("m60") }
	line := b.unwarmed(nil)
	for _, id := range []string{"m1", "m2", "m3"} {
		if i := slices.Index(line, id); i < 0 || i > 8 {
			t.Errorf("the details of %s are number %d in the line", id, i)
		}
	}
	if len(line) < 1000 {
		t.Errorf("only %d in the line", len(line))
	}
	h := b.line()
	h.stuck = func(id string) bool { return !mine(id) } // HolyArrs is slow for the first
	b.work()
	begin := time.Now()
	b.Pages.ask(seat{"p2", "movie"}, true)
	soon(t, "the first one's day is being made", func() bool { return len(h.seen(&h.fetched)) > 2 })
	a := b.ok(as("p3", "movie", polishHello))
	if d := time.Since(begin); d > time.Second || a.State.Building || len(a.State.Day.Cards) != 4 {
		t.Errorf("the other one's day: building %v, %d cards after %v", a.State.Building, len(a.State.Day.Cards), d)
	}
	if !b.building(seat{"p2", "movie"}) {
		t.Error("the first one's day was done already, so this proves nothing")
	}
	soon(t, "two rounds of names", func() bool { return len(h.seen(&h.names)) >= 24 })
	theirs := 0
	for _, x := range h.seen(&h.names)[:24] {
		if !mine(strings.TrimPrefix(x, "pl ")) {
			theirs++
		}
	}
	b.shows.mu.Lock()
	spoken := b.shows.spoken["m1"]
	b.shows.mu.Unlock()
	if theirs == 0 || spoken.Name == "" {
		t.Errorf("%d of the first 24 names are the first one's; the other one's: %+v", theirs, spoken)
	}
}

func TestScoresAreAskedForInTurn(t *testing.T) {
	b := setup(t)
	for i, who := range []string{"p2", "p3"} {
		b.say(who, model.Disliked, true, some("movie", 1+30*i, 30+30*i)...)
		b.editOf(who, func(p *model.Profile) { p.Opened = noon.Add(-time.Duration(i) * time.Minute) })
	}
	b.rate(t.Context(), noon, map[string]time.Time{}, map[seat]int{})
	got := b.shows.asks()
	if n := len(slices.DeleteFunc(slices.Clone(got), func(id string) bool { return !slices.Contains(some("movie", 31, 60), id) })); len(got) != 12 || n != 6 {
		t.Errorf("%d of %d are for the second one: %v", n, len(got), got)
	}
}

// A movie that may belong to a series is asked about again, also when its IMDb id is known. HolyArrs' client decides how often.
func TestAnUnsureMovieIsAskedAboutAgain(t *testing.T) {
	b := setup(t)
	for id, unsure := range map[string]bool{"m21": true, "m22": false} {
		s := b.shows.full[id]
		s.IMDb, s.Unsure = "tt"+id[1:], unsure
		b.shows.full[id] = s
	}
	b.shows.imdb = map[string]string{"m21": "tt21"}
	b.rates.all = map[string]float64{"tt21": 8.5, "tt22": 7.5}
	b.say(store.Owner, model.Loved, true, "m1")
	b.details("m21", "m22")
	b.rate(t.Context(), noon, map[string]time.Time{}, map[seat]int{})
	if got := b.shows.asks(); !slices.Contains(got, "m21") || slices.Contains(got, "m22") {
		t.Errorf("asked for %v", got)
	}
	if b.details("m21"); b.Pages.details("m21").Rating != 8.5 {
		t.Error("its rating got lost")
	}
}

// Details that a day waits for go past the pace of the background. With a thousand watched movies they would use up
// everybody's calls, again and again while the day is empty.
func TestADayWaitsOnlyForWhatMatters(t *testing.T) {
	b := setup(t)
	b.shows.full["m1"] = model.Show{TMDB: "m1", Kind: "movie", Name: "Loved", Similar: []string{}}
	b.edit(func(p *model.Profile) {
		p.Speaks = "pl"
		p.Entries["m1"] = model.Entry{Answer: model.Loved, At: noon, From: "page"}
		for _, id := range some("movie", 1000, 1999) {
			p.Watched[id] = model.Watched{Total: 1, Seen: 1, Last: noon}
			b.shows.full[id] = model.Show{TMDB: id, Kind: "movie", Name: "Film", Similar: []string{}}
		}
	})
	b.explore["movie"] = some("movie", 5000, 5199) // and for these HolyArrs has only errors
	h := b.line()
	close(b.listed)
	b.makeDay(t.Context(), ownersMovies, true)
	got := h.seen(&h.fetched)
	if len(got) != 2*vital || !slices.Contains(got[:3], "m1") || !slices.Contains(got, "m5000") {
		t.Errorf("%d were waited for, %v first", len(got), got[:min(3, len(got))])
	}
	b.shows.mu.Lock()
	defer b.shows.mu.Unlock()
	if len(b.shows.now) > 0 {
		t.Errorf("%d names were waited for, and there is nothing on the page", len(b.shows.now))
	}
}

func TestInTurn(t *testing.T) {
	got := inTurn([]string{"a", "b", "c", "d"}, nil, []string{"a", "x", "x"}, []string{"y"})
	if want := []string{"a", "x", "y", "b", "c", "d"}; !slices.Equal(got, want) { // a title two wait for costs nobody a turn
		t.Errorf("%v, not %v", got, want)
	}
}

// Without details a movie is never picked. The day is still being made then, and only when they are there and nothing
// fits is the list offered again.
func TestNoOfferWhileDetailsAreOnTheirWay(t *testing.T) {
	for _, fits := range []bool{true, false} {
		b := setup(t)
		b.explore["movie"] = some("movie", 41, 60)
		b.say(store.Owner, model.Loved, true, "1", "2", "3") // the other side leads
		b.edit(func(p *model.Profile) { p.Movies.Met = true })
		b.Pages.pick = func(p model.Profile, side string, known map[string]model.Show, candidates []model.Show) (picks []model.Card, _ []model.Row) {
			for _, id := range []string{"1", "2", "3"} {
				if known[id].Similar == nil {
					t.Error("the engine doesn't get the details of the other side")
				}
			}
			for _, c := range candidates {
				if fits && side == "movie" && c.Similar != nil {
					picks = append(picks, model.Card{TMDB: c.TMDB, Kind: "pick", Why: "loved", Because: []string{"1"}})
				}
			}
			return picks, nil
		}
		b.tick, b.patience = 50*time.Millisecond, 20*time.Millisecond
		full := b.shows.full
		b.shows.full = map[string]model.Show{} // HolyArrs has nothing to tell yet
		for _, id := range b.explore["movie"] {
			b.shows.kept[id] = bare(full[id])
		}
		b.shows.explore = b.explore["movie"]
		b.work()
		a := b.ok(onMovies(hello))
		for range 20 {
			if a = b.ok(onMovies(look)); a.State.Offer || !a.State.Building {
				t.Fatalf("offer %v, building %v, and no details are there", a.State.Offer, a.State.Building)
			}
			time.Sleep(3 * time.Millisecond)
		}
		b.shows.mu.Lock()
		b.shows.full = full
		b.shows.mu.Unlock()
		soon(t, "their details", func() bool { b.shows.arrive(); return b.ready(b.profile(), "movie") })
		end := time.Now().Add(3 * time.Second)
		for a = b.ok(onMovies(look)); a.State.Building && time.Now().Before(end); a = b.ok(onMovies(look)) {
			time.Sleep(3 * time.Millisecond)
		}
		if a.State.Building || a.State.Offer == fits || len(a.State.Day.Cards) > 0 != fits {
			t.Errorf("fits %v: building %v, offer %v, %d cards", fits, a.State.Building, a.State.Offer, len(a.State.Day.Cards))
		}
	}
}

// "Show new picks" must bring some. Often the details that come after a day was made change nothing about it.
func TestNewPicksAreOnlyOfferedWhenThereAreSome(t *testing.T) {
	for name, c := range map[string]struct {
		turn, answered bool
		want           bool
	}{
		"the same ones again":                    {false, false, false},
		"others":                                 {true, false, true},
		"the same, but some were answered since": {false, true, false},
	} {
		b := setup(t)
		b.say(store.Owner, model.Liked, true, some("movie", 1, 38)...) // similar to 20 others that aren't answered
		b.edit(func(p *model.Profile) {
			for i := 21; i <= 38; i++ {
				delete(p.Entries, model.ID("movie", itoa(i)))
			}
			for i := 21; i <= 30; i++ {
				p.Movies.Day.Cards = append(p.Movies.Day.Cards, model.Card{TMDB: model.ID("movie", itoa(i)), Kind: "pick"})
			}
			for i := 1; i <= 10; i++ { // so the day is full
				p.Movies.Day.Cards = append(p.Movies.Day.Cards, model.Card{TMDB: model.ID("movie", itoa(i)), Kind: "how"})
			}
			p.Movies.Day.Date, p.Movies.Met = "2026-12-27", true
			if c.answered {
				p.Entries["m21"], p.Entries["m22"] = model.Entry{Answer: model.Want, At: noon}, model.Entry{Answer: model.Liked, At: noon}
			}
		})
		b.Pages.pick = func(p model.Profile, _ string, _ map[string]model.Show, candidates []model.Show) (picks []model.Card, _ []model.Row) {
			for _, s := range candidates {
				picks = append(picks, model.Card{TMDB: s.TMDB, Kind: "pick", Why: "liked", Because: []string{"m1"}})
			}
			slices.SortFunc(picks, func(a, b model.Card) int { return strings.Compare(a.TMDB, b.TMDB) })
			if c.turn {
				slices.Reverse(picks)
			}
			return picks, nil
		}
		b.details(some("movie", 21, 41)...)
		o := &outlook{early: true, since: noon}
		b.lookAgain(ownersMovies, o)
		if d := b.profile().Movies.Day; d.Fresh != c.want || o.early {
			t.Errorf("%s: offered %v, still early %v", name, d.Fresh, o.early)
		}
	}
}

// When many people begin at once, the details of a new day have to wait for their turn. A day that would have hardly any
// cards for that reason is tried again for a while, and then it is made from what there is.
func TestAThinDayIsTriedAgain(t *testing.T) {
	for name, c := range map[string]struct{ rounds, cards int }{"room after two tries": {2, 20}, "never any room": {99, 2}} {
		b := setup(t)
		b.say(store.Owner, model.Loved, true, some("movie", 1, 19)...) // similar to 21 to 40, of which two are known
		b.details("m21", "m22")
		b.Pages.pick = func(p model.Profile, side string, k map[string]model.Show, l []model.Show) ([]model.Card, []model.Row) {
			cards, _ := simplePick(p, side, k, slices.DeleteFunc(l, func(s model.Show) bool { return s.Similar == nil }))
			return cards, nil
		}
		h := b.line()
		tries := map[string]int{}
		h.full = func(id string) bool { tries[id]++; return tries[id] <= c.rounds }
		close(b.listed)
		b.tick = 4 * time.Millisecond
		if made, thin := b.makeDay(t.Context(), ownersMovies, true); !made || thin != (c.cards < 10) {
			t.Errorf("%s: made %v, thin %v", name, made, thin)
		}
		if d := b.profile().Movies.Day; len(d.Cards) != c.cards {
			t.Errorf("%s: %d cards", name, len(d.Cards))
		}
		if n := tries["m30"]; n != min(c.rounds+1, 4) {
			t.Errorf("%s: asked %d times", name, n)
		}
		if h.full = func(id string) bool { tries[id]++; return tries[id] <= 7 }; c.cards < 10 { // and then it gets what it was missing
			if b.catchUp(t.Context(), ownersMovies); !b.ready(b.profile(), "movie") {
				t.Errorf("%s: the details never came", name)
			}
		}
	}
}

// Posters that are up never change their name, so there is no use in looking again for names meanwhile.
func TestNobodyLooksAgainWhileChoosing(t *testing.T) {
	b := setup(t)
	b.inPolish()
	b.patience = 0 // nobody makes a day here
	b.popular["movie"] = some("movie", 1, 30)
	b.loved("1")
	b.edit(func(p *model.Profile) { p.Speaks = "pl" })
	if a := b.ok(onMovies(look)); !a.State.First || a.State.Later {
		t.Errorf("first %v, later %v", a.State.First, a.State.Later)
	}
	if !b.ok(look).State.Later {
		t.Error("on the other side a name is missing, and nobody says so")
	}
}

// Somebody who loves shows and tapped no movie may get one card, and tomorrow the same one. Then the list is the way on.
func TestFewPicksOfferTheListToo(t *testing.T) {
	b := setup(t)
	b.shows.known = some("movie", 1, 20)
	b.popular["movie"] = b.shows.known
	close(b.listed) // nobody waits for names
	b.edit(func(p *model.Profile) { p.Movies.Met = true })
	for name, c := range map[string]struct {
		cards, rows, cur, answers int
		want                      bool
	}{
		"one card, not through":          {1, 0, 0, 0, false},
		"one card, through":              {1, 0, 1, 1, true},
		"four cards, through":            {4, 0, 4, 2, true},
		"four, and another in a row":     {4, 1, 4, 2, false},
		"four, and the same in a row":    {4, -4, 4, 2, true},
		"five cards":                     {5, 0, 5, 2, false},
		"four cards, but enough answers": {4, 0, 4, 3, false},
	} {
		b.edit(func(p *model.Profile) {
			clear(p.Entries)
			for _, id := range some("movie", 21, 20+c.answers) {
				p.Entries[id] = model.Entry{Answer: model.NotForMe, At: noon, From: "page"}
			}
			card := func(id string) model.Card { return model.Card{TMDB: id, Kind: "pick"} }
			d := model.Day{Date: "2026-12-27", Cur: c.cur, Skipped: map[string]bool{}}
			for _, id := range some("movie", 21, 20+c.cards) {
				d.Cards = append(d.Cards, card(id))
			}
			if c.rows > 0 {
				d.Rows = []model.Row{{Items: []model.Card{card("m50")}}}
			} else if c.rows < 0 {
				d.Rows = []model.Row{{Items: d.Cards}}
			}
			p.Movies.Day = d
		})
		if a := b.ok(onMovies(look)); a.State.Offer != c.want || (len(offered(a)) > 0) != c.want {
			t.Errorf("%s: offer %v, a list of %d", name, a.State.Offer, len(offered(a)))
		}
	}
}

// Somebody who got only a few cards because many people began at once doesn't have to wait until nearly all details are
// there: as soon as there is half a day's worth of picks, they are offered.
func TestAThinDayIsOfferedAnewSoon(t *testing.T) {
	b := setup(t)
	b.explore["movie"] = some("movie", 1001, 1200) // 200 more to wait for
	b.say(store.Owner, model.Loved, true, some("movie", 1, 19)...)
	b.Pages.pick = func(p model.Profile, side string, k map[string]model.Show, l []model.Show) ([]model.Card, []model.Row) {
		cards, _ := simplePick(p, side, k, slices.DeleteFunc(l, func(s model.Show) bool { return s.Similar == nil }))
		return cards, nil
	}
	b.edit(func(p *model.Profile) {
		p.Movies.Met = true
		p.Movies.Day = model.Day{Date: "2026-12-27", Cards: []model.Card{{TMDB: "m21", Kind: "pick"}, {TMDB: "m22", Kind: "pick"}}, Cur: 2}
	})
	b.details("m21", "m22")
	o := &outlook{}
	b.judge(ownersMovies, o)
	for n, want := range map[int]bool{26: false, 30: true} {
		b.edit(func(p *model.Profile) { p.Movies.Day.Fresh = false })
		*o = outlook{early: true, had: o.had, last: o.had, since: noon}
		for i := 23; i <= n; i++ {
			b.shows.mu.Lock()
			b.shows.keep(b.shows.full[model.ID("movie", itoa(i))])
			b.shows.mu.Unlock()
		}
		b.lookAgain(ownersMovies, o)
		if fresh := b.profile().Movies.Day.Fresh; fresh != want || o.early == want {
			t.Errorf("details up to %d: offered %v, still early %v", n, fresh, o.early)
		}
		for i := 23; i <= n; i++ {
			b.shows.mu.Lock()
			delete(b.shows.kept, model.ID("movie", itoa(i)))
			b.shows.mu.Unlock()
		}
	}
}
