package pages

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"taste/internal/jellyfin"
	"taste/internal/lang"
	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/store"
)

// jellyfinServer is one address of the setting, as the page shows it.
type jellyfinServer struct {
	Address string `json:"-"`              // what it is kept under
	Name    string `json:"name"`           // name and port, from the setting
	Allow   string `json:"allow"`          // the name and port that HolyArrs has to allow
	Problem string `json:"problem"`        // a jellyfin.Problem, or nothing
	Checked string `json:"checked"`        // empty before the first time
	Code    string `json:"code,omitempty"` // the Quick Connect code for this server, while it waits to be typed in Jellyfin
}

// jellyfinState is what someone's page says about Jellyfin.
type jellyfinState struct {
	Configured bool             `json:"configured"` // the owner put an address in the setting
	Connected  bool             `json:"connected"`
	Problem    string           `json:"problem"`
	Unmatched  int              `json:"unmatched"`
	Checked    string           `json:"checked"` // empty before the first time
	Servers    []jellyfinServer `json:"servers"`
	Allow      string           `json:"allow"` // the names HolyArrs has to allow, all in one line; for the owner
}

// onCode is one Quick Connect code that waits in one Jellyfin server, and who that server said it is.
type onCode struct {
	quick jellyfin.Code
	info  jellyfin.Info
}

// codeSet is the codes of one try to sign in, one for each Jellyfin server that answered. Its place in memory says which
// try they belong to.
type codeSet struct{ at map[string]onCode }

// jellyfinConnected says whether this person has a Jellyfin sign-in.
func jellyfinConnected(j model.Jellyfin) bool {
	for _, x := range j.Servers {
		if x.Token != "" {
			return true
		}
	}
	return false
}

// jellyfinState is what someone's page says about Jellyfin.
func (s *Pages) jellyfinState(p model.Profile, who string) jellyfinState {
	addresses := s.Jellyfin.Servers()
	out := jellyfinState{Configured: len(addresses) > 0, Connected: jellyfinConnected(p.Jellyfin), Problem: p.Jellyfin.Problem, Unmatched: p.Jellyfin.Unmatched, Checked: stamp(p.Jellyfin.Checked), Servers: s.jellyfinServers(p, who)}
	if who == store.Owner {
		out.Allow = jellyfinAllow(addresses)
	}
	if who != store.Owner && out.Connected && len(p.Jellyfin.Servers) > 0 && len(addresses) > 0 {
		out.Problem = theirJellyfinProblem(out.Servers)
	}
	return out
}

// jellyfinServers gives each server with its state. Others don't see what only the owner could repair.
func (s *Pages) jellyfinServers(p model.Profile, who string) []jellyfinServer {
	addresses := s.Jellyfin.Servers()
	out := []jellyfinServer{}
	if len(addresses) == 0 {
		return out
	}
	s.mu.Lock()
	looked, codes := s.at(who).lookedJ, s.at(who).codes
	s.mu.Unlock()
	for _, a := range addresses {
		had := p.Jellyfin.Servers[a]
		x := jellyfinServer{Address: a, Name: media.Name(a), Allow: media.Name(a), Problem: had.Problem, Checked: stamp(had.Checked)}
		if now, there := looked[a]; there {
			x.Problem = now
		}
		if codes != nil {
			if c, ok := codes.at[a]; ok {
				x.Code = c.quick.Code
			}
		}
		if who != store.Owner {
			x.Allow = ""
			switch jellyfin.Problem(x.Problem) {
			case "", jellyfin.SignIn, jellyfin.Away:
			default:
				x.Problem = askOwner
			}
		}
		out = append(out, x)
	}
	return out
}

// theirJellyfinProblem says in one text key what is wrong, for others: with the servers their account can use.
func theirJellyfinProblem(servers []jellyfinServer) string {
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
		return "jellyfin.problem.some"
	case slices.Contains(wrong, string(jellyfin.SignIn)):
		return "jellyfin.problem.signin"
	case slices.Contains(wrong, askOwner):
		return "jellyfin.problem.ask"
	}
	return "jellyfin.problem." + wrong[0]
}

// jellyfinAllow is the line for HolyArrs with the names of all servers in the setting. It holds those that are allowed
// already, so it can always go in whole.
func jellyfinAllow(addresses []string) string {
	var l []string
	for _, a := range addresses {
		if n := media.Name(a); !slices.Contains(l, n) {
			l = append(l, n)
		}
	}
	return strings.Join(l, ", ")
}

