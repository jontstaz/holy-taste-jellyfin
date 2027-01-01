package pages

import (
	"cmp"
	"encoding/json"
	"hash/maphash"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"taste/internal/importer"
	"taste/internal/model"
	"taste/internal/queue"
	"taste/internal/store"
)

// state is all the page draws from. Its shape is fixed in docs/contract.md; testdata/state.json is an example.
type state struct {
	Today     string            `json:"today"`
	Building  bool              `json:"building"`
	Notice    string            `json:"notice"`
	Who       string            `json:"who"`
	Owner     bool              `json:"owner"`
	Side      string            `json:"side"`
	Sides     []string          `json:"sides"` // the parts HolyArrs has switched on, without those hidden from this person
	First     bool              `json:"first"`
	Offer     bool              `json:"offer"` // too few picks and answers: the page offers the list of the first visit again
	Day       day               `json:"day"`
	Shows     map[string]show   `json:"shows"`
	Answers   map[string]answer `json:"answers"`
	Want      []string          `json:"want"`
	Next      []nextCard        `json:"next"`
	Requested map[string]string `json:"requested"`
	Mine      []string          `json:"mine"`
	Undo      bool              `json:"undo"`
	Later     bool              `json:"later"` // names in the page's language, or what Plex says, are still on their way
	Place     model.Place       `json:"place"`
	Plex      plexState         `json:"plex"`
	Jellyfin  jellyfinState     `json:"jellyfin"`
	Scrob     scrobState        `json:"scrob"`
	Popular   any               `json:"popular,omitempty"` // a list while First or Offer, else nothing
	Import    *importer.Waiting `json:"import"`
	Turn      int64             `json:"turn"` // grows with each state, so that the page can tell when one arrives too late
}

type day struct {
	Cards   []model.Card `json:"cards"`
	Rows    []model.Row  `json:"rows"`
	Cur     int          `json:"cur"`
	Skipped []string     `json:"skipped"`
	Fresh   bool         `json:"fresh"`
	Date    string       `json:"date"` // older than Today when nothing new was found since
}

type show struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"` // empty when nobody knows it
	Year     int    `json:"year"`
	Seasons  int    `json:"seasons"`
	Minutes  int    `json:"minutes"`
	Overview string `json:"overview"`
	Poster   string `json:"poster"`
	Backdrop string `json:"backdrop"`
	Library  bool   `json:"library"`
	Seen     int    `json:"seen"`
	Total    int    `json:"total"`
	Binged   bool   `json:"binged"`

	IMDb   float64 `json:"imdb"` // 0 when not known, and so is Raters
	Raters int     `json:"raters"`
}

type answer struct {
	Answer     model.Answer `json:"answer"`
	From       string       `json:"from"`
	Note       string       `json:"note"`
	Understood []string     `json:"understood"`
}

type plexState struct {
	Configured bool         `json:"configured"`
	Connected  bool         `json:"connected"`
	Code       string       `json:"code"`
	Problem    string       `json:"problem"`
	Unmatched  int          `json:"unmatched"`
	Checked    string       `json:"checked"` // empty before the first time
	Servers    []plexServer `json:"servers"`
	Allow      string       `json:"allow"` // the line for HolyArrs with the names of all servers, when Plex named them; for the owner
}

func empty(d model.Day) bool { return len(d.Cards)+len(d.Rows) == 0 }

// details gives what is known about a title without asking anyone.
func (s *Pages) details(id string) model.Show {
	d, _ := s.Shows.Peek(id)
	d.TMDB, d.Kind = id, model.Kind(id)
	if d.Name == "" {
		s.mu.Lock()
		d.Name = s.names[id]
		s.mu.Unlock()
	}
	d.Rating, d.Raters = s.Ratings.Of(d.IMDb)
	return d
}

