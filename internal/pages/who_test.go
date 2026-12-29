package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"taste/internal/importer"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// named is HolyArrs with these accounts. Without any it doesn't say who there is.
type named struct {
	Shows
	mu    sync.Mutex
	l     []model.Account
	asked int
}

func (n *named) Users(context.Context) ([]model.Account, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.asked++; n.l == nil {
		return nil, errors.New("no names")
	}
	return slices.Clone(n.l), nil
}

func (b *bench) accounts(l ...model.Account) *named {
	n := &named{Shows: b.shows, l: l}
	b.Shows = n
	return n
}

// newPage is what a page knows about who may be looking.
type newPage struct {
	People     []account
	LanguageOf map[string]string
	Back       []struct{ Key, Who, Looks string }
	Last       map[string]string
}

func (b *bench) open() (o newPage) {
	b.t.Helper()
	html := string(b.Serve(b.t.Context(), "index.html").Body)
	for name, into := range map[string]any{"people": &o.People, "languageOf": &o.LanguageOf, "back": &o.Back, "last": &o.Last} {
		_, rest, ok := strings.Cut(html, "taste."+name+"=")
		if err := json.NewDecoder(strings.NewReader(rest)).Decode(into); !ok || err != nil {
			b.t.Fatalf("the page doesn't say taste.%s: %v", name, err)
		}
	}
	return o
}

const looks = "en-GB Europe/London 390 844 Browser"

// again is what a page says right before it opens itself anew.
func again(who, looks string) string {
	return theirs(who, fmt.Sprintf(`{"do":"place","again":true,"quiet":true,"looks":%q,"place":{"tab":"you"}}`, looks))
}

// claim is the first action of a page that goes on with a key, and notMine what a page says about one that isn't its own.
func claim(who, key string) string {
	return theirs(who, fmt.Sprintf(`{"do":"state","zone":"UTC","open":true,"looks":%q,"taken":%q}`, looks, key))
}
func notMine(who, key string) string {
	return theirs(who, fmt.Sprintf(`{"do":"state","quiet":true,"taken":%q}`, key))
}

func (b *bench) refused(action string) {
	b.t.Helper()
	if a := b.do(action); a.OK || a.Say != "who.again" || strings.Contains(a.raw, `"state"`) {
		b.t.Errorf("went on as someone: %.200s", a.raw)
	}
}

func TestAKeyCountsOnce(t *testing.T) {
	b := setup(t)
	b.ok(again("p2", looks))
	o := b.open()
	if len(o.Back) != 1 || o.Back[0].Who != "p2" || o.Back[0].Looks != looks || len(o.Back[0].Key) < 10 {
		t.Fatalf("%+v", o.Back)
	}
	key := o.Back[0].Key
	b.refused(claim("p3", key)) // it is p2's
	begin := time.Now()
	if a := b.ok(claim("p2", key)); a.State.Who != "p2" || time.Since(begin) > time.Second {
		t.Errorf("%q after %v", a.State.Who, time.Since(begin))
	}
	b.refused(claim("p2", key))
	b.refused(claim("p2", "made-up"))
	if o := b.open(); len(o.Back) != 0 {
		t.Errorf("still given out: %+v", o.Back)
	}
}

func TestAKeyInTwoPagesCountsForNone(t *testing.T) {
	b := setup(t)
	b.patience = 300 * time.Millisecond
	b.ok(again("p2", looks))
	key := b.open().Back[0].Key
	if two := b.open().Back; len(two) != 1 || two[0].Key != key {
		t.Fatalf("%+v", two)
	}
	var both sync.WaitGroup
	for range 2 { // both look like the page before
		both.Go(func() { b.refused(claim("p2", key)) })
	}
	both.Wait()
	b.refused(claim("p2", key))

	// The other page says nothing, so nobody knows whose it is.
	b.ok(again("p2", looks))
	key = b.open().Back[0].Key
	b.open()
	b.refused(claim("p2", key))
	b.do(notMine("p2", key)) // too late
	b.refused(claim("p2", key))
}

