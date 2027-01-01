package pages

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"taste/internal/hook"
	"taste/internal/importer"
	"taste/internal/jellyfin"
	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/scrob"
	"taste/internal/store"
	"taste/internal/watch"
)

// Small stand-ins for the other parts, so these tests only look at this one.

type fakeShows struct {
	mu      sync.Mutex
	full    map[string]model.Show // what HolyArrs knows
	kept    map[string]model.Show // what Peek gives
	owned   map[string]bool
	explore []string // of both kinds, as the next
	known   []string
	parts   []string // what HolyArrs has switched on
	warmed  []string
	named   []string               // whose IMDb id was asked for
	imdb    map[string]string      // the ids HolyArrs knows
	polish  map[string]model.Words // what HolyArrs has in Polish; the only language it knows here
	spoken  map[string]model.Words // what of it was asked for
	now     []string               // asked for at once, while a page waits
	first   []string               // titles whose details went before all others
	block   chan struct{}          // when set, every call waits for it
	asked   int
}

func (f *fakeShows) wait(ctx context.Context) error {
	f.mu.Lock()
	b := f.block
	f.asked++
	f.mu.Unlock()
	if b == nil {
		return ctx.Err()
	}
	select {
	case <-b:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeShows) Show(ctx context.Context, id string) (model.Show, error) {
	if err := f.wait(ctx); err != nil {
		return model.Show{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.full[id]
	if !ok {
		return s, errors.New("unknown")
	}
	f.keep(s)
	return s, nil
}

func (f *fakeShows) ShowNow(ctx context.Context, id string) (model.Show, error) {
	f.mu.Lock()
	f.first = append(f.first, id)
	f.mu.Unlock()
	return f.Show(ctx, id)
}

func (f *fakeShows) keep(s model.Show) {
	f.kept[s.TMDB] = s
	for _, id := range s.Similar {
		if _, ok := f.kept[id]; !ok {
			f.kept[id] = bare(f.full[id])
		}
	}
}

func bare(s model.Show) model.Show {
	return model.Show{TMDB: s.TMDB, Kind: s.Kind, Name: s.Name, Year: s.Year, Poster: s.Poster}
}

func (f *fakeShows) Peek(id string) (model.Show, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.kept[id]
	return s, ok
}

func (f *fakeShows) Warm(_ context.Context, ids []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.warmed = append(f.warmed, ids...)
}

func (f *fakeShows) Identify(_ context.Context, ids []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.named = append(f.named, ids...)
	for _, id := range ids {
		s := f.kept[id]
		s.IMDb = f.imdb[id]
		f.kept[id] = s
	}
}

func (f *fakeShows) Words(lang, id string) (model.Words, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w, ok := f.spoken[id]
	return w, ok && lang == "pl"
}

func (f *fakeShows) Translate(ctx context.Context, lang string, ids []string) {
	if f.wait(ctx) != nil || lang != "pl" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.spoken == nil {
		f.spoken = map[string]model.Words{}
	}
	for _, id := range ids {
		f.spoken[id] = f.polish[id]
	}
}

func (f *fakeShows) TranslateNow(ctx context.Context, lang string, ids []string) {
	f.mu.Lock()
	f.now = append(f.now, ids...)
	f.mu.Unlock()
	f.Translate(ctx, lang, ids)
}

// fakeRatings are what IMDb says, by its own ids. Only what was looked up is known.
type fakeRatings struct {
	mu    sync.Mutex
	all   map[string]float64 // each from 1000 people
	known map[string]float64
}

func (f *fakeRatings) Work(context.Context) {}
func (f *fakeRatings) Learn(ids []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		if x := f.all[id]; x > 0 {
			f.known[id] = x
		}
	}
}
func (f *fakeRatings) Of(id string) (float64, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if x := f.known[id]; x > 0 {
		return x, 1000
	}
	return 0, 0
}

// arrive is the moment everything asked for in the background is there.
func (f *fakeShows) arrive() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range f.warmed {
		if s, ok := f.full[id]; ok {
			f.keep(s)
		}
	}
}

func (f *fakeShows) Owned(ctx context.Context) (map[string]bool, error) {
	return maps.Clone(f.owned), f.wait(ctx)
}

func (f *fakeShows) list(ctx context.Context, ids []string) ([]model.Show, error) {
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.Show
	for _, id := range ids {
		if _, ok := f.kept[id]; !ok {
			f.kept[id] = bare(f.full[id])
		}
		out = append(out, f.kept[id])
	}
	return out, nil
}

func only(kind string, ids []string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return model.Kind(id) != kind })
}