func jellyfinIdentity(p model.Profile) jellyfin.Identity {
	return jellyfin.Identity{Client: lang.T("app.name", nil), Version: "1.0", Device: "HolyArrs", ID: p.Jellyfin.ClientID}
}

func (s *Pages) setCodes(who string, c *codeSet) {
	s.mu.Lock()
	s.at(who).codes = c
	s.mu.Unlock()
}

func (s *Pages) codesOf(who string) *codeSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.at(who).codes
}

func (s *Pages) setLookedJellyfin(who string, l map[string]string) {
	s.mu.Lock()
	s.at(who).lookedJ = l
	s.mu.Unlock()
}

// startJellyfin asks at every address whether Jellyfin is there, and for a code at each that answers. A code is no use
// before that. Without a code, the state says what is wrong with each server.
func (s *Pages) startJellyfin(ctx context.Context, who string, p model.Profile) reply {
	if p.Jellyfin.ClientID == "" {
		p.Jellyfin.ClientID = rand.Text()
		if r := s.save(who, "", func(now *model.Profile) { now.Jellyfin.ClientID = p.Jellyfin.ClientID }); !r.ok {
			return r
		}
	}
	s.setCodes(who, nil)
	addresses := s.Jellyfin.Servers()
	if len(addresses) == 0 {
		return yes
	}
	cx, stop := context.WithTimeout(ctx, s.patience)
	defer stop()
	found := make([]string, len(addresses))
	codes := map[string]onCode{}
	var mu sync.Mutex
	var all sync.WaitGroup
	for i, a := range addresses {
		all.Go(func() {
			info, err := s.Jellyfin.Check(cx, jellyfinIdentity(p), a)
			if err == nil {
				var code jellyfin.Code
				if code, err = s.Jellyfin.StartLink(cx, jellyfinIdentity(p), a); err == nil {
					mu.Lock()
					codes[a] = onCode{quick: code, info: info}
					mu.Unlock()
					return
				}
			}
			found[i] = string(wrong(p.Jellyfin.Servers[a], err))
		})
	}
	all.Wait()
	looked := map[string]string{}
	for i, a := range addresses {
		looked[a] = found[i]
	}
	s.setLookedJellyfin(who, looked)
	if len(codes) > 0 {
		s.setCodes(who, &codeSet{codes})
	}
	return yes
}

// checkJellyfin looks whether a code was typed in Jellyfin. The page asks every few seconds until the codes are gone.
func (s *Pages) checkJellyfin(ctx context.Context, who string, p model.Profile) reply {
	codes := s.codesOf(who)
	if codes == nil {
		return yes
	}
	addresses := slices.Sorted(maps.Keys(codes.at))
	type said struct {
		session jellyfin.Session
		problem jellyfin.Problem // when it can't be looked at now, or the code ran out
		final   bool             // the code is no more: ran out, or Quick Connect was turned off
	}
	got := make([]said, len(addresses))
	var all sync.WaitGroup
	cx, stop := context.WithTimeout(ctx, s.patience)
	defer stop()
	for i, a := range addresses {
		all.Go(func() {
			session, err := s.Jellyfin.CheckLink(cx, jellyfinIdentity(p), a, codes.at[a].quick)
			if err != nil {
				said := said{problem: problem(err)}
				said.final = said.problem == jellyfin.SignIn || said.problem == jellyfin.Quick
				got[i] = said
				return
			}
			got[i] = said{session: session}
		})
	}
	all.Wait()
	waiting, looked, signed := map[string]onCode{}, map[string]string{}, []string{}
	for i, a := range addresses {
		switch g := got[i]; {
		case g.session.Token != "":
			signed = append(signed, a)
		case g.final:
			if g.problem == jellyfin.Quick {
				looked[a] = string(jellyfin.Quick)
			}
		default:
			waiting[a] = codes.at[a] // still to be typed, or not answered just now
		}
	}
	if len(signed) > 0 {
		given := true
		r := s.save(who, "", func(now *model.Profile) {
			if given = s.codesOf(who) == codes; !given { // the person pressed Disconnect, or asked for another code, meanwhile
				return
			}
			if now.Jellyfin.Servers == nil {
				now.Jellyfin.Servers = map[string]model.Server{}
			}
			for i, a := range addresses {
				if got[i].session.Token == "" {
					continue
				}
				info := codes.at[a].info
				now.Jellyfin.Servers[a] = model.Server{Token: got[i].session.Token, User: got[i].session.User, ID: info.ID, Name: info.Name, Way: a}
			}
			now.Plex = signedOutPlex(now.Plex) // one media server at a time
			now.Scrob = signedOutScrob(now.Scrob)
		})
		if !r.ok || !given {
			return r
		}
		s.setPin(who, nil)
		s.mu.Lock()
		stop, stopScrob := s.at(who).stopReading, s.at(who).stopScrob
		s.mu.Unlock()
		stop()
		stopScrob()
		s.setScrobCodes(who, nil)
		s.setLookedJellyfin(who, nil)
		s.wantJellyfin(who)
	}
	if s.codesOf(who) == codes { // it wasn't changed meanwhile
		for a, why := range looked {
			waiting[a] = codes.at[a]
			s.mu.Lock()
			one := s.at(who)
			if one.lookedJ == nil {
				one.lookedJ = map[string]string{}
			}
			one.lookedJ[a] = why
			s.mu.Unlock()
		}
		if len(waiting) == 0 {
			s.setCodes(who, nil)
		} else {
			s.setCodes(who, &codeSet{waiting})
		}
	}
	return yes
}

