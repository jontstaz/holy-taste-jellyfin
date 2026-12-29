package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/store"
)

// browser stands in for one page: it keeps the state it got last, and puts a part into it as core.js does.
type browser struct {
	*bench
	at             seat
	have           int64
	state          map[string]json.RawMessage // all but shows and answers
	shows, answers map[string]json.RawMessage
}

// send sends an action and takes the state that comes. It says which shows and answers were in it, and whether that was only a part.
func (w *browser) send(op, action string) (shows, answers []string, part bool) {
	w.t.Helper()
	f := w.Serve(w.t.Context(), raw(op, as(w.at.who, w.at.side, fmt.Sprintf(`{"have":%d,%s`, w.have, action[1:]))))
	return w.take(op, f.Body)
}

func (w *browser) take(op string, body []byte) (shows, answers []string, part bool) {
	w.t.Helper()
	body = bytes.TrimSuffix(bytes.TrimPrefix(body, []byte(`taste.reply("`+op+`",`)), []byte(");"))
	var a struct {
		Nr    int64
		State map[string]json.RawMessage
	}
	if err := json.Unmarshal(body, &a); err != nil || a.State == nil {
		w.t.Fatalf("no state (%v): %.300s", err, body)
	}
	into := func(key string, v any) {
		if err := json.Unmarshal(a.State[key], v); err != nil {
			w.t.Fatalf("%s: %v", key, err)
		}
		delete(a.State, key)
	}
	var newShows, newAnswers map[string]json.RawMessage
	into("shows", &newShows)
	into("answers", &newAnswers)
	if a.State["part"] != nil {
		into("part", &part)
	}
	if !part {
		w.shows, w.answers = map[string]json.RawMessage{}, map[string]json.RawMessage{}
	}
	w.state, w.have = a.State, a.Nr
	for _, m := range []struct{ all, some map[string]json.RawMessage }{{w.shows, newShows}, {w.answers, newAnswers}} {
		maps.Copy(m.all, m.some)
		maps.DeleteFunc(m.all, func(_ string, v json.RawMessage) bool { return string(v) == "null" })
	}
	return keysOf(newShows), keysOf(newAnswers), part
}

func (b *bench) browser(who, side string) *browser {
	b.t.Helper()
	w := &browser{bench: b, at: seat{who, side}}
	if _, _, part := w.send("first-"+who+side, hello); part {
		b.t.Fatal("a page that has nothing got a part")
	}
	return w
}

// same checks that the page has what a page gets that asks for everything now.
func (w *browser) same(after string) {
	w.t.Helper()
	whole := &browser{bench: w.bench, at: w.at}
	if _, _, part := whole.send(fmt.Sprint("whole-", w.n.Add(1)), look); part {
		w.t.Fatal("asked for a whole state, got a part")
	}
	equal := func(what string, a, b map[string]json.RawMessage) {
		for _, k := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(keysOf(a), keysOf(b))))) {
			if !bytes.Equal(a[k], b[k]) {
				w.t.Fatalf("after %s the page has as %s %s %.200s, but it is %.200s", after, what, k, a[k], b[k])
			}
		}
	}
	delete(w.state, "turn") // each state has a number of its own
	delete(whole.state, "turn")
	equal("state", w.state, whole.state)
	equal("show", w.shows, whole.shows)
	equal("answer", w.answers, whole.answers)
}

// thousand gives the owner 1,000 watched movies, half of them rated.
func thousand(t *testing.T) *bench {
	b := setup(t)
	b.edit(func(p *model.Profile) {
		p.Movies.Day = model.Day{Date: "2026-12-27", Skipped: map[string]bool{}}
		for i := 1001; i <= 2000; i++ {
			id := model.ID("movie", itoa(i))
			b.shows.full[id] = model.Show{TMDB: id, Kind: "movie", Name: "Movie " + itoa(i), Overview: "About something.", Similar: []string{}}
			b.shows.keep(b.shows.full[id])
			if p.Watched[id] = (model.Watched{Total: 1, Seen: 1, Last: noon}); i%2 == 0 {
				p.Entries[id] = model.Entry{Answer: model.Liked, At: noon, From: "page"}
			}
		}
	})
	return b
}

