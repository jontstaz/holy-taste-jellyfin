// Package plex signs one person in and reads what they watched and rated on their servers. It only ever reads from them.
package plex

import (
	"time"

	"taste/internal/watch"
)

// Identity is how the addon introduces itself to Plex.
type Identity struct{ ClientID, Product string }

// Pin is a short code to type at plex.tv/link.
type Pin struct {
	ID    int
	Code  string
	Until time.Time
}

// Show is one title on the server, with what this person did. A movie is a title with one episode. TMDB is its id, see model.ID,
// or nothing when Plex doesn't know the number.
type Show struct {
	TMDB, Name string
	Total      int
	Seen       []watch.Episode
	Rating     *float64 // 0 to 10
	RatedAt    time.Time

	left bool // it was on a server that is away or no longer has it, and only its rating is known
}

// Key opens one server. Address is the one in the setting. Way is where the token may go, from ServerToken.
type Key struct{ Address, Way, Token string }

// Reading is what one server said, or a Problem.
type Reading struct {
	Address string
	Shows   []Show
	Err     error
}

// Problem is what went wrong, for Server.Problem. Every error from this package is one of these. The page has a text for
// each: plex.is.<problem> and plex.fix.<problem>.
type Problem string

const (
	SignIn   Problem = "signin"   // the code ran out, or the sign-in stopped working
	Service  Problem = "service"  // plex.tv gives no answer for now
	Away     Problem = "away"     // the server gives no answer for now
	Blocked  Problem = "blocked"  // HolyArrs let nothing through: the name and port aren't allowed, lead nowhere, or nothing answers there. It doesn't say which
	Unusable Problem = "unusable" // no address, or one that HolyArrs never lets an addon go to
	Other    Problem = "other"    // something answers, but it isn't Plex
	HTTPS    Problem = "https"    // something answers, but not with an https that can be trusted
	NoAccess Problem = "access"   // the account can't use the server there
	Secure   Problem = "secure"   // the server isn't at home, and its secure address can't be reached: most likely it isn't allowed yet
	Unsafe   Problem = "unsafe"   // the server isn't at home and has no secure address
	Lost     Problem = "lost"     // Plex named the server, HolyArrs lets us go there, and nothing answers at any of its addresses
)

func (p Problem) Error() string { return string(p) }
