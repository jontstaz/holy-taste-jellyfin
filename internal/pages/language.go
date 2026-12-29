package pages

import (
	"bytes"
	"context"
	"strings"

	"taste/internal/hook"
	"taste/internal/lang"
	"taste/internal/model"
)

const nobody = `taste.people=[];` // the place in the page for what is known about who may be looking

// textsOf gives the script with all English texts, the languages that can be chosen, and room for who may be looking.
func textsOf() []byte {
	var there [][2]string
	for _, l := range lang.There() {
		there = append(there, [2]string{l.Code, l.Name})
	}
	return bytes.Join([][]byte{script("taste.languages=", there, ";").Body, []byte(nobody), script("taste.texts=", lang.All(), ";").Body}, nil)
}

// chosen is the page with what it needs to find out who is looking, and which language each of them chose. ctx says how long it may take.
func (s *Pages) chosen(ctx context.Context, page []byte) []byte {
	people := s.others(ctx) // first, because the rest should be as new as can be
	var all []byte
	for _, x := range []struct {
		name  string
		value any
	}{{"people", list(people)}, {"languageOf", s.speak()}, {"back", s.handOver()}, {"last", s.lastIn()}} {
		all = append(all, script("taste."+x.name+"=", x.value, ";").Body...)
	}
	return bytes.Replace(page, []byte(nobody), all, 1)
}

// words is the file of one language, such as words-pl.js. It holds only the texts that language has.
func words(file string) hook.File {
	code, ok := strings.CutSuffix(strings.TrimPrefix(file, "words-"), ".js")
	if !ok || !lang.Has(code) {
		return hook.File{Status: 404}
	}
	end := ",false);"
	for _, l := range lang.There() {
		if l.Code == code && l.RTL {
			end = ",true);"
		}
	}
	return script(`taste.speak("`+code+`",`, lang.Words(code), end)
}

// choose saves which language the page should speak; "" goes by the browser again.
func (s *Pages) choose(op, who, code string) reply {
	if code != "" && !lang.Has(code) {
		return no("app.trouble")
	}
	r := s.save(who, op, func(p *model.Profile) { p.Language = code })
	if r.ok {
		s.mu.Lock()
		s.at(who).language = &code
		s.mu.Unlock()
	}
	return r
}