func TestAPartIsWhatChanged(t *testing.T) {
	b := thousand(t)
	w := b.browser(store.Owner, "movie")
	if len(w.shows) != 1000 {
		t.Fatalf("%d movies", len(w.shows))
	}
	for i, c := range []struct{ what, action, shows, answers string }{
		{"nothing", look, "[]", "[]"},
		{"a watched movie rated", `{"do":"answer","id":"m1001","answer":"loved"}`, "[]", "[m1001]"},
		{"a note", `{"do":"note","id":"m1001","text":"a spy"}`, "[]", "[m1001]"},
		{"a rating taken back", `{"do":"clear","id":"m1002"}`, "[]", "[m1002]"},
		{"a movie that wasn't there", `{"do":"answer","id":"m2001","answer":"want"}`, "[m2001]", "[m2001]"},
	} {
		if c.what == "a movie that wasn't there" {
			b.shows.keep(model.Show{TMDB: "m2001", Kind: "movie", Name: "Another", Similar: []string{}})
		}
		shows, answers, part := w.send(fmt.Sprint("part-", i), c.action)
		if !part || fmt.Sprint(shows) != c.shows || fmt.Sprint(answers) != c.answers {
			t.Errorf("%s: part %v, shows %v, answers %v", c.what, part, shows, answers)
		}
		w.same(c.what)
	}
	if _, there := w.answers["m1002"]; there || len(w.answers) != 501 {
		t.Errorf("%d answers, the one taken back among them: %v", len(w.answers), there)
	}
}

func TestAPartAndTheRestMakeAWhole(t *testing.T) {
	b := films(t)
	w := b.browser(store.Owner, "show")
	r := rand.New(rand.NewPCG(1, 2))
	parts, kept := 0, []string{}
	for i := range 200 {
		id := model.ID(w.at.side, itoa(1+r.IntN(60)))
		if _, there := w.shows[id]; !there {
			if i%2 == 0 && len(w.shows) > 0 { // more often one the page shows
				id = keysOf(w.shows)[r.IntN(len(w.shows))]
			} else {
				b.shows.keep(b.shows.full[id])
			}
		}
		action := []string{
			`{"do":"answer","id":"` + id + `","answer":"` + []string{"loved", "liked", "disliked", "not_for_me", "want"}[r.IntN(5)] + `"}`,
			`{"do":"clear","id":"` + id + `"}`,
			`{"do":"note","id":"` + id + `","text":"` + []string{"", "a spy", "too slow"}[r.IntN(3)] + `"}`,
			`{"do":"skip","id":"` + model.ID(w.at.side, itoa(21+r.IntN(3))) + `"}`,
			`{"do":"undo"}`,
			`{"do":"go","n":` + itoa(r.IntN(3)) + `}`,
			`{"do":"requested","id":"` + id + `","what":"all"}`,
			`{"do":"search","words":"0` + itoa(r.IntN(10)) + `"}`,
			`{"do":"place","place":{"tab":"mine","open":"` + id + `"}}`,
			look,
		}[r.IntN(10)]
		switch r.IntN(12) { // what goes on behind the page's back
		case 0: // new details, and a rating on IMDb
			s := b.shows.full[id]
			s.Overview, s.IMDb = "Told anew "+itoa(i), "tt"+itoa(i)
			b.shows.keep(s)
			b.rates.known[s.IMDb] = 7.5
		case 1: // the library changes
			b.mu.Lock()
			owned := maps.Clone(b.owned)
			b.mu.Unlock()
			if owned == nil {
				owned = map[string]bool{}
			}
			owned[id] = !owned[id]
			b.Pages.mu.Lock()
			b.Pages.owned = owned
			b.Pages.mu.Unlock()
		case 2: // the person watched something
			b.edit(func(p *model.Profile) { p.Watched[id] = model.Watched{Total: 9, Seen: 1 + r.IntN(9), Last: noon} })
		case 3: // something is gone
			b.edit(func(p *model.Profile) { delete(p.Watched, id); delete(p.Entries, id) })
		case 4:
			w.at.side = model.Sides[r.IntN(2)]
		}
		op := fmt.Sprint("random-", i)
		if r.IntN(10) == 0 { // the answer gets lost, and the page asks again with the same file
			b.Serve(t.Context(), raw(op, as(w.at.who, w.at.side, fmt.Sprintf(`{"have":%d,%s`, w.have, action[1:]))))
		}
		_, _, part := w.send(op, action)
		if part {
			parts++
		}
		kept = append(kept, fmt.Sprintf("%s part %v", action, part))
		w.same(fmt.Sprint(kept[max(0, len(kept)-3):]))
	}
	if parts < 120 {
		t.Errorf("only %d of 200 were parts", parts)
	}
}

