package pages

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"taste/internal/lang"
	"taste/internal/model"
)

// The page knows which languages there are and what everyone chose, so it needs only one file more once it is known who is looking.
func TestThePageKnowsTheChoice(t *testing.T) {
	b := setup(t)
	chosen := func() string {
		m := regexp.MustCompile(`taste\.languages=(\[.*?\]);taste\.people=`).FindStringSubmatch(string(b.Serve(t.Context(), "index.html").Body))
		if m == nil {
			t.Fatal("the page doesn't say which languages there are")
		}
		var l [][2]string
		if err := json.Unmarshal([]byte(m[1]), &l); err != nil || len(l) != len(lang.There()) || l[0] != [2]string{"en", "English"} {
			t.Fatal(m[1], err)
		}
		return b.open().LanguageOf["owner"]
	}
	if got := chosen(); got != "" {
		t.Fatalf("nothing was chosen, but %q", got)
	}
	if a := b.do(`{"do":"language","language":"en"}`); !a.OK || chosen() != "en" {
		t.Fatal("the choice isn't in the page")
	}
	b.start() // it is still there after a restart
	if chosen() != "en" {
		t.Fatal("the choice was forgotten")
	}
	for _, bad := range []string{"xx", "EN", `en\";alert(1);\"`, "en-xa", "../en"} {
		if a := b.do(`{"do":"language","language":"` + bad + `"}`); a.OK || chosen() != "en" {
			t.Errorf("%q was taken", bad)
		}
	}
	if a := b.do(`{"do":"language","language":""}`); !a.OK || chosen() != "" {
		t.Fatal("no way back to automatic")
	}
}

// Another language is one small file. It holds only what that language has.
func TestTheFileOfALanguage(t *testing.T) {
	b := setup(t)
	for _, l := range lang.There() {
		if l.Code == "en" { // is in the page
			continue
		}
		f := b.Serve(t.Context(), "words-"+l.Code+".js")
		m := regexp.MustCompile(`\Ataste\.speak\("` + l.Code + `",(\{.*\}),(true|false)\);\z`).FindStringSubmatch(string(f.Body))
		if f.Status != 200 || f.Type != "text/javascript; charset=utf-8" || m == nil {
			t.Fatalf("%s: %d %.80s", l.Code, f.Status, f.Body)
		}
		var got map[string]string
		if err := json.Unmarshal([]byte(m[1]), &got); err != nil || len(got) != len(lang.Words(l.Code)) || (m[2] == "true") != l.RTL {
			t.Errorf("%s: %d texts, right to left %s, %v", l.Code, len(got), m[2], err)
		}
	}
	for _, name := range []string{"words-.js", "words-xx.js", "words-en.json", "words-en-xa.js", "words-../en.js", "words-pl", "languages.json", "notes.json"} {
		if f := b.Serve(t.Context(), name); f.Status != 404 {
			t.Errorf("%s: %d", name, f.Status)
		}
	}
}

// The page opens whatever is wrong with the profile, in the browser's language then.
func TestThePageOpensWithoutAProfile(t *testing.T) {
	b := setup(t)
	b.Store = noStore{b.Store}
	if f := b.Serve(t.Context(), "index.html"); f.Status != 200 || !strings.Contains(string(f.Body), `taste.languageOf={};`) {
		t.Fatal(f.Status)
	}
}

type noStore struct{ Store }

func (noStore) Read(string) (model.Profile, error) { return model.New(), errOther }

// inPolish gives shows Polish names. Show 22 has no other description, show 23 nothing at all.
func (b *bench) inPolish() {
	b.shows.polish = map[string]model.Words{}
	for id := range b.shows.full {
		b.shows.polish[id] = model.Words{Name: "Serial " + id, Overview: "Opis " + id}
	}
	b.shows.polish["22"], b.shows.polish["23"] = model.Words{Name: "Serial 22"}, model.Words{}
}

const polishHello = `{"do":"state","zone":"UTC","open":true,"lang":"pl"}`

// The page gets names in its language, and the picks are made from the English ones.
func TestNamesInThePagesLanguage(t *testing.T) {
	if !lang.Has("pl") {
		t.Skip("no Polish")
	}
	b := setup(t)
	b.inPolish()
	b.loved("1", "2")
	b.Pages.pick = func(p model.Profile, side string, known map[string]model.Show, candidates []model.Show) ([]model.Card, []model.Row) {
		for _, s := range slices.Concat(slices.Collect(maps.Values(known)), candidates) {
			if s.Name != "" && !strings.HasPrefix(s.Name, "Show ") {
				t.Errorf("the picks are made from %q", s.Name)
			}
		}
		return simplePick(p, side, known, candidates)
	}
	b.work()
	var a answered
	b.until("a day, with every name", func(answered) bool {
		a = b.ok(polishHello)
		return len(a.State.Day.Cards) > 0 && !a.State.Later
	})
	s := a.State.Shows
	if s["1"].Name != "Serial 1" || s["21"].Name != "Serial 21" || s["21"].Overview != "Opis 21" {
		t.Errorf("%+v %+v", s["1"], s["21"])
	}
	if s["22"].Name != "Serial 22" || s["22"].Overview != b.shows.full["22"].Overview || s["23"].Name != "Show 23" {
		t.Errorf("what isn't there is English: %+v %+v", s["22"], s["23"])
	}
	if a := b.ok(`{"do":"answer","id":"21","answer":"want"}`); a.State.Shows["21"].Name != "Serial 21" {
		t.Error("an answer to a click is in English again")
	}
	b.start()
	if a := b.ok(`{"do":"state"}`); a.State.Shows["1"].Name != "Serial 1" {
		t.Error("after a restart the page that is open turns English")
	}
	if a := b.ok(`{"do":"state","zone":"UTC","open":true,"lang":"en"}`); a.State.Shows["1"].Name != "Show 01" || a.State.Later {
		t.Errorf("a page in English: %+v", a.State.Shows["1"])
	}
	for _, bad := range []string{"xx", "../en", ""} {
		if a := b.ok(`{"do":"state","lang":"` + bad + `"}`); a.State.Shows["1"].Name != "Show 01" || b.profile().Speaks != "en" {
			t.Errorf("%q was taken for a language", bad)
		}
	}
}

