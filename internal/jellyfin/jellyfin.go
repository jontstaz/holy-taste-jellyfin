// Package jellyfin signs one person in and reads what they watched and liked on their servers. It only ever reads from
// them: nothing but the sign-in asks, which make a token for a person who typed a code in Jellyfin.
package jellyfin

import (
	"context"
	"errors"
	"time"

	"taste/internal/media"
)

// Identity is how the addon introduces itself to Jellyfin. ID is a device id it makes once for a person, which keeps
// their tokens apart from everyone else's.
type Identity struct{ Client, Version, Device, ID string }

// Info is what a server says about itself, before anyone is signed in.
type Info struct {
	ID   string // its own id
	Name string // what its owner calls it
}

// Code is a short code to type in Jellyfin, under Quick Connect. Until is by our own clock.
type Code struct {
	Code, Secret string
	Until        time.Time
}

// Session is a person signed in at a server: the token it opens with for them, and the user they are there.
type Session struct{ Token, User string }

// Key opens one server: where it is, the token for the person there, and which user they are.
type Key struct{ Address, Token, User string }

// Problem is what went wrong, for one server. Every error from this package is one of these. The page has a text for each:
// jellyfin.is.<problem> and jellyfin.fix.<problem>.
type Problem = media.Problem

const (
	SignIn   Problem = media.SignIn
	Away     Problem = media.Away
	Blocked  Problem = media.Blocked
	Unusable Problem = media.Unusable
	Other    Problem = media.Other
	HTTPS    Problem = media.HTTPS
	Quick    Problem = media.Quick // Quick Connect is turned off there, so no code can be had
)

// howLong a Quick Connect code works, by our own clock. Jellyfin may give up on it sooner; then it says the secret is unknown.
const howLong = 10 * time.Minute

// tell writes down what went wrong and gives the caller the problem.
func tell(err error) error { return media.Tell("jellyfin", err) }

// Check asks whether a Jellyfin server answers at address, without any token.
func Check(ctx context.Context, address string, id Identity) (Info, error) {
	info, err := check(ctx, address, id)
	if err != nil {
		return Info{}, tell(err)
	}
	return info, nil
}

// check asks at address who it is. It tells that to anyone, so no token goes there.
func check(ctx context.Context, address string, id Identity) (Info, error) {
	l, err := server(address, id, "")
	if err != nil {
		return Info{}, err
	}
	var a public
	if err := l.get(ctx, pathInfo, &a); err != nil {
		var f media.Failed
		if errors.As(err, &f) && f.Problem == SignIn { // Jellyfin asks for nobody here
			f.Problem = Other
			return Info{}, f
		}
		return Info{}, err
	}
	if !isJellyfin(a.ProductName) || a.ID == "" {
		return Info{}, media.Failed{Problem: Other, Why: "GET " + pathInfo + ": it is not a Jellyfin server"}
	}
	return Info{ID: string(a.ID), Name: string(a.ServerName)}, nil
}

// StartLink asks for a code at address. Quick Connect has to be on there: without it the server answers 401, and that is
// media.Quick, which the owner can turn on in Jellyfin's settings.
func StartLink(ctx context.Context, address string, id Identity) (Code, error) {
	l, err := server(address, id, "")
	if err != nil {
		return Code{}, tell(err)
	}
	var q quick
	if err := l.send(ctx, "POST", pathQuickStart, nil, &q); err != nil {
		var f media.Failed
		if errors.As(err, &f) && f.Status == 401 {
			f.Problem = Quick
			err = f
		}
		return Code{}, tell(err)
	}
	if q.Code == "" || q.Secret == "" {
		return Code{}, tell(media.Failed{Problem: Other, Why: "POST " + pathQuickStart + ": no code in the answer"})
	}
	return Code{Code: string(q.Code), Secret: string(q.Secret), Until: time.Now().Add(howLong)}, nil
}

// CheckLink looks whether the code was typed in Jellyfin. Once it was, it gives the token and the user. SignIn means the
// code ran out: ask for a new one. Before it was typed, and for Service, ask again.
func CheckLink(ctx context.Context, address string, id Identity, c Code) (Session, error) {
	l, err := server(address, id, "")
	if err != nil {
		return Session{}, tell(err)
	}
	var q quick
	if err := l.get(ctx, pathQuick+query(c.Secret), &q); err != nil {
		var f media.Failed
		if errors.As(err, &f) {
			switch {
			case f.Status == 404: // no secret like this: it ran out
				return Session{}, SignIn
			case f.Status == 401: // Quick Connect was turned off meanwhile
				f.Problem = Quick
				return Session{}, f.Problem
			}
		}
		return Session{}, tell(err)
	}
	if !q.Authenticated {
		if !c.Until.IsZero() && time.Now().After(c.Until) {
			return Session{}, SignIn
		}
		return Session{}, nil
	}
	var a auth
	if err := l.send(ctx, "POST", pathQuickAuth, []byte(`{"Secret":`+quote(c.Secret)+`}`), &a); err != nil {
		var f media.Failed
		if errors.As(err, &f) && (f.Status == 400 || f.Status == 401 || f.Status == 404) {
			return Session{}, SignIn // only just taken away, or it ran out meanwhile
		}
		return Session{}, tell(err)
	}
	if a.AccessToken == "" || a.User == nil || a.User.ID == "" {
		return Session{}, tell(media.Failed{Problem: SignIn, Why: "POST " + pathQuickAuth + ": no token in the answer"})
	}
	return Session{Token: string(a.AccessToken), User: string(a.User.ID)}, nil
}
