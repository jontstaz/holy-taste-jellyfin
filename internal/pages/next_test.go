package pages

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/store"
)

// listing gives the owner a list of the shows with these numbers, added one day after the other, and all details. Show 1 is
// loved: 21 and 22 are similar to it. Show 2 was watched yesterday: 22 and 23 are similar to that one.
func (b *bench) listing(ids ...string) {
	b.patience = time.Millisecond // nobody makes a day here, unless a test says so
	for id, s := range b.shows.full {
		b.shows.kept[id] = s
	}
	b.edit(func(p *model.Profile) {
		p.Zone, p.Shows.Met = "UTC", true
		p.Entries["1"] = model.Entry{Answer: model.Loved, At: noon, From: "page"}
		p.Watched["2"] = model.Watched{Total: 4, Seen: 4, Last: noon.AddDate(0, 0, -1), Played: noon.AddDate(0, 0, -1)}
		for i, id := range ids {
			p.Entries[id] = model.Entry{Answer: model.Want, At: noon.AddDate(0, 0, i-len(ids)), From: "page"}
		}
	})
}

func next(a answered) (out []string) {
	for _, c := range a.State.Next {
		out = append(out, c.Kind+" "+c.TMDB)
	}
	return out
}

func (b *bench) expect(what string, a answered, want ...string) {
	b.t.Helper()
	if got := next(a); !slices.Equal(got, want) {
		b.t.Errorf("%s: %v, not %v", what, got, want)
	}
}

const onTheList = `{"do":"place","place":{"tab":"want"}}`

func TestWhatToWatchNextStaysForTheDay(t *testing.T) {
	b := setup(t)
	b.listing("41", "42", "43", "21", "23")
	b.expect("five are easy to choose from", b.ok(hello))
	a := b.ok(`{"do":"answer","id":"44","answer":"want"}`)
	b.expect("the sixth", a, "best 21", "same 23")
	if c := a.State.Next; !slices.Equal(c[0].Because, []string{"1"}) || c[0].Why != "loved" || !slices.Equal(c[1].Because, []string{"2"}) || c[1].Since != "2026-12-26T12:00:00Z" {
		t.Errorf("%+v", c)
	}
	if want := []string{"21", "23", "44", "43", "42", "41"}; !slices.Equal(a.State.Want, want) {
		t.Errorf("the list is %v, not %v", a.State.Want, want)
	}
	b.expect("a better match comes along", b.ok(`{"do":"answer","id":"22","answer":"want"}`), "best 21", "same 23")
	b.pass(12*time.Hour + time.Minute)
	b.expect("past midnight, on an open page", b.ok(look), "best 21", "same 23")
	b.ok(`{"do":"place","again":true,"place":{"tab":"want"}}`)
	b.expect("the page opened itself anew", b.ok(hello), "best 21", "same 23")
	b.pass(2 * time.Minute)
	b.edit(func(p *model.Profile) { delete(p.Entries, "21") })
	b.expect("a visit", b.ok(hello), "best 22", "same 23")
}

func TestWhatLeavesTheListMakesRoom(t *testing.T) {
	b := setup(t)
	b.listing("41", "42", "43", "44", "21", "22", "23")
	b.expect("a visit", b.ok(hello), "best 22", "same 23")
	b.expect("the best is taken off", b.ok(`{"do":"clear","id":"22"}`), "best 21", "same 23")
	b.expect("and put back", b.ok(`{"do":"undo","id":"22"}`), "best 22", "same 23")
	b.expect("requested today", b.ok(`{"do":"requested","id":"22","what":"all"}`), "best 22", "same 23")
	b.pass(24 * time.Hour)
	b.expect("the next day", b.ok(hello), "best 21", "same 23")
	b.edit(func(p *model.Profile) { p.Watched["23"] = model.Watched{Total: 10, Seen: 9} })
	b.expect("watched", b.ok(look), "best 21")
	b.shows.owned = map[string]bool{"22": true}
	b.work()
	b.until("the library", func(a answered) bool { return a.State.Shows["22"].Library })
	b.pass(24 * time.Hour)
	a := b.ok(hello)
	b.expect("what was requested is there", a, "best 22")
	if a.State.Want[0] != "22" {
		t.Errorf("what is there isn't the first of %v", a.State.Want)
	}
}

func TestTheListOnScreenCounts(t *testing.T) {
	b := setup(t)
	b.listing("41", "42", "43", "44", "21", "22")
	for day := range 9 {
		a := b.ok(hello)
		if best := next(a)[0]; (best == "best 22") != (day < 8) {
			t.Fatalf("day %d: %s", day, best)
		}
		if day > 0 { // on the first one nobody opens the list
			b.ok(onTheList)
		}
		b.pass(24 * time.Hour)
	}
	if n := len(b.profile().Rests); n != 0 {
		t.Errorf("%d rests among those of the picks", n)
	}
	b.pass(13 * 24 * time.Hour)
	b.expect("two weeks later", b.ok(hello), "best 22")
}

func TestEachSideHasItsOwnToWatchNext(t *testing.T) {
	b := setup(t)
	b.listing("41", "42", "43", "44", "21", "22")
	b.edit(func(p *model.Profile) {
		for i := range 6 {
			p.Entries[fmt.Sprintf("m%d", 41+i)] = model.Entry{Answer: model.Want, At: noon.AddDate(0, 0, -40-i), From: "page"}
		}
	})
	b.expect("movies", b.ok(as("owner", "movie", hello)), "waiting m46")
	b.expect("shows", b.ok(hello), "best 22")
}

// Right after an update nobody knows what was watched lately. Plex says so within a minute, and the page looks again.
func TestThePageLooksAgainWhilePlexIsRead(t *testing.T) {
	b := setup(t)
	b.listing("41", "42", "43", "44", "21")
	b.edit(func(p *model.Profile) { p.Plex.Token = "account" })
	if a := b.ok(hello); a.State.Later {
		t.Error("a short list needs no look")
	}
	b.expect("nothing else is known", b.ok(`{"do":"answer","id":"23","answer":"want"}`), "best 21", "same 23")
	if a := b.ok(look); !a.State.Later {
		t.Error("Plex may say more")
	}
	b.Pages.mu.Lock()
	b.Pages.at(store.Owner).plexWanted, b.Pages.at(store.Owner).plexTried = false, noon
	b.Pages.mu.Unlock()
	if a := b.ok(look); a.State.Later {
		t.Error("nothing is on its way any more")
	}
}

// Back from a title's page finds the whole list as it was. The next day begins with what to watch next again.
func TestTheWholeListClosesOverNight(t *testing.T) {
	b := setup(t)
	b.listing("41", "42", "43", "44", "21", "22")
	b.ok(hello)
	b.ok(`{"do":"place","place":{"tab":"want","filter":"whole","scroll":900}}`)
	b.pass(time.Hour)
	if p := b.ok(hello).State.Place; p.Filter != "whole" || p.Scroll != 900 {
		t.Errorf("an hour later: %+v", p)
	}
	b.pass(24 * time.Hour)
	if p := b.ok(hello).State.Place; p.Filter != "" || p.Scroll != 0 || p.Tab != "want" {
		t.Errorf("a day later: %+v", p)
	}
}
