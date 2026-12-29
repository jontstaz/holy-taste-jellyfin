package store_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"taste/internal/model"
	"taste/internal/store"
)

func open(t *testing.T, dir string) *store.Store {
	t.Helper()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func read(t *testing.T, s *store.Store) model.Profile {
	t.Helper()
	p, err := s.Read(store.Owner)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func answer(id string) func(*model.Profile) error {
	return func(p *model.Profile) error {
		p.Entries[id] = model.Entry{Answer: model.Loved}
		return nil
	}
}

func change(t *testing.T, s *store.Store, op string, f func(*model.Profile) error) model.Profile {
	t.Helper()
	p, err := s.Change(store.Owner, op, f)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func newest(dir string) string { return filepath.Join(dir, "profiles", "owner.json") }

// cut leaves half of the file, as a power loss can.
func cut(t *testing.T, file string) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw[:len(raw)/2], 0o600); err != nil {
		t.Fatal(err)
	}
}

// has checks that exactly these shows are answered.
func has(t *testing.T, p model.Profile, ids ...string) {
	t.Helper()
	if len(p.Entries) != len(ids) {
		t.Errorf("%d answers, want %d", len(p.Entries), len(ids))
	}
	for _, id := range ids {
		if p.Entries[id].Answer != model.Loved {
			t.Errorf("the answer for %s is missing", id)
		}
	}
}

func TestSameOpRunsOnce(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "x", answer("1"))
	has(t, change(t, s, "x", answer("2")), "1")
	s = open(t, dir)
	has(t, change(t, s, "x", answer("3")), "1")
	change(t, s, "", answer("4"))
	has(t, change(t, s, "", answer("5")), "1", "4", "5")
}

func TestLast500OpsAreRemembered(t *testing.T) {
	s := open(t, t.TempDir())
	change(t, s, "", func(p *model.Profile) error {
		for i := range 500 {
			p.Done = append(p.Done, fmt.Sprint(i))
		}
		return nil
	})
	p := change(t, s, "new", answer("1"))
	if len(p.Done) != 500 || p.Done[0] != "1" || p.Done[499] != "new" {
		t.Fatalf("%d ops, from %s to %s", len(p.Done), p.Done[0], p.Done[len(p.Done)-1])
	}
}

func TestTwoTabsKeepBothAnswers(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	var all sync.WaitGroup
	var ids []string
	for i := range 50 {
		id := fmt.Sprint(i + 1)
		ids = append(ids, id)
		all.Go(func() {
			if _, err := s.Change(store.Owner, "op"+id, answer(id)); err != nil {
				t.Error(err)
			}
			if _, err := s.Read(store.Owner); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	has(t, read(t, open(t, dir)), ids...)
}

func TestCutOffFileFallsBack(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "a", answer("1"))
	change(t, s, "b", answer("2"))
	if read(t, s).Notice != "" {
		t.Fatal("recovered without any damage")
	}
	cut(t, newest(dir))
	s = open(t, dir)
	p := read(t, s)
	has(t, p, "1")
	if p.Notice != "app.recovered" {
		t.Errorf("notice %q", p.Notice)
	}

	// The lost action may come again, and a second cut must not reach the damaged file.
	has(t, change(t, s, "b", answer("2")), "1", "2")
	cut(t, newest(dir))
	has(t, read(t, open(t, dir)), "1")
}

func TestNoticeStaysAwayOnceCleared(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "", answer("1"))
	change(t, s, "", answer("2"))
	cut(t, newest(dir))
	s = open(t, dir)
	change(t, s, "", func(p *model.Profile) error { p.Notice = ""; return nil })
	if n := read(t, s).Notice; n != "" {
		t.Errorf("notice %q came back", n)
	}
	s = open(t, dir)
	if n := read(t, s).Notice; n != "" {
		t.Errorf("notice %q came back after reopening", n)
	}
}

func TestStopDuringFirstSave(t *testing.T) {
	dir := t.TempDir()
	change(t, open(t, dir), "", answer("1"))
	// As if stopped before the first file was in place.
	if err := os.Rename(newest(dir), newest(dir)+".tmp"); err != nil {
		t.Fatal(err)
	}
	cut(t, newest(dir)+".tmp")
	s := open(t, dir)
	p := read(t, s)
	has(t, p)
	if p.Notice != "" {
		t.Errorf("notice %q though nothing was ever saved", p.Notice)
	}
	change(t, s, "", answer("1"))
	has(t, read(t, open(t, dir)), "1")
}

func TestMissingFileFallsBack(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "", answer("1"))
	change(t, s, "", answer("2"))
	if err := os.Remove(newest(dir)); err != nil {
		t.Fatal(err)
	}
	p := read(t, open(t, dir))
	has(t, p, "1")
	if p.Notice != "app.recovered" {
		t.Errorf("notice %q", p.Notice)
	}
}

