// Package plex signs one person in and reads what they watched and rated on their servers. It only ever reads from them.
package plex

import (
	"time"

	"taste/internal/media"
)

// Identity is how the addon introduces itself to Plex.
type Identity struct{ ClientID, Product string }

// Pin is a short code to type at plex.tv/link.
type Pin struct {
	ID    int
	Code  string
	Until time.Time
}

// Show is one title on the server, with what this person did. See media.Show.
type Show = media.Show

// Key opens one server. Address is the one in the setting. Way is where the token may go, from ServerToken.
type Key struct{ Address, Way, Token string }

// Reading is what one server said, or a Problem.
type Reading = media.Reading

// Problem is what went wrong, for Server.Problem. Every error from this package is one of these. The page has a text for
// each: plex.is.<problem> and plex.fix.<problem>.
type Problem = media.Problem

const (
	SignIn   Problem = media.SignIn
	Service  Problem = media.Service
	Away     Problem = media.Away
	Blocked  Problem = media.Blocked
	Unusable Problem = media.Unusable
	Other    Problem = media.Other
	HTTPS    Problem = media.HTTPS
	NoAccess Problem = media.NoAccess
	Secure   Problem = media.Secure
	Unsafe   Problem = media.Unsafe
	Lost     Problem = media.Lost
)

// Addresses takes the setting apart, see media.Addresses.
func Addresses(setting string) []string { return media.Addresses(setting) }

// Name is the name and port of an address, see media.Name.
func Name(address string) string { return media.Name(address) }
