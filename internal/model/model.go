// Package model holds the types every part shares, and what an id says. No other logic lives here.
package model

import (
	"strings"
	"time"
)

// Sides are the two sides of the page, in HolyArrs' own words. They are also the two kinds of titles.
var Sides = []string{"show", "movie"}

// A title's id says what it is, because a show and a movie can have the same number at TMDB. A show's id is that number,
// such as 1396, as it always was. A movie's is m and the number, such as m603.

// ID makes the id of a show or a movie from the number HolyArrs and TMDB know it by.
func ID(kind, tmdb string) string {
	if kind == "movie" {
		return "m" + tmdb
	}
	return tmdb
}

// Kind says what the title with this id is: "movie" or "show".
func Kind(id string) string {
	if strings.HasPrefix(id, "m") {
		return "movie"
	}
	return "show"
}

// Number is what HolyArrs and TMDB call it: "603" for "m603".
func Number(id string) string { return strings.TrimPrefix(id, "m") }

// IsID says whether id can be a title's id. It keeps anything else out of what is saved, out of addresses and out of file names.
func IsID(id string) bool {
	n := Number(id)
	return n != "" && len(n) <= 12 && n[0] != '0' && strings.Trim(n, "0123456789") == ""
}

// Answer is what a person said about a show.
type Answer string

const (
	Loved    Answer = "loved"
	Liked    Answer = "liked"
	Disliked Answer = "disliked"
	Dropped  Answer = "dropped"
	NotForMe Answer = "not_for_me"
	Want     Answer = "want"
	Still    Answer = "still"
)

// Rated says whether a is a verdict on the show itself.
func (a Answer) Rated() bool {
	return a == Loved || a == Liked || a == Disliked || a == Dropped || a == NotForMe
}

// Show is one title as HolyArrs describes it, a show or a movie. TMDB is its id everywhere in the addon, see ID.
type Show struct {
	TMDB      string   `json:"tmdb"`
	Kind      string   `json:"kind"` // "show" or "movie"
	Name      string   `json:"name"`
	Year      int      `json:"year"`
	Seasons   int      `json:"seasons"` // without specials
	Overview  string   `json:"overview"`
	Poster    string   `json:"poster"`   // full TMDB address
	Backdrop  string   `json:"backdrop"` // full TMDB address
	Genres    []string `json:"genres"`
	Keywords  []string `json:"keywords"`
	Similar   []string `json:"similar"` // ids
	Votes     int      `json:"votes"`
	InLibrary bool     `json:"in_library"`
	NeverAdd  bool     `json:"never_add"`
	IMDb      string   `json:"imdb"`   // its id there, such as tt5875444. Empty until it is known
	Rating    float64  `json:"rating"` // what people on IMDb give it, from 1 to 10, or 0 when that isn't known
	Raters    int      `json:"raters"` // how many of them

	// Only for movies.
	Minutes int      `json:"minutes"` // its length, 0 when not known
	Soon    bool     `json:"soon"`    // not out yet
	Series  []string `json:"series"`  // the films of its series in order, itself among them
	Unsure  bool     `json:"unsure"`  // it may belong to a series nobody told us about yet
}

// Account is someone HolyArrs knows.
type Account struct {
	ID   int64
	Name string
}

// Words are a show's name and description in the language of the page. Only the page sees them: the picks are made from
// the English details, or they would change with the language.
type Words struct{ Name, Overview string }

// Entry is one person's answer to one show. From: "page", "plex", "plex_episodes", "jellyfin", "jellyfin_episodes",
// "scrob", "scrob_episodes", "import" or "first_visit".
type Entry struct {
	Answer Answer    `json:"answer"`
	At     time.Time `json:"at"`
	From   string    `json:"from"`
	Note   string    `json:"note,omitempty"`
}

// Watched is what the media server says about one show, specials left out.
type Watched struct {
	Total  int       `json:"total"`
	Seen   int       `json:"seen"`
	Last   time.Time `json:"last"`
	Played time.Time `json:"played,omitzero"` // the last one that wasn't just ticked off by hand; nothing when nobody knows
	Binged bool      `json:"binged"`
}

// Most says whether nearly all of it was watched.
func (w Watched) Most() bool { return w.Total > 0 && w.Seen*10 >= w.Total*9 }

