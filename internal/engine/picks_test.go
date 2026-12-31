package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"taste/internal/lang"
	"taste/internal/model"
)

// show makes a well-voted show with all its details, rated well enough on IMDb to need no other reason to be a pick.
// Links are the ids after the keywords.
func show(id string, keywords []string, links ...string) model.Show {
	return model.Show{TMDB: id, Kind: "show", Name: "Show " + id, Genres: []string{"Crime", "Drama"}, Keywords: keywords, Similar: append([]string{}, links...), Votes: 1000, Rating: 8.4, Raters: 5000}
}

// Reasons says why a title fits: "loved", "liked", "binged" or "", with at most three ids, best first. They are all of the
// other side when nothing on its own side is a reason.
func Reasons(t Taste, p model.Profile, c model.Show) (why string, because []string) {
	return explain(reasons(t, p), c)
}

func TestGenresAreNoReason(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Loved})
	for _, c := range []struct {
		name       string
		mine, hers []string
		want       string
	}{
		{"one shared keyword", []string{"heist", "prison"}, []string{"heist", "island"}, ""},
		{"two shared keywords", []string{"heist", "prison"}, []string{"heist", "prison"}, "loved"},
		{"two words for one theme", []string{"spacecraft", "space travel"}, []string{"starship", "alien planet"}, ""},
		{"any two crime shows", []string{"detective", "murder"}, []string{"police detective", "murder", "investigation"}, ""},
		{"noise", []string{"miniseries", "suspenseful", "london, england"}, []string{"miniseries", "suspenseful", "london, england"}, ""},
	} {
		taste := Read(p, byID(show("1", c.mine)), "show")
		why, because := Reasons(taste, p, show("2", c.hers))
		if why != c.want || (why == "") != (len(because) == 0) {
			t.Errorf("%s: %q %v", c.name, why, because)
		}
	}
}

func TestLovedBeforeLiked(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Liked, "2": model.Loved, "3": model.Disliked})
	p.Watched["4"] = model.Watched{Total: 9, Seen: 9, Binged: true}
	p.Watched["5"] = model.Watched{Total: 9, Seen: 9}
	taste := Read(p, byID(show("1", nil, "c"), show("2", nil), show("3", nil, "c"), show("4", nil), show("5", nil)), "show")
	for _, c := range []struct {
		links []string
		why   string
		want  []string
	}{
		{[]string{"1", "2", "3", "4", "5"}, "loved", []string{"2"}},
		{[]string{"1", "3", "4", "5"}, "liked", []string{"1"}},
	} {
		if why, because := Reasons(taste, p, show("c", nil, c.links...)); why != c.why || !slices.Equal(because, c.want) {
			t.Errorf("%v: %q %v", c.links, why, because)
		}
	}
	for link, want := range map[string]string{"3": "", "4": "binged", "5": ""} {
		if why, _ := Reasons(taste, p, show("other", nil, link)); why != want {
			t.Errorf("linked to %s: %q, want %q", link, why, want)
		}
	}
}

func TestBestReasonsFirst(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Loved, "2": model.Loved, "3": model.Loved, "4": model.Loved})
	taste := Read(p, byID(show("1", nil), show("2", []string{"heist"}), show("3", nil, "c"), show("4", []string{"heist", "prison", "island"})), "show")
	_, because := Reasons(taste, p, show("c", []string{"heist", "prison", "island"}, "1", "2", "3"))
	if want := []string{"3", "2", "4"}; !slices.Equal(because, want) {
		t.Errorf("%v, want %v", because, want)
	}
}

func TestNoReasonNoPick(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Loved})
	taste := Read(p, byID(show("1", []string{"heist"}, "linked")), "show")
	got := Picks(taste, p, []model.Show{show("alone", []string{"heist"}), show("linked", nil)})
	if !slices.Equal(ids(got), []string{"linked"}) {
		t.Fatalf("%v", got)
	}
	if c := got[0]; c.Kind != "pick" || c.Why != "loved" || !slices.Equal(c.Because, []string{"1"}) {
		t.Errorf("%+v", c)
	}
}

func TestAnsweredShowsNeverComeBack(t *testing.T) {
	answers := []model.Answer{model.Loved, model.Liked, model.Disliked, model.Dropped, model.NotForMe, model.Want, model.Still}
	p := answered(map[string]model.Answer{"1": model.Loved})
	candidates := []model.Show{show("open", nil, "1"), show("started", nil, "1"), show("requested", nil, "1")}
	p.Requested["requested"] = "season 1"
	for i, a := range answers {
		id := fmt.Sprint("a", i)
		p.Entries[id] = model.Entry{Answer: a}
		candidates = append(candidates, show(id, nil, "1"))
	}
	p.Watched["started"] = model.Watched{Total: 10, Seen: 1}
	p.Watched["open"] = model.Watched{Total: 10}
	if got := ids(Picks(Read(p, byID(show("1", nil)), "show"), p, candidates)); !slices.Equal(got, []string{"open"}) {
		t.Errorf("%v", got)
	}
}

