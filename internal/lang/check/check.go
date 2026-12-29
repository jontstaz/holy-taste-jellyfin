// Package check finds what is wrong with the texts of a language. It is for the tests and for tools/words, and isn't
// part of the program.
package check

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"taste/internal/lang"
)

// Problem is one thing that is wrong.
type Problem struct{ File, Key, What string }

func (p Problem) String() string {
	return strings.Join(slices.DeleteFunc([]string{p.File, p.Key, p.What}, func(s string) bool { return s == "" }), ": ")
}

// note is what a translator should know about a text. Room is how many letters fit, 0 when there is enough.
type note struct {
	Note string `json:"note"`
	Room int    `json:"max"`
}

type text struct{ key, text string }

// set is everything there is to check.
type set struct {
	langs   []lang.Language
	notes   map[string]note
	same    map[string][]string // texts that may read as in English, by language, and "all"
	theirs  shared
	english map[string]string            // by key
	file    map[string]string            // the English file a key is in
	texts   map[string]map[string][]text // by language and file, in the order they are written
}

// shared is which of HolyArrs' own texts say the same as ours, by our key. Terms are words and buttons. Places are the
// menus, tabs and fields of HolyArrs that a text of ours sends people to.
type shared struct{ Terms, Places map[string][]string }

// read takes in a folder with languages.json, notes.json, same.json, holyarrs.json and one folder per language.
func read(dir fs.FS) (*set, error) {
	s := &set{english: map[string]string{}, file: map[string]string{}, texts: map[string]map[string][]text{}}
	for name, into := range map[string]any{"languages.json": &s.langs, "notes.json": &s.notes, "same.json": &s.same, "holyarrs.json": &s.theirs} {
		raw, err := fs.ReadFile(dir, name)
		if err == nil {
			err = json.Unmarshal(raw, into)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	files, err := fs.Glob(dir, "*/*.json")
	if err != nil {
		return nil, err
	}
	for _, name := range files {
		raw, err := fs.ReadFile(dir, name)
		if err != nil {
			return nil, err
		}
		l, err := inOrder(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		code, file := path.Split(name)
		if code = path.Clean(code); s.texts[code] == nil {
			s.texts[code] = map[string][]text{}
		}
		s.texts[code][file] = l
	}
	for file, l := range s.texts["en"] {
		for _, t := range l {
			s.english[t.key], s.file[t.key] = t.text, file
		}
	}
	return s, nil
}

// inOrder reads one file of texts and keeps their order.
func inOrder(raw []byte) (l []text, err error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("doesn't begin with {")
	}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, err
		}
		var v string
		if err := d.Decode(&v); err != nil {
			return nil, fmt.Errorf("%v: %w", k, err)
		}
		l = append(l, text{k.(string), v})
	}
	_, err = d.Token()
	return l, err
}

var forms = []string{"zero", "one", "two", "few", "many", "other"}

// plural splits a key such as list.found.few. ok says whether it is a plural: English
// has both list.found.one and list.found.other then. Alone, "other" is a word like any.
func (s *set) plural(key string) (base, form string, ok bool) {
	i := strings.LastIndexByte(key, '.')
	if i < 0 || !slices.Contains(forms, key[i+1:]) {
		return "", "", false
	}
	_, one := s.english[key[:i]+".one"]
	_, other := s.english[key[:i]+".other"]
	return key[:i], key[i+1:], one && other
}

// original gives the English text a translation is made from. Every plural form but the one for 1 is made from other.
func (s *set) original(key string) (string, bool) {
	if base, form, ok := s.plural(key); ok && form != "one" {
		key = base + ".other"
	}
	t, ok := s.english[key]
	return t, ok
}

// about gives the note for a key: its own, that of its plural, or that of its nearest group, such as act.*.
func (s *set) about(key string) (n note) {
	near := -1
	for name := range s.notes {
		if group, ok := strings.CutSuffix(name, "*"); ok && strings.HasPrefix(key, group) && len(group) > near {
			n, near = s.notes[name], len(group)
		}
	}
	if base, _, ok := s.plural(key); ok && s.notes[base] != (note{}) {
		n = s.notes[base]
	}
	if own, ok := s.notes[key]; ok {
		n = own
	}
	return n
}

// oneNumber says whether a plural form is used for one number only. Then the text may do without the number.
func oneNumber(l lang.Language, form string) bool {
	return l.Forms[form] != "" && !strings.ContainsAny(l.Forms[form], ",.")
}