// disconnectJellyfin forgets the sign-in: codes that are being checked no longer count, and a reading ends. Of each server
// only the titles stay that this account had watched or rated there, so the next account's first reading can tell what to
// take back.
func (s *Pages) disconnectJellyfin(op, who string) reply {
	s.setCodes(who, nil)
	s.setLookedJellyfin(who, nil)
	_, err := s.Store.Forget(who, op, func(p *model.Profile) error {
		p.Jellyfin = signedOutJellyfin(p.Jellyfin)
		return nil
	})
	s.mu.Lock()
	stop := s.at(who).stopJellyfin
	s.mu.Unlock()
	stop()
	return saved(err)
}

// signedOutJellyfin keeps of a Jellyfin sign-in only what the next account's first reading needs: the titles this one had
// watched or rated there. Never its keys.
func signedOutJellyfin(j model.Jellyfin) model.Jellyfin {
	keep := model.Jellyfin{ClientID: j.ClientID, Servers: map[string]model.Server{}}
	for a, x := range j.Servers {
		if !x.Gone {
			keep.Servers[a] = model.Server{Shows: x.Shows}
		}
	}
	return keep
}

// inStepJellyfin keeps the servers that are in the setting, like inStep does for Plex. One that was taken out goes, with
// its token.
func (s *Pages) inStepJellyfin(j *model.Jellyfin) {
	keep := map[string]model.Server{}
	for _, a := range s.Jellyfin.Servers() {
		if x, ok := j.Servers[a]; ok {
			keep[a] = x
		}
	}
	j.Servers = keep
}

// keepJellyfinServers does that once: HolyArrs starts the program again when the setting changes. It is for everyone, also
// for those who haven't been here for long: nobody's token stays for a server that is gone.
func (s *Pages) keepJellyfinServers() {
	for _, who := range s.Store.People() {
		p, err := s.Store.Read(who)
		if err != nil {
			continue
		}
		now := p.Jellyfin
		s.inStepJellyfin(&now)
		if len(now.Servers) == len(p.Jellyfin.Servers) {
			continue
		}
		// Forget, so that the copy on disk holds no token of a server that is gone.
		if _, err := s.Store.Forget(who, "", func(p *model.Profile) error { s.inStepJellyfin(&p.Jellyfin); return nil }); err != nil {
			log.Printf("could not save which Jellyfin servers there are: %v", err)
		}
	}
}

// wantJellyfin wishes for someone's Jellyfin to be read as soon as possible.
func (s *Pages) wantJellyfin(who string) {
	s.mu.Lock()
	s.at(who).jfWanted = true
	s.mu.Unlock()
	wake(s.jellyfinNow)
}

