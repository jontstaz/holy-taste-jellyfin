package engine

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"taste/internal/model"
)

var evening = time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)

// lister is someone with a list to watch, and what they watched.
type lister struct {
	p     model.Profile
	shows map[string]model.Show
}

func (l lister) add(s model.Show, a model.Answer, listed, played int, genres ...string) { // days ago; played 0: not at all
	if len(genres) > 0 {
		s.Genres = genres
	}
	l.shows[s.TMDB] = s
	if a != "" {
		l.p.Entries[s.TMDB] = model.Entry{Answer: a, At: evening.AddDate(0, 0, -listed)}
	}
	if played > 0 {
		l.p.Watched[s.TMDB] = model.Watched{Total: 8, Seen: 8, Last: evening, Played: evening.AddDate(0, 0, -played)}
	}
}

func (l lister) next(have ...model.Card) []model.Card {
	t := Read(l.p, l.shows, "show")
	var list []model.Show
	for id, e := range l.p.Entries {
		if e.Answer == model.Want {
			list = append(list, l.shows[id])
		}
	}
	return Next(t, l.p, ByMatch(t, l.p, list), have, evening)
}

// spies is someone who loves spies, has just finished a show about a heist, and has a list.
func spies() lister {
	l := lister{model.New(), map[string]model.Show{}}
	l.add(show("1", []string{"spy", "undercover"}), model.Loved, 300, 0)
	l.add(show("2", []string{"heist", "prison"}), model.Loved, 5, 5)
	l.add(show("3", []string{"robot", "outer space"}), "", 0, 90, "Sci-Fi & Fantasy", "Drama") // not lately
	l.add(show("11", []string{"spy", "undercover"}, "1"), model.Want, 3, 0)
	l.add(show("12", []string{"spy", "undercover"}), model.Want, 2, 0)
	l.add(show("13", []string{"heist", "prison"}), model.Want, 1, 0)
	l.add(show("14", []string{"robot", "outer space"}), model.Want, 1, 0, "Sci-Fi & Fantasy", "Drama")
	l.add(show("15", []string{"island"}), model.Want, 40, 0)
	l.add(show("16", []string{"desert"}), model.Want, 50, 0)
	return l
}

func TestNextHasOneOfEachKind(t *testing.T) {
	want := []model.Card{
		{TMDB: "11", Kind: "best", Why: "loved", Because: []string{"1"}},
		{TMDB: "13", Kind: "same", Because: []string{"2"}},
		{TMDB: "14", Kind: "change", Because: []string{"2"}},
		{TMDB: "16", Kind: "waiting"},
	}
	if got := spies().next(); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

// What is on the server can be watched tonight, so it goes first, but it isn't a better match for that.
func TestNextPrefersWhatIsThere(t *testing.T) {
	l := spies()
	l.add(show("23", []string{"heist", "prison"}), model.Want, 1, 0)
	l.add(show("24", nil), model.Want, 1, 0, "Comedy")
	for _, id := range []string{"12", "23", "24", "15"} {
		s := l.shows[id]
		s.InLibrary = true
		l.shows[id] = s
	}
	if got := ids(l.next()); !slices.Equal(got, []string{"11", "23", "24", "15"}) {
		t.Errorf("%v", got)
	}
}

func TestNextLeavesOutWhatHasNoReason(t *testing.T) {
	kinds := func(l lister) (out []string) {
		for _, c := range l.next() {
			out = append(out, c.Kind)
		}
		return out
	}
	for _, c := range []struct {
		name   string
		change func(l lister)
		want   []string
	}{
		{"nothing watched lately", func(l lister) { delete(l.p.Watched, "2") }, []string{"best", "waiting"}},
		{"the last one was no good", func(l lister) { l.p.Entries["2"] = model.Entry{Answer: model.Disliked} }, []string{"best", "change", "waiting"}},
		{"only ticked off", func(l lister) { l.p.Watched["2"] = model.Watched{Total: 8, Seen: 8, Last: evening} }, []string{"best", "waiting"}},
		{"nothing loved", func(l lister) { delete(l.p.Entries, "1"); delete(l.p.Entries, "2") }, []string{"same", "change", "waiting"}},
		{"everything is new on the list", func(l lister) {
			for id, e := range l.p.Entries {
				e.At = evening.Add(-29 * 24 * time.Hour)
				l.p.Entries[id] = e
			}
		}, []string{"best", "same", "change"}},
		{"nothing is known about the last one", func(l lister) { l.shows["2"] = model.Show{TMDB: "2", Kind: "show", Name: "Bare"} }, []string{"best", "waiting"}},
		{"no list", func(l lister) {
			for _, id := range []string{"11", "12", "13", "14", "15", "16"} {
				delete(l.p.Entries, id)
			}
		}, nil},
	} {
		l := spies()
		c.change(l)
		if got := kinds(l); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, not %v", c.name, got, c.want)
		}
	}
}