var (
	braces = regexp.MustCompile(`\{\w+\}`)
	code   = regexp.MustCompile(`<[^>]*>?|&#?\w+;|>`)
	marks  = regexp.MustCompile("[\u200e\u200f\u202a-\u202e\u2066-\u2069]")
)

// Look finds what is wrong in a folder of languages. An error means that a file can't be read at all.
func Look(dir fs.FS) ([]Problem, error) {
	s, err := read(dir)
	if err != nil {
		return nil, err
	}
	var out []Problem
	add := func(file, key, what string, args ...any) {
		out = append(out, Problem{file, key, fmt.Sprintf(what, args...)})
	}
	for lcode, files := range s.texts {
		at := slices.IndexFunc(s.langs, func(l lang.Language) bool { return l.Code == lcode })
		if at < 0 {
			add(lcode, "", "is none of HolyArrs' languages")
			continue
		}
		s.language(s.langs[at], files, add)
	}
	for _, l := range s.same {
		for _, key := range l {
			if !s.names(key) {
				add("same.json", key, "English has no such text")
			}
		}
	}
	for _, l := range []map[string][]string{s.theirs.Terms, s.theirs.Places} {
		for key := range l {
			if !s.names(key) {
				add("holyarrs.json", key, "English has no such text")
			}
		}
	}
	for key := range s.notes {
		if !s.names(key) {
			add("notes.json", key, "English has no such text")
		}
	}
	slices.SortFunc(out, func(a, b Problem) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(out), nil
}

// names says whether a key in notes.json, same.json or holyarrs.json speaks of any text: a key, a plural without its form, or a group with a * at its end.
func (s *set) names(key string) bool {
	if group, ok := strings.CutSuffix(key, "*"); ok {
		for k := range s.english {
			if strings.HasPrefix(k, group) {
				return true
			}
		}
	}
	_, one := s.english[key]
	_, many := s.english[key+".other"]
	return one || many
}

type adder func(file, key, what string, args ...any)

func (s *set) language(l lang.Language, files map[string][]text, add adder) {
	all, seen := map[string]bool{}, map[string]string{} // seen: the file of each plural that is there
	app := s.english["app.name"]
	for _, l := range files {
		for _, t := range l {
			if all[t.key] = true; t.key == "app.name" {
				app = t.text
			}
		}
	}
	for file, texts := range files {
		at := l.Code + "/" + file
		for _, t := range texts {
			base, form, isPlural := s.plural(t.key)
			original, ok := s.original(t.key)
			if !ok {
				add(at, t.key, "English has no such text")
				continue
			}
			if base, one := strings.CutSuffix(t.key, ".one"); one && !isPlural {
				add(at, t.key, "needs %s.other beside it, or another key", base)
			}
			if base, other := strings.CutSuffix(t.key, ".other"); other && !isPlural && strings.Contains(t.text, "{n}") {
				add(at, t.key, "needs %s.one beside it, or another key", base)
			}
			if isPlural {
				if seen[base] = at; l.Forms[form] == "" && form != "other" {
					add(at, t.key, "this language has no such plural form")
				}
			}
			home := s.file[t.key]
			if isPlural {
				home = s.file[base+".other"]
			}
			if home != file {
				add(at, t.key, "belongs in %s, as in English", home)
			}
			if t.text == "" || strings.TrimSpace(t.text) != t.text {
				add(at, t.key, "is empty, or has a space at one end")
			}
			if c := code.FindString(t.text); c != "" {
				add(at, t.key, "has code in it: %s", c)
			}
			if marks.MatchString(t.text) {
				add(at, t.key, "has marks for the direction in it; the page puts them there")
			}
			if strings.ContainsAny(braces.ReplaceAllString(t.text, ""), "{}") {
				add(at, t.key, "has a brace too many")
			}
			s.placeholders(l, at, t, original, add)
			if low := strings.ToLower(t.text); t.key != "app.name" && (strings.Contains(low, strings.ToLower(app)) || strings.Contains(low, strings.ToLower(s.english["app.name"]))) {
				add(at, t.key, "has the name written out; use {app}")
			}
			if n := width(t.text); s.about(t.key).Room > 0 && n > s.about(t.key).Room {
				add(at, t.key, "is %d letters long, and there is room for %d", n, s.about(t.key).Room)
			}
			if l.Code == "en" {
				if strings.ContainsAny(t.text, "—–") {
					add(at, t.key, "has a dash that isn't plain")
				}
			} else if strings.EqualFold(t.text, original) && strings.ContainsFunc(braces.ReplaceAllString(t.text, ""), unicode.IsLetter) && !s.maySay(l.Code, t.key) {
				add(at, t.key, "is still in English")
			}
		}
	}
	for base, at := range seen {
		for _, form := range forms {
			if l.Forms[form] != "" && !all[base+"."+form] {
				add(at, base+"."+form, "is missing; it is for %s", l.Forms[form])
			}
		}
	}
}

// placeholders compares what stands in braces with English. The form for a single number, such as 1, may leave the number out.
func (s *set) placeholders(l lang.Language, at string, t text, original string, add adder) {
	need, has := braces.FindAllString(original, -1), braces.FindAllString(t.text, -1)
	if base, form, ok := s.plural(t.key); ok {
		need = braces.FindAllString(s.english[base+".other"], -1)
		if !slices.Contains(need, "{n}") {
			need = append(need, "{n}")
		}
		if oneNumber(l, form) && !slices.Contains(has, "{n}") {
			has = append(has, "{n}")
		}
	}
	slices.Sort(need)
	if slices.Sort(has); !slices.Equal(need, has) {
		add(at, t.key, "needs %s, and has %s", cmp.Or(strings.Join(need, " "), "nothing in braces"), cmp.Or(strings.Join(has, " "), "nothing in braces"))
	}
}

// maySay says whether same.json lists a text, or its plural, as one that may read as in English.
func (s *set) maySay(code, key string) bool {
	base, _, ok := s.plural(key)
	return slices.ContainsFunc(slices.Concat(s.same["all"], s.same[code]), func(k string) bool { return k == key || ok && k == base })
}

// width counts letters the way they take up room: marks on other letters none, Chinese, Japanese and Korean ones two.
func width(text string) (n int) {
	for _, r := range braces.ReplaceAllString(text, "00") {
		switch {
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul), r >= 0x3000 && r <= 0x303f, r >= 0xff00 && r <= 0xff60:
			n += 2
		default:
			n++
		}
	}
	return n
}