// followJellyfin reads Jellyfin for everyone who is active every half hour, and for one person when asked to, the way
// followPlex reads Plex. People are read side by side, but nobody twice at the same time.
func (s *Pages) followJellyfin(ctx context.Context) {
	s.keepJellyfinServers()
	room := make(chan struct{}, abreast)
	var all sync.WaitGroup
	defer all.Wait()
	read := func(who string) {
		s.mu.Lock()
		one := s.at(who)
		busy := one.jfReading
		one.jfReading, one.jfWanted = true, true
		s.mu.Unlock()
		if busy {
			return // it is read once more right after
		}
		all.Go(func() {
			select {
			case room <- struct{}{}:
				s.readJellyfin(ctx, who)
				<-room
			case <-ctx.Done():
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if one.jfReading = false; one.jfWanted {
				wake(s.jellyfinNow)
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
			case <-s.jellyfinNow:
				for _, who := range s.wantingJellyfin() {
					read(who)
				}
			case <-next:
				next = nil
			}
		}
	}
}

func (s *Pages) wantingJellyfin() (out []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for who, one := range s.people {
		if one.jfWanted {
			out = append(out, who)
		}
	}
	return out
}

func (s *Pages) readJellyfin(ctx context.Context, who string) {
	cx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	s.mu.Lock()
	s.at(who).jfWanted = false
	s.at(who).stopJellyfin = stop
	s.mu.Unlock()
	p, err := s.Store.Read(who)
	if err != nil || !jellyfinConnected(p.Jellyfin) {
		return
	}
	s.mu.Lock()
	s.at(who).jfTried = s.now()
	s.mu.Unlock()
	var keys []jellyfin.Key
	for _, a := range s.Jellyfin.Servers() {
		if x := p.Jellyfin.Servers[a]; x.Token != "" {
			keys = append(keys, jellyfin.Key{Address: a, Token: x.Token, User: x.User})
		}
	}
	said := map[string]media.Reading{}
	if len(keys) > 0 {
		for _, r := range s.Jellyfin.Read(cx, jellyfinIdentity(p), keys) {
			said[r.Address] = r
		}
	}
	if cx.Err() != nil {
		return
	}
	s.mu.Lock()
	s.at(who).lookedJ = nil
	for _, r := range said {
		for _, x := range r.Shows {
			if x.TMDB != "" {
				s.names[x.TMDB] = x.Name
			}
		}
	}
	s.mu.Unlock()
	news, err := s.keepJellyfinReading(who, keys, said)
	if err != nil {
		if !errors.Is(err, errGone) {
			log.Printf("could not save what Jellyfin says: %v", err)
		}
		return
	}
	sides := s.sidesOf(who)
	if news = slices.DeleteFunc(news, func(side string) bool { return !slices.Contains(sides, side) }); len(news) > 0 {
		s.news(who, news...)
	}
	wake(s.warm)
}

// keepJellyfinReading saves what the servers said, as long as the person is still signed in with the same tokens. keys are
// what was read. It gives the sides with much that is new: all of them when a server was read for the first time and had
// something to tell, else a side a server knew nothing of before.
func (s *Pages) keepJellyfinReading(who string, keys []jellyfin.Key, said map[string]media.Reading) (news []string, err error) {
	now, save := s.now(), s.Store.Change
	if had, err := s.Store.Read(who); err == nil && slices.ContainsFunc(slices.Collect(maps.Keys(had.Jellyfin.Servers)), func(a string) bool {
		return !slices.Contains(s.Jellyfin.Servers(), a)
	}) {
		save = s.Store.Forget // so that the copy on disk holds no key of a server that is gone
	}
	_, err = save(who, "", func(p *model.Profile) error {
		for _, k := range keys {
			if x := p.Jellyfin.Servers[k.Address]; x.Token != k.Token {
				return errGone
			}
		}
		if p.Jellyfin.Servers == nil {
			p.Jellyfin.Servers = map[string]model.Server{}
		}
		s.inStepJellyfin(&p.Jellyfin)
		before, first := maps.Clone(p.Jellyfin.Servers), false
		var read []media.Reading
		for _, k := range keys {
			had, r := p.Jellyfin.Servers[k.Address], said[k.Address]
			r.Address = k.Address
			first = first || r.Err == nil && len(r.Shows) > 0 && had.Checked.IsZero()
			p.Jellyfin.Servers[k.Address] = had
			read = append(read, r)
		}
		moveOn(p, func() { s.Jellyfin.Apply(p, read, now) })
		news = slices.DeleteFunc(slices.Clone(model.Sides), func(side string) bool {
			for a, x := range p.Jellyfin.Servers {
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