// Rest counts how often a show was passed over, and until when it stays away.
type Rest struct {
	Passed  int       `json:"passed"`
	RowDays int       `json:"row_days"`
	Until   time.Time `json:"until"`
}

// Card is one place in the queue or in a row. Kind: "pick", "how" or "what". Why: "loved", "liked" or "binged".
type Card struct {
	TMDB    string   `json:"id"`
	Kind    string   `json:"kind"`
	Why     string   `json:"why,omitempty"`
	Because []string `json:"because,omitempty"`
}

// Row is one row of posters. Key is the text with its name. Show is the show that name speaks of, if any.
type Row struct {
	Key   string `json:"key"`
	Show  string `json:"show,omitempty"`
	Title string `json:"title,omitempty"` // the finished name, in profiles from before there were languages
	Items []Card `json:"items"`
}

// Day is what one person sees for one calendar day. Cards and Rows never change during the day.
type Day struct {
	Date    string          `json:"date"`
	Cards   []Card          `json:"cards"`
	Rows    []Row           `json:"rows"`
	Cur     int             `json:"cur"` // len(Cards) when all are done
	Skipped map[string]bool `json:"skipped"`
	Fresh   bool            `json:"fresh"` // new picks wait for a click
	Seen    bool            `json:"seen"`  // For you was on screen; without it nothing counts as left alone
}

// NextKinds are the reasons to watch something next, in the order of the page, see engine.Next.
var NextKinds = []string{"best", "same", "change", "waiting"}

// Next is what someone could watch next from their list, on one side. The cards stay for the day. Their Kind is one of
// NextKinds. When there are more of one kind, only one counts, see queue.Next.
type Next struct {
	Date  string          `json:"date"`
	Cards []Card          `json:"cards"`
	Seen  bool            `json:"seen"`  // the list was on screen that day; without it nothing counts as left alone
	Rests map[string]Rest `json:"rests"` // apart from those of the picks. Passed counts days here
}

// Side is what one person has on one side of the page.
type Side struct {
	Day   Day   `json:"day"`
	Next  Next  `json:"next"`
	Place Place `json:"place"`
	Met   bool  `json:"met"` // the first visit to this side is over
}

// Place is where the person was on one side of the page.
type Place struct {
	Tab    string   `json:"tab"`
	Filter string   `json:"filter"`
	Words  string   `json:"words"`
	Open   string   `json:"open"` // show whose window is open
	Scroll int      `json:"scroll"`
	Rails  []int    `json:"rails"`
	Taps   []string `json:"taps"`  // shows tapped on the first visit, not saved as answers yet
	Focus  string   `json:"focus"` // where the keyboard was, as a selector
	Said   string   `json:"said"`  // the message with Undo that was showing, and the show it is about
	About  string   `json:"about"`
}

// Plex is one person's own sign-in. Tokens never leave the program.
type Plex struct {
	ClientID  string            `json:"client_id"`
	Token     string            `json:"token"`
	Servers   map[string]Server `json:"servers,omitempty"` // by the address in the setting, or plex:<machine id> for one that Plex named
	Checked   time.Time         `json:"checked"`           // when any of them was read last
	Unmatched int               `json:"unmatched"`         // on all of them
	Problem   string            `json:"problem"`           // a text key, empty when all is well

	// What a version for a single server saved. It moves into Servers.
	ServerToken string `json:"server_token,omitempty"`
	ServerID    string `json:"server_id,omitempty"`
}

// Server is one media server, Plex or Jellyfin, as far as this person's sign-in goes.
type Server struct {
	Token     string    `json:"token"`
	User      string    `json:"user,omitempty"`    // Jellyfin: the id of this person's user there
	Refresh   string    `json:"refresh,omitempty"` // Scrob: the token that gets a new one once Token runs out
	Until     time.Time `json:"until,omitzero"`    // Scrob: when Token runs out, by our own clock
	ID        string    `json:"id"`                // empty until it answered once
	Way       string    `json:"way"`               // the address the token may go to: the one in the setting, or the server's own secure one
	Name      string    `json:"name,omitempty"`    // only of one that Plex named, as is Ways: all of its own addresses
	Ways      []string  `json:"ways,omitempty"`
	Gone      bool      `json:"gone,omitempty"` // Plex doesn't name it any more. Only its Shows still count, as if it were away
	Checked   time.Time `json:"checked"`
	Unmatched int       `json:"unmatched"`
	Problem   string    `json:"problem"` // a plex.Problem
	// Shows is what this person watched or rated there, by id. It counts on while the server is away. Nil when it was never written down.
	Shows map[string]Rated `json:"shows"`
}

