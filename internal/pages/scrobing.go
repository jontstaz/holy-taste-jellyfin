package pages

import (
	"context"
	"errors"
	"log"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"taste/internal/lang"
	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/scrob"
	"taste/internal/store"
)

// scrobServer is one address of the setting, as the page shows it.
type scrobServer struct {
	Address string `json:"-"`              // what it is kept under
	Name    string `json:"name"`           // name and port, from the setting
	Allow   string `json:"allow"`          // the name and port that HolyArrs has to allow
	Problem string `json:"problem"`        // a scrob.Problem, or nothing
	Checked string `json:"checked"`        // empty before the first time
	Code    string `json:"code,omitempty"` // the code to approve in Scrob, while it waits
	Link    string `json:"link,omitempty"` // where to approve it, with the code already in it
}

// scrobState is what someone's page says about Scrob.
type scrobState struct {
	Configured bool          `json:"configured"` // the owner put an address in the setting
	Connected  bool          `json:"connected"`
	Problem    string        `json:"problem"`
	Unmatched  int           `json:"unmatched"`
	Checked    string        `json:"checked"` // empty before the first time
	Servers    []scrobServer `json:"servers"`
	Allow      string        `json:"allow"` // the names HolyArrs has to allow, all in one line; for the owner
}

// onScrobCode is a code that waits in one Scrob instance, and where the person goes to approve it.
type onScrobCode struct {
	code scrob.Code
	link string
}

// scrobCodeSet is the codes of one try to sign in, one for each Scrob instance that answered. Its place in memory says
// which try they belong to.
type scrobCodeSet struct{ at map[string]onScrobCode }

// scrobConnected says whether this person has a Scrob sign-in.
func scrobConnected(j model.Scrob) bool {
	for _, x := range j.Servers {
		if x.Token != "" {
			return true
		}
	}
	return false
}

// scrobState is what someone's page says about Scrob.
func (s *Pages) scrobState(p model.Profile, who string) scrobState {
	addresses := s.Scrob.Servers()
	out := scrobState{Configured: len(addresses) > 0, Connected: scrobConnected(p.Scrob), Problem: p.Scrob.Problem, Unmatched: p.Scrob.Unmatched, Checked: stamp(p.Scrob.Checked), Servers: s.scrobServers(p, who)}
	if who == store.Owner {
		out.Allow = jellyfinAllow(addresses)
	}
	if who != store.Owner && out.Connected && len(p.Scrob.Servers) > 0 && len(addresses) > 0 {
		out.Problem = theirScrobProblem(out.Servers)
	}
	return out
}

// scrobServers gives each server with its state. Others don't see what only the owner could repair.
func (s *Pages) scrobServers(p model.Profile, who string) []scrobServer {
	addresses := s.Scrob.Servers()
	out := []scrobServer{}
	if len(addresses) == 0 {
		return out
	}
	s.mu.Lock()
	looked, codes := s.at(who).lookedS, s.at(who).scrobCodes
	s.mu.Unlock()
	for _, a := range addresses {
		had := p.Scrob.Servers[a]
		x := scrobServer{Address: a, Name: media.Name(a), Allow: media.Name(a), Problem: had.Problem, Checked: stamp(had.Checked)}
		if now, there := looked[a]; there {
			x.Problem = now
		}
		if codes != nil {
			if c, ok := codes.at[a]; ok {
				x.Code, x.Link = c.code.User, c.link
			}
		}
		if who != store.Owner {
			x.Allow = ""
			switch scrob.Problem(x.Problem) {
			case "", scrob.SignIn, scrob.Away:
			default:
				x.Problem = askOwner
			}
		}
		out = append(out, x)
	}
	return out
}