// Two people whose pages open themselves anew at the same moment: each new page has both keys. It says which one isn't its own.
func TestTwoAtOnceGoOnAsThemselves(t *testing.T) {
	b := setup(t)
	b.ok(again("p2", looks))
	b.ok(again("p3", "another browser"))
	keys := map[string]string{}
	for range 2 {
		o := b.open()
		if len(o.Back) != 2 {
			t.Fatalf("%+v", o.Back)
		}
		for _, x := range o.Back {
			keys[x.Who] = x.Key
		}
	}
	done := make(chan answered)
	go func() { done <- b.do(claim("p2", keys["p2"])) }() // before the other one has said a word
	time.Sleep(50 * time.Millisecond)
	select {
	case a := <-done:
		t.Fatalf("didn't wait for the other page: %.200s", a.raw)
	default:
	}
	b.ok(notMine("p2", keys["p2"]))
	if a := <-done; !a.OK || a.State.Who != "p2" {
		t.Errorf("%.200s", a.raw)
	}
	b.ok(notMine("p3", keys["p3"]))
	if a := b.do(claim("p3", keys["p3"])); !a.OK || a.State.Who != "p3" {
		t.Errorf("%.200s", a.raw)
	}
}

// spent is what a page says about keys that fit it but that it has no use for: HolyArrs named the person, or nobody can be sure any more.
func spent(who string, keys ...string) string {
	return theirs(who, fmt.Sprintf(`{"do":"state","quiet":true,"open":true,"taken":%q}`, strings.Join(keys, " ")))
}

// The page a key was meant for is there and knows its person without it. Then the key is no good to anyone else.
func TestAKeyIsSpentWithoutBeingUsed(t *testing.T) {
	b := setup(t)
	b.ok(again("p2", looks))
	key := b.open().Back[0].Key
	begin := time.Now()
	if a := b.ok(spent("p2", key)); strings.Contains(a.raw, `"state"`) || time.Since(begin) > time.Second {
		t.Errorf("after %v: %.200s", time.Since(begin), a.raw)
	}
	if o := b.open(); len(o.Back) != 0 {
		t.Errorf("still given out: %+v", o.Back)
	}
	b.refused(claim("p2", key))

	// Somebody who looks the same opened the page in between and claims it first. They are asked.
	b.ok(again("p2", looks))
	key = b.open().Back[0].Key
	b.open()
	done := make(chan answered)
	go func() { done <- b.do(claim("p2", key)) }()
	time.Sleep(50 * time.Millisecond)
	b.ok(spent("p2", key))
	if a := <-done; a.OK || a.Say != "who.again" {
		t.Errorf("went on as someone: %.200s", a.raw)
	}
}

// It is no visit: a message that is shown once waits for the page that shows it.
func TestSpendingAKeyIsNoVisit(t *testing.T) {
	b := setup(t)
	b.editOf("p2", func(p *model.Profile) { p.Notice = "app.recovered" })
	b.ok(again("p2", looks))
	b.ok(spent("p2", b.open().Back[0].Key))
	if n := b.profileOf("p2").Notice; n != "app.recovered" {
		t.Errorf("notice %q", n)
	}
}

// Five people at once: each page says about all the other keys in one go.
func TestManyKeysInOneAction(t *testing.T) {
	b := setup(t)
	for i := range 5 {
		b.ok(again(store.Person(int64(i+2)), fmt.Sprint("browser ", i)))
	}
	one, two := b.open(), b.open()
	var rest []string
	for _, x := range two.Back {
		if x.Who != "p3" {
			rest = append(rest, x.Key)
		}
	}
	if len(rest) != 4 {
		t.Fatalf("%+v", two.Back)
	}
	b.ok(notMine("p2", strings.Join(rest, " ")))
	begin := time.Now()
	for _, x := range one.Back {
		if x.Who == "p3" {
			continue
		}
		if a := b.do(claim(x.Who, x.Key)); !a.OK || a.State.Who != x.Who {
			t.Errorf("%s: %.200s", x.Who, a.raw)
		}
	}
	if d := time.Since(begin); d > time.Second {
		t.Errorf("waited %v for a page that had said it all", d)
	}
}

func TestLaterThanAllowed(t *testing.T) {
	b := setup(t)
	b.ok(again("p2", looks))
	b.pass(5 * time.Second)
	if o := b.open(); len(o.Back) != 0 {
		t.Errorf("after 5 seconds: %+v", o.Back)
	}
	b.ok(again("p2", looks))
	b.pass(4 * time.Second)
	o := b.open()
	if len(o.Back) != 1 {
		t.Fatalf("after 4 seconds: %+v", o.Back)
	}
	b.pass(30 * time.Second)
	b.ok(claim("p2", o.Back[0].Key))

	b.ok(again("p2", looks))
	key := b.open().Back[0].Key
	b.pass(61 * time.Second)
	b.refused(claim("p2", key))
}

