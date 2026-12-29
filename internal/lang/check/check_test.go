package check_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"taste/internal/lang/check"
)

// Every text that is shipped. What is wrong is said the way tools/words says it.
func TestEveryLanguage(t *testing.T) {
	found, err := check.Look(os.DirFS(".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range found {
		t.Error(p)
	}
}

// folder is a small set of languages; more replaces or adds files.
func folder(more map[string]string) fstest.MapFS {
	all := map[string]string{
		"languages.json": `[{"code":"en","name":"English","forms":{"one":"1","other":"0, 2 ..."}},
			{"code":"pl","name":"Polski","forms":{"one":"1","few":"2, 3 ...","many":"0, 5 ..."}},
			{"code":"ru","name":"Русский","forms":{"one":"1, 21 ...","few":"2, 3 ...","many":"0, 5 ..."}},
			{"code":"he","name":"עברית","rtl":true,"forms":{"one":"1","two":"2","other":"0, 3 ..."}},
			{"code":"ja","name":"日本語","forms":{"other":"0, 1 ..."}}]`,
		"notes.json":    `{"act.skip":{"note":"A button","max":10},"act.*":{"note":"Buttons"},"list.found":{"note":"Below the list","max":24}}`,
		"same.json":     `{"all":["app.name"],"pl":["act.film"]}`,
		"holyarrs.json": `{"terms":{"act.skip":["ui.skip"],"list.found.one":["ui.found"]},"places":{"app.about":["nav.addons","tab.own"]}}`,
		"en/app.json": `{"app.name":"Good Name","app.about":"{app} finds shows.","act.skip":"Skip","act.film":"Film",
			"said.want":"{name} is on your list","list.found.one":"{n} show found.","list.found.other":"{n} shows found."}`,
	}
	for name, text := range more {
		all[name] = text
	}
	fs := fstest.MapFS{}
	for name, text := range all {
		fs[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return fs
}

func look(t *testing.T, more map[string]string) string {
	t.Helper()
	found, err := check.Look(folder(more))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range found {
		out = append(out, p.String())
	}
	return strings.Join(out, "\n")
}

func TestGoodOnes(t *testing.T) {
	for name, more := range map[string]map[string]string{
		"only English": nil,
		"all there": {"pl/app.json": `{"app.about":"{app} znajduje seriale.","act.skip":"Pomiń","act.film":"Film","said.want":"Na liście: {name}",
			"list.found.one":"Znaleziono {n} serial.","list.found.few":"Znaleziono {n} seriale.","list.found.many":"Znaleziono {n} seriali."}`},
		"some missing":              {"pl/app.json": `{"act.skip":"Pomiń"}`},
		"a name of its own":         {"ja/app.json": `{"app.name":"よい名前","app.about":"{app}が番組を見つけます。"}`},
		"no number where it is one": {"he/app.json": `{"list.found.one":"נמצאה סדרה אחת.","list.found.two":"נמצאו שתי סדרות.","list.found.other":"נמצאו {n} סדרות."}`},
	} {
		if got := look(t, more); got != "" {
			t.Errorf("%s:\n%s", name, got)
		}
	}
}

func TestWhatIsWrong(t *testing.T) {
	for want, more := range map[string]map[string]string{
		// what a translation can get wrong
		`pl/app.json: act.skip: is still in English`:                                         {"pl/app.json": `{"act.skip":"skip"}`},
		`pl/app.json: act.skip: is empty, or has a space at one end`:                         {"pl/app.json": `{"act.skip":"Pomiń "}`},
		`pl/app.json: act.skip: is 14 letters long, and there is room for 10`:                {"pl/app.json": `{"act.skip":"Pomiń na razie"}`},
		`ja/app.json: act.skip: is 12 letters long, and there is room for 10`:                {"ja/app.json": `{"act.skip":"スキップする"}`},
		`pl/app.json: act.skip: has code in it: <b>`:                                         {"pl/app.json": `{"act.skip":"<b>Pomiń"}`},
		`pl/app.json: act.skip: has code in it: &amp;`:                                       {"pl/app.json": `{"act.skip":"A&amp;B"}`},
		`pl/app.json: act.skip: has marks for the direction in it; the page puts them there`: {"pl/app.json": `{"act.skip":"\u2068Pomiń\u2069"}`},
		`pl/app.json: said.want: needs {name}, and has {nazwa}`:                              {"pl/app.json": `{"said.want":"Na liście: {nazwa}"}`},
		`pl/app.json: said.want: needs {name}, and has nothing in braces`:                    {"pl/app.json": `{"said.want":"Na liście"}`},
		`pl/app.json: said.want: needs {name}, and has {name} {name}`:                        {"pl/app.json": `{"said.want":"{name}, {name}"}`},
		`pl/app.json: said.want: has a brace too many`:                                       {"pl/app.json": `{"said.want":"{name}} jest na liście"}`},
		`pl/app.json: app.about: has the name written out; use {app}`:                        {"pl/app.json": `{"app.about":"{app}, good name, znajduje seriale."}`},
		`ja/app.json: said.want: has the name written out; use {app}`:                        {"ja/app.json": `{"app.name":"よい名前","said.want":"よい名前: {name}"}`},
		`pl/app.json: act.gone: English has no such text`:                                    {"pl/app.json": `{"act.gone":"Nie ma"}`},
		`pl/app.json: list.found.few: is missing; it is for 2, 3 ...`:                        {"pl/app.json": `{"list.found.one":"{n} serial","list.found.many":"{n} seriali"}`},
		`pl/app.json: list.found.two: this language has no such plural form`:                 {"pl/app.json": `{"list.found.one":"{n} serial","list.found.two":"{n} seriale","list.found.few":"{n} seriale","list.found.many":"{n} seriali"}`},
		`ru/app.json: list.found.one: needs {n}, and has nothing in braces`:                  {"ru/app.json": `{"list.found.one":"Найден сериал","list.found.few":"{n} сериала","list.found.many":"{n} сериалов"}`},
		`pl/more.json: act.skip: belongs in app.json, as in English`:                         {"pl/more.json": `{"act.skip":"Pomiń"}`},
		`xx: is none of HolyArrs' languages`:                                                 {"xx/app.json": `{"act.skip":"Xx"}`},
		// what English can get wrong
		`en/app.json: act.long: has a dash that isn't plain`:                  {"en/app.json": `{"app.name":"Good Name","act.long":"One — two"}`},
		`en/app.json: app.about: has the name written out; use {app}`:         {"en/app.json": `{"app.name":"Good Name","app.about":"Good Name finds shows"}`},
		`en/app.json: act.one: needs act.other beside it, or another key`:     {"en/app.json": `{"app.name":"Good Name","act.one":"One"}`},
		`en/kind.json: kind.other: needs kind.one beside it, or another key`:  {"en/kind.json": `{"kind.other":"{n} others"}`},
		`en/app.json: list.found.other: needs {n}, and has nothing in braces`: {"en/app.json": `{"app.name":"Good Name","list.found.one":"One show","list.found.other":"Shows"}`},
		`notes.json: act.gone: English has no such text`:                      {"notes.json": `{"act.gone":{"note":"A button"}}`},
		`holyarrs.json: act.gone: English has no such text`:                   {"holyarrs.json": `{"terms":{"act.gone":["ui.gone"]},"places":{}}`},
		`same.json: act.gone: English has no such text`:                       {"same.json": `{"all":["app.name","act.gone"]}`},
	} {
		if got := look(t, more); !slices.Contains(strings.Split(got, "\n"), want) {
			t.Errorf("wanted  %s\nand got %s\n", want, got)
		}
	}
}

func TestAFileThatCannotBeRead(t *testing.T) {
	for _, bad := range []string{`{"act.skip":`, `{"act.skip":3}`} {
		if _, err := check.Look(folder(map[string]string{"pl/app.json": bad})); err == nil || !strings.Contains(err.Error(), "pl/app.json") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

// What a translator starts from: every text that is missing, in English, in English's order, with the plural forms of the language.
func TestFill(t *testing.T) {
	dir := t.TempDir()
	for name, f := range folder(map[string]string{"pl/app.json": `{"act.skip":"Pomiń","act.gone":"Nie ma"}`}) {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	added, err := check.Fill(dir, "pl")
	if err != nil || added != 6 {
		t.Fatal(added, err)
	}
	want := `{
  "app.about": "{app} finds shows.",
  "act.skip": "Pomiń",
  "act.film": "Film",
  "said.want": "{name} is on your list",
  "list.found.one": "{n} show found.",
  "list.found.few": "{n} shows found.",
  "list.found.many": "{n} shows found.",
  "act.gone": "Nie ma"
}
`
	read := func() string { raw, _ := os.ReadFile(filepath.Join(dir, "pl/app.json")); return string(raw) }
	if got := read(); got != want {
		t.Fatalf("got %s", got)
	}
	if added, err := check.Fill(dir, "pl"); err != nil || added != 0 || read() != want {
		t.Fatal("the second time changed something", added, err)
	}
	if _, err := check.Fill(dir, "xx"); err == nil {
		t.Fatal("filled a language HolyArrs doesn't have")
	}
	if added, err := check.Fill(dir, "ja"); err != nil || added != 5 {
		t.Fatal("a new language", added, err)
	}
}

// How much there is to translate: placeholders are no words, and the name is left alone.
func TestSize(t *testing.T) {
	l, err := check.Size(folder(map[string]string{"en/more.json": `{"more.one_word":"Go!","more.none":"{name} ({n})"}`}))
	if err != nil || len(l) != 2 || l[0] != (check.Amount{File: "app.json", Texts: 6, Words: 12}) || l[1] != (check.Amount{File: "more.json", Texts: 2, Words: 1}) {
		t.Fatal(l, err)
	}
}

// Of two groups that fit, the one that says more counts.
func TestTheNearestNote(t *testing.T) {
	for range 20 { // maps have no order
		l, err := check.Missing(folder(map[string]string{"notes.json": `{"act.*":{"note":"Any"},"act.f*":{"note":"Near","max":9},"act.skip":{"note":"Own"}}`}), "pl")
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range l {
			if want := map[string]string{"act.film": "Near", "act.skip": "Own"}[m.Key]; m.Note != want {
				t.Fatalf("%s: %q, want %q", m.Key, m.Note, want)
			}
		}
	}
}

// What HolyArrs calls the same things. Ours may differ, but a place that a text sends people to may not.
func TestTheWordsOfHolyArrs(t *testing.T) {
	theirs := fstest.MapFS{
		"pl/ui.json":  {Data: []byte(`{"ui.skip":"Pomiń…","ui.found":"Znaleziono seriale: {n}"}`)},
		"pl/nav.json": {Data: []byte(`{"nav.addons":"Dodatki","tab.own":"Zezwól na serwer","nav.other":"Inne"}`)},
	}
	ours := func(about, skip string) fstest.MapFS {
		return folder(map[string]string{"pl/app.json": `{"app.about":"` + about + `","act.skip":"` + skip + `"}`})
	}
	terms, wrong, err := check.Terms(ours("Otwórz Dodatki, „Zezwól na serwer”. {app}", "Pomiń teraz"), theirs, "pl")
	if err != nil || len(wrong) != 0 || len(terms) != 2 {
		t.Fatal(terms, wrong, err)
	}
	if want := (check.Term{Key: "act.skip", English: "Skip", Theirs: "Pomiń…", Ours: "Pomiń teraz", Same: true}); terms[0] != want {
		t.Errorf("%+v", terms[0])
	}
	if want := (check.Term{Key: "list.found.one", English: "{n} show found.", Theirs: "Znaleziono seriale: {n}"}); terms[1] != want { // not translated yet: good to know before
		t.Errorf("%+v", terms[1])
	}
	terms, wrong, err = check.Terms(ours("Otwórz Add-ons, „Zezwól na serwer”. {app}", "Dalej"), theirs, "pl")
	if err != nil || terms[0].Same || len(wrong) != 1 || wrong[0].String() != `pl/app.json: app.about: HolyArrs calls this place "Dodatki", and the text doesn't` {
		t.Fatal(terms, wrong, err)
	}
	if _, _, err := check.Terms(ours("", ""), theirs, "ja"); err == nil || !strings.Contains(err.Error(), "ja") {
		t.Error("a language HolyArrs' folder doesn't have:", err)
	}
	delete(theirs, "pl/nav.json") // HolyArrs has given its texts other names
	if _, wrong, _ := check.Terms(ours("Dodatki. {app}", "Pomiń"), theirs, "pl"); len(wrong) != 2 || !strings.Contains(wrong[0].String(), "holyarrs.json: app.about: HolyArrs has no text nav.addons") {
		t.Error(wrong)
	}
}

func TestMissing(t *testing.T) {
	l, err := check.Missing(folder(map[string]string{"pl/app.json": `{"act.skip":"Pomiń","app.about":"{app}!","said.want":"{name}"}`}), "pl")
	if err != nil || len(l) != 4 {
		t.Fatal(l, err)
	}
	if m := l[1]; m.Key != "list.found.one" || m.English != "{n} show found." || m.Note != "Below the list" || m.Room != 24 || m.For != "1" {
		t.Errorf("%+v", m)
	}
}