// files gives everything in the profiles folder, by name.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	list, err := os.ReadDir(filepath.Dir(newest(dir)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range list {
		raw, _ := os.ReadFile(filepath.Join(filepath.Dir(newest(dir)), f.Name()))
		all[f.Name()] = string(raw)
	}
	return all
}

var aside = regexp.MustCompile(`^owner\.damaged-\d+(\.json|\.json\.bak)$`)

func TestDamagedBeyondRepairStartsFresh(t *testing.T) {
	bak := func(dir string) string { return newest(dir) + ".bak" }
	for name, c := range map[string]struct {
		damage func(t *testing.T, dir string)
		kept   []string
	}{
		"both cut off":       {func(t *testing.T, dir string) { cut(t, newest(dir)); cut(t, bak(dir)) }, []string{".json", ".json.bak"}},
		"cut off, no copy":   {func(t *testing.T, dir string) { cut(t, newest(dir)); _ = os.Remove(bak(dir)) }, []string{".json"}},
		"gone, copy cut off": {func(t *testing.T, dir string) { _ = os.Remove(newest(dir)); cut(t, bak(dir)) }, []string{".json.bak"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			s := open(t, dir)
			change(t, s, "a", answer("1"))
			change(t, s, "b", answer("2"))
			c.damage(t, dir)
			before := files(t, dir)

			s = open(t, dir)
			p := read(t, s)
			has(t, p)
			if p.Notice != "app.lost" {
				t.Errorf("notice %q", p.Notice)
			}
			found := map[string]bool{}
			for file, text := range files(t, dir) {
				if file == "owner.json" {
					continue
				}
				m := aside.FindStringSubmatch(file)
				if m == nil {
					t.Errorf("%s was left behind", file)
					continue
				}
				found[m[1]] = true
				if text != before["owner"+m[1]] {
					t.Errorf("%s is not what was there", file)
				}
				if i, err := os.Stat(filepath.Join(filepath.Dir(newest(dir)), file)); err != nil || i.Mode().Perm() != 0o600 {
					t.Errorf("%s is not private", file)
				}
			}
			for _, end := range c.kept {
				if !found[end] {
					t.Errorf("the damaged %s was not kept", end)
				}
			}
			if len(found) != len(c.kept) {
				t.Errorf("kept %v, want %v", found, c.kept)
			}

			// Stopped before the page could say it: the next start still does, and moves nothing again.
			n := len(files(t, dir))
			s = open(t, dir)
			if got := read(t, s).Notice; got != "app.lost" {
				t.Errorf("notice %q after reopening", got)
			}
			change(t, s, "a", func(p *model.Profile) error { p.Notice = ""; return answer("3")(p) })
			s = open(t, dir)
			has(t, read(t, s), "3")
			if got := read(t, s).Notice; got != "" {
				t.Errorf("notice %q came back", got)
			}
			if got := len(files(t, dir)); got != n+1 { // the new copy before
				t.Errorf("%d files, want %d", got, n+1)
			}
		})
	}
}

// block makes the file unreadable without touching what is in it, also for root. The answer puts it back.
func block(t *testing.T, file string) func() {
	t.Helper()
	away := filepath.Join(t.TempDir(), "away")
	if err := errors.Join(os.Rename(file, away), os.Mkdir(file, 0o700)); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := errors.Join(os.Remove(file), os.Rename(away, file)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUnreadableFileIsAnErrorAndStays(t *testing.T) {
	for name, c := range map[string]struct {
		blocked string // the file that can't be read
		cut     string // the file that is damaged, if any
		want    []string
	}{
		"newest":                   {"", "none", []string{"1", "2"}},
		"newest, copy damaged":     {"", ".bak", []string{"1", "2"}},
		"copy, newest was cut off": {".bak", "", []string{"1"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			s := open(t, dir)
			change(t, s, "", answer("1"))
			change(t, s, "", answer("2"))
			if c.cut != "none" {
				cut(t, newest(dir)+c.cut)
			}
			unblock := block(t, newest(dir)+c.blocked)
			before := files(t, dir)
			s = open(t, dir)
			if _, err := s.Read(store.Owner); err == nil {
				t.Error("no error from Read")
			}
			if _, err := s.Change(store.Owner, "", answer("3")); err == nil {
				t.Error("no error from Change")
			}
			if after := files(t, dir); !reflect.DeepEqual(after, before) {
				t.Error("the files were touched")
			}
			unblock()
			has(t, read(t, s), c.want...)
		})
	}
}

func TestNoPermissionIsAnErrorAndStays(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may read everything")
	}
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "", answer("1"))
	change(t, s, "", answer("2"))
	if err := os.Chmod(newest(dir), 0); err != nil {
		t.Fatal(err)
	}
	s = open(t, dir)
	if _, err := s.Read(store.Owner); !errors.Is(err, os.ErrPermission) {
		t.Errorf("got %v", err)
	}
	if n := len(files(t, dir)); n != 2 {
		t.Errorf("%d files, want 2", n)
	}
	if err := os.Chmod(newest(dir), 0o600); err != nil {
		t.Fatal(err)
	}
	has(t, read(t, s), "1", "2")
}