// Lacking is a text a language doesn't have yet, with what helps to translate it. For: the numbers a plural form is for.
type Lacking struct {
	File, Key, English, Note, For string
	Room                          int
}

// Missing lists what a language lacks, in English's order. A language that isn't there yet lacks everything.
func Missing(dir fs.FS, code string) ([]Lacking, error) {
	s, err := read(dir)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(s.langs, func(l lang.Language) bool { return l.Code == code })
	if at < 0 {
		return nil, fmt.Errorf("%s is none of HolyArrs' languages; internal/lang/languages.json has them all", code)
	}
	has := map[string]bool{"app.name": true} // the name is the same everywhere, unless a language wants its own
	for _, l := range s.texts[code] {
		for _, t := range l {
			has[t.key] = true
		}
	}
	var out []Lacking
	for _, file := range s.files() {
		for _, t := range s.wanted(s.langs[at], file) {
			if !has[t.key] {
				n, numbers := s.about(t.key), ""
				if _, form, ok := s.plural(t.key); ok {
					numbers = s.langs[at].Forms[form]
				}
				out = append(out, Lacking{File: file, Key: t.key, English: t.text, Note: n.Note, Room: n.Room, For: numbers})
			}
		}
	}
	return out, nil
}

// Term is a word or a button that HolyArrs has too. Ours is empty while it isn't translated.
type Term struct {
	Key, English, Theirs, Ours string
	Same                       bool
}