// A page says it twice when HolyArrs didn't open it the first time. The owner is always recognised, and so is a page that doesn't say how it looks.
func TestWhoIsHandedOver(t *testing.T) {
	b := setup(t)
	b.ok(again("p2", looks))
	first := b.open().Back[0].Key
	b.ok(again("p2", looks))
	o := b.open()
	if len(o.Back) != 1 || o.Back[0].Key == first {
		t.Errorf("%+v", o.Back)
	}
	b.refused(claim("p2", first))
	b.ok(claim("p2", o.Back[0].Key))
	b.ok(again("owner", looks))
	b.ok(again("p3", ""))
	b.ok(again("p4", strings.Repeat("x", 1000)))
	if o := b.open(); len(o.Back) != 0 {
		t.Errorf("%+v", o.Back)
	}
}

// HolyArrs didn't open the page, and then they pressed "Not you?": what the first try left behind must not lead back to them.
func TestNotYouTakesTheKeysBack(t *testing.T) {
	b := setup(t)
	b.ok(again("p2", looks))
	b.ok(again("p3", "another browser"))
	var given string // to a page that somebody opened meanwhile
	for _, x := range b.open().Back {
		if x.Who == "p2" {
			given = x.Key
		}
	}
	b.ok(again("p2", "a wider window"))
	b.ok(again("p2", ""))
	if o := b.open(); len(o.Back) != 1 || o.Back[0].Who != "p3" {
		t.Errorf("%+v", o.Back)
	}
	b.refused(claim("p2", given))
}

func TestTheLastNameInABrowser(t *testing.T) {
	b := setup(t)
	seen := func(who, looks string) {
		b.ok(theirs(who, fmt.Sprintf(`{"do":"state","zone":"UTC","open":true,"looks":%q}`, looks)))
		b.pass(time.Minute)
	}
	seen("p2", looks)
	seen("p3", looks)
	seen("p2", "another browser")
	b.ok(theirs("p2", hello)) // recognised without a question
	b.ok(theirs("owner", hello))
	if o := b.open(); len(o.Last) != 2 || o.Last[looks] != "p3" || o.Last["another browser"] != "p2" {
		t.Errorf("%v", o.Last)
	}
	for i := range 20 {
		seen("p2", fmt.Sprint("browser ", i))
	}
	if o := b.open(); len(o.Last) > 10 || o.Last["browser 19"] != "p2" {
		t.Errorf("%d kept", len(o.Last))
	}
}

func TestTheNamesInThePage(t *testing.T) {
	b := setup(t)
	n := b.accounts(model.Account{ID: 7, Name: "Ada"}, model.Account{ID: 3, Name: "Boss"}, model.Account{ID: 12, Name: `</script><b>"Zoë"`})
	names := func() (out []string) {
		for _, p := range b.open().People {
			out = append(out, fmt.Sprint(p.ID, " ", p.Name))
		}
		return out
	}
	want := []string{"7 Ada", `12 </script><b>"Zoë"`} // the owner has the lowest number, wherever they are in the list
	if got := names(); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if html := string(b.Serve(t.Context(), "index.html").Body); strings.Contains(html, `</script><b>`) {
		t.Error("a name ends the script")
	}
	if names(); n.asked != 1 {
		t.Errorf("asked %d times within a minute", n.asked)
	}
	b.pass(61 * time.Second)
	n.l = n.l[:2]
	if got := names(); !slices.Equal(got, want[:1]) || n.asked != 2 {
		t.Errorf("%q, asked %d times", got, n.asked)
	}
	// With one name left nobody is asked who they are, so somebody new must not be missing.
	n.l = append(n.l, model.Account{ID: 20, Name: "New"})
	if got := names(); len(got) != 2 {
		t.Errorf("%q", got)
	}
	for _, p := range b.open().People {
		if p.Old {
			t.Errorf("%+v", p)
		}
	}
	// HolyArrs doesn't answer. The names from before are better than none, and the page is told that somebody may be missing.
	b.pass(61 * time.Second)
	n.l = nil
	before := n.asked
	for range 2 {
		o := b.open()
		if len(o.People) != 2 || !o.People[0].Old || !o.People[1].Old || o.People[0].Name != "Ada" {
			t.Errorf("%+v", o.People)
		}
	}
	if n.asked != before+2 {
		t.Errorf("asked %d times, want it asked again each time", n.asked-before)
	}
	n.l = []model.Account{{ID: 3, Name: "Boss"}, {ID: 7, Name: "Ada"}, {ID: 20, Name: "New"}}
	if o := b.open(); len(o.People) != 2 || o.People[0].Old {
		t.Errorf("%+v", o.People)
	}
}