func TestSomethingDifferent(t *testing.T) {
	crime, space, fun := []string{"Crime", "Drama"}, []string{"Sci-Fi & Fantasy", "Drama"}, []string{"Comedy"}
	for _, c := range []struct {
		name    string
		watched [][]string // genres, the last one first: shows 1, 2 ...
		listed  [][]string // the best match first: shows 20, 21 ...
		want    string
		from    []string
	}{
		{"a lot of crime, and one about space", [][]string{space, crime, crime, crime, crime}, [][]string{crime, space, space}, "21", []string{"2", "3", "4"}},
		{"what is rarest wins, not the best match", [][]string{space, crime, crime, crime}, [][]string{space, fun}, "21", []string{"1", "2", "3"}},
		{"like half of it", [][]string{space, crime}, [][]string{crime, space}, "", nil},
		{"like one of three", [][]string{crime, fun, fun}, [][]string{crime}, "20", []string{"2", "3"}},
		{"a drama that is nothing else", [][]string{{"Drama"}}, [][]string{crime}, "20", []string{"1"}},
		{"two plain dramas", [][]string{{"Drama"}}, [][]string{{"Drama"}}, "", nil},
		{"no genre known", [][]string{{}}, [][]string{crime}, "", nil},
		{"nothing known about the one on the list", [][]string{crime}, [][]string{{}}, "", nil},
	} {
		l := lister{model.New(), map[string]model.Show{}}
		add := func(first, day int, all [][]string, a model.Answer) {
			for i, genres := range all {
				s := show(fmt.Sprint(first+i), nil)
				s.Genres = genres
				l.add(s, a, i, day*(i+1))
			}
		}
		add(1, 1, c.watched, "")
		add(20, 0, c.listed, model.Want)
		var got model.Card
		if cards := l.next(); len(cards) > 0 {
			got = cards[0]
		}
		if got.TMDB != c.want || !slices.Equal(got.Because, c.from) {
			t.Errorf("%s: %+v, not %s because of %v", c.name, got, c.want, c.from)
		}
	}
	l := spies()
	l.add(show("17", []string{"spy", "undercover"}), model.Want, 1, 0, "Comedy")
	l.add(show("14", []string{"outer space"}), model.Want, 1, 0, "Reality")
	if got := l.next()[2]; got.TMDB != "14" {
		t.Errorf("%+v is like the best match", got)
	}
}

// A card keeps its place for the day, and its title doesn't come up a second time.
func TestNextKeepsWhatIsThere(t *testing.T) {
	l := spies()
	have := []model.Card{{TMDB: "13", Kind: "waiting"}, {TMDB: "12", Kind: "best"}}
	got := l.next(have...)
	if !slices.Equal(ids(got), []string{"12", "14", "13"}) || got[0].Kind != "best" || got[1].Kind != "change" || got[2].Kind != "waiting" {
		t.Errorf("%+v", got)
	}
}

func TestByMatch(t *testing.T) {
	l := spies()
	list := []model.Show{l.shows["15"], l.shows["16"], l.shows["12"], l.shows["11"]}
	if got := ByMatch(Read(l.p, l.shows, "show"), l.p, list); got[0].TMDB != "11" || got[1].TMDB != "12" || got[2].TMDB != "15" || list[0].TMDB != "15" {
		t.Errorf("%v %v %v, and the list given begins with %v", got[0].TMDB, got[1].TMDB, got[2].TMDB, list[0].TMDB)
	}
}