// Jellyfin is one person's own sign-in to their Jellyfin servers. Tokens never leave the program.
type Jellyfin struct {
	ClientID  string            `json:"client_id"`         // a device id, made once for a person
	Servers   map[string]Server `json:"servers,omitempty"` // by the address in the setting
	Checked   time.Time         `json:"checked"`           // when any of them was read last
	Unmatched int               `json:"unmatched"`         // on all of them
	Problem   string            `json:"problem"`           // a text key, empty when all is well
}

// Scrob is one person's own sign-in to their Scrob instances. Tokens never leave the program.
type Scrob struct {
	Servers   map[string]Server `json:"servers,omitempty"` // by the address in the setting
	Checked   time.Time         `json:"checked"`           // when any of them was read last
	Unmatched int               `json:"unmatched"`         // on all of them
	Problem   string            `json:"problem"`           // a text key, empty when all is well
}

// Rated is the rating a show itself has on a server. 0 when it has none.
type Rated struct {
	Rating float64   `json:"rating,omitempty"`
	At     time.Time `json:"at,omitzero"`
}

// Undo is what the last answer or skip replaced. The id says on which side.
type Undo struct {
	TMDB    string          `json:"tmdb"`
	Before  *Entry          `json:"before"`
	Cur     int             `json:"cur"`
	Skipped map[string]bool `json:"skipped"`
	Rest    Rest            `json:"rest"`
}

// Format is how a profile is written now. A version that writes it another way takes the next number, and converts what it finds.
const Format = 2

// Profile is everything kept about one person. The maps by id hold shows and movies.
type Profile struct {
	Format    int                `json:"format"`
	Side      string             `json:"side"` // looked at last; empty counts as "show"
	Shows     Side               `json:"shows"`
	Movies    Side               `json:"movies"`
	Opened    time.Time          `json:"opened"` // the last visit, written at most once a day
	Zone      string             `json:"zone"`
	Language  string             `json:"language"` // the person's own choice; empty: the browser's
	Speaks    string             `json:"speaks"`   // what the page spoke when it was opened last
	Entries   map[string]Entry   `json:"entries"`
	Watched   map[string]Watched `json:"watched"`
	Rests     map[string]Rest    `json:"rests"`
	Requested map[string]string  `json:"requested"`
	// PlexSaid is the last rating (0 to 10) Plex gave for a show, whether or not it became the answer.
	// Only a rating that differs from it is news, so an answer cleared on the page stays cleared.
	PlexSaid map[string]float64 `json:"plex_said"`
	// JellyfinSaid is the same for Jellyfin, and ScrobSaid for Scrob.
	JellyfinSaid map[string]float64 `json:"jellyfin_said"`
	ScrobSaid    map[string]float64 `json:"scrob_said"`
	Plex         Plex               `json:"plex"`
	Jellyfin     Jellyfin           `json:"jellyfin"`
	Scrob        Scrob              `json:"scrob"`
	// WatchedBy is what each kind of source last said of a title, by kind: "plex", "jellyfin" or "scrob". Watched is
	// all of them joined: a title watched on one of them is watched, with as many episodes as the most of them saw.
	WatchedBy map[string]map[string]Watched `json:"watched_by,omitempty"`
	Done      []string                      `json:"done"` // the last 500 action ids
	Undo      *Undo                         `json:"undo"`
	Notice    string                        `json:"notice"` // a text key shown once
}

// On is what this person has on one side, "show" or "movie".
func (p *Profile) On(kind string) *Side {
	if kind == "movie" {
		return &p.Movies
	}
	return &p.Shows
}

// New is an empty profile with every map ready.
func New() Profile {
	side := func() Side { return Side{Day: Day{Skipped: map[string]bool{}}} }
	return Profile{Format: Format, Shows: side(), Movies: side(), Entries: map[string]Entry{}, Watched: map[string]Watched{}, Rests: map[string]Rest{}, Requested: map[string]string{}, PlexSaid: map[string]float64{}, JellyfinSaid: map[string]float64{}, ScrobSaid: map[string]float64{}}
}
