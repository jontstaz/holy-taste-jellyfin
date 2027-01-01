package pages

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"taste/internal/holyarrs"
	"taste/internal/hook"
	"taste/internal/model"
	"taste/internal/queue"
)

// action is one click. docs/contract.md says what each needs.
type action struct {
	Do     string       `json:"do"`
	ID     string       `json:"id"`
	Answer model.Answer `json:"answer"`
	N      *int         `json:"n"`
	Text   string       `json:"text"`
	Place  *model.Place `json:"place"`
	What   string       `json:"what"`
	Words  string       `json:"words"`
	Zone   string       `json:"zone"`
	Speaks string       `json:"lang"` // with state: the language of the page
	Loved  []string     `json:"loved"`
	Lang   string       `json:"language"` // a code such as pl; empty: the browser's
	Quiet  bool         `json:"quiet"`
	Again  bool         `json:"again"` // with a place: the page is about to open itself anew
	Open   bool         `json:"open"`  // with state: the page or this side of it was just opened, and doesn't only look how things are

	Who  string `json:"-"`    // who sent it: HolyArrs says so, never the page
	Side string `json:"side"` // for which side; empty: the one looked at last
	Have int64  `json:"have"` // the number of the state this page has, see sent
}

func (a action) at() seat { return seat{a.Who, a.Side} }

// reply is what came of it. The state is added when it is sent, so a repeated answer never takes the page back in time.
type reply struct {
	ok     bool
	say    string // a text key
	notice string
	more   map[string]any
}

var yes = reply{ok: true}

// no refuses, with the text key of the reason for people.
func no(key string) reply { return reply{say: key} }

// replies remembers what came of the last actions, by who sent them and their op, so asking twice does nothing twice.
type replies struct {
	mu   sync.Mutex
	kept map[string]*kept
	line []string
}

type kept struct {
	done  chan struct{}
	reply reply
}

func (r *replies) once(ctx context.Context, op string, f func() reply) reply {
	r.mu.Lock()
	k, again := r.kept[op]
	if !again {
		if r.kept == nil {
			r.kept = map[string]*kept{}
		}
		k = &kept{done: make(chan struct{})}
		r.kept[op], r.line = k, append(r.line, op)
		if len(r.line) > 200 {
			delete(r.kept, r.line[0])
			r.line = r.line[1:]
		}
	}
	r.mu.Unlock()
	if !again {
		k.reply = f()
		close(k.done)
	}
	select {
	case <-k.done:
		return k.reply
	case <-ctx.Done():
		return no("app.trouble")
	}
}

var actionFile = regexp.MustCompile(`\Aa/([A-Za-z0-9_-]{1,64})/([^/]+)\.js\z`)

// act does what a file name asks for, as the person HolyArrs says is looking, and answers with a script.
func (s *Pages) act(ctx context.Context, file, who string) hook.File {
	part := actionFile.FindStringSubmatch(file)
	if part == nil {
		return hook.File{Status: 404}
	}
	op, r := part[1], no("app.trouble")
	var a action
	if raw, err := base64.RawURLEncoding.DecodeString(part[2]); err == nil && len(raw) <= 32<<10 && json.Unmarshal(raw, &a) == nil {
		if r = no(s.seated(&a, who)); r.say == "" {
			s.Shows.Attend()
			r = s.replies.once(ctx, who+" "+op, func() reply { return s.do(ctx, op, a) })
		}
	}
	out := map[string]any{"ok": r.ok}
	maps.Copy(out, r.more)
	if !r.ok {
		out["say"] = r.say
	} else if !a.Quiet {
		building := s.building(a.at()) // before the profile: the page stops asking once this is false, so it must have the new day by then
		if p, err := s.Store.Read(a.Who); err == nil {
			now := s.state(p, a.at(), building)
			now.Notice = r.notice
			out["state"], out["nr"] = s.sent.less(now, a.Have)
		}
	}
	return script(`taste.reply("`+op+`",`, out, ");")
}

// save changes someone's profile. The same op twice changes it once, also after a restart.
func (s *Pages) save(who, op string, f func(p *model.Profile)) reply {
	_, err := s.Store.Change(who, op, func(p *model.Profile) error { f(p); return nil })
	return saved(err)
}

func saved(err error) reply {
	if err != nil {
		log.Printf("could not save: %v", err)
		return no("app.trouble")
	}
	return yes
}

// known says whether the page can have got this title from us.
func (s *Pages) known(p model.Profile, id string) bool {
	if !model.IsID(id) {
		return false
	}
	_, answered := p.Entries[id]
	_, watched := p.Watched[id]
	return answered || watched || slices.Contains(today(p, model.Kind(id)), id) || s.details(id).Name != ""
}

// today lists the titles of a side's day.
func today(p model.Profile, side string) (ids []string) {
	d := p.On(side).Day
	for _, c := range d.Cards {
		ids = append(ids, c.TMDB)
	}
	for _, r := range d.Rows {
		for _, c := range r.Items {
			ids = append(ids, c.TMDB)
		}
	}
	return ids
}

func letters(text string) int { return utf8.RuneCountInString(text) }

