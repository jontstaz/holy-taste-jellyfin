// Command words helps to translate. docs/translate.md says how to use it.
//
//	go run ./tools/words            how much there is to translate, and for every language what is missing and what is wrong
//	go run ./tools/words de         one language: what is missing, and what is wrong
//	go run ./tools/words start de   writes what is missing into its files, in English, ready to be translated
//	go run ./tools/words terms ../HolyArrs-Languages/languages de
//	                                what HolyArrs calls the same things, beside our texts, and names of places that differ
package main

import (
	"cmp"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"taste/internal/lang"
	"taste/internal/lang/check"
)

const folder = "internal/lang"

func main() {
	log.SetFlags(0)
	if _, err := os.Stat(folder + "/languages.json"); err != nil {
		log.Fatal("run this in the addon's own folder, where go.mod is")
	}
	wrong := false
	switch args := os.Args[1:]; {
	case len(args) == 0:
		sizes()
		for _, l := range lang.Known() {
			if _, err := os.Stat(folder + "/" + l.Code); err == nil {
				lacking := missing(l.Code)
				fmt.Printf("%-7s %-24s %s\n", l.Code, l.Name, counted(len(lacking)))
			}
		}
		wrong = problems("")
	case len(args) == 1:
		for _, m := range missing(args[0]) {
			fmt.Printf("%s: %s\n    %s\n", m.File, m.Key, m.English)
			if m.For != "" {
				fmt.Printf("    for %s\n", m.For)
			}
			if m.Room > 0 {
				fmt.Printf("    room for %d letters\n", m.Room)
			}
			if m.Note != "" {
				fmt.Printf("    %s\n", m.Note)
			}
		}
		fmt.Printf("%s: %s\n", args[0], counted(len(missing(args[0]))))
		wrong = problems(args[0])
	case len(args) == 2 && args[0] == "start":
		n, err := check.Fill(folder, args[1])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%d texts added to %s/%s, in English. Translate them there, then run: go run ./tools/words %s\n", n, folder, args[1], args[1])
	case len(args) == 3 && args[0] == "terms":
		wrong = terms(args[1], args[2])
	default:
		log.Fatal("go run ./tools/words [language], go run ./tools/words start <language>, or go run ./tools/words terms <folder of HolyArrs' languages> <language>")
	}
	if wrong {
		os.Exit(1)
	}
}

// sizes prints how much there is to translate.
func sizes() {
	l, err := check.Size(os.DirFS(folder))
	if err != nil {
		log.Fatal(err)
	}
	all := check.Amount{File: "in all"}
	for _, a := range l {
		fmt.Printf("%-14s %4d texts %5d words\n", a.File, a.Texts, a.Words)
		all.Texts, all.Words = all.Texts+a.Texts, all.Words+a.Words
	}
	fmt.Printf("%-14s %4d texts %5d words\n\n", all.File, all.Texts, all.Words)
}

func missing(code string) []check.Lacking {
	l, err := check.Missing(os.DirFS(folder), code)
	if err != nil {
		log.Fatal(err)
	}
	return l
}

func counted(n int) string {
	if n == 0 {
		return "everything is there"
	}
	return fmt.Sprintf("%d missing, shown in English", n)
}

// terms prints the words that HolyArrs has too, those that differ first. A wrong name of a place is a problem.
func terms(theirs, code string) bool {
	l, wrong, err := check.Terms(os.DirFS(folder), os.DirFS(theirs), code)
	if err != nil {
		log.Fatal(err)
	}
	for _, same := range []bool{false, true} {
		fmt.Println(map[bool]string{false: "Not the same as in HolyArrs. Take its word, unless this one has to end differently or stands for something else:", true: "\nThe same:"}[same])
		for _, t := range l {
			if t.Same == same {
				fmt.Printf("  %-28s %-26s HolyArrs: %-30s ours: %s\n", t.Key, t.English, t.Theirs, cmp.Or(t.Ours, "not translated yet"))
			}
		}
	}
	fmt.Println()
	for _, p := range wrong {
		fmt.Println(p)
	}
	return len(wrong) > 0
}

// problems prints what is wrong with one language, or with all.
func problems(code string) bool {
	found, err := check.Look(os.DirFS(folder))
	if err != nil {
		log.Fatal(err)
	}
	if code != "" {
		found = slices.DeleteFunc(found, func(p check.Problem) bool { return !strings.HasPrefix(p.File, code+"/") })
	}
	for _, p := range found {
		fmt.Println(p)
	}
	return len(found) > 0
}