func TestObscureAndUnwantedStayOut(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Loved, "2": model.Loved, "3": model.Loved})
	obscure, unknown, never, bare, enough := show("obscure", nil, "1"), show("unknown", nil, "1"), show("never", nil, "1"), model.Show{TMDB: "bare", Name: "Bare"}, show("enough", nil, "2")
	obscure.Votes, unknown.Votes, never.NeverAdd, enough.Votes = 99, 0, true, 100 // only a bare show's 0 means "not known yet"
	alone := model.Show{TMDB: "alone", Name: "Alone", Similar: []string{}}        // full, but like nothing else
	got := ids(Picks(Read(p, byID(show("1", nil, "bare", "alone"), show("2", nil), show("3", nil)), "show"), p, []model.Show{alone, obscure, unknown, never, bare, enough, bare}))
	slices.Sort(got)
	if !slices.Equal(got, []string{"bare", "enough"}) {
		t.Errorf("%v", got)
	}
}

// A children's show comes only to someone who loved or liked one. Bare shows have genres too.
func TestChildrensShows(t *testing.T) {
	kids := model.Show{TMDB: "kids", Name: "Kids", Genres: []string{"Comedy", "Kids"}}
	other, mine := show("other", nil, "1"), show("known", nil)
	mine.Genres = []string{"Kids"}
	shows := byID(show("1", nil, "kids"), mine)
	for _, c := range []struct {
		name string
		mine model.Answer
		want []string
	}{
		{"none", "", []string{"other"}},
		{"disliked one", model.Disliked, []string{"other"}},
		{"one on the list", model.Want, []string{"other"}},
		{"liked one", model.Liked, []string{"kids", "other"}},
	} {
		p := answered(map[string]model.Answer{"1": model.Loved, "known": c.mine})
		p.Watched["known"] = model.Watched{Total: 9, Seen: 9, Binged: true} // perhaps with the children, so it says nothing
		got := ids(Picks(Read(p, shows, "show"), p, []model.Show{kids, other}))
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// checkVariety allows a third of five with the same first reason only when no later pick had another one that fits.
func checkVariety(t *testing.T, cards []model.Card) {
	t.Helper()
	for i := range cards {
		leads := map[string]int{}
		for _, c := range cards[max(i-4, 0):i] {
			leads[c.Because[0]]++
		}
		if leads[cards[i].Because[0]] >= 2 && slices.ContainsFunc(cards[i+1:], func(c model.Card) bool { return leads[c.Because[0]] < 2 }) {
			t.Fatalf("place %d repeats a first reason while others are left", i+1)
		}
	}
}

func TestAtMostTwoOfFiveShareAReason(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Loved, "2": model.Loved, "3": model.Loved})
	var candidates []model.Show
	for _, id := range []string{"1", "2", "3"} {
		for i := range 10 {
			candidates = append(candidates, show(fmt.Sprintf("%s-%d", id, i), nil, id))
		}
	}
	first := show("1", nil) // links back to its ten, so they all score higher than the rest
	for _, c := range candidates[:10] {
		first.Similar = append(first.Similar, c.TMDB)
	}
	got := Picks(Read(p, byID(first, show("2", nil), show("3", nil)), "show"), p, candidates)
	checkVariety(t, got)
	if len(got) != 30 {
		t.Errorf("%d of 30 are left", len(got))
	}
}

// With one or two loved shows nothing is lost, and there is something for a row.
func TestFewLovedShowsStillFillTheList(t *testing.T) {
	for loved := 1; loved <= 2; loved++ {
		p, shows := model.New(), map[string]model.Show{}
		for i := range loved {
			id := fmt.Sprint(i + 1)
			p.Entries[id] = model.Entry{Answer: model.Loved}
			shows[id] = show(id, nil)
			for n := range 12 {
				c := show(fmt.Sprintf("%s-%d", id, n), nil, id)
				shows[c.TMDB] = c
			}
		}
		picks := Picks(Read(p, shows, "show"), p, sorted(shows))
		checkVariety(t, picks)
		if len(picks) != 12*loved {
			t.Errorf("%d loved: %d of %d picks", loved, len(picks), 12*loved)
		}
		if got := len(rowsFor(t, p, shows)); got != loved {
			t.Errorf("%d loved: %d rows", loved, got)
		}
	}
}

