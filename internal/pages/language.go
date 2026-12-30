package pages

import (
	"bytes"
	"strings"

	"taste/internal/hook"
	"taste/internal/lang"
	"taste/internal/model"
)

const unchosen = `taste.choice="";` // the place in the page for the language its person chose

// textsOf gives the script with all English texts, the languages that can be chosen, and room for the one that was.
func textsOf() []byte {
	var there [][2]string
	for _, l := range lang.There() {
		there = append(there, [2]string{l.Code, l.Name})
	}
	return bytes.Join([][]byte{script("taste.languages=", there, ";").Body, []byte(unchosen), script("taste.texts=", lang.All(), ";").Body}, nil)
}

// chosen is the page with the language who chose, where they chose one.
func (s *Pages) chosen(page []byte, who string) []byte {
	if who == "" {
		return page
	}
	p, err := s.Store.Read(who)
	if err != nil || !lang.Has(p.Language) { // the page opens all the same, in the browser's language
		return page
	}
	return bytes.Replace(page, []byte(unchosen), script("taste.choice=", p.Language, ";").Body, 1)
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
	return s.save(who, op, func(p *model.Profile) { p.Language = code })
}
