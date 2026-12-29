// Command name writes the shown name from the language file into the manifest and the README's first line.
package main

import (
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"

	"taste/internal/lang"
)

func main() {
	raw, err := os.ReadFile("holyarrs-plugin.json")
	if err != nil {
		log.Fatal(err)
	}
	s := string(raw)
	for field, key := range map[string]string{"name": "app.name", "description": "app.description"} {
		re := regexp.MustCompile(`(?m)^(  "` + field + `": )"(?:[^"\\]|\\.)*"`)
		if !re.MatchString(s) {
			log.Fatalf("no %q line in the manifest", field)
		}
		s = re.ReplaceAllStringFunc(s, func(l string) string { return re.FindStringSubmatch(l)[1] + strconv.Quote(lang.T(key, nil)) })
	}
	if err := os.WriteFile("holyarrs-plugin.json", []byte(s), 0o644); err != nil {
		log.Fatal(err)
	}
	if raw, err := os.ReadFile("README.md"); err == nil {
		_, rest, _ := strings.Cut(string(raw), "\n")
		if err := os.WriteFile("README.md", []byte("# "+lang.T("app.name", nil)+"\n"+rest), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
