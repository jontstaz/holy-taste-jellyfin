package engine

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"taste/internal/model"
)

// movie makes one like show does: out, 100 minutes long and in no series.
func movie(id string, keywords []string, links ...string) model.Show {
	s := show(id, keywords, links...)
	s.Kind, s.Name, s.Minutes = "movie", "Movie "+id, 100
	return s
}

// everything gives the test shows and movies together, all with details, and the candidates of each side.
func everything(t *testing.T) (all map[string]model.Show, shows, movies []model.Show) {
	t.Helper()
	of := func(dir string) []model.Show {
		some, _ := readShows(t, dir)
		return sorted(detailed(some))
	}
	shows, movies = of("../../testdata/shows"), of("../../testdata/movies")
	return byID(slices.Concat(shows, movies)...), shows, movies
}

func movieGroups(t *testing.T) map[string][]string {
	t.Helper()
	var all map[string][]string
	readJSON(t, "../../testdata/movie-groups.json", &all)
	return all
}

// named gives the answers of one of the made-up people.
func named(t *testing.T, name string) map[string]model.Answer {
	t.Helper()
	all := people(t)
	return all[slices.IndexFunc(all, func(p person) bool { return p.Name == name })].Answers
}

// robots says whether a title is about machines that think.
func robots(s model.Show) bool {
	return slices.ContainsFunc(Keys(s), func(k string) bool { return k == "robot" || k == "artificial intelligence" })
}

// Five loved movies about robots lift the shows about them, for everyone. Where a person's own shows say a lot about space,
// those are at the top or at the bottom already, and their places stay. For the two others they come nearer.
func TestLovedMoviesLiftTheirThemes(t *testing.T) {
	all, shows, _ := everything(t)
	shows = slices.DeleteFunc(shows, func(s model.Show) bool { return len(s.Keywords) == 0 }) // plain details have no themes
	of := func(answers map[string]model.Answer) (place, score float64) {                      // of shows about robots, on average
		scores := Score(Read(answered(answers), all, "show"), shows)
		open := slices.DeleteFunc(slices.Clone(shows), func(s model.Show) bool { return answers[s.TMDB] != "" })
		slices.SortStableFunc(open, func(a, b model.Show) int { return cmp.Compare(scores[b.TMDB], scores[a.TMDB]) })
		n := 0.0
		for i, s := range open {
			if robots(s) {
				place, score, n = place+float64(i+1), score+scores[s.TMDB], n+1
			}
		}
		return place / n, score / n
	}
	for _, who := range people(t) {
		open := who.Name == "spies" || who.Name == "sitcoms"
		maps.DeleteFunc(who.Answers, func(id string, _ model.Answer) bool { return model.Kind(id) == "movie" })
		place, score := of(who.Answers)
		for _, id := range movieGroups(t)["robots"][:5] {
			who.Answers[id] = model.Loved
		}
		placeNow, scoreNow := of(who.Answers)
		t.Logf("%s: place %.1f, before %.1f; score %.3f, before %.3f", who.Name, placeNow, place, scoreNow, score)
		if scoreNow <= score || placeNow > place || open && placeNow == place {
			t.Errorf("%s: loved movies about robots don't lift shows about them", who.Name)
		}
	}
}

func TestManyMoviesDontDrownShows(t *testing.T) {
	all, shows, movies := everything(t)
	p := answered(named(t, "space"))
	for _, id := range movieGroups(t)["robots"][:5] {
		p.Entries[id] = model.Entry{Answer: model.Loved}
	}
	first := func() []string { return ids(Picks(Read(p, all, "show"), p, shows))[:20] }
	before := first()
	full := slices.DeleteFunc(movies, func(s model.Show) bool { return len(s.Keywords) == 0 })
	for i := range 500 { // the test movies over and over, under other ids
		s := full[i%len(full)]
		s.TMDB = fmt.Sprint("m", 5000000+i)
		all[s.TMDB], p.Watched[s.TMDB] = s, model.Watched{Total: 1, Seen: 1}
	}
	n := same(first(), before)
	t.Logf("%d of the first 20 stay", n)
	if n < 18 {
		t.Errorf("only %d of the first 20 stay", n)
	}
}

