package pages

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// atHome and rented are two servers as plex.tv names them, and friend is one that is only shared with the account.
var (
	atHome = plex.Server{ID: "m-home", Name: "Living room", Token: "SECRET-home", Mine: true, Ways: []string{"https://192-168-1-5.abc.plex.direct:32400", "https://203-0-113-9.abc.plex.direct:32400"}}
	rented = plex.Server{ID: "m-rented", Name: "Attic", Token: "SECRET-rented", Mine: true, Ways: []string{"https://203-0-113-4.def.plex.direct:13400"}}
	friend = plex.Server{ID: "m-friend", Name: "A friend's", Token: "SECRET-friend", Ways: []string{"https://203-0-113-7.fff.plex.direct:32400"}}
)

// unset is a bench without an address in the setting. There, plex.tv names these servers.
func unset(t *testing.T, all ...plex.Server) *bench {
	b := setup(t)
	b.plex.addresses = []string{}
	b.lists(all...)
	b.patience = 100 * time.Millisecond // nothing goes on in the background here, so a look at the page would wait in vain for picks
	return b
}

func (b *bench) lists(all ...plex.Server) {
	b.plex.named = func() ([]plex.Server, error) { return slices.Clone(all), nil }
}

// Nobody types an address: after the code the owner gets one line for HolyArrs, and the rest goes by itself.
func TestPlexNamesTheServers(t *testing.T) {
	b := unset(t, rented, friend, atHome)
	b.loved("1")
	b.plex.token, b.plex.shows = "SECRET", []plex.Show{{TMDB: "3", Name: "Show 03", Total: 8}}
	b.plex.open = func(plex.Server) (string, error) { return "", plex.Blocked }
	if a := b.ok(look); !a.State.Plex.Configured || a.State.Plex.Connected || a.State.Plex.Allow != "" {
		t.Errorf("at first: %+v", a.State.Plex)
	}
	if a := b.ok(`{"do":"plex-start"}`); a.State.Plex.Code == "" {
		t.Errorf("no code: %+v", a.State.Plex)
	}
	a := b.ok(`{"do":"plex-check"}`)
	const line = "203-0-113-4.def.plex.direct:13400, 192-168-1-5.abc.plex.direct:32400, 203-0-113-9.abc.plex.direct:32400"
	if s := a.State.Plex; problems(a) != "Attic blocked, Living room blocked" || s.Allow != line || !s.Connected || s.Code != "" || s.Problem != "plex.problem.blocked" || s.Checked != "" {
		t.Errorf("after the code: %+v", s)
	}
	if strings.Contains(a.raw, "SECRET") || strings.Contains(a.raw, "m-home") || len(b.plex.keys) != 0 {
		t.Errorf("a key or an id is out: %v\n%s", b.plex.keys, a.raw)
	}

	b.plex.open = nil // the owner saved the line, and HolyArrs started the program again
	b.start()
	if a := b.ok(look); a.State.Plex.Allow != line {
		t.Errorf("after a start: %+v", a.State.Plex)
	}
	b.readPlex(t.Context(), store.Owner)
	a = b.ok(look)
	if s := a.State.Plex; problems(a) != "Attic, Living room" || s.Problem != "" || s.Checked == "" || a.State.Shows["3"].Seen != 8 || s.Allow != line {
		t.Errorf("once allowed: %+v", s)
	}
	want := []plex.Key{{Address: "plex:m-home", Way: atHome.Ways[0], Token: "SECRET-home"}, {Address: "plex:m-rented", Way: rented.Ways[0], Token: "SECRET-rented"}}
	if slices.SortFunc(b.plex.keys, func(a, b plex.Key) int { return strings.Compare(a.Address, b.Address) }); !slices.Equal(b.plex.keys, want) {
		t.Errorf("read with %+v", b.plex.keys)
	}

	a = b.ok(`{"do":"plex-disconnect"}`)
	if s := a.State.Plex; s.Connected || len(s.Servers) != 0 || s.Allow != "" || !s.Configured {
		t.Errorf("disconnected: %+v", s)
	}
}