// When the fresh start can't be saved, the damage must stay in place, or the next start would be empty without a word.
func TestFreshStartThatCannotBeSaved(t *testing.T) {
	dir := t.TempDir()
	change(t, open(t, dir), "", answer("1"))
	cut(t, newest(dir))
	before := files(t, dir)["owner.json"]
	if err := os.Mkdir(newest(dir)+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	if _, err := s.Read(store.Owner); err == nil {
		t.Error("no error though nothing could be saved")
	}
	if files(t, dir)["owner.json"] != before {
		t.Error("the damaged file is gone")
	}
	if err := os.Remove(newest(dir) + ".tmp"); err != nil {
		t.Fatal(err)
	}
	if n := read(t, s).Notice; n != "app.lost" {
		t.Errorf("notice %q", n)
	}
}

func signIn(p *model.Profile) error {
	p.Plex = model.Plex{ClientID: "client", Token: `SECRET-"1"`, ServerToken: "SECRET-2", ServerID: "home"}
	return nil
}

func signOut(p *model.Profile) error {
	p.Plex = model.Plex{ClientID: p.Plex.ClientID}
	return nil
}

// secrets lists the files that still hold a token.
func secrets(t *testing.T, dir string) (found []string) {
	t.Helper()
	for name, text := range files(t, dir) {
		if strings.Contains(text, "SECRET") {
			found = append(found, name)
		}
	}
	return found
}

func TestForgetLeavesNothingBehind(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "", answer("1"))
	change(t, s, "", signIn)
	change(t, s, "", answer("2"))
	if len(secrets(t, dir)) != 2 {
		t.Fatal("the test needs a token in both files")
	}
	p, err := s.Forget(store.Owner, "x", signOut)
	if err != nil {
		t.Fatal(err)
	}
	has(t, p, "1", "2")
	if p.Plex.Token != "" || p.Plex.ClientID != "client" {
		t.Error("Forget did not give the changed profile")
	}
	if l := secrets(t, dir); l != nil {
		t.Errorf("still in %v", l)
	}
	// Seen before, also by Change.
	for _, again := range []func(string, string, func(*model.Profile) error) (model.Profile, error){s.Forget, s.Change} {
		if p, err = again(store.Owner, "x", signIn); err != nil || p.Plex.Token != "" {
			t.Errorf("the same op ran twice (%v)", err)
		}
	}
	// Going back to the copy must not sign in again, and loses nothing else.
	cut(t, newest(dir))
	p = read(t, open(t, dir))
	has(t, p, "1", "2")
	if p.Plex.Token != "" || p.Notice != "app.recovered" {
		t.Errorf("signed in again, or no word about the copy (notice %q)", p.Notice)
	}
}

func TestForgetAfterARecovery(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "", signIn)
	change(t, s, "", answer("1"))
	raw, _ := os.ReadFile(newest(dir))
	if err := os.WriteFile(newest(dir), raw[:len(raw)-2], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := open(t, dir).Forget(store.Owner, "", signOut); err != nil {
		t.Fatal(err)
	}
	if l := secrets(t, dir); l != nil {
		t.Errorf("still in %v", l)
	}
}

