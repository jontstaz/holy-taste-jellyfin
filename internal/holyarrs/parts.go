package holyarrs

import (
	"context"
	"errors"
	"time"

	"taste/internal/model"
)

// ErrOff is for a part of HolyArrs, Shows or Movies, that is switched off.
var ErrOff = errors.New("this part of HolyArrs is switched off")

// part is what is known about whether one side is switched on.
type part struct {
	known, on bool
	next      time.Time // when to ask again
}

// Parts gives the sides that HolyArrs has switched on, shows first. Only the lookup of a side tells: with nothing to look
// for it answers 409 when its part is off, and else that something is missing. An empty list says nothing. It asks every 30
// minutes. When it can't be told, what was known before stays, and it asks again a minute later.
func (c *Client) Parts(ctx context.Context) ([]string, error) {
	on, unknown := []string{}, false
	for _, kind := range model.Sides {
		c.mu.Lock()
		p := c.parts[kind]
		c.mu.Unlock()
		if now := c.now(); !now.Before(p.next) {
			code, _ := c.try(ctx, lookups(kind), nil)
			p.next = now.Add(time.Minute)
			if code == 409 || code == 400 || code == 200 {
				p = part{true, code != 409, now.Add(30 * time.Minute)}
			}
			c.mu.Lock()
			c.parts[kind] = p
			c.mu.Unlock()
		}
		if p.on {
			on = append(on, kind)
		}
		unknown = unknown || !p.known
	}
	if unknown {
		return nil, errors.New("HolyArrs didn't say which parts are switched on")
	}
	return on, nil
}

// Users gives everyone who has an account in HolyArrs, in the order of their names. The owner has the lowest id.
func (c *Client) Users(ctx context.Context) ([]model.Account, error) {
	var a struct{ Users []model.Account }
	if err := c.get(ctx, "/api/v1/plugin-hooks/users", &a); err != nil {
		return nil, err
	}
	if len(a.Users) == 0 { // there is always the owner
		return nil, errors.New("HolyArrs named nobody")
	}
	return a.Users, nil
}
