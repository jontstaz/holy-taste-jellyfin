// Package scrob signs one person in and reads what they watched and how they rated it on their Scrob instance. It only
// ever reads from it: nothing but the sign-in asks, which make a token for a person who approved a code in Scrob.
package scrob

import (
	"context"
	"errors"
	"time"

	"taste/internal/media"
)

// Identity is how the addon introduces itself on Scrob's approval screen.
type Identity struct{ Client string }

// Code is a code to type in Scrob, at its "Link a device" page, or to open as the link that has the code in it.
type Code struct {
	Device, User string // the secret to ask with, and the code the person types
	Link         string // where the person goes, with the code already in it
	Interval     time.Duration
	Until        time.Time // by our own clock
}

// Session is a person signed in at one Scrob instance: the token to read with, the one that gets a new one, and when the
// first runs out, by our own clock.
type Session struct {
	Access, Refresh string
	Until           time.Time
}

// Key reads one Scrob instance with one person's token.
type Key struct{ Address, Token string }

// Problem is what went wrong, for one server. Every error from this package is one of these. The page has a text for each:
// scrob.is.<problem> and scrob.fix.<problem>.
type Problem = media.Problem

const (
	SignIn   Problem = media.SignIn
	Away     Problem = media.Away
	Blocked  Problem = media.Blocked
	Unusable Problem = media.Unusable
	Other    Problem = media.Other
	HTTPS    Problem = media.HTTPS
)

// tell writes down what went wrong and gives the caller the problem.
func tell(err error) error { return media.Tell("scrob", err) }

// Check asks whether Scrob answers at address, without any token.
func Check(ctx context.Context, address string, id Identity) error {
	l, err := server(address, "")
	if err != nil {
		return tell(err)
	}
	var a struct {
		HasUsers *bool `json:"has_users"`
	}
	if err := l.get(ctx, pathUsers, &a); err != nil {
		var f media.Failed
		if errors.As(err, &f) && f.Problem == SignIn { // it asks for nobody here
			f.Problem = Other
			return tell(f)
		}
		return tell(err)
	}
	if a.HasUsers == nil {
		return tell(media.Failed{Problem: Other, Why: "GET " + pathUsers + ": it is not Scrob"})
	}
	return nil
}

// StartLink asks for a code at address. Scrob shows it on its "Link a device" page, where the person approves it and signs in.
func StartLink(ctx context.Context, address string, id Identity) (Code, error) {
	l, err := server(address, "")
	if err != nil {
		return Code{}, tell(err)
	}
	var a codeAnswer
	if err := l.send(ctx, "POST", pathCode, map[string]string{"client_name": id.Client, "scope": "read"}, &a); err != nil {
		return Code{}, tell(err)
	}
	if a.DeviceCode == "" || a.UserCode == "" {
		return Code{}, tell(media.Failed{Problem: Other, Why: "POST " + pathCode + ": no code in the answer"})
	}
	lasts := time.Duration(a.ExpiresIn) * time.Second
	if lasts <= 0 {
		lasts = 15 * time.Minute
	}
	every := time.Duration(a.Interval) * time.Second
	if every <= 0 {
		every = 5 * time.Second
	}
	return Code{Device: string(a.DeviceCode), User: string(a.UserCode), Link: string(a.VerificationComplete), Interval: every, Until: time.Now().Add(lasts)}, nil
}

// CheckLink looks whether the person approved the code in Scrob. Once they did, it gives the tokens. SignIn means the code
// ran out or was turned down: ask for a new one. Before that, and for Service, ask again.
func CheckLink(ctx context.Context, address string, id Identity, c Code) (Session, error) {
	l, err := server(address, "")
	if err != nil {
		return Session{}, tell(err)
	}
	s, done, err := grant(ctx, l, "urn:ietf:params:oauth:grant-type:device_code", "device_code", c.Device)
	if err != nil {
		return Session{}, err
	}
	if !done && !c.Until.IsZero() && time.Now().After(c.Until) {
		return Session{}, SignIn
	}
	return s, nil
}

// Refresh gets a new token pair from a refresh token. Every refresh token works once: the one Scrob gives back is the one
// to keep, as the old one stops working, and presenting it again cancels the sign-in there.
func Refresh(ctx context.Context, address string, id Identity, refresh string) (Session, error) {
	l, err := server(address, "")
	if err != nil {
		return Session{}, tell(err)
	}
	s, done, err := grant(ctx, l, "refresh_token", "refresh_token", refresh)
	if err != nil {
		return Session{}, err
	}
	if !done {
		return Session{}, SignIn
	}
	return s, nil
}

// grant asks at Scrob's token address, for a code or for a new pair from a refresh token. done says that tokens came
// back; when it is false and no error, the person hasn't typed the code yet.
func grant(ctx context.Context, l line, kind, field, value string) (s Session, done bool, err error) {
	var a tokenAnswer
	fail := l.send(ctx, "POST", pathToken, map[string]string{"grant_type": kind, field: value}, &a)
	var f media.Failed
	if errors.As(fail, &f) && f.Status == 400 {
		switch string(a.Error) {
		case "authorization_pending", "slow_down":
			return Session{}, false, nil
		case "expired_token", "access_denied", "invalid_grant":
			return Session{}, false, SignIn
		}
		return Session{}, false, tell(media.Failed{Problem: Other, Why: "POST " + pathToken + ": " + string(a.Error)})
	}
	if fail != nil {
		return Session{}, false, tell(fail)
	}
	if a.AccessToken == "" || a.RefreshToken == "" {
		return Session{}, false, tell(media.Failed{Problem: Other, Why: "POST " + pathToken + ": no token in the answer"})
	}
	lasts := time.Duration(a.ExpiresIn) * time.Second
	if lasts <= 0 {
		lasts = 24 * time.Hour
	}
	return Session{Access: string(a.AccessToken), Refresh: string(a.RefreshToken), Until: time.Now().Add(lasts)}, true, nil
}