// Terms puts our texts in a language beside HolyArrs' own, which are read from a folder with one folder per language.
// Ours may differ from a term, for example in its ending. The name of a place may not: people look for it on the screen.
func Terms(dir, theirs fs.FS, code string) (terms []Term, wrong []Problem, err error) {
	s, err := read(dir)
	if err != nil {
		return nil, nil, err
	}
	at := slices.IndexFunc(s.langs, func(l lang.Language) bool { return l.Code == code })
	if at < 0 {
		return nil, nil, fmt.Errorf("%s is none of HolyArrs' languages", code)
	}
	words, err := lang.Read(theirs, code)
	if err == nil && len(words) == 0 {
		err = fmt.Errorf("no texts of HolyArrs in %s there", code)
	}
	if err != nil {
		return nil, nil, err
	}
	ours := map[string]string{}
	for _, l := range s.texts[code] {
		for _, t := range l {
			ours[t.key] = t.text
		}
	}
	for _, file := range s.files() {
		for _, t := range s.wanted(s.langs[at], file) {
			for _, key := range s.theirs.Places[t.key] {
				if name, ok := words[key]; !ok {
					wrong = append(wrong, Problem{"holyarrs.json", t.key, "HolyArrs has no text " + key + " any more"})
				} else if text := ours[t.key]; text != "" && !strings.Contains(text, name) {
					wrong = append(wrong, Problem{code + "/" + file, t.key, fmt.Sprintf("HolyArrs calls this place %q, and the text doesn't", name)})
				}
			}
			term := Term{Key: t.key, English: t.text, Ours: ours[t.key]}
			var all []string
			for _, key := range s.theirs.Terms[t.key] {
				word, ok := words[key]
				if !ok {
					wrong = append(wrong, Problem{"holyarrs.json", t.key, "HolyArrs has no text " + key + " any more"})
				}
				if !ok || slices.ContainsFunc(all, func(w string) bool { return strings.EqualFold(w, word) }) {
					continue
				}
				all = append(all, word)
				term.Same = term.Same || strings.Contains(plain(term.Ours), plain(word))
			}
			if len(all) > 0 {
				term.Theirs = strings.Join(all, " / ")
				terms = append(terms, term)
			}
		}
	}
	return terms, wrong, nil
}

// plain is a text without what doesn't make it another word: capitals, and marks at its end.
func plain(text string) string { return strings.TrimRight(strings.ToLower(text), " .…:!") }

// Amount is how much there is to translate in one file.
type Amount struct {
	File         string
	Texts, Words int
}

// Size counts the English texts, file by file, without the addon's name.
func Size(dir fs.FS) ([]Amount, error) {
	s, err := read(dir)
	if err != nil {
		return nil, err
	}
	var out []Amount
	for _, file := range s.files() {
		a := Amount{File: file}
		for _, t := range s.texts["en"][file] {
			if t.key == "app.name" {
				continue
			}
			a.Texts++
			a.Words += len(strings.FieldsFunc(braces.ReplaceAllString(t.text, " "), func(r rune) bool {
				return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("'’./:½", r)
			}))
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *set) files() []string {
	var l []string
	for f := range s.texts["en"] {
		l = append(l, f)
	}
	slices.Sort(l)
	return l
}

// wanted gives the texts of an English file with the plural forms of another language.
func (s *set) wanted(l lang.Language, file string) (out []text) {
	done := map[string]bool{}
	for _, t := range s.texts["en"][file] {
		base, _, ok := s.plural(t.key)
		if !ok {
			out = append(out, t)
			continue
		}
		if done[base] {
			continue
		}
		done[base] = true
		for _, form := range forms {
			if l.Forms[form] != "" {
				key := base + "." + form
				english, _ := s.original(key)
				out = append(out, text{key, english})
			}
		}
	}
	return out
}

// Fill writes what a language lacks into its files, in English and in English's order, ready to be translated. What is
// there already stays as it is. It says how many texts it added.
func Fill(dir, code string) (added int, err error) {
	from := os.DirFS(dir)
	lacking, err := Missing(from, code)
	if err != nil || len(lacking) == 0 {
		return 0, err
	}
	s, err := read(from)
	if err != nil {
		return 0, err
	}
	at := slices.IndexFunc(s.langs, func(l lang.Language) bool { return l.Code == code })
	if err := os.MkdirAll(filepath.Join(dir, code), 0o755); err != nil {
		return 0, err
	}
	for _, file := range s.files() {
		if !slices.ContainsFunc(lacking, func(l Lacking) bool { return l.File == file }) {
			continue
		}
		have := s.texts[code][file]
		var out []text
		for _, t := range s.wanted(s.langs[at], file) {
			i := slices.IndexFunc(have, func(h text) bool { return h.key == t.key })
			switch {
			case i >= 0:
				out = append(out, have[i])
			case t.key != "app.name":
				out = append(out, t)
				added++
			}
		}
		for _, h := range have { // the rest, for a person to look at
			if !slices.ContainsFunc(out, func(t text) bool { return t.key == h.key }) {
				out = append(out, h)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, code, file), written(out), 0o644); err != nil {
			return added, err
		}
	}
	return added, nil
}

// written puts one text on each line.
func written(l []text) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	quote := func(s string) {
		_ = e.Encode(s)         // a text can always be encoded
		b.Truncate(b.Len() - 1) // the encoder's line break
	}
	before := "{\n  "
	for _, t := range l {
		b.WriteString(before)
		quote(t.key)
		b.WriteString(": ")
		quote(t.text)
		before = ",\n  "
	}
	b.WriteString("\n}\n")
	return b.Bytes()
}
