package lang_test

import (
	"slices"
	"strings"
	"testing"

	"taste/internal/lang"
)

// HolyArrs speaks 100 languages. Each is here once, named in itself, with the plural forms whole numbers need.
func TestTheHundredLanguages(t *testing.T) {
	all := lang.Known()
	if len(all) != 100 || all[0].Code != "en" {
		t.Fatalf("%d languages, the first is %q", len(all), all[0].Code)
	}
	seen, rtl := map[string]bool{}, []string{}
	for _, l := range all {
		if seen[l.Code] || l.Name == "" || len(l.Forms) == 0 {
			t.Errorf("%s: twice, without a name or without plural forms", l.Code)
		}
		if seen[l.Code] = true; l.RTL {
			rtl = append(rtl, l.Code)
		}
	}
	if slices.Sort(rtl); strings.Join(rtl, " ") != "ar ckb fa he ps sd ur" {
		t.Errorf("right to left: %v", rtl)
	}
}

// Only languages with texts can be chosen, English first.
func TestThere(t *testing.T) {
	there := lang.There()
	if there[0].Code != "en" {
		t.Fatalf("the first is %s", there[0].Code)
	}
	for _, l := range there {
		if !lang.Has(l.Code) || lang.Words(l.Code) == nil {
			t.Errorf("%s has no texts", l.Code)
		}
	}
	for _, code := range []string{"", "xx", "en-xa", "../en", "PL"} {
		if lang.Has(code) || lang.Words(code) != nil {
			t.Errorf("%q counts as a language", code)
		}
	}
}

// The page gets the texts as they are written. It puts the name in itself, because a language may have a name of its own.
func TestThePagePutsTheNameIn(t *testing.T) {
	if s := lang.All()["app.starting"]; !strings.Contains(s, "{app}") {
		t.Fatal(s)
	}
}

// A name that looks like a placeholder is only a name.
func TestAValueIsNotReadAgain(t *testing.T) {
	if got := lang.T("said.want", map[string]string{"name": "{app} {name}"}); !strings.HasPrefix(got, "{app} {name} ") {
		t.Fatal(got)
	}
}