// Someone who has only answered about shows opens Movies.
func TestAnEmptySideFollowsTheOther(t *testing.T) {
	all, _, movies := everything(t)
	p := answered(named(t, "space"))
	taste := Read(p, all, "movie")
	if taste.Other == nil || len(taste.Signals) > 0 {
		t.Fatal("the other side isn't there, or it is mixed in")
	}
	picks := Picks(taste, p, movies)
	rows := Rows(taste, p, picks, all)
	t.Logf("%d picks and %d rows", len(picks), len(rows))
	if len(picks) < 5 || len(rows) == 0 {
		t.Errorf("%d picks and %d rows", len(picks), len(rows))
	}
	checkPicks(t, p, all, picks)
	checkRows(t, all, rows)
	for _, r := range rows {
		if r.Show != "" {
			t.Errorf("a row of movies is named after a show")
		}
	}
	for _, c := range picks {
		for _, id := range c.Because {
			if c.Why != "loved" || model.Kind(id) != "show" || p.Entries[id].Answer != model.Loved {
				t.Errorf("%+v", c)
			}
		}
	}
	// The best match leads: the order is that of the shared themes, not the one the movies came in.
	score := Score(taste, movies)
	if !slices.IsSortedFunc(picks[:3], func(a, b model.Card) int { return cmp.Compare(score[b.TMDB], score[a.TMDB]) }) || score[picks[0].TMDB] == 0 {
		t.Error("the other side doesn't lead")
	}
	if got := Read(model.New(), all, "movie"); got.Other != nil {
		t.Error("there is another side without anything in it")
	}
}