// theirScrobProblem says in one text key what is wrong, for others: with the servers their account can use.
func theirScrobProblem(servers []scrobServer) string {
	var wrong []string
	for _, x := range servers {
		if x.Problem != "" {
			wrong = append(wrong, x.Problem)
		}
	}
	switch {
	case len(wrong) == 0:
		return ""
	case len(wrong) < len(servers):
		return "scrob.problem.some"
	case slices.Contains(wrong, string(scrob.SignIn)):
		return "scrob.problem.signin"
	case slices.Contains(wrong, askOwner):
		return "scrob.problem.ask"
	}
	return "scrob.problem." + wrong[0]
}

func scrobIdentity(p model.Profile) scrob.Identity {
	return scrob.Identity{Client: lang.T("app.name", nil)}
}

func (s *Pages) setScrobCodes(who string, c *scrobCodeSet) {
	s.mu.Lock()
	s.at(who).scrobCodes = c
	s.mu.Unlock()
}

func (s *Pages) scrobCodesOf(who string) *scrobCodeSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.at(who).scrobCodes
}

func (s *Pages) setLookedScrob(who string, l map[string]string) {
	s.mu.Lock()
	s.at(who).lookedS = l
	s.mu.Unlock()
}

// scrobLink is where the person goes to approve a code: what Scrob says, unless it names a computer of its own with
// nothing but localhost in it (which only works on that computer), and then the address from the setting.
func scrobLink(address string, c scrob.Code) string {
	if u, err := url.Parse(c.Link); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
		if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return c.Link
		}
	}
	return strings.TrimRight(address, "/") + "/link?code=" + url.QueryEscape(c.User)
}

// startScrob asks at every address whether Scrob is there, and for a code at each that answers. A code is no use
// before that. Without a code, the state says what is wrong with each server.
func (s *Pages) startScrob(ctx context.Context, who string, p model.Profile) reply {
	s.setScrobCodes(who, nil)
	addresses := s.Scrob.Servers()
	if len(addresses) == 0 {
		return yes
	}
	cx, stop := context.WithTimeout(ctx, s.patience)
	defer stop()
	found := make([]string, len(addresses))
	codes := map[string]onScrobCode{}
	var mu sync.Mutex
	var all sync.WaitGroup
	for i, a := range addresses {
		all.Go(func() {
			if err := s.Scrob.Check(cx, scrobIdentity(p), a); err != nil {
				found[i] = string(wrong(p.Scrob.Servers[a], err))
				return
			}
			code, err := s.Scrob.StartLink(cx, scrobIdentity(p), a)
			if err != nil {
				found[i] = string(wrong(p.Scrob.Servers[a], err))
				return
			}
			mu.Lock()
			codes[a] = onScrobCode{code: code, link: scrobLink(a, code)}
			mu.Unlock()
		})
	}
	all.Wait()
	looked := map[string]string{}
	for i, a := range addresses {
		looked[a] = found[i]
	}
	s.setLookedScrob(who, looked)
	if len(codes) > 0 {
		s.setScrobCodes(who, &scrobCodeSet{codes})
	}
	return yes
}