// Every pick for the made-up people has a reason that is true.
func TestReasonsAreTrue(t *testing.T) {
	shows, _ := readShows(t, "../../testdata/shows")
	for _, who := range people(t) {
		p := answered(who.Answers)
		taste := Read(p, shows, "show")
		picks := Picks(taste, p, sorted(shows))
		if len(picks) < 20 {
			t.Errorf("%s: only %d picks", who.Name, len(picks))
		}
		checkPicks(t, p, shows, picks)
		bare := slices.IndexFunc(picks, func(c model.Card) bool { return shows[c.TMDB].Similar == nil })
		if bare < 0 {
			bare = len(picks)
		}
		checkVariety(t, picks[:bare]) // where the bare ones begin, "details first" comes before variety
		if slices.ContainsFunc(picks[bare:], func(c model.Card) bool { return shows[c.TMDB].Similar != nil }) || bare < len(picks) && len(picks) > 20 {
			t.Errorf("%s: %d picks, and bare ones among or after them", who.Name, len(picks))
		}
	}
}

// detailed gives every bare show plain details, as they all have on a normal day.
func detailed(shows map[string]model.Show) map[string]model.Show {
	out := maps.Clone(shows)
	for id, s := range out {
		if s.Similar == nil {
			s.Similar, s.Votes, s.Genres = []string{}, 500, []string{"Drama"}
			out[id] = s
		}
	}
	return out
}

func sorted(shows map[string]model.Show) []model.Show {
	var out []model.Show
	for _, id := range slices.Sorted(maps.Keys(shows)) {
		out = append(out, shows[id])
	}
	return out
}

// checkPicks tests the truth rule on its own, without the engine's own helpers. It names no show.
func checkPicks(t *testing.T, p model.Profile, shows map[string]model.Show, cards []model.Card) {
	t.Helper()
	seen := map[string]bool{}
	for _, c := range cards {
		if seen[c.TMDB] || c.Kind != "pick" || len(c.Because) == 0 || len(c.Because) > 3 {
			t.Fatalf("a pick is there twice or has no reason")
		}
		seen[c.TMDB] = true
		if _, there := p.Entries[c.TMDB]; there {
			t.Error("an answered show is back")
		}
		for _, id := range c.Because {
			a, b := shows[id], shows[c.TMDB]
			shared := 0
			for _, k := range Keys(a) {
				if slices.Contains(Keys(b), k) {
					shared++
				}
			}
			if model.Kind(id) != model.Kind(c.TMDB) {
				if shared < 3 || c.Why != "loved" {
					t.Errorf("a reason from the other side isn't true")
				}
			} else if !slices.Contains(a.Similar, b.TMDB) && !slices.Contains(b.Similar, a.TMDB) && shared < 2 {
				t.Errorf("a reason isn't true")
			}
			switch answer := p.Entries[id].Answer; c.Why {
			case "loved", "liked":
				if string(answer) != c.Why {
					t.Errorf("says %s, but the answer was %s", c.Why, answer)
				}
			case "binged":
				if !p.Watched[id].Binged {
					t.Error("says binged, but it wasn't")
				}
			default:
				t.Errorf("odd why %q", c.Why)
			}
		}
	}
}

func checkRows(t *testing.T, shows map[string]model.Show, rows []model.Row) {
	t.Helper()
	if len(rows) > 6 {
		t.Errorf("%d rows", len(rows))
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if lang.All()[r.Key] == "" || r.Title != "" {
			t.Errorf("a row's name is no text: %q, or it is a finished one: %q", r.Key, r.Title)
		}
		if (r.Key == "rows.more_like") != (r.Show != "") || r.Show != "" && shows[r.Show].Name == "" {
			t.Errorf("%s speaks of show %q", r.Key, r.Show)
		}
		if n := len(r.Items); n < 4 || n > 20 {
			t.Errorf("a row of %d", n)
		}
		for _, c := range r.Items {
			if seen[c.TMDB] {
				t.Errorf("a show is in two rows")
			}
			seen[c.TMDB] = true
		}
	}
}

func rowsFor(t *testing.T, p model.Profile, shows map[string]model.Show) []model.Row {
	t.Helper()
	taste := Read(p, shows, "show")
	rows := Rows(taste, p, Picks(taste, p, sorted(shows)), shows)
	checkRows(t, shows, rows)
	return rows
}

// titles gives the rows' keys, with the show some of them speak of.
func titles(rows []model.Row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, strings.TrimSpace(r.Key+" "+r.Show))
	}
	return out
}

