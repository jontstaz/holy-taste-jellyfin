// Package lang holds every text people see, one folder per language. The program never makes sentences: it hands the
// page a key and its values, and only the page (web/words.js) turns them into words. See docs/translate.md.
package lang

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"sync"
)

//go:embed languages.json */*.json
var files embed.FS

// Language is one of the languages HolyArrs speaks. Forms are the plural forms whole numbers need, with the first numbers
// that use them: {"one": "1", "few": "2, 3, 4, 22, 23 ..."}.
type Language struct {
	Code  string            `json:"code"`
	Name  string            `json:"name"` // in the language itself
	RTL   bool              `json:"rtl"`
	Forms map[string]string `json:"forms"`
}

var known = func() (l []Language) {
	raw, err := files.ReadFile("languages.json")
	if err == nil {
		err = json.Unmarshal(raw, &l)
	}
	if err != nil {
		panic("lang: languages.json: " + err.Error())
	}
	return l
}()

// Known gives all 100, in HolyArrs' order.
func Known() []Language { return slices.Clone(known) }

// There gives the languages that have texts, English first.
var There = sync.OnceValue(func() []Language {
	return slices.DeleteFunc(Known(), func(l Language) bool {
		_, err := fs.Stat(files, l.Code)
		return err != nil
	})
})

// Has says whether there are texts in this language.
func Has(code string) bool {
	return slices.ContainsFunc(There(), func(l Language) bool { return l.Code == code })
}

// Words gives a language's own texts, as they are written. What it lacks is shown in English. Nil when there are none.
func Words(code string) map[string]string {
	if !Has(code) {
		return nil
	}
	all, err := Read(files, code)
	if err != nil {
		return nil // a test sees to it that every file can be read
	}
	return all
}

// Read puts together the files of one language's folder.
func Read(from fs.FS, code string) (map[string]string, error) {
	all := map[string]string{}
	l, err := fs.Glob(from, code+"/*.json")
	if err != nil {
		return nil, err
	}
	for _, name := range l {
		raw, err := fs.ReadFile(from, name)
		if err != nil {
			return nil, err
		}
		one := map[string]string{}
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for k, v := range one {
			if _, twice := all[k]; twice {
				return nil, fmt.Errorf("%s: %s is written twice", name, k)
			}
			all[k] = v
		}
	}
	return all, nil
}

var english = func() map[string]string {
	all, err := Read(files, "en")
	if err != nil {
		panic("lang: " + err.Error())
	}
	return all
}()

// All gives every English text, as it is written: {app} is still in there.
func All() map[string]string { return maps.Clone(english) }

var placeholder = regexp.MustCompile(`\{\w+\}`)

// T gives an English text with its {placeholders} filled in, for the few places outside the page, such as the page's
// title in HolyArrs. {app} is always filled. An unknown key comes back as it is.
func T(key string, args map[string]string) string {
	s, ok := english[key]
	if !ok {
		return key
	}
	return placeholder.ReplaceAllStringFunc(s, func(p string) string {
		if v, ok := args[p[1:len(p)-1]]; ok {
			return v
		}
		if p == "{app}" {
			return english["app.name"]
		}
		return p
	})
}