func TestFailedForgetChangesNothing(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "", signIn)
	change(t, s, "", answer("1"))
	before, no := files(t, dir), errors.New("no")
	p, err := s.Forget(store.Owner, "x", func(p *model.Profile) error { _ = signOut(p); return no })
	if !errors.Is(err, no) || p.Plex.Token == "" || !reflect.DeepEqual(files(t, dir), before) {
		t.Errorf("f said no, but something changed (%v)", err)
	}
	// Stopped after the copy, before the newest file: it did not happen yet, and the same op may try again.
	if err := os.Mkdir(newest(dir)+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if p, err = s.Forget(store.Owner, "x", signOut); err == nil || p.Plex.Token == "" {
		t.Errorf("no error, or no longer signed in (%v)", err)
	}
	if files(t, dir)["owner.json"] != before["owner.json"] {
		t.Error("the newest file changed")
	}
	if err := os.Remove(newest(dir) + ".tmp"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Forget(store.Owner, "x", signOut); err != nil || secrets(t, dir) != nil {
		t.Errorf("%v, still in %v", err, secrets(t, dir))
	}
}

func TestDamagedFilesHoldNoTokens(t *testing.T) {
	inPlex := func(plex string) string {
		return `{"entries":[],"plex":{"client_id":"client",` + plex + `},"done":["x"]}`
	}
	for name, c := range map[string]struct{ text, want string }{
		"cut off after the tokens":   {`{"entries":{"1":{"answer":"loved"}},"plex":{"client_id":"client","token":"SECRET-\"1\"","server_token":"SECRET-2","server_id":"home"`, `{"entries":{"1":{"answer":"loved"}},"plex":{"client_id":"client","token":"","server_token":"","server_id":"home"`},
		"cut off inside a token":     {`{"plex":{"token":"SECRET-1","server_token":"SECR`, `{"plex":{"token":"","server_token":""`},
		"cut off with odd spaces":    {`{"plex": {"token" : "SECRET-1", "server_token":` + "\n" + `"SECRET-2",`, `{"plex": {"token":"", "server_token":"",`},
		"a note that talks about it": {`{"entries":{"1":{"note":"\"token\":\"mine\""}},"plex":{"token":"SECRET`, `{"entries":{"1":{"note":"\"token\":\"mine\""}},"plex":{"token":""`},
		"whole, of another shape":    {inPlex(`"token":"SECRET-1","server_token":"SECRET-2"`), inPlex(`"token":"","server_token":""`)},
		"whole, token of any kind":   {inPlex(`"token":{"was":"SECRET-1"},"server_token":["SECRET-2"]`), inPlex(`"token":"","server_token":""`)},
		"whole, with two servers":    {inPlex(`"token":"SECRET-1","servers":{"http://plex:32400":{"token":"SECRET-2","id":"home"},"http://box:1":{"token":["SECRET-3"]}}`), inPlex(`"token":""`)},
		"cut off inside a server":    {`{"plex":{"token":"SECRET-1","servers":{"http://plex:32400":{"token":"SECRET-2","id":"home"},"http://box:1":{"token":"SEC`, `{"plex":{"token":"","servers":{"http://plex:32400":{"token":"","id":"home"},"http://box:1":{"token":""`},
		"whole, without a sign-in":   {`{"entries":[]}`, `{"entries":[]}`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			open(t, dir)
			for _, end := range []string{"", ".bak"} {
				if err := os.WriteFile(newest(dir)+end, []byte(c.text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if n := read(t, open(t, dir)).Notice; n != "app.lost" {
				t.Fatalf("notice %q", n)
			}
			n := 0
			for file, text := range files(t, dir) {
				if !aside.MatchString(file) {
					continue
				}
				n++
				var got, want any
				if json.Unmarshal([]byte(c.want), &want) == nil { // whole: only what it says counts
					if err := json.Unmarshal([]byte(text), &got); err != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("%s: %s", file, text)
					}
				} else if text != c.want {
					t.Errorf("%s: %s", file, text)
				}
			}
			if n != 2 {
				t.Errorf("%d files put aside, want 2", n)
			}
		})
	}
}

func TestFailedChangeChangesNothing(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "a", answer("1"))
	before, _ := os.ReadFile(newest(dir))
	no := errors.New("no")
	p, err := s.Change(store.Owner, "b", func(p *model.Profile) error { _ = answer("2")(p); return no })
	if !errors.Is(err, no) {
		t.Fatal(err)
	}
	has(t, p, "1")
	has(t, read(t, s), "1")
	if after, _ := os.ReadFile(newest(dir)); string(after) != string(before) {
		t.Error("the file changed")
	}
	// It did not happen, so the same op may try again.
	has(t, change(t, s, "b", answer("2")), "1", "2")
}

func TestFailedSaveChangesNothing(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "a", answer("1"))
	folder := filepath.Dir(newest(dir))
	if err := os.Rename(folder, folder+"-away"); err != nil {
		t.Fatal(err)
	}
	p, err := s.Change(store.Owner, "b", answer("2"))
	if err == nil {
		t.Fatal("no error without a folder")
	}
	has(t, p, "1")
	has(t, read(t, s), "1")
	if err := os.Rename(folder+"-away", folder); err != nil {
		t.Fatal(err)
	}
	change(t, s, "b", answer("2"))
	has(t, read(t, open(t, dir)), "1", "2")
}