func TestAShowIsInOneRow(t *testing.T) {
	shows, _ := readShows(t, "../../testdata/shows")
	shows = detailed(shows)
	for _, who := range people(t) {
		rows := rowsFor(t, answered(who.Answers), shows) // checks it
		if len(rows) < 3 {
			t.Errorf("%s has %d rows", who.Name, len(rows))
		}
	}
}

func TestRowNamesComeFromTheList(t *testing.T) {
	var spies []model.Show
	for i := range 6 {
		spies = append(spies, show(fmt.Sprint("spy", i), []string{"female spy"}, "1"), show(fmt.Sprint("other", i), nil, "2"))
	}
	shows := byID(append(spies, show("1", []string{"spy"}), show("2", nil), show("3", []string{"heist"}, "none"))...)
	p := answered(map[string]model.Answer{"1": model.Loved, "2": model.Loved, "3": model.Loved})
	// The variety rule lets only some of these through, so rows are asked for all of them here.
	var picks []model.Card
	for _, s := range spies {
		picks = append(picks, model.Card{TMDB: s.TMDB, Kind: "pick", Why: "loved", Because: s.Similar})
	}
	rows := Rows(Read(p, shows, "show"), p, picks, shows)
	checkRows(t, shows, rows)
	if want := []string{"rows.theme.spy", "rows.more_like 2"}; !slices.Equal(titles(rows), want) {
		t.Errorf("%v, want %v", titles(rows), want)
	}
}

