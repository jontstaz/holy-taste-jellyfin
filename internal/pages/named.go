package pages

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/store"
)

// Without an address in the setting, Plex itself says which servers there are and where. The owner only has to allow their
// names in HolyArrs, all in one go. Everyone else uses the servers that the owner uses, as far as their own account may.

// byPlex begins the name a server is kept under when Plex named it. Its machine id follows, so a new address changes nothing.
const byPlex = "plex:"

// asksPlex says whether Plex names the servers, because no address was typed.
func (s *Pages) asksPlex() bool { return len(s.Plex.Servers()) == 0 }

// servers lists what the servers are kept under, in the order of the setting, or by name.
func (s *Pages) servers(p model.Plex) []string {
	if !s.asksPlex() {
		return s.Plex.Servers()
	}
	l := slices.DeleteFunc(slices.Collect(maps.Keys(p.Servers)), func(a string) bool { return !strings.HasPrefix(a, byPlex) || p.Servers[a].Gone })
	slices.SortFunc(l, func(a, b string) int {
		return cmp.Or(strings.Compare(p.Servers[a].Name, p.Servers[b].Name), strings.Compare(a, b))
	})
	return l
}

// homes are the ids of the servers the owner uses, also of those that were in the setting before. Signing out doesn't change them.
// Those that are Gone only count when there are no others: plex.tv may have left out all of them just once.
func (s *Pages) homes() []string {
	p, err := s.Store.Read(store.Owner)
	if err != nil {
		return nil
	}
	var here, gone []string
	for a, x := range p.Plex.Servers {
		id, ok := strings.CutPrefix(a, byPlex)
		if !ok {
			id = x.ID
		}
		if x.Gone {
			gone = append(gone, id)
		} else if id != "" {
			here = append(here, id)
		}
	}
	if len(here) == 0 {
		return gone
	}
	return here
}

// allow is the line for HolyArrs with every name that leads to one of the servers. It holds those that are allowed already, so
// it can always go in whole.
func (s *Pages) allow(p model.Plex) string {
	var l []string
	for _, a := range s.servers(p) {
		for _, w := range p.Servers[a].Ways {
			l = append(l, plex.Name(w))
		}
	}
	return strings.Join(l, ", ")
}

// theirs leaves those servers that count for someone: for the owner their own ones, or if they have none those shared with them.
func (s *Pages) theirs(who string, all []plex.Server) []plex.Server {
	keep := func(x plex.Server) bool { return x.Mine }
	if who != store.Owner {
		homes := s.homes()
		keep = func(x plex.Server) bool { return slices.Contains(homes, x.ID) }
	} else if !slices.ContainsFunc(all, keep) {
		return all
	}
	return slices.DeleteFunc(all, func(x plex.Server) bool { return !keep(x) })
}

// openNamed finds the way to every server that Plex names. The error is about the account: none of its servers is known.
func (s *Pages) openNamed(ctx context.Context, who string, p model.Profile) ([]opened, error) {
	all, err := s.Plex.Named(ctx, identity(p), p.Plex.Token)
	if err != nil {
		var out []opened
		for _, a := range s.servers(p.Plex) {
			had := p.Plex.Servers[a]
			x := opened{address: a, name: had.Name, ways: had.Ways, Access: plex.Access{Token: had.Token, ID: had.ID, Way: had.Way}}
			if problem(err) != plex.Service || had.Token == "" || had.Way == "" { // while only plex.tv is away, the key goes the way it went before
				x.Access, x.err = plex.Access{ID: had.ID}, problem(err)
			}
			out = append(out, x)
		}
		return out, err
	}
	all = s.theirs(who, all)
	out := make([]opened, len(all))
	var wait sync.WaitGroup
	for i, x := range all {
		wait.Go(func() {
			way, err := s.Plex.Open(ctx, identity(p), x)
			if err != nil {
				if err = problem(err); err == plex.Lost && p.Plex.Servers[byPlex+x.ID].Way != "" {
					err = plex.Away // it was at one of them before
				}
			}
			out[i] = opened{address: byPlex + x.ID, name: x.Name, ways: x.Ways, Access: plex.Access{Token: x.Token, ID: x.ID, Way: way}, err: err}
		})
	}
	wait.Wait()
	return out, nil
}

// rename puts the servers of this reading in place of those that were kept. One that was kept under another name, by its address
// or by the one Plex gave it, is known by its id. One that Plex no longer names is Gone, but what was watched there isn't forgotten:
// plex.tv may leave a server out for a while, and then nobody could tell its titles from those that were taken back.
func rename(old map[string]model.Server, l []opened) map[string]model.Server {
	now := maps.Clone(old)
	for _, x := range l {
		had := now[x.address]
		for a, y := range now {
			if y.ID != x.ID || x.ID == "" || slices.ContainsFunc(l, func(z opened) bool { return z.address == a }) { // the setting may hold two addresses of one server
				continue
			}
			if had.Checked.IsZero() {
				had = y
			}
			delete(now, a)
		}
		had.ID, had.Name, had.Ways, had.Gone = cmp.Or(x.ID, had.ID), x.name, x.ways, false
		now[x.address] = had
	}
	for a := range now {
		if !slices.ContainsFunc(l, func(x opened) bool { return x.address == a }) {
			leave(now, a)
		}
	}
	return now
}

// leave keeps of a server only what counts while it is Gone. One that wasn't read since the sign-in has nothing of this account.
func leave(l map[string]model.Server, a string) {
	x := l[a]
	if l[a] = (model.Server{ID: x.ID, Checked: x.Checked, Shows: x.Shows, Gone: true}); x.Checked.IsZero() {
		delete(l, a)
	}
}

// noServers says in one text key why there is no server to read.
func noServers(who string, err error) string {
	switch {
	case err != nil && problem(err) == plex.SignIn:
		return "plex.problem.signin"
	case err != nil:
		return "plex.problem.service"
	case who != store.Owner:
		return noAccess
	}
	return "plex.problem.none"
}