func (s *Pages) do(ctx context.Context, op string, a action) reply {
	p, err := s.Store.Read(a.Who)
	if err != nil {
		log.Printf("could not read the profile: %v", err)
		return no("app.trouble")
	}
	bad, now, at := no("app.trouble"), s.now(), a.at()
	its := seat{a.Who, model.Kind(a.ID)} // the side the title is on. A card can name one of the other side as its reason
	switch a.Do {
	case "answer", "clear", "note", "requested":
		if !s.known(p, a.ID) {
			return bad
		}
		s.touch(at, a.ID)
	}
	switch a.Do {
	case "state":
		return s.hello(ctx, at, p, a)
	case "answer":
		if a.Answer != model.Want && a.Answer != model.Still && !a.Answer.Rated() {
			return bad
		}
		r := s.save(a.Who, op, func(p *model.Profile) { queue.Answer(p, a.ID, a.Answer, now) })
		if r.ok && empty(p.On(its.side).Day) && !a.Quiet {
			s.ask(its, true) // there is something to go on now
		}
		s.detailsNow(a.ID)
		s.ahead(its, false)
		wake(s.warm)
		return r
	case "skip":
		if !slices.ContainsFunc(p.On(its.side).Day.Cards, func(c model.Card) bool { return c.TMDB == a.ID }) {
			return bad
		}
		return s.save(a.Who, op, func(p *model.Profile) { queue.Skip(p, a.ID) })
	case "undo":
		r := s.undo(op, a.Who, a.ID)
		s.ahead(at, false)
		return r
	case "go":
		if a.N == nil || *a.N < 0 || *a.N >= len(p.On(at.side).Day.Cards) {
			return bad
		}
		return s.save(a.Who, op, func(p *model.Profile) { queue.Go(p, at.side, *a.N) })
	case "note":
		if letters(a.Text) > 1000 {
			return bad
		}
		r := s.save(a.Who, op, func(p *model.Profile) { setNote(p, a.ID, a.Text, now) })
		if r.ok {
			r.more = map[string]any{"understood": s.understood(p, a.ID, a.Text)}
		}
		return r
	case "clear":
		r := s.save(a.Who, op, func(p *model.Profile) { queue.Clear(p, a.ID) })
		s.ahead(its, false)
		return r
	case "place":
		return s.place(at, a)
	case "language":
		return s.choose(op, a.Who, a.Lang)
	case "new-picks":
		s.ask(at, true)
		return yes
	case "requested":
		if a.What == "" || letters(a.What) > 1000 {
			return bad
		}
		return s.save(a.Who, op, func(p *model.Profile) { p.Requested[a.ID] = a.What })
	case "search":
		return s.search(ctx, at, p, a.Words)
	case "first":
		return s.firstTaps(op, at, p, a.Loved, now)
	case "import-add":
		return s.addEarlier(op, a.Who, now)
	case "plex-start":
		return s.startPlex(ctx, a.Who, p)
	case "plex-check":
		return s.checkPlex(ctx, a.Who, p)
	case "plex-now":
		s.wantPlex(a.Who)
		return yes
	case "plex-disconnect":
		return s.disconnect(op, a.Who)
	case "jellyfin-start":
		return s.startJellyfin(ctx, a.Who, p)
	case "jellyfin-check":
		return s.checkJellyfin(ctx, a.Who, p)
	case "jellyfin-now":
		s.wantJellyfin(a.Who)
		return yes
	case "jellyfin-disconnect":
		return s.disconnectJellyfin(op, a.Who)
	case "scrob-start":
		return s.startScrob(ctx, a.Who, p)
	case "scrob-check":
		return s.checkScrob(ctx, a.Who, p)
	case "scrob-now":
		s.wantScrob(a.Who)
		return yes
	case "scrob-disconnect":
		return s.disconnectScrob(op, a.Who)
	}
	return bad
}

var errOther = errors.New("the last thing done was about something else")

// undo takes back the last thing done, on whichever side that was. With a title's id only if it was about that title: in
// another tab something else may have been saved since the message with Undo came up.
func (s *Pages) undo(op, who, id string) reply {
	_, err := s.Store.Change(who, op, func(p *model.Profile) error {
		if id != "" && (p.Undo == nil || p.Undo.TMDB != id) {
			return errOther
		}
		queue.Undo(p)
		return nil
	})
	if errors.Is(err, errOther) {
		return no("line.undo_late")
	}
	return saved(err)
}

// touch keeps a title in the state for a while after its answer is gone, because the page may still show it.
func (s *Pages) touch(at seat, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.on(at)
	m.touched = append(slices.DeleteFunc(m.touched, func(x string) bool { return x == id }), id)
	m.touched = m.touched[max(0, len(m.touched)-50):]
}

func setNote(p *model.Profile, id, text string, now time.Time) {
	e, had := p.Entries[id]
	if !had {
		e = model.Entry{At: now, From: "page"}
	}
	if e.Note = text; text == "" && e.Answer == "" {
		delete(p.Entries, id)
		return
	}
	p.Entries[id] = e
}

func (s *Pages) search(ctx context.Context, at seat, p model.Profile, words string) reply {
	words = strings.TrimSpace(words)
	if letters(words) > 200 {
		return no("app.trouble")
	}
	ids := []string{}
	if words != "" {
		cx, stop := context.WithTimeout(ctx, s.patience)
		defer stop()
		found, err := s.Shows.Search(cx, at.side, words)
		if errors.Is(err, holyarrs.ErrOff) {
			return no(off[at.side])
		}
		if err != nil {
			return no("line.search_away")
		}
		for _, f := range found {
			ids = append(ids, f.TMDB)
		}
		names, enough := context.WithTimeout(cx, time.Second)
		defer enough()
		s.nameNow(names, p, ids[:min(12, len(ids))])
	}
	s.mu.Lock()
	s.on(at).found = ids
	s.mu.Unlock()
	return reply{ok: true, more: map[string]any{"found": ids}}
}
