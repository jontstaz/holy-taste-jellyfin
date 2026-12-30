package pages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/hook"
	"taste/internal/importer"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// A page can say what it likes about whose it is. Only what HolyArrs says counts.
func TestThePageCantSayWhoItIs(t *testing.T) {
	b := setup(t)
	b.loved("1")
	b.ok(theirs("p9", `{"do":"answer","id":"1","answer":"loved"}`))
	owner, nine := b.profile(), b.profileOf("p9")
	ada := hook.Viewer{ID: 7}
	for i, who := range []string{"owner", "p9", "p7", ""} {
		for _, action := range []string{`{"do":"language","language":"pl"}`, `{"do":"answer","id":"1","answer":"not_for_me"}`, `{"do":"plex-disconnect"}`, `{"do":"undo"}`, hello} {
			op := "a-" + itoa(i) + "-" + itoa(len(action))
			a := b.read(op, string(b.Serve(t.Context(), raw(op, as(who, "show", action)), ada).Body))
			if !a.OK || a.State.Who != "p7" || a.State.Owner || strings.Contains(a.raw, `"owner":true`) {
				t.Errorf("%q, %s: %.200s", who, action, a.raw)
			}
		}
	}
	if !reflect.DeepEqual(b.profile(), owner) || !reflect.DeepEqual(b.profileOf("p9"), nine) {
		t.Error("someone else's answers were changed")
	}
	if b.profileOf("p7").Language != "pl" {
		t.Error("their own were not")
	}
}

// Two people whose clicks have the same number: each is done, and nobody gets the answer the other one got.
func TestTheSameNumberFromTwoPeople(t *testing.T) {
	b := setup(t)
	b.shows.keep(b.shows.full["1"])
	for who, viewer := range map[string]hook.Viewer{"owner": {ID: 1, Owner: true}, "p7": {ID: 7}} {
		a := b.read("same", string(b.Serve(t.Context(), raw("same", `{"side":"show","do":"note","id":"1","text":"by `+who+`"}`), viewer).Body))
		if a.State.Who != who || a.State.Answers["1"].Note != "by "+who || b.profileOf(who).Entries["1"].Note != "by "+who {
			t.Errorf("%s: %.200s", who, a.raw)
		}
	}
}

// The page itself holds nothing about anyone but the one it is for: only the language they chose.
func TestThePageHoldsNothingOfOthers(t *testing.T) {
	b := setup(t)
	b.accounts(model.Account{ID: 1, Name: "Boss"}, model.Account{ID: 2, Name: "Ada"}, model.Account{ID: 3, Name: "Ben"})
	b.ok(`{"do":"language","language":"de"}`)
	b.ok(theirs("p2", `{"do":"language","language":"pl"}`))
	b.ok(theirs("p3", hello))
	for viewer, want := range map[hook.Viewer]string{{ID: 1, Owner: true}: "de", {ID: 2}: "pl", {ID: 3}: "", {ID: 4}: "", {}: ""} {
		page := string(b.Serve(t.Context(), "index.html", viewer).Body)
		if !strings.Contains(page, `;taste.choice="`+want+`";`) {
			t.Errorf("%+v: not %q", viewer, want)
		}
		if strings.Contains(page, "Ada") || strings.Contains(page, "Ben") || strings.Contains(page, "Boss") {
			t.Errorf("%+v: names of others are in the page", viewer)
		}
	}
	if _, err := os.Stat(filepath.Join(b.dir, "profiles", "p4.json")); err == nil {
		t.Error("opening the page made a file")
	}
}

// named is HolyArrs with these accounts. Without any it doesn't say who there is.
type named struct {
	Shows
	mu sync.Mutex
	l  []model.Account
}

func (n *named) Users(context.Context) ([]model.Account, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.l == nil {
		return nil, errors.New("no names")
	}
	return slices.Clone(n.l), nil
}

func (b *bench) accounts(l ...model.Account) *named {
	n := &named{Shows: b.shows, l: l}
	b.Shows = n
	return n
}

// An account that is gone in HolyArrs is left alone. Its file stays, for when it was only switched off.
func TestADeletedAccountIsLeftAlone(t *testing.T) {
	b := setup(t)
	n := b.accounts(model.Account{ID: 1, Name: "Boss"}, model.Account{ID: 2, Name: "Ada"}, model.Account{ID: 3, Name: "Ben"})
	for _, who := range []string{"owner", "p2", "p3"} {
		b.editOf(who, func(p *model.Profile) { p.Opened = noon })
	}
	active := func(what string, want int) {
		t.Helper()
		if l := b.active(); len(l) != want {
			t.Errorf("%s: %v", what, l)
		}
	}
	active("nobody was asked yet", 3)
	b.whoLeft(t.Context())
	active("all are there", 3)
	n.l = n.l[:2]
	b.whoLeft(t.Context())
	active("one is gone", 2)
	if _, err := os.Stat(filepath.Join(b.dir, "profiles", "p3.json")); err != nil {
		t.Error(err)
	}
	n.l = nil // HolyArrs can't say: what it said before stays
	b.whoLeft(t.Context())
	active("HolyArrs doesn't answer", 2)
	b.ok(theirs("p3", hello)) // the account is there again, and HolyArrs has just let them in
	active("they are back", 3)
}