// A server that answers right after the code is there, but nothing of it was read yet.
func TestFoundIsNotRead(t *testing.T) {
	b := unset(t, atHome, rented)
	b.plex.token = "SECRET"
	b.plex.open = func(s plex.Server) (string, error) {
		if s.ID == rented.ID {
			return "", plex.Blocked
		}
		return s.Ways[1], nil
	}
	b.ok(`{"do":"plex-start"}`)
	a := b.ok(`{"do":"plex-check"}`)
	if s := a.State.Plex; problems(a) != "Attic blocked, Living room" || s.Problem != "plex.problem.some" || s.Checked != "" || s.Servers[1].Checked != "" || len(b.plex.keys) != 0 {
		t.Errorf("%+v", s)
	}
}

func TestWhichServersCount(t *testing.T) {
	b := unset(t)
	for _, c := range []struct {
		all  []plex.Server
		want string
	}{
		{[]plex.Server{friend, atHome}, "Living room"},
		{[]plex.Server{friend}, "A friend's"},
		{nil, ""},
	} {
		b.signedIn(nil)
		b.lists(c.all...)
		b.readPlex(t.Context(), store.Owner)
		problem := ""
		if len(c.all) == 0 {
			problem = "plex.problem.none"
		}
		if a := b.ok(look); problems(a) != c.want || a.State.Plex.Problem != problem {
			t.Errorf("%q, %+v", problems(a), a.State.Plex)
		}
	}
}

// Others use what the owner uses. Of a server of their own they hear nothing, because only the owner could allow it.
func TestOthersFollowTheOwner(t *testing.T) {
	b := unset(t, atHome, friend)
	hers := atHome
	hers.Mine, hers.Token = false, "SECRET-hers"
	own := plex.Server{ID: "m-own", Name: "Her own", Token: "SECRET-own", Mine: true, Ways: []string{"https://192-168-7-7.eee.plex.direct:32400"}}
	if a := b.ok(theirs("p2", look)); a.State.Plex.Configured {
		t.Error("Plex is offered before the owner has any")
	}
	b.signedIn(nil)
	b.readPlex(t.Context(), store.Owner)
	if a := b.ok(theirs("p2", look)); !a.State.Plex.Configured || a.State.Plex.Connected {
		t.Errorf("%+v", a.State.Plex)
	}
	b.editOf("p2", func(p *model.Profile) { p.Plex = model.Plex{ClientID: "y", Token: "account-2"} })
	b.plex.keys = nil
	b.lists(own, hers)
	b.readPlex(t.Context(), "p2")
	a := b.ok(theirs("p2", look))
	if want := []plex.Key{{Address: "plex:m-home", Way: atHome.Ways[0], Token: "SECRET-hers"}}; !slices.Equal(b.plex.keys, want) || problems(a) != "Living room" || a.State.Plex.Problem != "" {
		t.Errorf("read with %+v, %q, %+v", b.plex.keys, problems(a), a.State.Plex)
	}
	b.plex.open = func(plex.Server) (string, error) { return "", plex.Blocked }
	b.readPlex(t.Context(), "p2")
	if a := b.ok(theirs("p2", look)); problems(a) != "Living room ask" || a.State.Plex.Problem != "plex.problem.ask" || strings.Contains(a.raw, "plex.direct") {
		t.Errorf("%q, %+v", problems(a), a.State.Plex)
	}
	b.lists(own)
	b.readPlex(t.Context(), "p2")
	if a := b.ok(theirs("p2", look)); problems(a) != "" || a.State.Plex.Problem != "plex.problem.no_access" {
		t.Errorf("%q, %+v", problems(a), a.State.Plex)
	}
}