func TestALostAnswerGivesAWholeState(t *testing.T) {
	b := films(t)
	w := b.browser(store.Owner, "show")
	had := w.have
	b.ok(`{"do":"answer","id":"22","answer":"loved"}`) // another page of the same person
	lost := raw("lost", as(store.Owner, "show", fmt.Sprintf(`{"have":%d,"do":"answer","id":"21","answer":"loved"}`, had)))
	b.Serve(t.Context(), lost)
	if _, _, part := w.take("lost", b.Serve(t.Context(), lost).Body); part {
		t.Error("the same action a second time gave a part of a state that never arrived")
	}
	w.same("a lost answer")

	// The page still has the state from before, whatever number it was given meanwhile.
	w.have = had
	if _, _, part := w.send("older", look); part {
		t.Error("a state older than the last one sent was taken for that one")
	}
	b.start()
	if _, _, part := w.send("restarted", look); part {
		t.Error("the program started anew and can't know what the page has")
	}
	if _, _, part := w.send("again", look); !part {
		t.Error("after a whole state the parts didn't come back")
	}
	for i := range 20 { // as many other pages
		b.browser(store.Person(int64(i+1)), "show")
	}
	if _, _, part := w.send("forgotten", look); part {
		t.Error("more than the last 20 are remembered")
	}
}

func TestSwitchingSidesGivesAWholeState(t *testing.T) {
	b := films(t)
	w := b.browser(store.Owner, "show")
	w.at.side = "movie"
	if _, _, part := w.send("switched", hello); part {
		t.Error("the other side came as a part of this one")
	}
	w.same("switching")
	w.at.who = "p2" // the same number from somebody else
	if _, _, part := w.send("somebody-else", look); part {
		t.Error("somebody else's state came as a part of this one")
	}
	w.same("a change of person")
}

// Two answers can be on their way at once, and arrive in another order than they were made. The number of a state says which
// is newer: whatever happened before one was numbered is in it, also when the profile was read earlier.
func TestAStateWithAHigherNumberIsNewer(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.day("2026-12-27", "21", "22", "23")
	b.details("21", "22", "23") // so that no page waits for names
	old := b.profile()
	first := b.ok(look)
	skipped := b.ok(`{"do":"skip","id":"21"}`)
	late := b.state(old, ownersShows, false) // it read the profile before the click, and gets its number after it
	if first.State.Turn >= skipped.State.Turn || skipped.State.Turn >= late.Turn {
		t.Errorf("numbers %d, %d, %d", first.State.Turn, skipped.State.Turn, late.Turn)
	}
	if late.Day.Cur != 1 || !slices.Equal(late.Day.Skipped, []string{"21"}) {
		t.Errorf("the newest number has an older day: card %d, skipped %v", late.Day.Cur, late.Day.Skipped)
	}
	b.pass(time.Second)
	b.start()
	if again := b.ok(look); again.State.Turn <= late.Turn {
		t.Errorf("after a restart %d comes after %d", again.State.Turn, late.Turn)
	}
}