func TestCopiesAreSafeToKeep(t *testing.T) {
	s := open(t, t.TempDir())
	mine := model.Entry{Answer: model.Loved}
	var inside *model.Profile
	out := change(t, s, "", func(p *model.Profile) error {
		inside = p
		p.Entries["1"], p.Undo = mine, &model.Undo{TMDB: "1", Before: &mine}
		p.Shows.Day.Cards = []model.Card{{TMDB: "1", Because: []string{"2"}}}
		return nil
	})
	got := read(t, s)
	for _, p := range []*model.Profile{inside, &out, &got} {
		p.Entries["9"], p.Shows.Day.Skipped["9"], p.Undo.Before.Note, p.Shows.Day.Cards[0].Because[0] = mine, true, "x", "9"
	}
	p := read(t, s)
	has(t, p, "1")
	if len(p.Shows.Day.Skipped) != 0 || p.Undo.Before.Note != "" || p.Shows.Day.Cards[0].Because[0] != "2" {
		t.Error("a kept copy changed the store")
	}
}

func TestEveryMapIsReady(t *testing.T) {
	// ready compares with model.New, so a map added there is checked here too.
	ready := func(name string, p model.Profile) {
		t.Helper()
		var walk func(path string, want, got reflect.Value)
		walk = func(path string, want, got reflect.Value) {
			switch want.Kind() {
			case reflect.Struct:
				for i := range want.NumField() {
					if f := want.Type().Field(i); f.IsExported() {
						walk(path+"."+f.Name, want.Field(i), got.Field(i))
					}
				}
			case reflect.Map:
				if !want.IsNil() && got.IsNil() {
					t.Errorf("%s: %s is nil", name, path)
				}
			}
		}
		walk("Profile", reflect.ValueOf(model.New()), reflect.ValueOf(p))
	}
	for name, text := range map[string]string{
		"no maps":   `{"zone":"Europe/Warsaw","day":{"date":"2026-12-27"}}`,
		"null maps": `{"zone":"Europe/Warsaw","entries":null,"watched":null,"rests":null,"requested":null,"day":{"skipped":null}}`,
	} {
		dir := t.TempDir()
		open(t, dir)
		if err := os.WriteFile(newest(dir), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		p := read(t, open(t, dir))
		ready(name, p)
		if p.Zone != "Europe/Warsaw" || p.Notice != "" {
			t.Errorf("%s: zone %q, notice %q", name, p.Zone, p.Notice)
		}
	}
	s := open(t, t.TempDir())
	ready("nobody yet", read(t, s))
	ready("cleared by a change", change(t, s, "", func(p *model.Profile) error { *p = model.Profile{}; return nil }))
	change(t, s, "", func(p *model.Profile) error { ready("the next change", *p); return nil })
}

func TestNonsenseIsLeftOut(t *testing.T) {
	dir := t.TempDir()
	open(t, dir)
	ids := func(value string) string {
		return `{"":` + value + `,"tt0903747":` + value + `,"__proto__":` + value + `,"0":` + value + `,"-5":` + value + `,"1396":` + value + `}`
	}
	cards := `[{"id":"","kind":"pick"},{"id":"1396","kind":"pick"},{"id":"abc","kind":"how"},{"kind":"pick"}]`
	text := `{"format":2,"zone":"Europe/Warsaw","entries":` + ids(`{"answer":"want","note":"mine"}`) + `,"watched":` + ids(`{"seen":3}`) + `,"rests":` + ids(`{"passed":1}`) +
		`,"requested":` + ids(`"season 1"`) + `,"plex_said":` + ids(`8`) + `,"shows":{"day":{"date":"2026-12-27","cur":-1,"skipped":` + ids(`true`) + `,"cards":` + cards + `,"rows":[{"title":"Row","items":` + cards + `}]}}}`
	if err := os.WriteFile(newest(dir), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	for _, p := range []model.Profile{read(t, s), change(t, s, "", func(*model.Profile) error { return nil }), read(t, open(t, dir))} {
		want := model.New()
		want.Zone, want.Entries["1396"], want.Watched["1396"], want.Rests["1396"] = "Europe/Warsaw", model.Entry{Answer: model.Want, Note: "mine"}, model.Watched{Seen: 3}, model.Rest{Passed: 1}
		want.Requested["1396"], want.PlexSaid["1396"] = "season 1", 8
		card := []model.Card{{TMDB: "1396", Kind: "pick"}}
		want.Shows.Day = model.Day{Date: "2026-12-27", Cards: card, Rows: []model.Row{{Title: "Row", Items: card}}, Skipped: map[string]bool{"1396": true}}
		if !reflect.DeepEqual(p, want) {
			t.Fatalf("got  %+v\nwant %+v", p, want)
		}
	}
}

func TestPeopleAreApart(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	change(t, s, "x", answer("1"))
	p, err := s.Change("p7", "x", answer("2"))
	if err != nil {
		t.Fatal(err)
	}
	has(t, p, "2")
	has(t, read(t, s), "1")
	for _, who := range []string{"", "../owner", "a/b", `a\b`} {
		if _, err := s.Change(who, "", answer("3")); err == nil {
			t.Errorf("%q was taken as a person", who)
		}
	}
}

func TestFilesArePrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s := open(t, dir)
	change(t, s, "", answer("1"))
	change(t, s, "", answer("2"))
	for file, want := range map[string]os.FileMode{filepath.Dir(newest(dir)): 0o700, newest(dir): 0o600, newest(dir) + ".bak": 0o600} {
		i, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if i.Mode().Perm() != want {
			t.Errorf("%s has mode %o, want %o", filepath.Base(file), i.Mode().Perm(), want)
		}
	}
	files, _ := os.ReadDir(filepath.Dir(newest(dir)))
	if len(files) != 2 {
		t.Errorf("%d files, want the newest and the copy before", len(files))
	}
}

// A card without a title in what to watch next, as in a file edited by hand, is left out like any other.
func TestWhatToWatchNextIsReadWithCare(t *testing.T) {
	dir := t.TempDir()
	open(t, dir)
	raw := `{"format":2,"entries":{"1":{"answer":"want"}},"movies":{"next":{"date":"2026-12-29","cards":[{"id":"","kind":"best"},{"id":"m1","kind":"same"},{"id":"x/y","kind":"change"}],"rests":{"m2":{"passed":3}}}}}`
	if err := os.WriteFile(newest(dir), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	n := read(t, open(t, dir)).Movies.Next
	if len(n.Cards) != 1 || n.Cards[0].TMDB != "m1" || n.Rests["m2"].Passed != 3 {
		t.Errorf("%+v", n)
	}
}

func TestPeople(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	if l := s.People(); len(l) != 0 {
		t.Errorf("%v before anyone came", l)
	}
	for _, who := range []string{store.Person(12), store.Person(2), store.Owner, store.Person(12)} {
		if _, err := s.Change(who, "", answer("1")); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"owner.damaged-1766851200.json", "owner.damaged-1766851200.json.bak", "p3.json.tmp", "p4.json.bak", "p5.damaged-1.json", "7.json", "p0.json", "p07.json", "px.json", "p.json"} {
		if err := os.WriteFile(filepath.Join(dir, "profiles", file), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []*store.Store{s, open(t, dir)} {
		if l := s.People(); !slices.Equal(l, []string{"owner", "p2", "p12"}) {
			t.Errorf("%v", l)
		}
	}
	for who, want := range map[string]bool{"owner": true, "p12": true, "p9223372036854775807": true, "": false, "x": false, "p": false, "p0": false, "p-1": false, "p1.5": false, "12": false, "Owner": false, "p12\n": false, "owner.damaged-1": false, "p99999999999999999999999": false} {
		if store.IsPerson(who) != want {
			t.Errorf("%q: %v", who, !want)
		}
	}
	if _, err := s.Read("x"); err == nil {
		t.Error("x was read")
	}
}

func TestEveryChangeSaysTheFormat(t *testing.T) {
	dir := t.TempDir()
	change(t, open(t, dir), "", func(p *model.Profile) error {
		*p = model.Profile{Shows: model.Side{Place: model.Place{Tab: "want"}}}
		return nil
	})
	if p := read(t, open(t, dir)); p.Shows.Place.Tab != "want" || p.Format != model.Format {
		t.Errorf("%+v, format %d", p.Shows.Place, p.Format)
	}
}
