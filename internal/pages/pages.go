// Package pages is the program's side of the page: its files, what a click does, and the work behind it.
package pages

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"taste/internal/engine"
	"taste/internal/hook"
	"taste/internal/importer"
	"taste/internal/model"
)

//go:embed web/*.html web/*.js web/*.css
var web embed.FS

// Parts is what the page is joined to.
type Parts struct {
	Store    Store
	Shows    Shows
	Plex     Plex     // nil until the owner entered an address
	Jellyfin Jellyfin // the addresses in the setting; without any, Jellyfin is off
	Scrob    Scrob    // the addresses in the setting; without any, Scrob is off
	Earlier  Earlier
	Ratings  Ratings
	Data     string // the addon's folder; pictures go into <Data>/pictures
	Images   string // where pictures come from, such as https://image.tmdb.org/t/p
}

// Pages answers the page. Serve is quick; everything slow happens in Work.
type Pages struct {
	Parts
	images   *images
	replies  replies
	sent     sent
	pick     func(p model.Profile, side string, known map[string]model.Show, candidates []model.Show) ([]model.Card, []model.Row)
	note     func(s model.Show, a model.Answer, text string) (map[string]float64, []string)
	now      func() time.Time
	tick     time.Duration // between two looks at what goes on in the background
	patience time.Duration // for a call the page is waiting for

	// A wish waits in here until its loop in Work has time.
	build, errand, warm, plexNow, jellyfinNow, scrobNow, scores, naming chan struct{}
	listed                                                              chan struct{} // closed once the library and the extra candidates were asked for

	mu        sync.Mutex         // guards everything below
	people    map[string]*person // see at
	wishes    int                // how many wishes for a day there were
	made      chan struct{}      // closed after the next try to make one
	opened    bool               // a page was opened since the last errands
	kinds     []string           // the sides HolyArrs has switched on; never changed in place
	owned     map[string]bool    // never changed in place
	ownedAt   time.Time
	explore   map[string][]string // by kind, as the next two
	exploreAt map[string]time.Time
	popular   map[string][]string
	waiting   *importer.Waiting // for the owner
	names     map[string]string // from Plex and the earlier ratings, for titles without details
	warmed    map[string]time.Time
	left      map[string]bool // who has a profile, but no account in HolyArrs any more
}

// New joins the parts. Nothing runs until Work.
func New(parts Parts) *Pages {
	c := func() chan struct{} { return make(chan struct{}, 1) }
	return &Pages{Parts: parts, images: newImages(path.Join(parts.Data, "pictures"), parts.Images, 300<<20),
		pick: pick, note: engine.ReadNote, now: time.Now, tick: 5 * time.Second, patience: 7 * time.Second,
		build: c(), errand: c(), warm: c(), plexNow: c(), jellyfinNow: c(), scrobNow: c(), scores: c(), naming: c(), listed: make(chan struct{}), made: make(chan struct{}),
		people: map[string]*person{}, kinds: model.Sides, explore: map[string][]string{}, exploreAt: map[string]time.Time{}, popular: map[string][]string{}, names: map[string]string{}, warmed: map[string]time.Time{}}
}

// Work does everything heavy until ctx ends.
func (s *Pages) Work(ctx context.Context) {
	var all sync.WaitGroup
	for _, f := range []func(context.Context){s.buildDays, s.runErrands, s.warmUp, s.followPlex, s.followJellyfin, s.followScrob, s.followRatings, s.followNames, s.Ratings.Work} {
		all.Go(func() { f(ctx) })
	}
	all.Wait()
}

func wake(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Serve answers one file of the page. Each costs two of the 600 calls HolyArrs allows an addon in a minute, so there
// are few: the page itself, a click, and many pictures at once.
func (s *Pages) Serve(ctx context.Context, file string, viewer hook.Viewer) hook.File {
	switch {
	case file == "index.html":
		return hook.File{Status: 200, Type: "text/html; charset=utf-8", Body: s.chosen(page(), s.looking(viewer))}
	case strings.HasPrefix(file, "a/"):
		return s.act(ctx, file, s.looking(viewer))
	case strings.HasPrefix(file, "words-"):
		return words(file)
	case strings.HasPrefix(file, "pics/"):
		return s.images.serve(ctx, file)
	}
	return hook.File{Status: 404}
}

var parts = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)">|<script src="([^"]+)"></script>`)

// page is index.html with every style, script and English text in it.
var page = sync.OnceValue(func() []byte {
	read := func(name string) []byte {
		raw, err := web.ReadFile("web/" + name)
		if err != nil {
			panic(err) // index.html names a file that isn't there; a test sees to that
		}
		return raw
	}
	return parts.ReplaceAllFunc(read("index.html"), func(tag []byte) []byte {
		m := parts.FindSubmatch(tag)
		switch {
		case len(m[1]) > 0:
			return slices.Concat([]byte("<style>"), read(string(m[1])), []byte("</style>"))
		case string(m[2]) == "texts.js":
			return slices.Concat([]byte("<script>"), textsOf(), []byte("</script>"))
		}
		return slices.Concat([]byte("<script>"), read(string(m[2])), []byte("</script>"))
	})
})

// script writes v between two pieces of code. The encoder writes < as \u003c, so no text can end the script.
func script(before string, v any, after string) hook.File {
	var b bytes.Buffer
	b.WriteString(before)
	if err := json.NewEncoder(&b).Encode(v); err != nil {
		return hook.File{Status: 500}
	}
	b.Truncate(b.Len() - 1) // the encoder's line break
	b.WriteString(after)
	return hook.File{Status: 200, Type: "text/javascript; charset=utf-8", Body: b.Bytes()}
}