// The first round after a start knows it already, before anyone opens the page.
func TestADeletedAccountsPlexIsntRead(t *testing.T) {
	b := setup(t)
	b.accounts(model.Account{ID: 1, Name: "Boss"}, model.Account{ID: 2, Name: "Ada"})
	for _, who := range []string{"p2", "p3"} {
		b.editOf(who, func(p *model.Profile) { p.Plex = model.Plex{ClientID: who, Token: "SECRET"} })
	}
	b.work()
	b.until("a reading", func(answered) bool { return !b.profileOf("p2").Plex.Checked.IsZero() })
	time.Sleep(50 * time.Millisecond)
	if !b.profileOf("p3").Plex.Checked.IsZero() {
		t.Error("read for an account that is gone")
	}
}

// signed gives someone a sign-in at two servers.
func (b *bench) signed(who string, servers map[string]string) {
	b.plex.addresses = []string{home, box}
	b.editOf(who, func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "x", Token: "SECRET", Checked: noon, Servers: map[string]model.Server{}}
		for a, problem := range servers {
			p.Plex.Servers[a] = model.Server{Checked: noon, Problem: problem, Way: safe}
		}
	})
}

func TestOthersSkipServersThatArentTheirs(t *testing.T) {
	const some = "plex.problem.some"
	for _, x := range []struct {
		home, box, kept       string // what is wrong with each, and what the reading made of it
		servers, owner, other string
	}{
		{"", "access", some, "plex:32400", some, ""},
		{"access", "access", "plex.problem.address", "", "plex.problem.address", "plex.problem.no_access"},
		{"away", "access", "plex.problem.away", "plex:32400 away", "plex.problem.away", "plex.problem.away"},
		{"", "away", some, "plex:32400, box.example.com:13400 away", some, some},
		{"signin", "access", "plex.problem.signin", "plex:32400 signin", "plex.problem.signin", "plex.problem.signin"},
		{"service", "service", "plex.problem.service", "plex:32400 service, box.example.com:13400 service", "plex.problem.service", "plex.problem.service"},
		{"blocked", "access", "plex.problem.blocked", "plex:32400 ask", "plex.problem.blocked", "plex.problem.ask"},
		{"unusable", "secure", "plex.problem.address", "plex:32400 ask, box.example.com:13400 ask", "plex.problem.address", "plex.problem.ask"},
		{"", "", "", "plex:32400, box.example.com:13400", "", ""},
	} {
		b := setup(t)
		for _, who := range []string{"owner", "p2"} {
			b.signed(who, map[string]string{home: x.home, box: x.box})
			b.editOf(who, func(p *model.Profile) { p.Plex.Problem = x.kept })
		}
		a := b.ok(theirs("p2", look))
		if got := problems(a); got != x.servers || a.State.Plex.Problem != x.other || !a.State.Plex.Connected {
			t.Errorf("%s and %s: %q, %q", x.home, x.box, got, a.State.Plex.Problem)
		}
		if a := b.ok(look); len(a.State.Plex.Servers) != 2 || a.State.Plex.Problem != x.owner {
			t.Errorf("%s and %s, the owner: %q, %q", x.home, x.box, problems(a), a.State.Plex.Problem)
		}
	}
}

func TestOnlyTheOwnerSeesSetup(t *testing.T) {
	b := setup(t)
	b.setWaiting(&importer.Waiting{Items: []importer.Item{{ID: "7", Name: "Show 07", Answer: model.Liked}}})
	for _, who := range []string{"owner", "p2"} {
		b.signed(who, map[string]string{home: "blocked", box: "secure"})
	}
	if a := b.ok(look); a.State.Import == nil || a.State.Plex.Servers[0].Allow != "plex:32400" || a.State.Plex.Servers[1].Allow != plex.Name(safe) {
		t.Errorf("the owner: %+v", a.State.Plex)
	}
	a := b.ok(theirs("p2", look))
	if a.State.Import != nil || len(a.State.Plex.Servers) != 2 || strings.Contains(a.raw, "plex.direct") {
		t.Errorf("%+v", a.State.Plex)
	}
	for _, s := range a.State.Plex.Servers {
		if s.Allow != "" {
			t.Errorf("%+v", s)
		}
	}
	// What a code that couldn't be had finds in the way is no more their business.
	b.editOf("p2", func(p *model.Profile) { p.Plex = model.Plex{} })
	b.plex.look = func(context.Context, string) error { return plex.Blocked }
	if a := b.ok(theirs("p2", `{"do":"plex-start"}`)); problems(a) != "plex:32400 ask, box.example.com:13400 ask" || a.State.Plex.Servers[0].Allow != "" {
		t.Errorf("%+v", a.State.Plex)
	}
	b.Pages.Plex = nil
	if a := b.ok(theirs("p2", look)); a.State.Plex.Configured || len(a.State.Plex.Servers) != 0 {
		t.Errorf("without an address: %+v", a.State.Plex)
	}
}