// Of equally loved shows, the one behind the best picks leads, not the one with the most.
func TestBestPicksLeadTheRows(t *testing.T) {
	p := answered(map[string]model.Answer{"1": model.Loved, "2": model.Loved})
	var picks []model.Card
	for i := range 12 {
		because := "2"
		if i < 4 {
			because = "1"
		}
		picks = append(picks, model.Card{TMDB: fmt.Sprint("c", i), Kind: "pick", Why: "loved", Because: []string{because}})
	}
	got := titles(Rows(Read(p, byID(show("1", nil), show("2", nil)), "show"), p, picks, nil))
	if want := []string{"rows.more_like 1", "rows.more_like 2"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// The binge row isn't the day's cards all over again.
func TestBingeRowAddsSomething(t *testing.T) {
	p, shows := model.New(), map[string]model.Show{}
	var picks []model.Card
	for _, id := range []string{"1", "2", "3"} {
		p.Entries[id], p.Watched[id] = model.Entry{Answer: model.Loved}, model.Watched{Total: 9, Seen: 9, Binged: true}
		shows[id] = show(id, nil)
	}
	for i := range 45 {
		s := show(fmt.Sprint("c", i), nil, "1")
		shows[s.TMDB] = s
		picks = append(picks, model.Card{TMDB: s.TMDB, Kind: "pick", Why: "loved", Because: []string{"1"}})
	}
	rows := Rows(Read(p, shows, "show"), p, picks, shows)
	checkRows(t, shows, rows)
	row, both := rows[len(rows)-1], 0
	for _, c := range picks[:20] {
		if slices.Contains(ids(row.Items), c.TMDB) {
			both++
		}
	}
	if row.Key != "rows.binge" || len(row.Items) != 20 || both > 10 {
		t.Errorf("%q: %d shows, %d of them among the first 20", row.Key, len(row.Items), both)
	}
}

// What was disliked never names a row.
func TestNoRowForWhatWasDisliked(t *testing.T) {
	shows := byID(show("1", []string{"spy", "heist"}), show("2", []string{"spy"}), show("3", nil))
	p := answered(map[string]model.Answer{"1": model.Loved, "2": model.Disliked, "3": model.Disliked})
	var picks []model.Card
	for i := range 10 {
		s := show(fmt.Sprint("c", i), [][]string{{"spy", "heist"}, {"spy"}}[i%2], "1")
		shows[s.TMDB] = s
		picks = append(picks, model.Card{TMDB: s.TMDB, Kind: "pick", Why: "loved", Because: []string{"1"}})
	}
	if got := titles(Rows(Read(p, shows, "show"), p, picks, shows)); !slices.Equal(got, []string{"rows.theme.heist", "rows.more_like 1"}) {
		t.Errorf("%v", got)
	}
}

func TestBingeRowNeedsThree(t *testing.T) {
	shows, _ := readShows(t, "../../testdata/shows")
	who := people(t)[0]
	loved := who.Answers
	p := answered(loved)
	for i, id := range []string{"1972", "67198", "85949"} { // none of these is rated
		if loved[id] != "" {
			t.Fatal("pick an unrated show")
		}
		p.Watched[id] = model.Watched{Total: 20, Seen: 10, Binged: true}
		rows := rowsFor(t, p, shows)
		at := slices.IndexFunc(rows, func(r model.Row) bool { return r.Key == "rows.binge" })
		if (at >= 0) != (i == 2) {
			t.Fatalf("%d binged: rows %v", i+1, titles(rows))
		}
		if at >= 0 {
			checkPicks(t, p, shows, rows[at].Items)
			for _, c := range rows[at].Items {
				if c.Why != "binged" {
					t.Errorf("%+v", c)
				}
			}
		}
	}
	// A binged show that was disliked doesn't count.
	p.Entries["1972"] = model.Entry{Answer: model.Disliked}
	if got := titles(rowsFor(t, p, shows)); slices.Contains(got, "rows.binge") {
		t.Errorf("%v", got)
	}
}

// On a first visit only the names and links of candidates are known. "More like" rows stop at three.
// Without details neither the votes nor the themes can speak for a show or against it. So shows with details always come
// first, and bare ones only fill the list up to a day's cards.
func TestBareShowsOnlyFillUp(t *testing.T) {
	for _, c := range []struct{ full, bare, want int }{{30, 40, 30}, {20, 40, 20}, {12, 40, 20}, {0, 40, 20}, {5, 3, 8}} {
		p, shows := model.New(), map[string]model.Show{}
		var candidates []model.Show
		var loved []model.Show
		for i := range 6 {
			loved = append(loved, show(fmt.Sprint(i+1), nil))
		}
		for i := range c.bare { // the more links, the better; number 0 is the best, and better than any with details
			id := fmt.Sprintf("bare-%d", i)
			for l := range loved {
				if l == i%6 || i < 20 && (l == (i+1)%6 || l == (i+2)%6) {
					loved[l].Similar = append(loved[l].Similar, id)
				}
			}
			candidates = append(candidates, model.Show{TMDB: id, Name: id})
		}
		for i := range c.full {
			id := fmt.Sprintf("full-%d", i)
			loved[i%6].Similar = append(loved[i%6].Similar, id)
			candidates = append(candidates, show(id, nil))
		}
		for _, s := range loved {
			p.Entries[s.TMDB], shows[s.TMDB] = model.Entry{Answer: model.Loved}, s
		}
		picks := Picks(Read(p, shows, "show"), p, candidates)
		if len(picks) != c.want {
			t.Errorf("%d full and %d bare: %d picks, want %d", c.full, c.bare, len(picks), c.want)
		}
		for i, card := range picks {
			if full := strings.HasPrefix(card.TMDB, "full"); full != (i < c.full) {
				t.Errorf("%d full and %d bare: %s at place %d", c.full, c.bare, card.TMDB, i)
			}
			var n int
			if fmt.Sscanf(card.TMDB, "bare-%d", &n); n >= 20 {
				t.Errorf("%s has one link and comes before those with three", card.TMDB)
			}
		}
	}
}

func TestBareCandidatesGiveRows(t *testing.T) {
	p := model.New()
	shows := map[string]model.Show{}
	for _, id := range []string{"1", "2", "3", "4"} {
		p.Entries[id] = model.Entry{Answer: model.Loved, From: "first_visit"}
		s := show(id, []string{"spy"})
		for i := range 12 {
			c := fmt.Sprintf("%s-%d", id, i)
			s.Similar = append(s.Similar, c)
			shows[c] = model.Show{TMDB: c, Name: c}
		}
		shows[id] = s
	}
	// All score the same here, so the loved shows take turns and nothing is lost to the variety rule.
	picks := Picks(Read(p, shows, "show"), p, sorted(shows))
	checkVariety(t, picks)
	leads := map[string]bool{}
	for _, c := range picks[:4] {
		leads[c.Because[0]] = true
	}
	if len(picks) != 20 || len(leads) != 4 {
		t.Errorf("%d picks instead of a day's 20, the first four for %d loved shows", len(picks), len(leads))
	}
	rows := rowsFor(t, p, shows)
	if len(rows) != 3 {
		t.Errorf("%v", titles(rows))
	}
	for _, r := range rows {
		if r.Key != "rows.more_like" {
			t.Errorf("%s", r.Key)
		}
	}
}

func TestNothingKnown(t *testing.T) {
	p := model.New()
	taste := Read(p, nil, "show")
	if got := Picks(taste, p, []model.Show{show("1", nil)}); len(got) != 0 {
		t.Errorf("%v", got)
	}
	if got := Rows(taste, p, nil, nil); len(got) != 0 {
		t.Errorf("%v", got)
	}
}