func (f *fakeShows) Explore(ctx context.Context, kind string) ([]model.Show, error) {
	return f.list(ctx, only(kind, f.explore))
}
func (f *fakeShows) WellKnown(ctx context.Context, kind string) ([]model.Show, error) {
	return f.list(ctx, only(kind, f.known))
}
func (f *fakeShows) Users(context.Context) ([]model.Account, error) {
	return nil, errors.New("no names")
}                                                            // see named
func (f *fakeShows) Parts(context.Context) ([]string, error) { return f.parts, nil }
func (f *fakeShows) Attend()                                 {}

func (f *fakeShows) Search(ctx context.Context, kind, words string) ([]model.Show, error) {
	var ids []string
	for id, s := range f.full {
		if s.Kind == kind && strings.Contains(strings.ToLower(s.Name), strings.ToLower(words)) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return f.list(ctx, ids)
}

const (
	home = "http://plex:32400"
	box  = "http://box.example.com:13400"
	safe = "https://203-0-113-4.abc.plex.direct:13400"
)

type fakePlex struct {
	mu        sync.Mutex
	addresses []string // home unless it says more
	token     string   // given once the code was typed
	shows     []plex.Show
	err       error
	reads     int
	starts    int   // codes asked for
	noCode    error // why there is none

	look   func(ctx context.Context, address string) error // what Check gives, else all is well
	server func(address string) (plex.Access, error)       // what ServerToken gives, else a good answer
	check  func()                                          // runs while a code is being checked
	read   func(ctx context.Context)                       // runs while the server is being read
	each   func(address string) ([]plex.Show, error)       // what a server says, else shows and err
	keys   []plex.Key                                      // what the servers were read with
	named  func() ([]plex.Server, error)                   // what plex.tv says there is, for an empty list of addresses
	open   func(s plex.Server) (string, error)             // what Open gives, else the first way
	apply  func(p *model.Profile)                          // what a reading changes besides
}

func (f *fakePlex) Servers() []string {
	if f.addresses == nil {
		return []string{home}
	}
	return f.addresses
}

func (f *fakePlex) Check(ctx context.Context, _ plex.Identity, address string) error {
	if f.look != nil {
		return f.look(ctx, address)
	}
	return nil
}

func (f *fakePlex) StartLink(context.Context, plex.Identity) (plex.Pin, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	return plex.Pin{ID: 7, Code: "K7QF", Until: noon.Add(15 * time.Minute)}, f.noCode
}

func (f *fakePlex) CheckLink(context.Context, plex.Identity, plex.Pin) (string, error) {
	if f.check != nil {
		f.check()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.token, nil
}

func (f *fakePlex) ServerToken(_ context.Context, _ plex.Identity, address, _ string) (plex.Access, error) {
	if f.server != nil {
		return f.server(address)
	}
	return plex.Access{Token: "SECRET-server", ID: "machine", Way: address}, nil
}

func (f *fakePlex) Named(context.Context, plex.Identity, string) ([]plex.Server, error) {
	if f.named != nil {
		return f.named()
	}
	return nil, nil
}

func (f *fakePlex) Open(_ context.Context, _ plex.Identity, s plex.Server) (string, error) {
	if f.open != nil {
		return f.open(s)
	}
	return s.Ways[0], nil
}

func (f *fakePlex) Read(ctx context.Context, _ plex.Identity, keys []plex.Key) (out []plex.Reading) {
	if f.read != nil {
		f.read(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	f.keys = append(f.keys, keys...)
	for _, k := range keys {
		r := plex.Reading{Address: k.Address, Shows: f.shows, Err: f.err}
		if f.each != nil {
			r.Shows, r.Err = f.each(k.Address)
		}
		out = append(out, r)
	}
	return out
}

// Apply is the real one. A title with no episodes at all (nil, not none) and a Total says that all of it was watched.
func (f *fakePlex) Apply(p *model.Profile, read []plex.Reading, now time.Time) {
	for i := range read {
		for j := range read[i].Shows {
			if s := &read[i].Shows[j]; s.Total > 0 && s.Seen == nil {
				s.Seen = watchedAll(s.Total, now)
			}
		}
	}
	if plex.Apply(p, read, now); f.apply != nil {
		f.apply(p)
	}
}

// watchedAll is n episodes watched at one moment: none of them follows another closely enough to have been ticked off by
// hand, so none counts as played for "what to watch next".
func watchedAll(n int, at time.Time) []watch.Episode {
	out := make([]watch.Episode, n)
	for i := range out {
		out[i] = watch.Episode{Season: 1, Number: i + 1, At: at}
	}
	return out
}

const jfHome = "http://jellyfin:8096"

// fakeJellyfin is a Jellyfin server: one address unless it says more, a code that works, and what it read.
type fakeJellyfin struct {
	mu        sync.Mutex
	addresses []string
	session   jellyfin.Session // given once the code was typed
	shows     []media.Show
	err       error
	reads     int
	starts    int   // codes asked for
	noCode    error // why there is none

	look  func(ctx context.Context, address string) (jellyfin.Info, error) // what Check gives, else a good answer
	check func()                                                           // runs while a code is being checked
	read  func(ctx context.Context)                                        // runs while the server is being read
	each  func(address string) ([]media.Show, error)                       // what a server says, else shows and err
	eachK func(key jellyfin.Key) ([]media.Show, error)                     // the same, by the key it was read with
	keys  []jellyfin.Key                                                   // what the servers were read with
	apply func(p *model.Profile)                                           // what a reading changes besides
}

func (f *fakeJellyfin) Servers() []string {
	if f.addresses == nil {
		return []string{jfHome}
	}
	return f.addresses
}

func (f *fakeJellyfin) Check(ctx context.Context, _ jellyfin.Identity, address string) (jellyfin.Info, error) {
	if f.look != nil {
		return f.look(ctx, address)
	}
	return jellyfin.Info{ID: "server-id", Name: "Home"}, nil
}

func (f *fakeJellyfin) StartLink(context.Context, jellyfin.Identity, string) (jellyfin.Code, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	return jellyfin.Code{Code: "QK7QF", Secret: "SECRET-secret", Until: noon.Add(10 * time.Minute)}, f.noCode
}

func (f *fakeJellyfin) CheckLink(context.Context, jellyfin.Identity, string, jellyfin.Code) (jellyfin.Session, error) {
	if f.check != nil {
		f.check()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.session, nil
}

func (f *fakeJellyfin) Read(ctx context.Context, _ jellyfin.Identity, keys []jellyfin.Key) (out []media.Reading) {
	if f.read != nil {
		f.read(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	f.keys = append(f.keys, keys...)
	for _, k := range keys {
		r := media.Reading{Address: k.Address, Shows: f.shows, Err: f.err}
		if f.each != nil {
			r.Shows, r.Err = f.each(k.Address)
		}
		if f.eachK != nil {
			r.Shows, r.Err = f.eachK(k)
		}
		out = append(out, r)
	}
	return out
}

// Apply is the real one. A title with no episodes at all (nil, not none) and a Total says that all of it was watched.
func (f *fakeJellyfin) Apply(p *model.Profile, read []media.Reading, now time.Time) {
	for i := range read {
		for j := range read[i].Shows {
			if s := &read[i].Shows[j]; s.Total > 0 && s.Seen == nil {
				s.Seen = watchedAll(s.Total, now)
			}
		}
	}
	if jellyfin.Apply(p, read, now); f.apply != nil {
		f.apply(p)
	}
}

const scrobHome = "http://scrob:7330"

// fakeScrob is a Scrob instance: one address unless it says more, a code that works, and what it read.
type fakeScrob struct {
	mu        sync.Mutex
	addresses []string
	session   scrob.Session // given once the code was approved
	shows     []media.Show
	err       error
	reads     int
	starts    int // codes asked for
	refreshes int
	noCode    error // why there is none

	look    func(ctx context.Context, address string) error    // what Check gives, else all is well
	check   func()                                             // runs while a code is being checked
	read    func(ctx context.Context)                          // runs while the server is being read
	each    func(address string) ([]media.Show, error)         // what a server says, else shows and err
	eachK   func(key scrob.Key) ([]media.Show, error)          // the same, by the key it was read with
	refresh func(address, token string) (scrob.Session, error) // what Refresh gives, else a new pair
	keys    []scrob.Key                                        // what the servers were read with
	apply   func(p *model.Profile)                             // what a reading changes besides
}

func (f *fakeScrob) Servers() []string {
	if f.addresses == nil {
		return []string{scrobHome}
	}
	return f.addresses
}

func (f *fakeScrob) Check(ctx context.Context, _ scrob.Identity, address string) error {
	if f.look != nil {
		return f.look(ctx, address)
	}
	return nil
}

func (f *fakeScrob) StartLink(context.Context, scrob.Identity, string) (scrob.Code, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	return scrob.Code{Device: "SECRET-device", User: "ABCD-EFGH", Link: "http://scrob:7330/link?code=ABCD-EFGH", Interval: 5 * time.Second, Until: noon.Add(15 * time.Minute)}, f.noCode
}

func (f *fakeScrob) CheckLink(context.Context, scrob.Identity, string, scrob.Code) (scrob.Session, error) {
	if f.check != nil {
		f.check()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.session, nil
}

func (f *fakeScrob) Refresh(_ context.Context, _ scrob.Identity, address, token string) (scrob.Session, error) {
	f.mu.Lock()
	f.refreshes++
	refresh := f.refresh
	f.mu.Unlock()
	if refresh != nil {
		return refresh(address, token)
	}
	return scrob.Session{Access: "SECRET-access-2", Refresh: "SECRET-refresh-2", Until: noon.Add(24 * time.Hour)}, nil
}

func (f *fakeScrob) Read(ctx context.Context, _ scrob.Identity, keys []scrob.Key) (out []media.Reading) {
	if f.read != nil {
		f.read(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	f.keys = append(f.keys, keys...)
	for _, k := range keys {
		r := media.Reading{Address: k.Address, Shows: f.shows, Err: f.err}
		if f.each != nil {
			r.Shows, r.Err = f.each(k.Address)
		}
		if f.eachK != nil {
			r.Shows, r.Err = f.eachK(k)
		}
		out = append(out, r)
	}
	return out
}

// Apply is the real one. A title with no episodes at all (nil, not none) and a Total says that all of it was watched.
func (f *fakeScrob) Apply(p *model.Profile, read []media.Reading, now time.Time) {
	for i := range read {
		for j := range read[i].Shows {
			if s := &read[i].Shows[j]; s.Total > 0 && s.Seen == nil {
				s.Seen = watchedAll(s.Total, now)
			}
		}
	}
	if scrob.Apply(p, read, now); f.apply != nil {
		f.apply(p)
	}
}

type fakeEarlier struct {
	w    *importer.Waiting
	done int
}

func (f *fakeEarlier) Find(context.Context) (*importer.Waiting, error) { return f.w, nil }
func (f *fakeEarlier) Add(p *model.Profile, w *importer.Waiting, now time.Time) {
	for _, i := range w.Items {
		p.Entries[i.ID] = model.Entry{Answer: i.Answer, At: now, From: "import"}
	}
}
func (f *fakeEarlier) Done() error { f.done++; f.w = nil; return nil }

// simplePick makes one card for each candidate that is similar to a loved show, and one row with the same.
func simplePick(p model.Profile, _ string, known map[string]model.Show, candidates []model.Show) ([]model.Card, []model.Row) {
	var cards []model.Card
	for _, c := range candidates {
		for id, e := range p.Entries {
			if e.Answer == model.Loved && slices.Contains(known[id].Similar, c.TMDB) {
				cards = append(cards, model.Card{TMDB: c.TMDB, Kind: "pick", Why: "loved", Because: []string{id}})
				break
			}
		}
	}
	if len(cards) == 0 {
		return nil, nil
	}
	return cards, []model.Row{{Key: "rows.binge", Items: cards}}
}

func simpleNote(_ model.Show, _ model.Answer, text string) (map[string]float64, []string) {
	if strings.Contains(text, "spy") {
		return nil, []string{"spy"}
	}
	return nil, nil
}

var noon = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

var ownersShows = seat{store.Owner, "show"}

type bench struct {
	*Pages
	t        *testing.T
	dir      string
	shows    *fakeShows
	plex     *fakePlex
	jellyfin *fakeJellyfin
	scrob    *fakeScrob
	early    *fakeEarlier
	rates    *fakeRatings
	mu       sync.Mutex
	at       time.Time
	n        atomic.Int32

	gate   sync.Mutex // while a test holds it, a day stays under construction
	builds atomic.Int32
}

// setup makes shows 1 to 60 and movies m1 to m60. Number n has n+20 and n+21 as similar ones.
func setup(t *testing.T) *bench {
	b := &bench{t: t, at: noon, plex: &fakePlex{}, jellyfin: &fakeJellyfin{}, scrob: &fakeScrob{}, early: &fakeEarlier{}, rates: &fakeRatings{all: map[string]float64{}, known: map[string]float64{}},
		dir:   t.TempDir(),
		shows: &fakeShows{full: map[string]model.Show{}, kept: map[string]model.Show{}, owned: map[string]bool{}, parts: model.Sides}}
	for _, kind := range model.Sides {
		for i := 1; i <= 60; i++ {
			s := model.Show{TMDB: model.ID(kind, fmt.Sprint(i)), Kind: kind, Name: fmt.Sprintf("%s %02d", map[string]string{"show": "Show", "movie": "Movie"}[kind], i), Year: 2000 + i, Poster: fmt.Sprintf("https://image.tmdb.org/t/p/w500/p%d.jpg", i), Genres: []string{"Drama"}, Similar: []string{}}
			if i <= 38 {
				s.Similar = []string{model.ID(kind, fmt.Sprint(i+20)), model.ID(kind, fmt.Sprint(i+21))}
			}
			b.shows.full[s.TMDB] = s
		}
	}
	b.start()
	return b
}

// start starts the program, again if need be, with what is on disk.
func (b *bench) start() {
	st, err := store.Open(b.dir)
	if err != nil {
		b.t.Fatal(err)
	}
	b.Pages = New(Parts{Store: st, Shows: b.shows, Plex: b.plex, Jellyfin: b.jellyfin, Scrob: b.scrob, Earlier: b.early, Ratings: b.rates, Data: b.dir, Images: "http://127.0.0.1:1"})
	b.Pages.note, b.Pages.now, b.tick = simpleNote, b.clock, 5*time.Millisecond
	b.Pages.pick = func(p model.Profile, side string, known map[string]model.Show, candidates []model.Show) ([]model.Card, []model.Row) {
		b.gate.Lock()
		defer b.gate.Unlock()
		b.builds.Add(1)
		return simplePick(p, side, known, candidates)
	}
}

// edit changes the owner's profile behind the page's back.
func (b *bench) edit(f func(p *model.Profile)) { b.t.Helper(); b.editOf(store.Owner, f) }
func (b *bench) editOf(who string, f func(p *model.Profile)) {
	b.t.Helper()
	if _, err := b.Store.Change(who, "", func(p *model.Profile) error { f(p); return nil }); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) profile() model.Profile { b.t.Helper(); return b.profileOf(store.Owner) }
func (b *bench) profileOf(who string) model.Profile {
	b.t.Helper()
	p, err := b.Store.Read(who)
	if err != nil {
		b.t.Fatal(err)
	}
	return p
}

// day gives the person a day from before.
func (b *bench) day(date string, ids ...string) {
	b.edit(func(p *model.Profile) {
		p.Shows.Day = model.Day{Date: date, Cards: []model.Card{}, Skipped: map[string]bool{}}
		for _, id := range ids {
			p.Shows.Day.Cards = append(p.Shows.Day.Cards, model.Card{TMDB: id, Kind: "pick"})
		}
	})
}

func (b *bench) clock() time.Time { b.mu.Lock(); defer b.mu.Unlock(); return b.at }
func (b *bench) pass(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.at = b.at.Add(d)
}

// loved gives the person shows they loved, with their details at hand.
func (b *bench) loved(ids ...string) {
	for _, id := range ids {
		b.shows.keep(b.shows.full[id])
	}
	b.edit(func(p *model.Profile) {
		for _, id := range ids {
			p.Entries[id] = model.Entry{Answer: model.Loved, At: noon, From: "page"}
		}
	})
}

func (b *bench) work() { b.t.Cleanup(b.workUntil()) }

// workUntil starts what goes on in the background, and gives what ends it.
func (b *bench) workUntil() (end func()) {
	ctx, stop := context.WithCancel(b.t.Context())
	var all sync.WaitGroup
	all.Go(func() { b.Work(ctx) })
	return func() { stop(); all.Wait() }
}

// as is an action of someone on one side. "who" is only for these tests, see viewer: the program never reads it.
func as(who, side, action string) string {
	return fmt.Sprintf(`{"who":%q,"side":%q,`, who, side) + strings.TrimPrefix(action, "{")
}

// click is the file an action travels in. One that doesn't say whose it is comes from the owner, on the side of shows.
func click(op, action string) string {
	if strings.HasPrefix(action, `{"do"`) {
		action = as(store.Owner, "show", action)
	}
	return raw(op, action)
}

func raw(op, action string) string {
	return "a/" + op + "/" + base64.RawURLEncoding.EncodeToString([]byte(action)) + ".js"
}

// viewer is what HolyArrs says about who asks for a file: the owner, unless it is an action that names someone else.
func viewer(file string) hook.Viewer {
	var a struct{ Who string }
	if part := actionFile.FindStringSubmatch(file); part != nil {
		text, _ := base64.RawURLEncoding.DecodeString(part[2])
		_ = json.Unmarshal(text, &a)
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(a.Who, "p"), 10, 64)
	if err != nil {
		return hook.Viewer{ID: 1, Owner: true}
	}
	return hook.Viewer{ID: id}
}

// serve asks for one file of the page, as HolyArrs does.
func (b *bench) serve(file string) hook.File {
	return b.Serve(b.t.Context(), file, viewer(file))
}

type answered struct {
	OK                bool
	Say               string
	State             state
	Found, Understood []string
	raw               string
}

func (b *bench) read(op, raw string) answered {
	b.t.Helper()
	body, ok := strings.CutPrefix(raw, `taste.reply("`+op+`",`)
	body, ok2 := strings.CutSuffix(body, ");")
	a := answered{raw: raw}
	if err := json.Unmarshal([]byte(body), &a); !ok || !ok2 || err != nil {
		b.t.Fatalf("not an answer (%v): %.300s", err, raw)
	}
	return a
}

// do sends one action and gives the answer.
func (b *bench) do(action string) answered {
	b.t.Helper()
	op := fmt.Sprintf("op-%d", b.n.Add(1))
	f := b.serve(click(op, action))
	if f.Status != 200 {
		b.t.Fatalf("status %d for %s", f.Status, action)
	}
	return b.read(op, string(f.Body))
}

func (b *bench) ok(action string) answered {
	b.t.Helper()
	a := b.do(action)
	if !a.OK {
		b.t.Fatalf("%s was refused: %s", action, a.Say)
	}
	return a
}

const (
	hello = `{"do":"state","zone":"UTC","open":true}` // the page was opened
	look  = `{"do":"state","zone":"UTC"}`             // it only asks how things are
)

// until asks for the state again and again, as the page does.
func (b *bench) until(what string, ok func(answered) bool) answered {
	b.t.Helper()
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(3 * time.Millisecond) {
		if a := b.ok(hello); ok(a) {
			return a
		} else if time.Now().After(end) {
			b.t.Fatalf("never happened: %s\n%.600s", what, a.raw)
		}
	}
}

func ids(cards []model.Card) (out []string) {
	for _, c := range cards {
		out = append(out, c.TMDB)
	}
	return out
}
