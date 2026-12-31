package plex

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Everything this package believes about Plex's paths, headers and field names is in this file.
// It was checked against real Plex servers with their owner's account. How Plex answers someone a server is shared with was
// only tried with a pretend one, tools/devhost/plex.mjs.

const (
	pathPins      = "/api/v2/pins" // POST for a code, GET with /<id> to look at it
	pathResources = "/api/v2/resources?includeHttps=1"

	pathIdentity = "/identity" // answers without a sign-in
	pathSections = "/library/sections"
	pathMovies   = "/library/sections/%s/all?type=1&includeGuids=1"
	pathShows    = "/library/sections/%s/all?type=2&includeGuids=1"
	pathEpisodes = "/library/sections/%s/all?type=4&unwatched=0"
	pathSeasons  = "/library/metadata/%s/children"

	headerClient  = "X-Plex-Client-Identifier"
	headerProduct = "X-Plex-Product"
	headerToken   = "X-Plex-Token"
	headerStart   = "X-Plex-Container-Start"
	headerSize    = "X-Plex-Container-Size"

	// The types of a library with shows and of one with movies. They are also the words for the two kinds of titles in model.
	showSection  = "show"
	movieSection = "movie"

	secureNames = ".plex.direct" // a server's own certificate is good for its names under here
)

// homeVideos are the agents of a library with videos of one's own. Its type is that of movies, but Plex looks nothing up for it.
var homeVideos = []text{"tv.plex.agents.none", "com.plexapp.agents.none"}

// pinAnswer is what plex.tv says about a code.
type pinAnswer struct {
	ID        number `json:"id"`
	Code      text   `json:"code"`
	ExpiresIn number `json:"expiresIn"` // seconds
	AuthToken text   `json:"authToken"` // null until the code was typed
}

// resource is one device or server of the account.
type resource struct {
	Name    text         `json:"name"`             // the one its owner gave it
	Kind    text         `json:"provides"`         // what it is, with commas between: "server" for a server
	Mine    bool         `json:"owned"`            // it belongs to this account, and isn't only shared with it
	On      *bool        `json:"presence"`         // it is connected to plex.tv right now
	Machine text         `json:"clientIdentifier"` // for a server the same as its machineIdentifier
	Token   text         `json:"accessToken"`
	Near    bool         `json:"publicAddressMatches"` // plex.tv sees the server and us come from the same place
	Ways    []connection `json:"connections"`
}

// connection is one way to reach a server.
type connection struct {
	URI   text `json:"uri"`
	Local bool `json:"local"` // inside the server's own network
	Relay bool `json:"relay"` // through Plex's own computers, by a name that keeps changing
	IPv6  bool `json:"IPv6"`
}

// answer wraps everything the server says.
type answer struct {
	Container *struct {
		Machine  text      `json:"machineIdentifier"` // only from /identity
		Total    number    `json:"totalSize"`         // of all pages together
		Sections []section `json:"Directory"`
		Items    []item    `json:"Metadata"`
	} `json:"MediaContainer"`
}

type section struct {
	Key   text `json:"key"`
	Type  text `json:"type"`
	Agent text `json:"agent"` // what looks its titles up
}

// item is a movie, a show, a season or an episode.
type item struct {
	Key      text   `json:"ratingKey"`
	ShowKey  text   `json:"grandparentRatingKey"` // on episodes
	Title    text   `json:"title"`
	Guid     text   `json:"guid"` // Go would put this into Guids if it were not here, since only the first letter differs
	Guids    []guid `json:"Guid"`
	Index    number `json:"index"`        // number of the season or episode
	Season   number `json:"parentIndex"`  // on episodes; 0 for specials
	Episodes number `json:"leafCount"`    // on shows and seasons
	Views    number `json:"viewCount"`    // missing when never watched to the end
	Last     number `json:"lastViewedAt"` // seconds since 1970; also there when it was only started
	Length   number `json:"duration"`     // thousandths of a second
	Rating   number `json:"userRating"`   // 0 to 10, the person's own
	RatedAt  number `json:"lastRatedAt"`  // seconds since 1970
}

type guid struct {
	ID text `json:"id"` // such as tmdb://1396
}

// number accepts 5, 5.0 and "5". Anything else, or nothing, is 0.
type number float64

func (n *number) UnmarshalJSON(raw []byte) error {
	v, err := strconv.ParseFloat(strings.Trim(string(raw), `"`), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	*n = number(v)
	return nil
}

// text accepts "5" and 5. Anything else, or nothing, is empty.
type text string

func (t *text) UnmarshalJSON(raw []byte) error {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var n json.Number
		if json.Unmarshal(raw, &n) == nil {
			s = n.String()
		}
	}
	*t = text(s)
	return nil
}