func TestReasonsAcrossSides(t *testing.T) {
	three, two := []string{"heist", "prison", "island"}, []string{"heist", "prison"}
	for _, c := range []struct {
		name  string
		p     map[string]model.Answer
		shows []model.Show
		pick  model.Show
		why   string
		want  []string
	}{
		{"three themes", map[string]model.Answer{"1": model.Loved}, []model.Show{show("1", three)}, movie("m9", three), "loved", []string{"1"}},
		{"the other way round", map[string]model.Answer{"m1": model.Loved}, []model.Show{movie("m1", three)}, show("9", three), "loved", []string{"m1"}},
		{"two themes and two genres", map[string]model.Answer{"1": model.Loved}, []model.Show{show("1", two)}, movie("m9", two), "", nil},
		{"three words for two themes", map[string]model.Answer{"1": model.Loved}, []model.Show{show("1", []string{"heist", "robbery", "prison"})}, movie("m9", []string{"heist", "robbery", "prison"}), "", nil},
		{"two themes and noise", map[string]model.Answer{"1": model.Loved}, []model.Show{show("1", append(two, "suspenseful"))}, movie("m9", append(two, "suspenseful")), "", nil},
		{"only liked", map[string]model.Answer{"1": model.Liked}, []model.Show{show("1", three)}, movie("m9", three), "", nil},
		{"on the list", map[string]model.Answer{"1": model.Want}, []model.Show{show("1", three)}, movie("m9", three), "", nil},
		{"disliked", map[string]model.Answer{"1": model.Disliked}, []model.Show{show("1", three)}, movie("m9", three), "", nil},
		{"binged and never rated", nil, []model.Show{show("2", three)}, movie("m9", three), "", nil},
		{"no details", map[string]model.Answer{"1": model.Loved}, nil, movie("m9", three), "", nil},
		{"loved on both", map[string]model.Answer{"1": model.Loved, "m1": model.Loved}, []model.Show{show("1", three), movie("m1", two)}, movie("m9", three), "loved", []string{"m1"}},
		{"liked here, loved there", map[string]model.Answer{"1": model.Loved, "m1": model.Liked}, []model.Show{show("1", three), movie("m1", two)}, movie("m9", three), "liked", []string{"m1"}},
		{"the same number", map[string]model.Answer{"9": model.Loved}, []model.Show{show("9", three)}, movie("m9", three), "loved", []string{"9"}},
	} {
		p := answered(c.p)
		p.Watched["2"] = model.Watched{Total: 9, Seen: 9, Binged: true}
		taste := Read(p, byID(c.shows...), c.pick.Kind)
		why, because := Reasons(taste, p, c.pick)
		if why != c.why || !slices.Equal(because, c.want) {
			t.Errorf("%s: %q %v, want %q %v", c.name, why, because, c.why, c.want)
		}
		if got := Picks(taste, p, []model.Show{c.pick}); len(got) != min(len(c.want), 1) || len(got) > 0 && got[0].Why != why {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// The same on real titles, for someone with many answers on both sides, and for someone who has loved a single movie.
func TestReasonsOnBothSides(t *testing.T) {
	all, shows, movies := everything(t)
	one := named(t, "space")
	one["m238"] = model.Loved
	for _, c := range []struct {
		name, side string
		answers    map[string]model.Answer
		candidates []model.Show
		across     bool // whether some reasons come from the other side
	}{
		{"both", "show", named(t, "both"), shows, false},
		{"both", "movie", named(t, "both"), movies, false},
		{"one movie", "show", one, shows, false},
		{"one movie", "movie", one, movies, true},
	} {
		p, side, candidates := answered(c.answers), c.side, c.candidates
		taste := Read(p, all, side)
		picks := Picks(taste, p, candidates)
		checkPicks(t, p, all, picks)
		checkVariety(t, picks)
		rows := Rows(taste, p, picks, all)
		checkRows(t, all, rows)
		across, alone := 0, taste
		alone.Other = nil
		for _, c := range picks {
			if model.Kind(c.Because[0]) == side {
				continue
			}
			across++
			if why, _ := Reasons(alone, p, all[c.TMDB]); why != "" {
				t.Error("a reason from the other side stands before one from this side")
			}
		}
		for _, r := range rows {
			if r.Show != "" && model.Kind(r.Show) != side {
				t.Error("a row is named after a title of the other side")
			}
		}
		t.Logf("%s, %ss: %d picks, %d of them with a reason from the other side, and %d rows", c.name, side, len(picks), across, len(rows))
		if len(picks) == 0 || across > 0 != c.across {
			t.Errorf("%s, %ss: %d picks, %d of them with a reason from the other side", c.name, side, len(picks), across)
		}
	}
}

func TestUnratedNeverCountMoreThanRated(t *testing.T) {
	for _, c := range []struct {
		name                     string
		watched, loved, disliked int
		want                     float64 // what the unrated ones weigh together
	}{
		{"200 against 18", 200, 4, 2, 18},
		{"36 against 18", 36, 4, 2, 18},
		{"30 against 18", 30, 4, 2, 15},
		{"ten and nothing rated", 10, 0, 0, 5},
		{"200 and nothing rated", 200, 0, 0, 5},
		{"200 and one rated", 200, 1, 0, 5},
	} {
		for _, side := range model.Sides {
			p := model.New()
			add := func(name string, n int, a model.Answer) {
				for i := range n {
					id := model.ID(side, fmt.Sprint(name, i))
					if p.Watched[id] = (model.Watched{Total: 9, Seen: 9}); a != "" {
						p.Entries[id] = model.Entry{Answer: a}
					}
				}
			}
			add("1", c.watched, "")
			add("2", c.loved, model.Loved)
			add("3", c.disliked, model.Disliked)
			add("4", 7, model.Want)
			binged, begun := model.ID(side, "binged"), model.ID(side, "begun")
			p.Watched[binged] = model.Watched{Total: 9, Seen: 3, Binged: true}
			p.Watched[begun] = model.Watched{Total: 9, Seen: 1}
			got, sum := Read(p, nil, side).Signals, 0.0
			for id, x := range got {
				switch model.Number(id)[0] {
				case '1':
					sum += x
				case '4':
					if x != 0.5 {
						t.Fatalf("%s: something on the list counts %v", c.name, x)
					}
				}
			}
			if math.Abs(sum-c.want) > 1e-9 || got[binged] != 0.5 || got[begun] != 0 {
				t.Errorf("%s: together %v, want %v, a binge counts %v and one that was begun %v", c.name, sum, c.want, got[binged], got[begun])
			}
		}
	}
	// Watched to the end and binged: only the half for having watched it shrinks.
	p := model.New()
	for i := range 20 {
		p.Watched[fmt.Sprint(i+1)] = model.Watched{Total: 9, Seen: 9, Binged: i == 0}
	}
	if got := Read(p, nil, "show").Signals; got["1"] != 0.75 || got["2"] != 0.25 {
		t.Errorf("a binge counts %v, what was only watched %v", got["1"], got["2"])
	}
	// What the other side weighs follows the same rule.
	if got := Read(p, nil, "movie").Other.Signals; got["1"] != 0.75 || got["2"] != 0.25 {
		t.Errorf("from the other side a binge counts %v, what was only watched %v", got["1"], got["2"])
	}
}

func TestAFilmSeriesInOrder(t *testing.T) {
	series := []string{"m1", "m2", "m3"}
	film := func(id string, change func(*model.Show)) model.Show {
		s := movie(id, nil, "m9")
		s.Series = series
		if change != nil {
			change(&s)
		}
		return s
	}
	one, two, three := film("m1", nil), film("m2", nil), film("m3", nil)
	seen := model.Watched{Total: 1, Seen: 1}
	for _, c := range []struct {
		name    string
		answers map[string]model.Answer
		watched []string
		films   []model.Show
		want    []string
	}{
		{"nothing seen", nil, nil, []model.Show{three, two, one}, []string{"m1"}},
		{"one seen", nil, []string{"m1"}, []model.Show{three, two, one}, []string{"m2"}},
		{"one rated", map[string]model.Answer{"m1": model.Disliked}, nil, []model.Show{three, two, one}, []string{"m2"}},
		{"all but the last", map[string]model.Answer{"m1": model.Loved}, []string{"m2"}, []model.Show{three, two, one}, []string{"m3"}},
		{"three seen first", nil, []string{"m3"}, []model.Show{three, two, one}, []string{"m1"}},
		{"one not for me", map[string]model.Answer{"m1": model.NotForMe}, nil, []model.Show{three, two, one}, nil},
		{"two not for me", map[string]model.Answer{"m2": model.NotForMe}, nil, []model.Show{three, two, one}, nil},
		{"one on the list", map[string]model.Answer{"m1": model.Want}, nil, []model.Show{three, two, one}, nil},
		{"one rests, or nobody knows it", nil, nil, []model.Show{three, two}, nil},
		{"one isn't out", nil, nil, []model.Show{three, two, film("m1", func(s *model.Show) { s.Soon = true })}, nil},
		{"one has no details", nil, nil, []model.Show{three, two, {TMDB: "m1", Kind: "movie", Name: "Bare"}}, nil},
		{"one seen, two isn't out", nil, []string{"m1"}, []model.Show{three, film("m2", func(s *model.Show) { s.Soon = true })}, nil},
		{"one seen, two has no details", nil, []string{"m1"}, []model.Show{three, {TMDB: "m2", Kind: "movie", Name: "Bare"}}, nil},
		{"one is never to be added", nil, nil, []model.Show{three, two, film("m1", func(s *model.Show) { s.NeverAdd = true })}, nil},
	} {
		p := answered(c.answers)
		p.Entries["m9"] = model.Entry{Answer: model.Loved}
		for _, id := range c.watched {
			p.Watched[id] = seen
		}
		if got := ids(Picks(Read(p, byID(movie("m9", nil)), "movie"), p, c.films)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	p := answered(map[string]model.Answer{"m9": model.Loved})
	p.Requested["m1"] = "all" // it is on its way, and not seen yet
	if got := Picks(Read(p, byID(movie("m9", nil)), "movie"), p, []model.Show{three, two, one}); len(got) > 0 {
		t.Errorf("one requested: %v", ids(got))
	}
	// Real series, for someone who loved a movie of each group.
	all, _, movies := everything(t)
	for name, group := range movieGroups(t) {
		p := answered(map[string]model.Answer{group[0]: model.Loved})
		for _, c := range Picks(Read(p, all, "movie"), p, movies) {
			for _, before := range all[c.TMDB].Series {
				if before == c.TMDB {
					break
				}
				if p.Entries[before].Answer == "" {
					t.Errorf("%s: %s comes before %s", name, all[c.TMDB].Name, all[before].Name)
				}
			}
		}
	}
}

func TestNotOutYetOrUnsure(t *testing.T) {
	soon, unsure, bare := movie("m2", nil, "m1"), movie("m3", nil, "m1"), model.Show{TMDB: "m4", Kind: "movie", Name: "Bare"}
	soon.Soon, unsure.Unsure = true, true
	mine := byID(movie("m1", nil, "m2", "m3", "m4", "m5"))
	p := answered(map[string]model.Answer{"m1": model.Loved})
	// Of a bare one nobody knows whether it is out, or the third part of something.
	if got := ids(Picks(Read(p, mine, "movie"), p, []model.Show{soon, unsure, bare, movie("m5", nil)})); !slices.Equal(got, []string{"m5"}) {
		t.Errorf("%v", got)
	}
}

func TestChildrensMovies(t *testing.T) {
	with := func(s model.Show, genres ...string) model.Show {
		s.Genres = genres
		return s
	}
	candidates := []model.Show{
		with(movie("m1", nil, "m9"), "Animation", "Comedy", "Family"),
		with(movie("m2", nil, "m9"), "Family", "Comedy"),
		with(movie("m3", nil, "m9"), "Animation", "Action"),
	}
	mine := byID(movie("m9", nil), with(movie("m8", nil), "Family", "Animation"), with(movie("m7", nil), "Family"), with(show("6", nil), "Kids"))
	for _, c := range []struct {
		name  string
		mine  string
		a     model.Answer
		first bool // whether the children's movie is among the picks
	}{
		{"none", "m8", "", false},
		{"loved one", "m8", model.Loved, true},
		{"liked one", "m8", model.Liked, true},
		{"disliked one", "m8", model.Disliked, false},
		{"one on the list", "m8", model.Want, false},
		{"loved one for the whole family", "m7", model.Loved, false},
		{"loved a children's show", "6", model.Loved, false},
	} {
		p := answered(map[string]model.Answer{"m9": model.Loved, c.mine: c.a})
		got := ids(Picks(Read(p, mine, "movie"), p, candidates))
		slices.Sort(got)
		want := []string{"m2", "m3"}
		if c.first {
			want = []string{"m1", "m2", "m3"}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", c.name, got, want)
		}
	}
	// A show with these two genres isn't one for children: HolyArrs says Kids for those.
	s := with(show("1", nil, "2"), "Family", "Animation")
	p := answered(map[string]model.Answer{"2": model.Loved})
	if got := Picks(Read(p, byID(show("2", nil)), "show"), p, []model.Show{s}); len(got) != 1 {
		t.Error("a show for the whole family is taken for one for children")
	}
}

// Someone turns down every movie over 150 minutes, and takes most of the others.
func TestLengthIsAHabit(t *testing.T) {
	const often, long = 20, 150
	before, after := 0, 0
	for seed := range often {
		r := rand.New(rand.NewPCG(uint64(seed), 1))
		some := func(name string, n int, others []model.Show) []model.Show {
			out := madeUp(r, name, n, others)
			for i := range out {
				out[i].Kind, out[i].Seasons, out[i].Minutes = "movie", 0, 80+r.IntN(120)
			}
			return out
		}
		mine := some("mknown", 150, nil)
		candidates := some("mnew", 400, mine)
		p := model.New()
		for _, s := range mine {
			a := model.Liked
			if s.Minutes > long || r.IntN(5) == 0 {
				a = model.Disliked
			}
			p.Entries[s.TMDB] = model.Entry{Answer: a}
		}
		over := func(l []string) (n int) {
			for _, s := range candidates {
				if s.Minutes > long && slices.Contains(l, s.TMDB) {
					n++
				}
			}
			return n
		}
		with, without := first(p, Read(p, byID(mine...), "movie"), candidates)
		before, after = before+over(without), after+over(with)
	}
	t.Logf("%.1f of 40 are too long, %.1f without habits", float64(after)/often, float64(before)/often)
	if 4*after > before {
		t.Error("the length says nothing")
	}
	// What isn't known says nothing.
	if x, known := looks[len(looks)-1].of(show("1", nil)); known {
		t.Errorf("a show is %v minutes long", x)
	}
}

func TestNoBingeRowForMovies(t *testing.T) {
	themes := []string{"heist", "prison", "island"}
	p, all := model.New(), map[string]model.Show{}
	for _, id := range []string{"1", "2", "3", "4"} {
		p.Entries[id], p.Watched[id] = model.Entry{Answer: model.Loved}, model.Watched{Total: 9, Seen: 9, Binged: true}
		all[id] = show(id, themes)
	}
	var movies []model.Show
	for i := range 30 {
		movies = append(movies, movie(fmt.Sprint("m", i+1), themes))
		all[movies[i].TMDB] = movies[i]
	}
	taste := Read(p, all, "movie")
	picks := Picks(taste, p, movies)
	rows := titles(Rows(taste, p, picks, all))
	if len(picks) != 30 || len(rows) == 0 {
		t.Errorf("%d picks, rows %v", len(picks), rows)
	}
	if slices.ContainsFunc(rows, func(s string) bool { return !strings.HasPrefix(s, themeRow) }) {
		t.Errorf("%v", rows)
	}
}

// While a side's own titles have no name for a row, those of the other side give it.
func TestRowNamesFromTheOtherSide(t *testing.T) {
	for _, c := range []struct {
		name string
		mine []string // the themes of a loved movie
		want []string
	}{
		{"nothing of its own", nil, []string{"rows.theme.heist", "rows.more_like m1"}},
		{"no movies for its own name", []string{"vampire"}, []string{"rows.theme.heist", "rows.more_like m1"}},
		{"its own name", []string{"island"}, []string{"rows.theme.island", "rows.more_like m1"}},
	} {
		all := byID(show("1", []string{"heist"}), movie("m1", c.mine))
		var picks []model.Card
		for i := range 12 {
			s := movie(fmt.Sprint("m", 10+i), [][]string{{"heist"}, {"island"}, nil}[i%3])
			all[s.TMDB] = s
			picks = append(picks, model.Card{TMDB: s.TMDB, Kind: "pick", Why: "loved", Because: []string{"m1", "1"}})
		}
		p := answered(map[string]model.Answer{"1": model.Loved, "m1": model.Loved})
		rows := Rows(Read(p, all, "movie"), p, picks, all)
		checkRows(t, all, rows)
		if !slices.Equal(titles(rows), c.want) {
			t.Errorf("%s: %v, want %v", c.name, titles(rows), c.want)
		}
	}
}

// The other side only ever says something through its themes, and the more so the more of it is rated.
func TestTheOtherSideCountsLess(t *testing.T) {
	heist, prison := movie("m1", []string{"heist"}), movie("m2", []string{"prison"})
	ahead := func(n int, answers map[string]model.Answer) float64 {
		all, answers := map[string]model.Show{}, maps.Clone(answers)
		for id := range answers {
			all[id] = movie(id, []string{"prison"})
		}
		for i := range n {
			s := show(fmt.Sprint(100+i), []string{"heist"}, "m1") // a link that can't be
			all[s.TMDB], answers[s.TMDB] = s, model.Loved
		}
		got := Score(Read(answered(answers), all, "movie"), []model.Show{heist, prison})
		return got["m1"] - got["m2"]
	}
	// Two candidates are 1 and -1 on each scale, so the themes of a side are worth twice its weight.
	for n, want := range map[int]float64{1: 0.25 / 21, 20: 0.125, 180: 0.225} {
		if got := ahead(n, map[string]model.Answer{}); math.Abs(got-want) > 1e-9 {
			t.Errorf("%d loved shows: %v, want %v", n, got, want)
		}
	}
	if got, want := ahead(180, map[string]model.Answer{"m9": model.Liked}), 0.225-2*themesCount; math.Abs(got-want) > 1e-9 {
		t.Errorf("one liked movie against 180 loved shows: %v, want %v", got, want)
	}
}
