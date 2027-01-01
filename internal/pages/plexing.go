package pages

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"taste/internal/lang"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// problem turns an error into what is wrong with Plex.
func problem(err error) plex.Problem {
	p := plex.Away
	errors.As(err, &p)
	return p
}

// wrong is problem for one server, knowing what is kept about it. HolyArrs says the same about a server that is switched
// off as about one that isn't allowed. One that answered before was allowed then, so most likely it is only off.
func wrong(had model.Server, err error) plex.Problem {
	if p := problem(err); p != plex.Blocked || had.ID == "" {
		return p
	}
	return plex.Away
}

// plexServer is one address of the setting, as the page shows it.
type plexServer struct {
	Name    string `json:"name"`    // name and port, or what its owner calls it when Plex named it
	Allow   string `json:"allow"`   // the name and port that HolyArrs has to allow for what is wrong now
	Problem string `json:"problem"` // a plex.Problem, or nothing
	Checked string `json:"checked"` // empty before the first time
}

// Problems that only others see. They can't set anything up, so they aren't told how.
const (
	askOwner = "ask"                    // of a server: the owner has something to do
	allAsk   = "plex.problem.ask"       // the same for all of them
	noAccess = "plex.problem.no_access" // their account can use none
)

// plexState is what someone's page says about Plex.
func (s *Pages) plexState(p model.Profile, who string) plexState {
	out := plexState{Configured: true, Connected: p.Plex.Token != "", Problem: p.Plex.Problem, Unmatched: p.Plex.Unmatched, Checked: stamp(p.Plex.Checked), Servers: s.plexServers(p, who)}
	if s.asksPlex() && who == store.Owner {
		out.Allow = s.allow(p.Plex)
	} else if s.asksPlex() {
		out.Configured = len(s.homes()) > 0
		out.Connected = out.Connected && out.Configured
	}
	if who != store.Owner && out.Connected && len(p.Plex.Servers) > 0 && len(s.servers(p.Plex)) > 0 {
		out.Problem = theirProblem(out.Servers)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if pin := s.at(who).pin; pin != nil {
		out.Code = pin.Code
	}
	return out
}

// plexServers gives each server with its state. Others don't see those their account can't use, nor what the owner would have to do.
func (s *Pages) plexServers(p model.Profile, who string) []plexServer {
	out := []plexServer{}
	if s.asksPlex() && p.Plex.Token == "" {
		return out
	}
	s.mu.Lock()
	looked := s.at(who).looked
	s.mu.Unlock()
	for _, a := range s.servers(p.Plex) {
		had := p.Plex.Servers[a]
		x := plexServer{Name: plex.Name(a), Allow: plex.Name(a), Problem: had.Problem, Checked: stamp(had.Checked)}
		if s.asksPlex() {
			x.Name, x.Allow = had.Name, ""
		}
		if now, there := looked[a]; there {
			x.Problem = now
		}
		if x.Problem == string(plex.Secure) {
			x.Allow = plex.Name(had.Way)
		}
		if who != store.Owner {
			x.Allow = ""
			switch plex.Problem(x.Problem) {
			case plex.NoAccess:
				continue
			case "", plex.SignIn, plex.Service, plex.Away:
			default:
				x.Problem = askOwner
			}
		}
		out = append(out, x)
	}
	return out
}

// theirProblem says in one text key what is wrong, for others: with the servers their account can use.
func theirProblem(servers []plexServer) string {
	var wrong []string
	for _, x := range servers {
		if x.Problem != "" {
			wrong = append(wrong, x.Problem)
		}
	}
	switch {
	case len(servers) == 0:
		return noAccess
	case len(wrong) == 0:
		return ""
	case len(wrong) < len(servers):
		return "plex.problem.some"
	case slices.Contains(wrong, string(plex.SignIn)):
		return "plex.problem.signin"
	case slices.Contains(wrong, askOwner):
		return allAsk
	}
	return "plex.problem." + wrong[0]
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// inStep makes the servers that are kept those of the setting. One that was taken out goes, with its token.
// The version for a single server didn't say which address it was about, so that is taken to be the first.
func (s *Pages) inStep(p *model.Plex) {
	old := p.Servers
	if old == nil {
		old = map[string]model.Server{}
	}
	now := map[string]model.Server{}
	for i, a := range s.Plex.Servers() {
		x := old[a]
		if x.Gone = false; i == 0 && p.Servers == nil {
			x = model.Server{Token: p.ServerToken, ID: p.ServerID, Checked: p.Checked, Unmatched: p.Unmatched}
		}
		now[a] = x
	}
	for a, x := range old { // which ones there are is known at the next reading
		if by := strings.HasPrefix(a, byPlex); by || s.asksPlex() {
			if now[a] = x; !by || !s.asksPlex() {
				leave(now, a)
			}
		}
	}
	p.Servers, p.ServerToken, p.ServerID = now, "", ""
}

// keepServers does that once: HolyArrs starts the program again when the setting changes. It is for everyone, also for those
// who haven't been here for long: nobody's token stays for a server that is gone.
func (s *Pages) keepServers() {
	for _, who := range s.Store.People() {
		s.keepServersOf(who)
	}
}

func (s *Pages) keepServersOf(who string) {
	p, err := s.Store.Read(who)
	if err != nil {
		return
	}
	now := p.Plex
	if s.inStep(&now); now.Token == "" && len(p.Plex.Servers) == 0 || p.Plex.ServerToken+p.Plex.ServerID == "" && maps.EqualFunc(now.Servers, p.Plex.Servers, func(a, b model.Server) bool { return a.Token == b.Token && a.Gone == b.Gone }) {
		return
	}
	// Forget, so that the copy on disk holds no token of a server that is gone.
	if _, err := s.Store.Forget(who, "", func(p *model.Profile) error { s.inStep(&p.Plex); return nil }); err != nil {
		log.Printf("could not save which Plex servers there are: %v", err)
	}
}

func (s *Pages) setPin(who string, p *plex.Pin) {
	s.mu.Lock()
	s.at(who).pin = p
	s.mu.Unlock()
}

func identity(p model.Profile) plex.Identity {
	return plex.Identity{ClientID: p.Plex.ClientID, Product: lang.T("app.name", nil)}
}

func (s *Pages) startPlex(ctx context.Context, who string, p model.Profile) reply {
	if p.Plex.ClientID == "" {
		p.Plex.ClientID = rand.Text()
		if r := s.save(who, "", func(now *model.Profile) { now.Plex.ClientID = p.Plex.ClientID }); !r.ok {
			return r
		}
	}
	s.setPin(who, nil)
	cx, stop := context.WithTimeout(ctx, s.patience)
	defer stop()
	if !s.asksPlex() && !s.findServers(cx, who, p) {
		return yes // without a code: the state says what is wrong with each server
	}
	pin, err := s.Plex.StartLink(cx, identity(p))
	if err != nil {
		return no("plex.problem.service")
	}
	s.setPin(who, &pin)
	return yes
}

// findServers asks at every address whether Plex is there, and says whether it is at any. A code is no use before that.
func (s *Pages) findServers(ctx context.Context, who string, p model.Profile) bool {
	cx, stop := context.WithTimeout(ctx, s.patience/2) // the rest is for the code
	defer stop()
	addresses := s.Plex.Servers()
	found := make([]string, len(addresses))
	var all sync.WaitGroup
	for i, a := range addresses {
		all.Go(func() {
			if err := s.Plex.Check(cx, identity(p), a); err != nil {
				found[i] = string(wrong(p.Plex.Servers[a], err))
			}
		})
	}
	all.Wait()
	looked := map[string]string{}
	for i, a := range addresses {
		looked[a] = found[i]
	}
	s.setLooked(who, looked)
	return slices.Contains(found, "")
}

func (s *Pages) setLooked(who string, l map[string]string) {
	s.mu.Lock()
	s.at(who).looked = l
	s.mu.Unlock()
}

// checkPlex looks whether the code was typed. The page asks every few seconds until the code is gone.
func (s *Pages) checkPlex(ctx context.Context, who string, p model.Profile) reply {
	s.mu.Lock()
	pin := s.at(who).pin
	s.mu.Unlock()
	if pin == nil {
		return yes
	}
	cx, stop := context.WithTimeout(ctx, s.patience)
	defer stop()
	token, err := s.Plex.CheckLink(cx, identity(p), *pin)
	if err != nil && problem(err) == plex.SignIn || token == "" && !pin.Until.IsZero() && s.now().After(pin.Until) {
		s.setPin(who, nil) // the code ran out
		return yes
	}
	if err != nil || token == "" {
		return yes // not yet
	}
	given := true
	r := s.save(who, "", func(now *model.Profile) {
		if given = s.isPin(who, pin); !given { // the person pressed Disconnect, or asked for another code, meanwhile
			return
		}
		now.Plex.Token, now.Plex.Problem = token, ""
		s.inStep(&now.Plex)
		for a, x := range now.Plex.Servers { // the keys were for the account of before
			x.Token, x.Way, x.Problem = "", "", ""
			now.Plex.Servers[a] = x
		}
		now.Jellyfin = signedOutJellyfin(now.Jellyfin) // one media server at a time
		now.Scrob = signedOutScrob(now.Scrob)
	})
	if !r.ok || !given {
		return r
	}
	s.setLooked(who, nil)
	s.setCodes(who, nil)
	s.mu.Lock()
	stopJellyfin, stopScrob := s.at(who).stopJellyfin, s.at(who).stopScrob
	s.mu.Unlock()
	stopJellyfin()
	stopScrob()
	s.setScrobCodes(who, nil)
	if p, err = s.Store.Read(who); err == nil {
		// What is wrong is good to know right away. Who only didn't answer in this short time is asked again below.
		servers, why := s.openServers(cx, who, p)
		if why == nil || cx.Err() == nil {
			s.keepFound(cx, who, token, servers, why)
		}
	}
	if s.isPin(who, pin) {
		s.setPin(who, nil)
	}
	s.wantPlex(who)
	return yes
}

func (s *Pages) isPin(who string, p *plex.Pin) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.at(who).pin == p
}

// disconnect forgets the sign-in: a code that is being checked no longer counts, and a reading ends. Of each server only the
// titles stay that this account had watched or rated there. The next account may be another one, and only so its first
// reading can tell what to take back.
func (s *Pages) disconnect(op, who string) reply {
	s.setPin(who, nil)
	s.setLooked(who, nil)
	_, err := s.Store.Forget(who, op, func(p *model.Profile) error {
		p.Plex = signedOutPlex(p.Plex)
		return nil
	})
	s.mu.Lock()
	stop := s.at(who).stopReading
	s.mu.Unlock()
	stop()
	return saved(err)
}

// signedOutPlex keeps of a Plex sign-in only what the next account's first reading needs: the titles this one had
// watched or rated there. Never its keys.
func signedOutPlex(p model.Plex) model.Plex {
	keep := model.Plex{ClientID: p.ClientID, Servers: map[string]model.Server{}}
	for a, x := range p.Servers {
		if !x.Gone {
			keep.Servers[a] = model.Server{Shows: x.Shows}
		}
	}
	return keep
}

// opened is one server, with the key for it or what is wrong.
type opened struct {
	address string // what it is kept under
	plex.Access
	err   error
	name  string // of one that Plex named, as is ways
	ways  []string
	later bool // it is only found so far: nothing is said about reading it
}

// openServers finds the key for every server. It asks each time whose server is at an address, because that can change.
// There can be none only when Plex names them, and the error says why.
func (s *Pages) openServers(ctx context.Context, who string, p model.Profile) ([]opened, error) {
	if s.asksPlex() {
		return s.openNamed(ctx, who, p)
	}
	addresses := s.Plex.Servers()
	out := make([]opened, len(addresses))
	var all sync.WaitGroup
	for i, a := range addresses {
		all.Go(func() {
			had := p.Plex.Servers[a]
			got, err := s.Plex.ServerToken(ctx, identity(p), a, p.Plex.Token)
			if err != nil && problem(err) == plex.Service && got.ID != "" && got.ID == had.ID && had.Token != "" && had.Way != "" {
				// Only the sign-in service is away. The key we have may still go to its own server, the way it went before.
				got, err = plex.Access{Token: had.Token, ID: had.ID, Way: had.Way}, nil
			}
			if err != nil {
				err = wrong(had, err)
			}
			out[i] = opened{address: a, Access: got, err: err}
		})
	}
	all.Wait()
	return out, nil
}

// keepFound saves how the servers are before they are read, which can take long. Of one that didn't answer in time nothing is
// said yet.
func (s *Pages) keepFound(ctx context.Context, who, token string, servers []opened, why error) {
	servers = slices.Clone(servers)
	for i, x := range servers {
		servers[i].later = x.err == nil || ctx.Err() != nil && (x.err == plex.Away || x.err == plex.Service)
	}
	_, _ = s.keepReading(who, token, servers, nil, why)
}

// keepReading saves the keys and what the servers said, as long as the person is still signed in with token. servers and why are
// what openServers gave. It gives the sides with much that is new: all of them when a server was read for the first time and had
// something to tell, else a side a server knew nothing of before. So the first movies are news after an update from a version
// that read only shows.
func (s *Pages) keepReading(who, token string, servers []opened, said map[string]plex.Reading, why error) (news []string, err error) {
	now, save := s.now(), s.Store.Change
	if had, err := s.Store.Read(who); err == nil && s.asksPlex() && why == nil && slices.ContainsFunc(s.servers(had.Plex), func(a string) bool {
		return !slices.ContainsFunc(servers, func(x opened) bool { return x.address == a })
	}) {
		save = s.Store.Forget // so that the copy on disk holds no key of a server that is gone
	}
	_, err = save(who, "", func(p *model.Profile) error {
		if p.Plex.Token != token {
			return errGone
		}
		if p.Plex.Servers == nil {
			p.Plex.Servers = map[string]model.Server{}
		}
		if why == nil && (s.asksPlex() || slices.ContainsFunc(slices.Collect(maps.Keys(p.Plex.Servers)), func(a string) bool { return strings.HasPrefix(a, byPlex) })) {
			p.Plex.Servers = rename(p.Plex.Servers, servers)
		}
		before, first := maps.Clone(p.Plex.Servers), false
		var read []plex.Reading
		for _, x := range servers {
			had, r := p.Plex.Servers[x.address], said[x.address]
			if x.later {
				if had.Problem = ""; x.err == nil {
					p.Plex.Servers[x.address] = had
				}
				continue
			}
			if r.Address = x.address; x.err != nil {
				r.Err = x.err
			}
			first = first || r.Err == nil && len(r.Shows) > 0 && had.Checked.IsZero()
			switch x.err {
			case nil, plex.Secure, plex.Unsafe, plex.NoAccess: // plex.tv answered, and only its last word counts
				had.Token, had.Way, had.ID = x.Token, x.Way, cmp.Or(x.ID, had.ID)
			}
			p.Plex.Servers[x.address] = had
			read = append(read, r)
		}
		moveOn(p, func() { s.Plex.Apply(p, read, now) })
		if len(servers) == 0 {
			p.Plex.Problem = noServers(who, why)
		}
		news = slices.DeleteFunc(slices.Clone(model.Sides), func(side string) bool {
			for a, x := range p.Plex.Servers {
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

// knows says whether a server told anything the person watched or rated on this side.
func knows(x model.Server, side string) bool {
	for id := range x.Shows {
		if model.Kind(id) == side {
			return true
		}
	}
	return false
}

// wantPlex wishes for someone's Plex to be read as soon as possible.
func (s *Pages) wantPlex(who string) {
	s.mu.Lock()
	s.at(who).plexWanted = true
	s.mu.Unlock()
	wake(s.plexNow)
}

// abreast is how many people's Plex is read at once. HolyArrs allows an addon 64 connections, and one reading takes up to 3
// for each server.
const abreast = 8

// followPlex reads Plex for everyone who is active every half hour, and for one person when asked to. People are read side by
// side, so that a slow server holds up only those who use it, but nobody twice at the same time.
func (s *Pages) followPlex(ctx context.Context) {
	s.keepServers()
	room := make(chan struct{}, abreast)
	var all sync.WaitGroup
	defer all.Wait()
	read := func(who string) {
		s.mu.Lock()
		one := s.at(who)
		busy := one.reading
		one.reading, one.plexWanted = true, true
		s.mu.Unlock()
		if busy {
			return // it is read once more right after
		}
		all.Go(func() {
			select {
			case room <- struct{}{}:
				s.readPlex(ctx, who)
				<-room
			case <-ctx.Done():
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if one.reading = false; one.plexWanted {
				wake(s.plexNow)
			}
		})
	}
	for {
		s.whoLeft(ctx) // an account that is gone is left alone
		for _, who := range s.active() {
			read(who)
		}
		for next := time.After(30 * time.Minute); next != nil; {
			select {
			case <-ctx.Done():
				return
			case <-s.plexNow:
				for _, who := range s.wantingPlex() {
					read(who)
				}
			case <-next:
				next = nil
			}
		}
	}
}

func (s *Pages) wantingPlex() (out []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for who, one := range s.people {
		if one.plexWanted {
			out = append(out, who)
		}
	}
	return out
}

var errGone = errors.New("signed out or signed in anew meanwhile")

func (s *Pages) readPlex(ctx context.Context, who string) {
	cx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	s.mu.Lock()
	s.at(who).plexWanted = false
	s.at(who).stopReading = stop // before the sign-in is looked up, so that no Disconnect falls in between
	s.mu.Unlock()
	p, err := s.Store.Read(who)
	if err != nil || p.Plex.Token == "" {
		return
	}
	s.mu.Lock()
	s.at(who).plexTried = s.now()
	s.mu.Unlock()
	servers, why := s.openServers(cx, who, p)
	if s.asksPlex() && p.Plex.Problem != "" && ctx.Err() == nil { // HolyArrs may let us through by now, and somebody waits for that
		s.keepFound(cx, who, p.Plex.Token, servers, why)
	}
	var keys []plex.Key
	for _, x := range servers {
		if x.err == nil {
			keys = append(keys, plex.Key{Address: x.address, Way: x.Way, Token: x.Token})
		}
	}
	said := map[string]plex.Reading{}
	if len(keys) > 0 {
		for _, r := range s.Plex.Read(cx, identity(p), keys) {
			said[r.Address] = r
		}
	}
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	s.at(who).looked = nil
	for _, r := range said {
		for _, x := range r.Shows {
			if x.TMDB != "" {
				s.names[x.TMDB] = x.Name
			}
		}
	}
	s.mu.Unlock()
	news, err := s.keepReading(who, p.Plex.Token, servers, said, why)
	if err != nil {
		if !errors.Is(err, errGone) {
			log.Printf("could not save what Plex says: %v", err)
		}
		return
	}
	sides := s.sidesOf(who)
	if news = slices.DeleteFunc(news, func(side string) bool { return !slices.Contains(sides, side) }); len(news) > 0 {
		s.news(who, news...)
	}
	wake(s.warm)
}