// checkScrob looks whether a code was approved in Scrob. The page asks every few seconds until the codes are gone.
func (s *Pages) checkScrob(ctx context.Context, who string, p model.Profile) reply {
	codes := s.scrobCodesOf(who)
	if codes == nil {
		return yes
	}
	addresses := slices.Sorted(maps.Keys(codes.at))
	type said struct {
		session scrob.Session
		problem scrob.Problem
		final   bool // the code is no more: it ran out, or was turned down
	}
	got := make([]said, len(addresses))
	var all sync.WaitGroup
	cx, stop := context.WithTimeout(ctx, s.patience)
	defer stop()
	for i, a := range addresses {
		all.Go(func() {
			session, err := s.Scrob.CheckLink(cx, scrobIdentity(p), a, codes.at[a].code)
			if err != nil {
				said := said{problem: problem(err)}
				said.final = said.problem == scrob.SignIn
				got[i] = said
				return
			}
			got[i] = said{session: session}
		})
	}
	all.Wait()
	waiting := map[string]onScrobCode{}
	signed := false
	for i, a := range addresses {
		switch g := got[i]; {
		case g.session.Access != "":
			signed = true
		case g.final:
		default:
			waiting[a] = codes.at[a] // still to be approved, or not answered just now
		}
	}
	if signed {
		given := true
		r := s.save(who, "", func(now *model.Profile) {
			if given = s.scrobCodesOf(who) == codes; !given { // the person pressed Disconnect, or asked for another code, meanwhile
				return
			}
			if now.Scrob.Servers == nil {
				now.Scrob.Servers = map[string]model.Server{}
			}
			for i, a := range addresses {
				if g := got[i]; g.session.Access != "" {
					now.Scrob.Servers[a] = model.Server{Token: g.session.Access, Refresh: g.session.Refresh, Until: g.session.Until, Way: a}
				}
			}
			now.Plex = signedOutPlex(now.Plex) // one media server at a time
			now.Jellyfin = signedOutJellyfin(now.Jellyfin)
		})
		if !r.ok || !given {
			return r
		}
		s.setPin(who, nil)
		s.setCodes(who, nil)
		s.mu.Lock()
		stopPlex, stopJellyfin := s.at(who).stopReading, s.at(who).stopJellyfin
		s.mu.Unlock()
		stopPlex()
		stopJellyfin()
		s.setLookedScrob(who, nil)
		s.wantScrob(who)
	}
	if s.scrobCodesOf(who) == codes { // it wasn't changed meanwhile
		if len(waiting) == 0 {
			s.setScrobCodes(who, nil)
		} else {
			s.setScrobCodes(who, &scrobCodeSet{waiting})
		}
	}
	return yes
}

// disconnectScrob forgets the sign-in: codes that are being checked no longer count, and a reading ends. Of each server
// only the titles stay that this account had watched or rated there, so the next account's first reading can tell what
// to take back.
func (s *Pages) disconnectScrob(op, who string) reply {
	s.setScrobCodes(who, nil)
	s.setLookedScrob(who, nil)
	_, err := s.Store.Forget(who, op, func(p *model.Profile) error {
		p.Scrob = signedOutScrob(p.Scrob)
		return nil
	})
	s.mu.Lock()
	stop := s.at(who).stopScrob
	s.mu.Unlock()
	stop()
	return saved(err)
}

// signedOutScrob keeps of a Scrob sign-in only what the next account's first reading needs: the titles this one had
// watched or rated there. Never its tokens.
func signedOutScrob(j model.Scrob) model.Scrob {
	keep := model.Scrob{Servers: map[string]model.Server{}}
	for a, x := range j.Servers {
		if !x.Gone {
			keep.Servers[a] = model.Server{Shows: x.Shows}
		}
	}
	return keep
}

// inStepScrob keeps the servers that are in the setting, like inStep does for Plex. One that was taken out goes, with
// its tokens.
func (s *Pages) inStepScrob(j *model.Scrob) {
	keep := map[string]model.Server{}
	for _, a := range s.Scrob.Servers() {
		if x, ok := j.Servers[a]; ok {
			keep[a] = x
		}
	}
	j.Servers = keep
}

// keepScrobServers does that once: HolyArrs starts the program again when the setting changes. It is for everyone, also
// for those who haven't been here for long: nobody's tokens stay for a server that is gone.
func (s *Pages) keepScrobServers() {
	for _, who := range s.Store.People() {
		p, err := s.Store.Read(who)
		if err != nil {
			continue
		}
		now := p.Scrob
		s.inStepScrob(&now)
		if len(now.Servers) == len(p.Scrob.Servers) {
			continue
		}
		// Forget, so that the copy on disk holds no token of a server that is gone.
		if _, err := s.Store.Forget(who, "", func(p *model.Profile) error { s.inStepScrob(&p.Scrob); return nil }); err != nil {
			log.Printf("could not save which Scrob servers there are: %v", err)
		}
	}
}