// One person's slow server holds up nobody else, and nobody is read twice at once.
func TestASlowServerHoldsUpOnlyItsOwn(t *testing.T) {
	b := setup(t)
	var mu sync.Mutex
	slow, now, most := make(chan struct{}), map[string]int{}, 0
	b.Pages.Plex = readBy{b.plex, func(ctx context.Context, id string) {
		mu.Lock()
		now[id]++
		most = max(most, now[id])
		mu.Unlock()
		if id == "p2" {
			select {
			case <-slow:
			case <-ctx.Done():
			}
		}
		mu.Lock()
		now[id]--
		mu.Unlock()
	}}
	for _, who := range []string{"owner", "p2", "p3"} {
		b.editOf(who, func(p *model.Profile) { p.Plex, p.Opened = model.Plex{ClientID: who, Token: "SECRET"}, noon })
	}
	b.editOf("p2", func(p *model.Profile) { p.Opened = noon.Add(time.Hour) }) // the first one to be read
	b.work()
	read := func(who string) bool { return !b.profileOf(who).Plex.Checked.IsZero() }
	b.until("the others", func(answered) bool { return read("owner") && read("p3") })
	if read("p2") {
		t.Error("the slow one was read")
	}
	b.pass(time.Minute)
	b.ok(theirs("p2", `{"do":"plex-now"}`)) // while a reading is under way
	b.ok(theirs("p3", `{"do":"plex-now"}`))
	b.until("p3 again", func(answered) bool { return b.profileOf("p3").Plex.Checked.After(noon) })
	n := b.plex.count()
	close(slow)
	b.until("p2, and once more because they asked", func(answered) bool { return read("p2") && b.plex.count() >= n+2 })
	mu.Lock()
	defer mu.Unlock()
	if most != 1 {
		t.Errorf("%d readings of one person at once", most)
	}
}

// readBy tells whose reading it is, by the client id.
type readBy struct {
	*fakePlex
	f func(ctx context.Context, id string)
}

func (r readBy) Read(ctx context.Context, id plex.Identity, keys []plex.Key) []plex.Reading {
	r.f(ctx, id.ClientID)
	return r.fakePlex.Read(ctx, id, keys)
}

// The servers were read before, but held only shows. The first movies are news for their side, once, and no news for the other.
func TestTheFirstTitlesOfASideAreNews(t *testing.T) {
	b := films(t)
	nine := 9.0
	b.edit(func(p *model.Profile) {
		p.Plex = model.Plex{ClientID: "x", Token: "SECRET", Checked: noon, Servers: map[string]model.Server{home: {ID: "machine", Checked: noon, Shows: map[string]model.Rated{"5": {Rating: 9}}}}}
	})
	shows := []plex.Show{{TMDB: "5", Name: "Show 05", Rating: &nine}, {TMDB: "6", Name: "Show 06", Rating: &nine}}
	read := func(l ...plex.Show) (show, movie bool) {
		b.edit(func(p *model.Profile) { p.Shows.Day.Fresh, p.Movies.Day.Fresh = false, false })
		b.plex.shows = append(slices.Clone(shows), l...)
		b.readPlex(t.Context(), store.Owner)
		p := b.profile()
		return p.Shows.Day.Fresh, p.Movies.Day.Fresh
	}
	if s, m := read(plex.Show{TMDB: "m7", Name: "Movie 07"}); s || m {
		t.Errorf("a movie nobody watched: shows %v, movies %v", s, m)
	}
	if s, m := read(plex.Show{TMDB: "m7", Name: "Movie 07", Rating: &nine}); s || !m {
		t.Errorf("the first movie: shows %v, movies %v", s, m)
	}
	if s, m := read(plex.Show{TMDB: "m7", Name: "Movie 07", Rating: &nine}, plex.Show{TMDB: "m8", Name: "Movie 08", Rating: &nine}); s || m {
		t.Errorf("one more: shows %v, movies %v", s, m)
	}
}