// A server is known by its id. So a new address, or none in the setting any more, loses nothing and asks nothing twice.
func TestAServerKeepsWhatIsKnown(t *testing.T) {
	seen := map[string]model.Rated{"3": {Rating: 9}, "m5": {}}
	b := unset(t, atHome)
	b.signedIn(map[string]model.Server{home: {Token: "SECRET-old", ID: "m-home", Way: home, Checked: noon, Shows: seen}, box: {Token: "SECRET-box", ID: "m-box", Way: safe, Checked: noon}})
	b.keepServers()
	files, _ := filepath.Glob(b.dir + "/profiles/*")
	for _, f := range files {
		if raw, _ := os.ReadFile(f); strings.Contains(string(raw), "SECRET-") {
			t.Errorf("%s still holds a key for an address that is gone", filepath.Base(f))
		}
	}
	b.plex.named = func() ([]plex.Server, error) { return nil, plex.Service }
	b.readPlex(t.Context(), store.Owner)
	if p := b.profile().Plex; !reflect.DeepEqual(p.Servers[home].Shows, seen) || p.Problem != "plex.problem.service" {
		t.Errorf("while plex.tv is away: %+v", p)
	}
	b.lists(atHome)
	b.plex.open = func(plex.Server) (string, error) { return "", plex.Blocked }
	b.readPlex(t.Context(), store.Owner)
	is := func(what string, ways []string) {
		t.Helper()
		l := b.profile().Plex.Servers
		if x := l["plex:m-home"]; len(l) != 2 || !l[box].Gone || !reflect.DeepEqual(x.Shows, seen) || !x.Checked.Equal(noon) || !slices.Equal(x.Ways, ways) || x.Name != "Living room" {
			t.Errorf("%s: %+v", what, l)
		}
	}
	is("named by Plex", atHome.Ways)
	moved := atHome
	moved.Ways = []string{"https://192-168-1-9.abc.plex.direct:32400"}
	b.lists(moved)
	b.readPlex(t.Context(), store.Owner)
	is("at a new address", moved.Ways)
	if a := b.ok(look); a.State.Plex.Allow != "192-168-1-9.abc.plex.direct:32400" {
		t.Errorf("the line is %q", a.State.Plex.Allow)
	}
}

func TestNamedServersInTrouble(t *testing.T) {
	kept := map[string]model.Server{"plex:m-home": {Token: "old", ID: "m-home", Name: "Living room", Way: atHome.Ways[1], Ways: atHome.Ways, Checked: noon}}
	fresh := map[string]model.Server{"plex:m-home": {ID: "m-home", Name: "Living room", Ways: atHome.Ways}}
	for name, c := range map[string]struct {
		had            map[string]model.Server
		named, open    error
		servers, whole string
		used           bool
	}{
		"plex.tv is away, and the old way is known": {kept, plex.Service, nil, "Living room", "", true},
		"plex.tv is away, and it never worked":      {fresh, plex.Service, nil, "Living room service", "plex.problem.service", false},
		"plex.tv is away, and nothing is known":     {nil, plex.Service, nil, "", "plex.problem.service", false},
		"the sign-in ran out":                       {kept, plex.SignIn, nil, "Living room signin", "plex.problem.signin", false},
		"the sign-in ran out before anything":       {nil, plex.SignIn, nil, "", "plex.problem.signin", false},
		"it never answered anywhere":                {fresh, nil, plex.Lost, "Living room lost", "plex.problem.away", false},
		"it answered before":                        {kept, nil, plex.Lost, "Living room away", "plex.problem.away", false},
		"a new name isn't allowed yet":              {kept, nil, plex.Blocked, "Living room blocked", "plex.problem.blocked", false},
	} {
		b := unset(t, atHome)
		b.signedIn(c.had)
		if c.named != nil {
			b.plex.named = func() ([]plex.Server, error) { return nil, c.named }
		}
		b.plex.open = func(plex.Server) (string, error) { return "", c.open }
		b.readPlex(t.Context(), store.Owner)
		if a := b.ok(look); problems(a) != c.servers || a.State.Plex.Problem != c.whole {
			t.Errorf("%s: %q, %q", name, problems(a), a.State.Plex.Problem)
		}
		if used := slices.Contains(b.plex.keys, plex.Key{Address: "plex:m-home", Way: atHome.Ways[1], Token: "old"}); used != c.used || len(b.plex.keys) > 1 {
			t.Errorf("%s: read with %+v", name, b.plex.keys)
		}
	}
}

// watchedOn gives someone two servers, and a show they watched and loved on the rented one only.
func (b *bench) watchedOn(who, one, other string) {
	b.editOf(who, func(p *model.Profile) {
		p.Opened, p.Watched["3"], p.PlexSaid["3"] = noon, model.Watched{Total: 8, Seen: 8, Last: noon}, 10
		p.Entries["3"] = model.Entry{Answer: model.Loved, At: noon, From: "plex"}
		p.Plex = model.Plex{ClientID: who, Token: "account-" + who, Checked: noon, Servers: map[string]model.Server{
			one:   {Token: "k1", ID: "m-home", Way: one, Checked: noon, Shows: map[string]model.Rated{"1": {}}},
			other: {Token: "k2", ID: "m-rented", Way: safe, Checked: noon, Shows: map[string]model.Rated{"3": {Rating: 10}}},
		}}
	})
}