// wantScrob wishes for someone's Scrob to be read as soon as possible.
func (s *Pages) wantScrob(who string) {
	s.mu.Lock()
	s.at(who).scrobWanted = true
	s.mu.Unlock()
	wake(s.scrobNow)
}

// followScrob reads Scrob for everyone who is active every half hour, and for one person when asked to, the way
// followPlex reads Plex. People are read side by side, but nobody twice at the same time.
func (s *Pages) followScrob(ctx context.Context) {
	s.keepScrobServers()
	room := make(chan struct{}, abreast)
	var all sync.WaitGroup
	defer all.Wait()
	read := func(who string) {
		s.mu.Lock()
		one := s.at(who)
		busy := one.scrobReading
		one.scrobReading, one.scrobWanted = true, true
		s.mu.Unlock()
		if busy {
			return // it is read once more right after
		}
		all.Go(func() {
			select {
			case room <- struct{}{}:
				s.readScrob(ctx, who)
				<-room
			case <-ctx.Done():
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if one.scrobReading = false; one.scrobWanted {
				wake(s.scrobNow)
			}
		})
	}
	for {
		for _, who := range s.active() {
			read(who)
		}
		for next := time.After(30 * time.Minute); next != nil; {
			select {
			case <-ctx.Done():
				return
			case <-s.scrobNow:
				for _, who := range s.wantingScrob() {
					read(who)
				}
			case <-next:
				next = nil
			}
		}
	}
}

func (s *Pages) wantingScrob() (out []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for who, one := range s.people {
		if one.scrobWanted {
			out = append(out, who)
		}
	}
	return out
}

// keepScrobTokens saves the pair of tokens a refresh gave, as long as the person is still signed in with the one before.
// A refresh token works once: when this can't be saved, what came back is lost, and the person connects again.
func (s *Pages) keepScrobTokens(who, address, before string, sess scrob.Session) bool {
	kept := false
	_, err := s.Store.Change(who, "", func(p *model.Profile) error {
		x := p.Scrob.Servers[address]
		if x.Token != before {
			return errGone
		}
		x.Token, x.Refresh, x.Until, x.Problem = sess.Access, sess.Refresh, sess.Until, ""
		p.Scrob.Servers[address] = x
		kept = true
		return nil
	})
	if err != nil && !errors.Is(err, errGone) {
		log.Printf("could not save what Scrob said: %v", err)
	}
	return kept
}

func (s *Pages) readScrob(ctx context.Context, who string) {
	cx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	s.mu.Lock()
	s.at(who).scrobWanted = false
	s.at(who).stopScrob = stop
	s.mu.Unlock()
	p, err := s.Store.Read(who)
	if err != nil || !scrobConnected(p.Scrob) {
		return
	}
	now := s.now()
	s.mu.Lock()
	s.at(who).scrobTried = now
	s.mu.Unlock()
	guard := map[string]string{}       // the token each server is read with, to see that nobody signed out meanwhile
	said := map[string]media.Reading{} // what each server said, or why it couldn't be read
	var keys []scrob.Key
	for _, a := range s.Scrob.Servers() {
		x := p.Scrob.Servers[a]
		if x.Token == "" {
			continue
		}
		guard[a] = x.Token
		if x.Until.IsZero() || !now.Add(time.Minute).Before(x.Until) {
			// It ran out, or is about to. The refresh token is the only way to a new one, and it works once.
			if x.Refresh == "" {
				said[a] = media.Reading{Address: a, Err: scrob.SignIn}
				continue
			}
			sess, err := s.Scrob.Refresh(cx, scrobIdentity(p), a, x.Refresh)
			if err != nil {
				said[a] = media.Reading{Address: a, Err: problem(err)}
				continue
			}
			if !s.keepScrobTokens(who, a, x.Token, sess) {
				continue // signed out, or signed in again, meanwhile
			}
			guard[a] = sess.Access
			keys = append(keys, scrob.Key{Address: a, Token: sess.Access})
			continue
		}
		keys = append(keys, scrob.Key{Address: a, Token: x.Token})
	}
	read := s.Scrob.Read(cx, scrobIdentity(p), keys)
	// A token Scrob no longer takes is asked about once more with the refresh token, before the person is told to
	// connect again.
	for i, r := range read {
		if r.Err == nil || problem(r.Err) != scrob.SignIn {
			continue
		}
		before, err := s.Store.Read(who)
		if err != nil {
			continue
		}
		x := before.Scrob.Servers[r.Address]
		if x.Refresh == "" || x.Token != guard[r.Address] {
			continue
		}
		sess, err := s.Scrob.Refresh(cx, scrobIdentity(before), r.Address, x.Refresh)
		if err != nil || !s.keepScrobTokens(who, r.Address, x.Token, sess) {
			continue
		}
		if again := s.Scrob.Read(cx, scrobIdentity(before), []scrob.Key{{Address: r.Address, Token: sess.Access}}); len(again) == 1 {
			guard[r.Address], read[i] = sess.Access, again[0]
		}
	}
	if cx.Err() != nil {
		return
	}
	for _, r := range read {
		said[r.Address] = r
	}
	s.mu.Lock()
	s.at(who).lookedS = nil
	for _, r := range said {
		for _, x := range r.Shows {
			if x.TMDB != "" {
				s.names[x.TMDB] = x.Name
			}
		}
	}
	s.mu.Unlock()
	news, err := s.keepScrobReading(who, guard, said)
	if err != nil {
		if !errors.Is(err, errGone) {
			log.Printf("could not save what Scrob says: %v", err)
		}
		return
	}
	sides := s.sidesOf(who)
	if news = slices.DeleteFunc(news, func(side string) bool { return !slices.Contains(sides, side) }); len(news) > 0 {
		s.news(who, news...)
	}
	wake(s.warm)
}

// keepScrobReading saves what Scrob said, as long as the person is still signed in with the same tokens. guard are the
// tokens each server was read with. It gives the sides with much that is new: all of them when a server was read for
// the first time and had something to tell, else a side a server knew nothing of before.
func (s *Pages) keepScrobReading(who string, guard map[string]string, said map[string]media.Reading) (news []string, err error) {
	now, save := s.now(), s.Store.Change
	if had, err := s.Store.Read(who); err == nil && slices.ContainsFunc(slices.Collect(maps.Keys(had.Scrob.Servers)), func(a string) bool {
		return !slices.Contains(s.Scrob.Servers(), a)
	}) {
		save = s.Store.Forget // so that the copy on disk holds no token of a server that is gone
	}
	_, err = save(who, "", func(p *model.Profile) error {
		for a, token := range guard {
			if p.Scrob.Servers[a].Token != token {
				return errGone
			}
		}
		if p.Scrob.Servers == nil {
			p.Scrob.Servers = map[string]model.Server{}
		}
		s.inStepScrob(&p.Scrob)
		before, first := maps.Clone(p.Scrob.Servers), false
		var read []media.Reading
		for _, a := range s.Scrob.Servers() {
			had, ok := p.Scrob.Servers[a]
			if !ok {
				continue
			}
			r, there := said[a]
			if !there {
				continue
			}
			r.Address = a
			first = first || r.Err == nil && len(r.Shows) > 0 && had.Checked.IsZero()
			read = append(read, r)
		}
		moveOn(p, func() { s.Scrob.Apply(p, read, now) })
		news = slices.DeleteFunc(slices.Clone(model.Sides), func(side string) bool {
			for a, x := range p.Scrob.Servers {
				if first || knows(x, side) && !knows(before[a], side) {
					return false
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return news, nil
}