// state puts together what the page needs to draw one side of p. It speaks of that side's titles, and of those of the other
// side that a card or a row names as its reason.
func (s *Pages) state(p model.Profile, at seat, building bool) state {
	turn := s.sent.next(s.now())
	if now, err := s.Store.Read(at.who); err == nil {
		p = now // read after the number was taken: so nothing in a state is older than in one with a lower number
	}
	s.mu.Lock()
	owned, popular := s.owned, s.popular[at.side]
	also := slices.Concat(s.on(at).found, s.on(at).touched)
	tried, reading := !s.on(at).tried.IsZero(), s.at(at.who).plexWanted || s.at(at.who).reading || s.at(at.who).jfWanted || s.at(at.who).jfReading || s.at(at.who).scrobWanted || s.at(at.who).scrobReading
	s.mu.Unlock()
	here, sides, hidden := func(id string) bool { return model.Kind(id) == at.side }, s.sidesOf(at.who), s.hidden(at.who)

	d, waiting := p.On(at.side).Day, s.importFor(at.who)
	out := state{Today: queue.Today(s.now(), p.Zone), Building: building, Who: at.who, Owner: at.who == store.Owner, Side: at.side, Sides: sides, First: s.first(p, at.side), Offer: !building && s.offer(p, at.side, tried),
		Shows: map[string]show{}, Answers: map[string]answer{}, Requested: map[string]string{}, Undo: p.Undo != nil, Place: p.On(at.side).Place, Import: waiting, Turn: turn,
		Day:  day{Cards: list(slices.Clone(d.Cards)), Rows: []model.Row{}, Cur: min(max(d.Cur, 0), len(d.Cards)), Skipped: list(slices.Sorted(maps.Keys(d.Skipped))), Fresh: d.Fresh && !building, Date: d.Date},
		Plex: s.plexState(p, at.who), Jellyfin: s.jellyfinState(p, at.who), Scrob: s.scrobState(p, at.who)}
	out.Place.Rails = list(out.Place.Rails)
	out.Place.Taps = list(out.Place.Taps)
	out.Later = !out.First && len(s.nameless(p, s.onPage(p, at))) > 0 // the posters of a first visit keep the names they came up with
	if out.First || out.Offer {                                       // with the offer too, so that the list opens at once
		out.Popular = list(choice(p, at.side, popular))
	}

	use := func(ids ...string) {
		for _, id := range ids {
			if _, there := out.Shows[id]; there || id == "" || slices.Contains(hidden, model.Kind(id)) { // a reason can be on a hidden side
				continue
			}
			d, w := s.details(id), p.Watched[id]
			if owned != nil {
				d.InLibrary = owned[id] // newer than the kept details
			}
			if speaks(p) != "" {
				local, _ := s.Shows.Words(speaks(p), id)
				d.Name, d.Overview = cmp.Or(local.Name, d.Name), cmp.Or(local.Overview, d.Overview)
			}
			out.Shows[id] = show{ID: id, Kind: d.Kind, Name: d.Name, Year: d.Year, Seasons: d.Seasons, Minutes: d.Minutes, Overview: d.Overview, Poster: d.Poster, Backdrop: d.Backdrop, Library: d.InLibrary, Seen: w.Seen, Total: w.Total, Binged: w.Binged, IMDb: d.Rating, Raters: d.Raters}
		}
	}
	cards := func(l []model.Card) {
		for _, c := range l {
			use(c.TMDB)
			use(c.Because...)
		}
	}
	cards(d.Cards)
	for i, c := range out.Day.Cards {
		if queue.Untrue(&p, c) { // the queue passes over it, but its small picture can still be pressed
			out.Day.Cards[i].Kind = "pick"
		}
	}
	for _, r := range d.Rows {
		r.Items = list(r.Items)
		cards(r.Items)
		out.Day.Rows = append(out.Day.Rows, r)
	}
	use(out.Day.Skipped...)
	use(popularOf(out)...)
	use(also...)
	use(out.Place.Open)
	use(out.Place.Taps...)
	if waiting != nil {
		for _, i := range waiting.Items {
			use(i.ID)
		}
	}
	for id, what := range p.Requested {
		if here(id) {
			use(id)
			out.Requested[id] = what
		}
	}
	for id := range p.Entries {
		if here(id) {
			use(id)
		}
	}
	for id, w := range p.Watched {
		if here(id) && w.Seen > 0 {
			use(id)
		}
	}
	out.Want, out.Next = s.listOf(p, at.side)
	out.Later = out.Later || reading && len(out.Want) > fewToWatch // what was watched lately decides what to watch next
	for _, c := range out.Next {
		use(c.Because...)
	}
	for id := range out.Shows {
		if e, there := p.Entries[id]; there {
			out.Answers[id] = answer{Answer: e.Answer, From: e.From, Note: e.Note, Understood: s.understood(p, id, e.Note)}
		}
	}
	out.Mine = mine(p, at.side, out.Shows)
	return out
}