// still says that nothing of that is lost.
func (b *bench) still(what string, people ...string) {
	b.t.Helper()
	for _, who := range people {
		if p := b.profileOf(who); p.Watched["3"].Seen != 8 || p.Entries["3"].Answer != model.Loved {
			b.t.Errorf("%s, %s: watched %+v, answered %+v, servers %+v", what, who, p.Watched["3"], p.Entries["3"], p.Plex.Servers)
		}
	}
}

// oneOff is how it is when the rented server is off, and the show is on the one at home too, where nobody watched it.
func (b *bench) oneOff() {
	b.plex.open = func(s plex.Server) (string, error) {
		if s.ID == rented.ID {
			return "", plex.Lost
		}
		return s.Ways[0], nil
	}
	b.plex.each = func(string) ([]plex.Show, error) {
		return []plex.Show{{TMDB: "3", Name: "Show 03"}, {TMDB: "1", Name: "Show 01"}}, nil
	}
}

// Everyone is read at once after the owner emptied the setting. The others know the owner's servers from before by then.
func TestEmptyingTheSettingLosesNothing(t *testing.T) {
	b := unset(t, atHome, rented)
	for _, who := range []string{"p2", "owner"} {
		b.watchedOn(who, home, box)
	}
	b.keepServers()
	b.plex.open = func(plex.Server) (string, error) { return "", plex.Blocked }
	for _, who := range []string{"p2", "owner"} { // the others first
		b.readPlex(t.Context(), who)
		if l := b.profileOf(who).Plex.Servers; len(l) != 2 || len(l["plex:m-rented"].Shows) != 1 || len(l["plex:m-home"].Shows) != 1 {
			t.Errorf("%s: %+v", who, l)
		}
	}
	if a := b.ok(theirs("p2", look)); a.State.Plex.Problem != "plex.problem.ask" {
		t.Errorf("%+v", a.State.Plex)
	}
	b.oneOff()
	for _, who := range []string{"p2", "owner"} {
		b.readPlex(t.Context(), who)
	}
	b.still("with one server off", "p2", "owner")
}

// plex.tv may give an odd answer once, or leave out a server for as long as it is off.
func TestAServerPlexLeavesOut(t *testing.T) {
	b := unset(t, atHome, rented)
	b.watchedOn("owner", "plex:m-home", "plex:m-rented")
	b.watchedOn("p2", "plex:m-home", "plex:m-rented")
	b.oneOff()
	for _, c := range []struct {
		what           string
		all            []plex.Server
		servers, whole string
	}{
		{"nothing at all", nil, "", "plex.problem.none"},
		{"only one", []plex.Server{atHome}, "Living room", ""},
		{"both again", []plex.Server{atHome, rented}, "Attic lost, Living room", "plex.problem.some"},
	} {
		b.lists(c.all...)
		b.readPlex(t.Context(), store.Owner)
		if a := b.ok(look); problems(a) != c.servers || a.State.Plex.Problem != c.whole {
			t.Errorf("%s: %q, %q", c.what, problems(a), a.State.Plex.Problem)
		}
		if a := b.ok(theirs("p2", look)); !a.State.Plex.Configured {
			t.Errorf("%s: Plex isn't set up for others any more", c.what)
		}
		b.still(c.what, "owner")
	}
	b.lists(atHome)
	b.readPlex(t.Context(), store.Owner)
	b.ok(`{"do":"plex-disconnect"}`) // the next account may be another one, so nothing is held on to for it
	if l := b.profile().Plex.Servers; len(l) != 1 || l["plex:m-home"].Gone {
		t.Errorf("after signing out: %+v", l)
	}
}