// A page that opens waits a moment for the names that are looked at first, and not for longer than for anything else.
func TestTheFirstNamesAreThereAtOnce(t *testing.T) {
	b := setup(t)
	b.inPolish()
	b.loved("1", "2")
	b.shows.keep(b.shows.full["40"])
	b.day("2026-12-27", "21", "22", "40")
	b.edit(func(p *model.Profile) { p.Shows.Day.Cards[1].Because, p.Shows.Day.Cur = []string{"1"}, 1 })
	a := b.ok(polishHello) // nothing works in the background here
	if s := a.State.Shows; s["22"].Name != "Serial 22" || s["1"].Name != "Serial 1" || s["40"].Name != "Serial 40" {
		t.Errorf("%+v", s)
	}
	if l := b.shows.now; len(l) < 5 || l[0] != "22" || l[1] != "1" {
		t.Errorf("the card that is up comes first: %v", l)
	}
	if n := len(b.shows.now); b.ok(`{"do":"state"}`).State.Later || len(b.shows.now) != n {
		t.Error("asked again, or by a page that was open already")
	}
	b = setup(t)
	b.inPolish()
	b.loved("1")
	b.day("2026-12-27", "21")
	b.patience, b.shows.block = 50*time.Millisecond, make(chan struct{})
	defer close(b.shows.block)
	begin := time.Now()
	if a := b.ok(polishHello); a.State.Shows["1"].Name != "Show 01" || !a.State.Later || time.Since(begin) > time.Second {
		t.Errorf("%q, more to come: %v, after %s", a.State.Shows["1"].Name, a.State.Later, time.Since(begin))
	}
}

// A page in English asks for nothing.
func TestEnglishAsksForNoNames(t *testing.T) {
	b := setup(t)
	b.loved("1", "2")
	b.work()
	b.until("a day", func(a answered) bool { return len(a.State.Day.Cards) > 0 && !a.State.Later })
	time.Sleep(30 * time.Millisecond)
	if len(b.shows.spoken)+len(b.shows.now) > 0 {
		t.Errorf("%v %v", b.shows.spoken, b.shows.now)
	}
}

// Only what is on the page is asked for, not the hundreds of shows the picks are made from.
func TestOnlyWhatIsOnThePage(t *testing.T) {
	b := setup(t)
	b.inPolish()
	b.shows.explore = []string{"55", "56", "57"}
	b.loved("1")
	b.work()
	b.until("a day, with every name", func(answered) bool {
		a := b.ok(polishHello)
		return len(a.State.Day.Cards) > 0 && !a.State.Later
	})
	a := b.ok(`{"do":"state"}`)
	b.shows.mu.Lock()
	defer b.shows.mu.Unlock()
	for id := range b.shows.spoken {
		if _, there := a.State.Shows[id]; !there {
			t.Errorf("asked for show %s, which isn't on the page", id)
		}
	}
}

// Whatever is refused, the program names a text for it and never makes a sentence.
func TestARefusalIsAKey(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.Pages.Plex = nil
	b.do(`{"do":"answer","id":"1","answer":"liked"}`)
	for _, bad := range []string{`{"do":"nonsense"}`, `{"do":"answer","id":"x","answer":"loved"}`, `{"do":"undo","id":"21"}`, `{"do":"plex-start"}`, `{"do":"language","language":"xx"}`} {
		if a := b.do(bad); a.OK || lang.All()[a.Say] == "" {
			t.Errorf("%s: %q", bad, a.Say)
		}
	}
}

// A text the page asks for by name is there, or a group of them, such as request.done. Names that are put together, such as 'mine.' + k, can't be seen here.
func TestThePageAsksForTextsThatExist(t *testing.T) {
	texts, groups, n := lang.All(), map[string]bool{}, 0
	for k := range texts {
		group, _, _ := strings.Cut(k, ".")
		groups[group] = true
	}
	files, _ := filepath.Glob("web/*.js")
	for _, name := range files {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`'([a-z]+)(\.[a-z0-9_.]*[a-z0-9_])'`).FindAllStringSubmatch(string(raw), -1) {
			if !groups[m[1]] {
				continue
			}
			k := m[1] + m[2]
			if n++; texts[k] == "" && !slices.ContainsFunc(slices.Collect(maps.Keys(texts)), func(x string) bool { return strings.HasPrefix(x, k+".") }) {
				t.Errorf("%s asks for %s", name, k)
			}
		}
	}
	if n < 100 {
		t.Errorf("found only %d", n)
	}
}