// understood gives the words of a note that count for the picks.
func (s *Pages) understood(p model.Profile, id, note string) []string {
	if note == "" {
		return []string{}
	}
	_, words := s.note(s.details(id), p.Entries[id].Answer, note)
	return list(words)
}

// part is a state for a page that has most of it already: Shows and Answers hold only what is new or different there, and
// nothing in place of what is gone.
type part struct {
	state
	Part    bool               `json:"part"`
	Shows   map[string]*show   `json:"shows"`
	Answers map[string]*answer `json:"answers"`
}

// sent remembers what the last pages got. Each state has a number, which goes along with it and is made of its shows and
// answers, and with its next action the page says which one it has. So whatever got lost or came late, a part can only be
// made for what the page really has.
type sent struct {
	mu    sync.Mutex
	pages []has // the one that got something last at the end
	turn  int64
}

// next numbers the states. The number is the time in microseconds, so that it goes on growing after a restart.
func (s *sent) next(now time.Time) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turn = max(s.turn+1, now.UnixMicro())
	return s.turn
}

// has is what one page has, as a hash of each title and each answer.
type has struct {
	nr             int64
	at             seat
	shows, answers map[string]uint64
}

const manyPages = 20

// less gives what a page needs to have all of now, and its number: a part, when it is known what the page has, else everything.
func (s *sent) less(now state, have int64) (any, int64) {
	next := has{at: seat{now.Who, now.Side}, shows: hashes(now.Shows), answers: hashes(now.Answers)}
	next.nr = int64(hash([]any{now.Who, now.Side, next.shows, next.answers})>>11 | 1) // JavaScript knows whole numbers up to 53 bits. 0 is no state
	var old has
	s.mu.Lock()
	if i := slices.IndexFunc(s.pages, func(h has) bool { return h.nr == have }); i >= 0 {
		old = s.pages[i]
		s.pages = slices.Delete(s.pages, i, i+1) // the page is about to have the new one
	}
	s.pages = append(s.pages, next)
	s.pages = s.pages[max(0, len(s.pages)-manyPages):]
	s.mu.Unlock()
	if old.at != next.at {
		return now, next.nr
	}
	return part{now, true, changed(now.Shows, old.shows, next.shows), changed(now.Answers, old.answers, next.answers)}, next.nr
}

var seed = maphash.MakeSeed()

// hash is made of what is really sent of v.
func hash(v any) uint64 {
	raw, _ := json.Marshal(v) // it is encoded once more to be sent, and an error shows there
	return maphash.Bytes(seed, raw)
}

func hashes[T any](m map[string]T) map[string]uint64 {
	out := make(map[string]uint64, len(m))
	for id, v := range m {
		out[id] = hash(v)
	}
	return out
}

// changed gives what is in now and wasn't the same before, and nil for what is gone.
func changed[T any](now map[string]T, before, after map[string]uint64) map[string]*T {
	out := map[string]*T{}
	for id, v := range now {
		if was, there := before[id]; !there || was != after[id] {
			out[id] = &v
		}
	}
	for id := range before {
		if _, there := now[id]; !there {
			out[id] = nil
		}
	}
	return out
}

func popularOf(s state) []string { l, _ := s.Popular.([]string); return l }

// list is l, but never nothing: the page goes through every list.
func list[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}

// mine gives everything of a side that was watched or rated: unrated first, then loved, liked, didn't like, not for me; by name in each group.
func mine(p model.Profile, side string, shows map[string]show) []string {
	group := map[model.Answer]int{model.Loved: 1, model.Liked: 2, model.Disliked: 3, model.Dropped: 3, model.NotForMe: 4}
	out := []string{}
	for id := range shows {
		if a := p.Entries[id].Answer; model.Kind(id) == side && (a.Rated() || a == model.Still || p.Watched[id].Seen > 0) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(group[p.Entries[a].Answer]-group[p.Entries[b].Answer], strings.Compare(strings.ToLower(shows[a].Name), strings.ToLower(shows[b].Name)), strings.Compare(a, b))
	})
	return out
}
