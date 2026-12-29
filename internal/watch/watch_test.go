package watch_test

import (
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/watch"
)

func TestAsk(t *testing.T) {
	now := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	said := func(a model.Answer, days int) *model.Entry { return &model.Entry{Answer: a, At: ago(days)} }
	for _, c := range []struct {
		name              string
		seen, total, days int
		entry             *model.Entry
		want              string
	}{
		{"nearly all, two weeks ago", 15, 16, 14, nil, "how"},
		{"nearly all, a day too soon", 15, 16, 13, nil, ""},
		{"a few, two months ago", 5, 6, 60, nil, "what"},
		{"a few, a day too soon", 5, 6, 59, nil, ""},
		{"only one", 1, 6, 365, nil, ""},
		{"the only one there is", 1, 1, 14, nil, "how"},
		{"nothing", 0, 6, 365, nil, ""},
		{"rated", 5, 6, 365, said(model.Liked, 300), ""},
		{"not for me", 15, 16, 365, said(model.NotForMe, 300), ""},
		{"on the list and seen since", 15, 16, 14, said(model.Want, 100), "how"},
		{"on the list and stopped", 5, 6, 60, said(model.Want, 100), "what"},
		{"still watching, a day too soon", 5, 6, 200, said(model.Still, 59), ""},
		{"still watching, two months and nothing since", 5, 6, 200, said(model.Still, 60), "what"},
		{"still watching, and watched since", 5, 6, 30, said(model.Still, 70), ""},
		{"still watching, then finished", 16, 16, 14, said(model.Still, 20), "how"},
		{"still watching, nothing since, now nearly all", 15, 16, 80, said(model.Still, 20), ""},
		{"only a note", 15, 16, 14, &model.Entry{Note: "slow", At: ago(1)}, "how"},
	} {
		w := model.Watched{Seen: c.seen, Total: c.total, Last: ago(c.days)}
		if got := watch.Ask(w, c.entry, now); got != c.want {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
}

func TestAskAboutAMovieTheNextDay(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Prague")
	if err != nil {
		t.Fatal(err)
	}
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, zone).UTC() }
	seen := model.Watched{Total: 1, Seen: 1, Last: at(27, 23, 0)}
	said := func(a model.Answer) *model.Entry { return &model.Entry{Answer: a, At: at(1, 12, 0)} }
	for _, c := range []struct {
		name  string
		w     model.Watched
		entry *model.Entry
		now   time.Time
		want  string
	}{
		{"the same evening", seen, nil, at(27, 23, 30), ""},
		{"half past midnight", seen, nil, at(28, 0, 30), "how"}, // in London it is still the same day
		{"watched just after midnight, the same night", model.Watched{Total: 1, Seen: 1, Last: at(28, 0, 10)}, nil, at(28, 2, 0), ""},
		{"a year later", seen, nil, at(27, 23, 0).AddDate(1, 0, 0), "how"},
		{"rated", seen, said(model.Liked), at(28, 12, 0), ""},
		{"not for me", seen, said(model.NotForMe), at(28, 12, 0), ""},
		{"on the list and seen since", seen, said(model.Want), at(28, 12, 0), "how"},
		{"only a note", seen, said(""), at(28, 12, 0), "how"},
		{"marked as watched, without a date", model.Watched{Total: 1, Seen: 1}, nil, at(27, 12, 0), "how"},
		{"not watched", model.Watched{Total: 1}, nil, at(28, 12, 0), ""},
	} {
		if got := watch.AskMovie(c.w, c.entry, c.now, zone); got != c.want {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
	if got := watch.AskMovie(seen, nil, at(28, 0, 30), nil); got != "" {
		t.Errorf("without a zone it is UTC, and there still the 27th: %q", got)
	}
}

func TestBinge(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Prague")
	if err != nil {
		t.Fatal(err)
	}
	// at gives n episodes of the given length, the first finished on that day and hour, one every gap.
	at := func(day, hour, n, minutes int, gap time.Duration) (out []watch.Episode) {
		for i := range n {
			out = append(out, watch.Episode{Season: 1, Minutes: minutes, At: time.Date(2026, 12, day, hour, 0, 0, 0, zone).Add(time.Duration(i) * gap).UTC()})
		}
		return
	}
	join := func(parts ...[]watch.Episode) (out []watch.Episode) {
		for _, p := range parts {
			out = append(out, p...)
		}
		return
	}
	hour := time.Hour
	for _, c := range []struct {
		name string
		seen []watch.Episode
		want bool
	}{
		{"three on Monday and three on Tuesday", join(at(21, 19, 3, 50, hour), at(22, 19, 3, 50, hour)), true},
		{"newest first", join(at(22, 19, 3, 50, hour), at(21, 19, 3, 50, hour)), true},
		{"six on one day", at(21, 12, 6, 50, hour), false},
		{"three on one day, two on the next", join(at(21, 19, 3, 50, hour), at(22, 19, 2, 50, hour)), false},
		{"past midnight is the same day", join(at(21, 22, 3, 50, 2*hour), at(23, 19, 3, 50, hour)), true},
		{"five in the morning is a new day", join(at(21, 3, 3, 50, hour), at(23, 19, 3, 50, hour)), false},
		{"marked by hand on two days", join(at(21, 19, 8, 50, 5*time.Second), at(22, 19, 8, 50, 5*time.Second)), false},
		{"a little faster than played", join(at(21, 19, 3, 50, 29*time.Minute), at(22, 19, 3, 50, hour)), false},
		{"skipping the titles", join(at(21, 19, 3, 50, 30*time.Minute), at(22, 19, 3, 50, hour)), true},
		{"length unknown", join(at(21, 19, 3, 0, 10*time.Minute), at(22, 19, 3, 0, 10*time.Minute)), true},
		{"length unknown, marked by hand", join(at(21, 19, 3, 0, 9*time.Minute), at(22, 19, 3, 0, 9*time.Minute)), false},
		{"no dates", make([]watch.Episode, 6), false},
	} {
		if got := watch.Sum(20, c.seen, zone).Binged; got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestSum(t *testing.T) {
	first, last := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC), time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	seen := []watch.Episode{{Season: 1, At: last}, {Season: 1, At: first}, {Season: 2}}
	if got, want := watch.Sum(16, seen, nil), (model.Watched{Total: 16, Seen: 3, Last: last, Played: last}); got != want {
		t.Errorf("%+v", got)
	}
	if !seen[0].At.Equal(last) {
		t.Error("the caller's list was changed")
	}
	if got := watch.Sum(16, nil, time.UTC); got != (model.Watched{Total: 16}) {
		t.Errorf("nothing seen: %+v", got)
	}
}

// Someone tells Plex about a show they saw long ago. That is not what they watched lately.
func TestPlayedLeavesOutWhatWasTickedOff(t *testing.T) {
	monday, today := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	at := func(from time.Time, n int, gap time.Duration) (out []watch.Episode) {
		for i := range n {
			out = append(out, watch.Episode{Season: 1, Minutes: 50, At: from.Add(time.Duration(i) * gap)})
		}
		return out
	}
	for _, c := range []struct {
		name string
		seen []watch.Episode
		want time.Time
	}{
		{"all ticked off at once", at(today, 40, time.Second), time.Time{}},
		{"two watched, then the rest ticked off", append(at(monday, 2, time.Hour), at(today, 8, 0)...), monday.Add(time.Hour)},
		{"one after the other", at(monday, 3, time.Hour), monday.Add(2 * time.Hour)},
		{"a single one", at(today, 1, 0), today},
		{"no dates", make([]watch.Episode, 3), time.Time{}},
	} {
		w := watch.Sum(40, c.seen, time.UTC)
		if !w.Played.Equal(c.want) {
			t.Errorf("%s: %v, not %v", c.name, w.Played, c.want)
		}
	}
}
