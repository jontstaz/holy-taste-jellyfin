package pages

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/store"
)

// lineShows is a HolyArrs that writes down what it is asked, in order, and can keep some waiting.
type lineShows struct {
	*fakeShows
	mu      sync.Mutex
	stuck   func(id string) bool // details that don't come until the call is given up
	full    func(id string) bool // details there is no room for now
	away    bool                 // Parts gets no answer
	fetched []string             // details somebody waited for
	names   []string             // the language and the title
	lists   []string             // the kinds whose lists were asked for
	parted  int                  // how often Parts was asked
}

// line puts one in place of the usual fake.
func (b *bench) line() *lineShows {
	l := &lineShows{fakeShows: b.shows}
	b.Pages.Shows = l
	return l
}

func (l *lineShows) note(to *[]string, what ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	*to = append(*to, what...)
}

func (l *lineShows) seen(of *[]string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(*of)
}

func (l *lineShows) Show(ctx context.Context, id string) (model.Show, error) {
	l.note(&l.fetched, id)
	if l.full != nil {
		l.mu.Lock()
		no := l.full(id)
		l.mu.Unlock()
		if no {
			return model.Show{}, context.DeadlineExceeded
		}
	}
	if l.stuck != nil && l.stuck(id) {
		<-ctx.Done()
		return model.Show{}, ctx.Err()
	}
	return l.fakeShows.Show(ctx, id)
}

func (l *lineShows) Translate(ctx context.Context, lang string, ids []string) {
	for _, id := range ids {
		l.note(&l.names, lang+" "+id)
	}
	l.fakeShows.Translate(ctx, lang, ids)
}

func (l *lineShows) Explore(ctx context.Context, kind string) ([]model.Show, error) {
	l.note(&l.lists, kind)
	return l.fakeShows.Explore(ctx, kind)
}

func (l *lineShows) WellKnown(ctx context.Context, kind string) ([]model.Show, error) {
	l.note(&l.lists, kind)
	return l.fakeShows.WellKnown(ctx, kind)
}

func (l *lineShows) Parts(ctx context.Context) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.parted++; l.away {
		return nil, errors.New("no answer")
	}
	return l.fakeShows.Parts(ctx)
}

func (l *lineShows) set(f func()) { l.mu.Lock(); defer l.mu.Unlock(); f() }

var ownersMovies = seat{store.Owner, "movie"}

// untilOn is until, for anyone on either side.
func (b *bench) untilOn(at seat, what string, ok func(answered) bool) answered {
	b.t.Helper()
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(3 * time.Millisecond) {
		if a := b.ok(as(at.who, at.side, hello)); ok(a) {
			return a
		} else if time.Now().After(end) {
			b.t.Fatalf("never happened: %s\n%.600s", what, a.raw)
		}
	}
}

// say gives someone the same answer to several titles, with their details at hand when known.
func (b *bench) say(who string, a model.Answer, known bool, ids ...string) {
	if known {
		b.details(ids...)
	}
	b.editOf(who, func(p *model.Profile) {
		for _, id := range ids {
			p.Entries[id] = model.Entry{Answer: a, At: noon, From: "page"}
		}
	})
}

// soon fails unless ok comes true within three seconds.
func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); !ok(); time.Sleep(3 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never happened: " + what)
		}
	}
}
