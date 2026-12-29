package queue_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/queue"
)

const zone = "Europe/Prague"

// evening is 20:00 on the nth day of the test. The clocks change on 28 March, inside the days used here.
func evening(n int) time.Time {
	z, err := time.LoadLocation(zone)
	if err != nil {
		panic(err)
	}
	return time.Date(2027, 3, n, 20, 0, 0, 0, z)
}

func cards(kind, prefix string, n int) (out []model.Card) {
	for i := range n {
		out = append(out, model.Card{TMDB: fmt.Sprint(prefix, i), Kind: kind})
	}
	return
}
func picks(n int) []model.Card     { return cards("pick", "p", n) }
func questions(n int) []model.Card { return cards("how", "q", n) }
func row(ids ...string) model.Row {
	r := model.Row{Title: "A row"}
	for _, id := range ids {
		r.Items = append(r.Items, model.Card{TMDB: id, Kind: "pick"})
	}
	return r
}
func ids(in []model.Card) []string {
	out := []string{}
	for _, c := range in {
		out = append(out, c.TMDB)
	}
	return out
}

// build makes the day, and the person looks at For you.
func build(p *model.Profile, picks []model.Card, rows []model.Row, questions []model.Card, now time.Time) {
	queue.Build(p, "show", picks, rows, questions, now)
	p.Shows.Day.Seen = true
}

// person has watched everything the questions are about.
func person() *model.Profile {
	p := model.New()
	p.Zone = zone
	for _, c := range questions(60) {
		p.Watched[c.TMDB] = model.Watched{Total: 1, Seen: 1}
	}
	return &p
}

// showing is the id of the current card, or "" when all are done.
func showing(p *model.Profile) string {
	if p.Shows.Day.Cur == len(p.Shows.Day.Cards) {
		return ""
	}
	return p.Shows.Day.Cards[p.Shows.Day.Cur].TMDB
}
func expect(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %v, not %v", what, got, want)
	}
}

