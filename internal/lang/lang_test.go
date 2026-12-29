package lang_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"taste/internal/lang"
)

func TestNameFillsEveryText(t *testing.T) {
	name := lang.T("app.name", nil)
	if got := lang.T("app.starting", nil); !strings.HasPrefix(got, name) {
		t.Fatal(got)
	}
	for k := range lang.All() {
		if strings.Contains(lang.T(k, nil), "{app}") {
			t.Errorf("%s still has {app}", k)
		}
	}
}

// The shown name may appear only in the language files, the manifest and the README's first line. In LICENSE it is the author's name.
func TestNameIsWrittenOnce(t *testing.T) {
	name, root := lang.T("app.name", nil), "../.."
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, p)
		if err != nil || d.IsDir() {
			if d != nil && (d.Name() == ".git" || d.Name() == "build") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(rel, "internal/lang/en/") || rel == "holyarrs-plugin.json" || rel == "LICENSE" {
			return nil
		}
		raw, _ := os.ReadFile(p)
		s := string(raw)
		if rel == "README.md" {
			_, s, _ = strings.Cut(s, "\n")
		}
		if strings.Contains(s, name) {
			t.Errorf("%s holds the shown name; use {app} in a language file instead", rel)
		}
		return nil
	})
}

// IMDb wants to be thanked in exactly these words, so they stay English in every language. One that lacks them shows them in English anyway.
func TestTheThanksToIMDb(t *testing.T) {
	const thanks = "Information courtesy of IMDb (https://www.imdb.com). Used with permission."
	for _, l := range lang.There() {
		if got, there := lang.Words(l.Code)["imdb.courtesy"]; got != thanks && (there || l.Code == "en") {
			t.Errorf("%s: %q", l.Code, got)
		}
	}
	if raw, err := os.ReadFile("../../README.md"); err != nil || !strings.Contains(string(raw), thanks) {
		t.Errorf("the README doesn't thank IMDb word for word (%v)", err)
	}
}

// HolyArrs' list of addons takes no longer help for a setting.
func TestHelpIsShortEnoughForTheList(t *testing.T) {
	raw, err := os.ReadFile("../../holyarrs-plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Settings []struct{ Key, Help string } }
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Settings) == 0 {
		t.Fatal("no settings", err)
	}
	for _, s := range m.Settings {
		if n := utf8.RuneCountInString(s.Help); n > 160 {
			t.Errorf("%s: %d letters, at most 160", s.Key, n)
		}
	}
}

func TestManifestNameMatches(t *testing.T) {
	raw, err := os.ReadFile("../../holyarrs-plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ ID, Name, Description string }
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "taste" || m.Name != lang.T("app.name", nil) || m.Description != lang.T("app.description", nil) {
		t.Fatalf("run: go run ./tools/name (id %q, name %q)", m.ID, m.Name)
	}
}