// slowNames takes its time, as when all calls to HolyArrs are taken.
type slowNames struct{ Shows }

func (slowNames) Users(ctx context.Context) ([]model.Account, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestThePageDoesntWaitLongForNames(t *testing.T) {
	b := setup(t)
	b.Shows = slowNames{b.shows}
	begin := time.Now()
	if o := b.open(); time.Since(begin) > 2500*time.Millisecond || len(o.People) != 0 {
		t.Errorf("%v, %+v", time.Since(begin), o.People)
	}
	b.accounts(model.Account{ID: 1, Name: "Boss"}, model.Account{ID: 2, Name: "Ada"})
	b.open()
	b.Shows = slowNames{b.shows} // with one name it is asked each time
	if o := b.open(); len(o.People) != 1 || o.People[0].Name != "Ada" || !o.People[0].Old {
		t.Errorf("%+v", o.People)
	}
}

func TestEverybodysLanguageIsInThePage(t *testing.T) {
	b := setup(t)
	b.ok(`{"do":"language","language":"en"}`)
	b.ok(theirs("p2", `{"do":"language","language":"pl"}`))
	b.ok(theirs("p3", hello))
	if l := b.open().LanguageOf; len(l) != 2 || l["owner"] != "en" || l["p2"] != "pl" {
		t.Errorf("%v", l)
	}
	b.start()
	b.ok(theirs("p2", `{"do":"language","language":""}`))
	if l := b.open().LanguageOf; len(l) != 1 || l["owner"] != "en" {
		t.Errorf("%v", l)
	}
}

// An account that is gone in HolyArrs is left alone. Its file stays, for when it was only a mistake.
func TestADeletedAccountIsLeftAlone(t *testing.T) {
	b := setup(t)
	n := b.accounts(model.Account{ID: 1, Name: "Boss"}, model.Account{ID: 2, Name: "Ada"}, model.Account{ID: 3, Name: "Ben"})
	for _, who := range []string{"owner", "p2", "p3"} {
		b.editOf(who, func(p *model.Profile) { p.Opened = noon })
	}
	b.open()
	if l := b.active(); len(l) != 3 {
		t.Errorf("%v", l)
	}
	n.l = n.l[:2]
	b.pass(2 * time.Minute)
	if o := b.open(); len(o.People) != 1 || o.People[0].Name != "Ada" {
		t.Errorf("%+v", o.People)
	}
	if l := b.active(); !slices.Equal(l, []string{"owner", "p2"}) {
		t.Errorf("%v", l)
	}
	if _, err := os.Stat(filepath.Join(b.dir, "profiles", "p3.json")); err != nil {
		t.Error(err)
	}
	n.l = nil // HolyArrs can't say: nobody is taken for gone
	b.pass(2 * time.Minute)
	b.open()
	if l := b.active(); len(l) != 3 {
		t.Errorf("%v", l)
	}
}

// The names are asked for once a minute. Who joined since then isn't gone: HolyArrs has just let them in.
func TestWhoJoinedAMomentAgoIsNotGone(t *testing.T) {
	b := setup(t)
	n := b.accounts(model.Account{ID: 1, Name: "Boss"}, model.Account{ID: 2, Name: "Ada"}, model.Account{ID: 3, Name: "Ben"})
	b.open()
	n.l = append(n.l, model.Account{ID: 4, Name: "Cy"})
	for range 2 { // the second time they are known
		b.ok(theirs("p4", `{"do":"state","zone":"UTC","open":true}`))
		if l := b.active(); !slices.Contains(l, "p4") {
			t.Errorf("%v", l)
		}
	}
	if n.asked != 2 {
		t.Errorf("asked %d times", n.asked)
	}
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