func TestFillingTheSettingAgainLosesNothing(t *testing.T) {
	b := setup(t)
	b.patience = 100 * time.Millisecond
	b.plex.addresses = []string{home, box}
	b.watchedOn("owner", "plex:m-home", "plex:m-rented")
	b.edit(func(p *model.Profile) {
		x := p.Plex.Servers["plex:m-rented"]
		x.Token = "SECRET-rented"
		p.Plex.Servers["plex:m-rented"] = x
	})
	b.keepServers()
	if raw, _ := os.ReadFile(b.dir + "/profiles/owner.json"); strings.Contains(string(raw), "SECRET-rented") {
		t.Error("a key stayed that nothing uses")
	}
	if a := b.ok(look); problems(a) != "plex:32400, box.example.com:13400" || a.State.Plex.Allow != "" {
		t.Errorf("%q, %+v", problems(a), a.State.Plex)
	}
	away := true
	b.plex.server = func(a string) (plex.Access, error) {
		switch {
		case a == home:
			return plex.Access{Token: "k", ID: "m-home", Way: a}, nil
		case away:
			return plex.Access{}, plex.Away
		}
		return plex.Access{Token: "k", ID: "m-rented", Way: safe}, nil
	}
	b.oneOff()
	b.readPlex(t.Context(), store.Owner)
	b.still("with one off", "owner")
	away = false
	b.plex.each = func(a string) ([]plex.Show, error) {
		if a == box {
			return []plex.Show{{TMDB: "3", Name: "Show 03", Total: 8, Rating: new(10.0)}}, nil
		}
		return []plex.Show{{TMDB: "3", Name: "Show 03"}}, nil
	}
	b.readPlex(t.Context(), store.Owner)
	b.still("with both", "owner")
	if l := b.profile().Plex.Servers; len(l) != 2 || l[home].ID != "m-home" || l[box].ID != "m-rented" || b.profile().Plex.Problem != "" {
		t.Errorf("%+v", l)
	}
}

// A big library takes a while. Whoever just allowed the server isn't told to do it again meanwhile.
func TestTheWayIsOpenBeforeItIsRead(t *testing.T) {
	b := unset(t, atHome, rented)
	b.signedIn(map[string]model.Server{"plex:m-home": {ID: "m-home", Name: "Living room", Ways: atHome.Ways, Problem: "blocked"}, "plex:m-rented": {ID: "m-rented", Name: "Attic", Ways: rented.Ways, Problem: "blocked"}})
	b.edit(func(p *model.Profile) { p.Plex.Problem, p.Plex.Checked = "plex.problem.blocked", time.Time{} })
	b.plex.open = func(s plex.Server) (string, error) {
		if s.ID == rented.ID {
			return "", plex.Lost
		}
		return s.Ways[0], nil
	}
	n := 0
	b.plex.read = func(context.Context) {
		n++
		if a := b.ok(look); problems(a) != "Attic lost, Living room" || a.State.Plex.Problem != "plex.problem.some" || a.State.Plex.Checked != "" {
			t.Errorf("while it is read: %q, %+v", problems(a), a.State.Plex)
		}
	}
	b.readPlex(t.Context(), store.Owner)
	if a := b.ok(look); n != 1 || a.State.Plex.Checked == "" {
		t.Errorf("read %d times, %+v", n, a.State.Plex)
	}
}

// Someone may open the page just while the program looks which accounts are gone. The race detector would tell.
func TestComingBackWhileAccountsAreCounted(t *testing.T) {
	b := setup(t)
	b.accounts(model.Account{ID: 1, Name: "Boss"})
	for _, who := range []string{"p2", "p3", "p4", "p5"} {
		b.signed(who, map[string]string{home: ""})
	}
	var all sync.WaitGroup
	all.Go(func() {
		for range 20 {
			b.whoLeft(t.Context())
		}
	})
	for range 40 {
		b.ok(theirs("p3", hello))
	}
	all.Wait()
}

// Signing out is the owner's own matter: the servers stay where they are, and everyone else goes on with them.
func TestTheOwnerSignsOutAlone(t *testing.T) {
	b := unset(t, atHome)
	for _, who := range []string{"owner", "p2"} {
		b.watchedOn(who, "plex:m-home", "plex:m-rented")
	}
	b.ok(`{"do":"plex-disconnect"}`)
	b.plex.keys = nil
	b.readPlex(t.Context(), "p2")
	if a := b.ok(theirs("p2", look)); !a.State.Plex.Configured || problems(a) != "Living room" || a.State.Plex.Problem != "" || len(b.plex.keys) != 1 {
		t.Errorf("%+v, read %+v", a.State.Plex, b.plex.keys)
	}
}