// copyOf is what the store would load after saving p.
func copyOf(t *testing.T, p *model.Profile) model.Profile {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	c := model.New()
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestToday(t *testing.T) {
	now := time.Date(2026, 12, 27, 23, 30, 0, 0, time.UTC)
	for z, want := range map[string]string{"Europe/Prague": "2026-12-28", "America/New_York": "2026-12-27", "": "2026-12-27", "No/Such": "2026-12-27"} {
		expect(t, z, queue.Today(now, z), want)
	}
}

func TestFirstCardIsAPick(t *testing.T) {
	p := person()
	build(p, picks(3), nil, questions(10), evening(1))
	expect(t, "cards", ids(p.Shows.Day.Cards), []string{"p0", "p1", "q0", "p2", "q1", "q2", "q3"})
	expect(t, "date", p.Shows.Day.Date, "2027-03-01")
	expect(t, "showing", showing(p), "p0")
}

func TestAtMostTwoQuestionsPerSet(t *testing.T) {
	p := person()
	build(p, picks(20), nil, questions(10), evening(1))
	expect(t, "number of cards", len(p.Shows.Day.Cards), 20)
	for i, c := range p.Shows.Day.Cards {
		if place := i%5 + 1; (c.Kind == "how") != (place == 3 || place == 5) {
			t.Errorf("place %d of a set holds a %s", place, c.Kind)
		}
	}
	for n := range 8 { // also when the picks run out
		p := person()
		build(p, picks(n), []model.Row{row("r")}, questions(10), evening(1))
		for set := range slices.Chunk(p.Shows.Day.Cards, 5) {
			asked := 0
			for _, c := range set {
				if c.Kind == "how" {
					asked++
				}
			}
			if asked > 2 {
				t.Errorf("%d picks: %d questions in one set", n, asked)
			}
		}
	}
}

func TestLeftAloneGoesLastNextDay(t *testing.T) {
	p := person()
	build(p, picks(5), nil, nil, evening(1))
	queue.Answer(p, "p0", model.Want, evening(1))
	queue.Skip(p, "p1")
	expect(t, "showing", showing(p), "p2")
	build(p, picks(6), nil, nil, evening(2))
	expect(t, "cards", ids(p.Shows.Day.Cards), []string{"p3", "p4", "p5", "p1", "p2"})
	expect(t, "skipped once", p.Rests["p1"].Passed, 1)
	expect(t, "left alone once", p.Rests["p2"].Passed, 1)
	expect(t, "never reached", p.Rests["p3"].Passed, 0)
	expect(t, "nothing is skipped yet", len(p.Shows.Day.Skipped), 0)
}

func TestThreeQuietDaysOffDontCount(t *testing.T) {
	p := person()
	build(p, picks(5), nil, nil, evening(1))
	build(p, picks(5), nil, nil, evening(5))
	expect(t, "passed", p.Rests["p0"].Passed, 1)
}

func TestNewPicksOnTheSameDay(t *testing.T) {
	p := person()
	build(p, picks(3), []model.Row{row("r")}, nil, evening(1))
	queue.Skip(p, "p0")
	p.Shows.Day.Fresh = true
	build(p, picks(4), []model.Row{row("r")}, nil, evening(1))
	expect(t, "cards", ids(p.Shows.Day.Cards), []string{"p1", "p2", "p3", "p0"})
	expect(t, "the card showing was not left", p.Rests["p1"].Passed, 0)
	expect(t, "the day of the row is not over", p.Rests["r"].RowDays, 0)
	expect(t, "fresh", p.Shows.Day.Fresh, false)
}

func TestRestsAfterThree(t *testing.T) {
	skip := func(p *model.Profile) {
		queue.Go(p, "show", slices.Index(ids(p.Shows.Day.Cards), "p0"))
		queue.Skip(p, "p0")
	}
	leave := func(p *model.Profile) { queue.Go(p, "show", slices.Index(ids(p.Shows.Day.Cards), "p0")) }
	for _, c := range []struct {
		name string
		do   func(*model.Profile)
	}{{"skipped", skip}, {"left alone", leave}} {
		p := person()
		for d := 1; d <= 3; d++ {
			build(p, picks(3), nil, nil, evening(d))
			c.do(p)
		}
		for d := 4; d <= 33; d++ {
			build(p, picks(3), []model.Row{row("p0", "r")}, nil, evening(d))
			if slices.Contains(ids(p.Shows.Day.Cards), "p0") || slices.Contains(ids(p.Shows.Day.Rows[0].Items), "p0") {
				t.Fatalf("%s: back on day %d of the rest", c.name, d-3)
			}
			queue.Go(p, "show", 1)
			p.Rests["p1"], p.Rests["p2"], p.Rests["r"] = model.Rest{}, model.Rest{}, model.Rest{}
		}
		build(p, picks(3), nil, nil, evening(34).Add(-19*time.Hour)) // one in the morning
		if !slices.Contains(ids(p.Shows.Day.Cards), "p0") {
			t.Errorf("%s: not back on day 31", c.name)
		}
		expect(t, c.name+": the count starts again", p.Rests["p0"].Passed, 0)
	}
}

func TestSkippingTwiceInADayCountsOnce(t *testing.T) {
	p := person()
	build(p, picks(3), nil, nil, evening(1))
	queue.Skip(p, "p0")
	queue.Go(p, "show", 0)
	queue.Skip(p, "p0")
	expect(t, "moved on", showing(p), "p1")
	queue.Go(p, "show", 0)
	build(p, picks(3), nil, nil, evening(2))
	expect(t, "passed", p.Rests["p0"].Passed, 1)
}

func TestRowPosterRestsAfterSevenDays(t *testing.T) {
	p := person()
	rows := []model.Row{row("a", "b"), row("a", "c")}
	for d := 1; d <= 7; d++ {
		build(p, picks(25), rows, nil, evening(d))
		expect(t, fmt.Sprint("day ", d), ids(p.Shows.Day.Rows[0].Items), []string{"a", "b"})
		if d == 3 {
			queue.Answer(p, "c", model.Loved, evening(d))
		}
	}
	expect(t, "an answered one stops counting", p.Rests["c"].RowDays, 2)
	for _, d := range []int{8, 37} {
		build(p, picks(25), rows, nil, evening(d))
		expect(t, fmt.Sprint("day ", d), p.Shows.Day.Rows, []model.Row{})
	}
	build(p, picks(25), rows, nil, evening(38))
	expect(t, "day 31 of the rest", len(p.Shows.Day.Rows), 2)
}

func TestPostersRestOnlyWhenOthersAreLeft(t *testing.T) {
	p := person()
	posters := cards("pick", "r", 10)
	rows := []model.Row{{Title: "A row", Items: posters}}
	for d := 1; d <= 12; d++ {
		build(p, slices.Concat(posters, picks(19)), rows, nil, evening(d))
		expect(t, fmt.Sprint("19 others, posters on day ", d), len(p.Shows.Day.Rows[0].Items), 10)
		p.Shows.Day.Cur = len(p.Shows.Day.Cards) // only the posters matter here
	}
	queue.Go(p, "show", slices.Index(ids(p.Shows.Day.Cards), "r0"))
	queue.Skip(p, "r0")
	expect(t, "one skip is not three", p.Rests["r0"].Until.IsZero(), true)
	expect(t, "one skip", p.Rests["r0"].Passed, 1)
	p.Shows.Day.Cur = len(p.Shows.Day.Cards)
	build(p, slices.Concat(posters, picks(20)), rows, nil, evening(13))
	expect(t, "20 others: rows", len(p.Shows.Day.Rows), 0)
	expect(t, "20 others: cards", len(p.Shows.Day.Cards), 20)
}

func TestPostersComeBackEarly(t *testing.T) {
	p := person()
	posters := cards("pick", "r", 10)
	all := slices.Concat(posters, picks(20))
	for d := 1; d <= 8; d++ {
		build(p, all, []model.Row{{Title: "A row", Items: posters}}, nil, evening(d))
		p.Shows.Day.Cur = len(p.Shows.Day.Cards)
	}
	expect(t, "they rest", len(p.Shows.Day.Rows), 0)
	p.Rests["r9"] = model.Rest{Until: evening(30)} // this one was passed three times
	queue.Answer(p, "p0", model.Liked, evening(8))
	build(p, all, []model.Row{{Title: "A row", Items: posters}}, nil, evening(9))
	expect(t, "with 19 others", ids(p.Shows.Day.Rows[0].Items), ids(posters[:9]))
	expect(t, "cards", len(p.Shows.Day.Cards), 20)
}

// The caller counts the day on a copy first, so it can choose from what is left.
func TestLeave(t *testing.T) {
	p := person()
	rows := []model.Row{row("a", "b")}
	for d := 1; d <= 7; d++ {
		build(p, picks(30), rows, nil, evening(d))
	}
	before := copyOf(t, p)
	counted := *p
	queue.Leave(&counted, "show", evening(7), true)
	expect(t, "the same day", copyOf(t, &counted), before)
	queue.Leave(&counted, "show", evening(8), true)
	expect(t, "the saved profile", copyOf(t, p), before)
	for _, id := range []string{"a", "b"} {
		if !evening(8).Before(counted.Rests[id].Until) {
			t.Errorf("%s doesn't rest", id)
		}
	}
	once := copyOf(t, &counted).Rests
	queue.Leave(&counted, "show", evening(8), true)
	expect(t, "counted twice", copyOf(t, &counted).Rests, once)
	build(&counted, picks(30), nil, nil, evening(8))
	expect(t, "counted before and in Build", copyOf(t, &counted).Rests, once)
	build(p, picks(30), []model.Row{row("c", "d")}, nil, evening(8))
	expect(t, "counted in Build", copyOf(t, p).Rests, once)
	expect(t, "new posters", ids(p.Shows.Day.Rows[0].Items), []string{"c", "d"})
}

func TestDaysWithoutForYouDontCount(t *testing.T) {
	p := person()
	for d := 1; d <= 9; d++ {
		queue.Build(p, "show", picks(30), []model.Row{row("a")}, nil, evening(d))
		expect(t, fmt.Sprint("on top on day ", d), showing(p), "p0")
	}
	expect(t, "rests", p.Rests, map[string]model.Rest{})
	p.Shows.Day.Seen = true
	queue.Build(p, "show", picks(31), []model.Row{row("a")}, nil, evening(9)) // "Show new picks"
	expect(t, "still seen on the same day", p.Shows.Day.Seen, true)
	queue.Build(p, "show", picks(31), []model.Row{row("a")}, nil, evening(10))
	expect(t, "a new day", p.Shows.Day.Seen, false)
	expect(t, "the day that was seen", []int{p.Rests["p0"].Passed, p.Rests["a"].RowDays}, []int{1, 1})
}

func TestSkippedStayBehind(t *testing.T) {
	for _, c := range []struct{ picks, days int }{{30, 6}, {15, 6}, {10, 4}} {
		p, last := person(), map[string]int{}
		for d := 1; d <= c.days; d++ {
			build(p, picks(c.picks), nil, nil, evening(d))
			for range 5 {
				id := showing(p)
				if was, there := last[id]; there && d-was < c.picks/5 {
					t.Errorf("%d picks: %s is back on day %d after day %d", c.picks, id, d, was)
				}
				last[id] = d
				queue.Skip(p, id)
			}
			p.Shows.Day.Cur = len(p.Shows.Day.Cards)
		}
	}
	p, was := person(), ""
	p.Rests["p1"], p.Rests["p2"] = model.Rest{Passed: 2}, model.Rest{Passed: 1}
	for d := 1; d <= 5; d++ {
		build(p, picks(3), nil, nil, evening(d))
		if showing(p) == was {
			t.Errorf("%s was left alone and is on top again on day %d", was, d)
		}
		was = showing(p)
	}
}

func TestVarietyAfterSkips(t *testing.T) {
	// Four shows lead in turn, so the picks keep the rule until some are moved back.
	var in []model.Card
	for i, lead := range []string{"x", "x", "y", "z", "w", "x", "x", "y", "z", "w", "x", "x", "y", "z", "w", "x", "x", "y", "z", "w", "y", "z", "w", "y", "z", "w"} {
		in = append(in, model.Card{TMDB: fmt.Sprint("p", i), Kind: "pick", Because: []string{lead}})
	}
	p := person()
	build(p, in, nil, nil, evening(1))
	for _, id := range []string{"p2", "p3", "p4", "p7"} {
		queue.Go(p, "show", slices.Index(ids(p.Shows.Day.Cards), id))
		queue.Skip(p, id)
	}
	build(p, in, nil, questions(9), evening(2))
	var leads []string
	for _, c := range p.Shows.Day.Cards {
		if c.Kind == "pick" {
			leads = append(leads, c.Because[0])
		}
	}
	for i := 0; i+5 <= len(leads); i++ {
		n := map[string]int{}
		for _, l := range leads[i : i+5] {
			if n[l]++; n[l] > 2 {
				t.Errorf("%d of five picks lead with %s: %v", n[l], l, leads)
			}
		}
	}
	// It is no reason to bring a skipped card forward.
	same := []model.Card{{TMDB: "a", Because: []string{"x"}}, {TMDB: "b", Because: []string{"x"}}, {TMDB: "c", Because: []string{"y"}}, {TMDB: "d", Because: []string{"x"}}}
	for i := range same {
		same[i].Kind = "pick"
	}
	p = person()
	build(p, same, nil, nil, evening(1))
	queue.Go(p, "show", 2)
	queue.Skip(p, "c")
	p.Shows.Day.Cur = len(p.Shows.Day.Cards)
	build(p, same, nil, nil, evening(2))
	expect(t, "skipped", ids(p.Shows.Day.Cards), []string{"a", "b", "d", "c"})
	// One that was passed longer ago may.
	p = person()
	p.Rests["c"] = model.Rest{Passed: 1}
	build(p, same, nil, nil, evening(1))
	expect(t, "passed before", ids(p.Shows.Day.Cards), []string{"a", "b", "c", "d"})
}

func TestStillHoldsFurtherWest(t *testing.T) {
	p := person()
	p.Zone = "Asia/Tokyo"
	noon := time.Date(2027, 3, 10, 3, 0, 0, 0, time.UTC)
	build(p, picks(3), nil, questions(1), noon)
	queue.Go(p, "show", 2)
	queue.Answer(p, "q0", model.Still, noon)
	p.Zone = "America/Los_Angeles"
	for range 3 {
		queue.Skip(p, showing(p))
		if showing(p) == "q0" {
			t.Fatal("asked again after a flight")
		}
	}
}

func TestFreshGoesWhenNothingIsNew(t *testing.T) {
	p := person()
	build(p, nil, nil, questions(2), evening(1))
	p.Shows.Day.Fresh = true
	before := ids(p.Shows.Day.Cards)
	build(p, nil, nil, questions(2), evening(1)) // the person pressed the button
	expect(t, "the button", p.Shows.Day.Fresh, false)
	expect(t, "the cards", ids(p.Shows.Day.Cards), before)
}

// Whoever undoes names the show, and compares it with this one.
func TestUndoKnowsItsShow(t *testing.T) {
	p := person()
	build(p, picks(4), []model.Row{row("r")}, nil, evening(1))
	queue.Answer(p, "r", model.Loved, evening(1))
	expect(t, "answer", p.Undo.TMDB, "r")
	queue.Skip(p, "p0")
	expect(t, "skip", p.Undo.TMDB, "p0")
	queue.Skip(p, "p3")
	queue.Clear(p, "p3")
	expect(t, "nothing happened to another show", p.Undo.TMDB, "p0")
	queue.Clear(p, "r")
	build(p, picks(4), nil, nil, evening(2))
	expect(t, "clear, on the next day", p.Undo.TMDB, "r")
}

// Sixty daily visits, with few or many picks, choosing as the page's program does. Only what was answered, or passed
// three times, may be missing.
func TestNeverEmptyWhilePicksAreLeft(t *testing.T) {
	for _, size := range []int{1, 4, 12, 19, 20, 21, 41, 60, 90} {
		for name, act := range map[string]func(p *model.Profile, now time.Time){
			"answers nothing": func(*model.Profile, time.Time) {},
			"one card a day": func(p *model.Profile, now time.Time) {
				if id := showing(p); id != "" {
					queue.Answer(p, id, model.NotForMe, now)
				}
			},
			"skips one": func(p *model.Profile, _ time.Time) { queue.Skip(p, showing(p)) },
			"skips all": func(p *model.Profile, _ time.Time) {
				for showing(p) != "" {
					queue.Skip(p, showing(p))
				}
			},
		} {
			p, passed, away := person(), map[string]int{}, map[string]time.Time{}
			pass := func(id string, from time.Time) {
				if passed[id]++; passed[id] == 3 {
					passed[id], away[id] = 0, from.AddDate(0, 0, 30)
				}
			}
			for d := 1; d <= 60; d++ {
				now := evening(d)
				if id := showing(p); d > 1 && id != "" && !p.Shows.Day.Skipped[id] {
					pass(id, now.Add(-20*time.Hour))
				}
				choose := func(p model.Profile) (left []model.Card, rows []model.Row) {
					for _, c := range picks(size) {
						if p.Entries[c.TMDB].Answer == "" && !now.Before(p.Rests[c.TMDB].Until) {
							left = append(left, c)
						}
					}
					for r := range slices.Chunk(left[:min(len(left), 40)], 10) {
						rows = append(rows, model.Row{Title: "A row", Items: r})
					}
					return
				}
				var chosen []model.Card
				var rows []model.Row
				for posters := true; ; posters = false {
					counted := *p
					some := queue.Leave(&counted, "show", now, posters)
					if chosen, rows = choose(counted); !some || len(chosen) >= queue.Enough {
						break
					}
				}
				build(p, chosen, rows, nil, now)
				left := 0
				for _, c := range picks(size) {
					if p.Entries[c.TMDB].Answer == "" && !now.Before(away[c.TMDB]) {
						left++
					}
				}
				if left > 0 && (p.Shows.Day.Date != queue.Today(now, zone) || len(p.Shows.Day.Cards) < min(20, left) || len(p.Shows.Day.Rows) == 0) {
					t.Fatalf("%d picks, %s: day %d has %d cards and %d rows, with %d picks left", size, name, d, len(p.Shows.Day.Cards), len(p.Shows.Day.Rows), left)
				}
				before := p.Shows.Day.Skipped
				act(p, now)
				for id := range p.Shows.Day.Skipped {
					if !before[id] {
						pass(id, now.Add(4*time.Hour))
					}
				}
			}
		}
	}
}

func TestEmptyListsAreNotNull(t *testing.T) {
	p := person()
	p.Entries["p0"] = model.Entry{Answer: model.Liked}
	queue.Build(p, "show", picks(1), nil, nil, evening(1))
	raw, _ := json.Marshal(p.Shows.Day)
	expect(t, "json", string(raw), `{"date":"2027-03-01","cards":[],"rows":[],"cur":0,"skipped":{},"fresh":false,"seen":false}`)
}

func TestTheGivenListsStayAsTheyAre(t *testing.T) {
	p := person()
	p.Entries["p0"], p.Entries["r1"] = model.Entry{Answer: model.Liked}, model.Entry{Answer: model.Liked}
	in, rows, asked := picks(4), []model.Row{row("r1", "r2")}, questions(3)
	build(p, in, rows, asked, evening(1))
	expect(t, "picks", in, picks(4))
	expect(t, "rows", rows, []model.Row{row("r1", "r2")})
	expect(t, "questions", asked, questions(3))
}