// The next sign-in may be another account. What the first one watched on a server the second can't use doesn't hold it back.
func TestAnotherAccountStartsAnew(t *testing.T) {
	for _, before := range []string{"plex:m-rented", box} { // in the second case the setting was emptied in between
		b := unset(t, atHome)
		b.watchedOn("owner", "plex:m-home", before)
		if before == box {
			b.plex.addresses = []string{home, box}
		}
		b.ok(`{"do":"plex-disconnect"}`)
		b.plex.addresses = []string{}
		b.keepServers()
		b.edit(func(p *model.Profile) { p.Plex.Token = "account-2" })
		b.oneOff()
		b.readPlex(t.Context(), store.Owner)
		if p := b.profile(); p.Watched["3"].Seen != 0 || p.Entries["3"].Answer != "" || len(p.Plex.Servers) != 1 {
			t.Errorf("%s: %+v, %+v, %+v", before, p.Watched["3"], p.Entries["3"], p.Plex.Servers)
		}
	}
}

func TestAServerThatIsGone(t *testing.T) {
	b := unset(t, atHome)
	b.signedIn(map[string]model.Server{home: {Token: "k", ID: "m-home", Checked: noon, Shows: map[string]model.Rated{"5": {}}}, "http://plex.example.com:80": {Token: "k", ID: "m-home", Checked: noon, Shows: map[string]model.Rated{"5": {}}},
		box: {Token: "k", ID: "m-friend", Checked: noon}})
	b.keepServers()
	b.readPlex(t.Context(), store.Owner)
	if l := b.profile().Plex.Servers; len(l) != 2 || l["plex:m-home"].Gone || !l[box].Gone { // it stood in the setting twice
		t.Errorf("%+v", l)
	}
	if l := b.homes(); !slices.Equal(l, []string{"m-home"}) { // the owner doesn't see the other one, so nobody is told to ask for it
		t.Errorf("others get %v", l)
	}
	b.edit(func(p *model.Profile) {
		x := p.Plex.Servers["plex:m-home"]
		x.Token = "SECRET-gone"
		p.Plex.Servers["plex:m-home"] = x
	})
	b.edit(func(p *model.Profile) { p.Opened = noon }) // now the copy has the key as well
	b.lists(rented)
	b.readPlex(t.Context(), store.Owner)
	files, _ := filepath.Glob(b.dir + "/profiles/*")
	for _, f := range files {
		if raw, _ := os.ReadFile(f); strings.Contains(string(raw), "SECRET-gone") {
			t.Errorf("%s still holds its key", filepath.Base(f))
		}
	}

	// Someone whose servers are all gone hears what is really wrong.
	b.watchedOn("p2", "plex:m-home", "plex:m-rented")
	b.lists()
	b.readPlex(t.Context(), "p2")
	b.plex.named = func() ([]plex.Server, error) { return nil, plex.SignIn }
	b.readPlex(t.Context(), "p2")
	if a := b.ok(theirs("p2", look)); a.State.Plex.Problem != "plex.problem.signin" {
		t.Errorf("%+v", a.State.Plex)
	}
}

// The owner tries the empty setting and goes back to the addresses, and nobody was read in between.
func TestThereAndBackAgain(t *testing.T) {
	b := unset(t)
	b.watchedOn("p2", home, box)
	b.keepServers()
	b.plex.addresses = []string{home, box}
	b.keepServers()
	if l := b.profileOf("p2").Plex.Servers; len(l) != 2 || l[home].Gone || l[box].Gone || len(l[box].Shows) != 1 {
		t.Errorf("%+v", l)
	}
}

// The setting may hold two addresses of one server. Neither takes the place of the other, or each reading would be a first one.
func TestOneServerTwice(t *testing.T) {
	was := map[string]model.Server{home: {ID: "m", Checked: noon}, box: {ID: "m", Checked: noon}, "plex:m-old": {ID: "m-old", Checked: noon, Gone: true}}
	l := []opened{{address: home, Access: plex.Access{ID: "m"}}, {address: box, Access: plex.Access{ID: "m"}}}
	if now := rename(was, l); !reflect.DeepEqual(now, was) {
		t.Errorf("%+v", now)
	}
}
