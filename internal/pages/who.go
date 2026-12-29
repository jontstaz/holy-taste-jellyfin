package pages

import (
	"cmp"
	"context"
	"crypto/rand"
	"slices"
	"time"

	"taste/internal/lang"
	"taste/internal/model"
	"taste/internal/store"
)

// HolyArrs doesn't tell an addon who is looking, so the page finds out by itself, and the program believes it. This is what
// the program does to help: it writes into each new page who there is, and hands a person over from a page that opens itself
// anew to the new one, which can't remember anything. web/who.js is the other half.

const (
	handover = 4500 * time.Millisecond // from telling to the new page: three times the longest that was measured, on a phone's slow network
	goodFor  = time.Minute             // a key that stood in a page. The page needs some calls before it can use it
	hush     = 3 * time.Second         // how long a page waits for what the others with the same key have to say
	browsers = 5                       // for each person, how many browsers are remembered
)

// told is a page that is about to open itself anew. Every page that opens right after that gets the key, and says whether
// it looks like the one before. Only when exactly one does, it goes on as the same person. Once that page is there the key
// is spent, also when it knew its person without it.
type told struct {
	key, looks string
	at         time.Time     // when it said so
	given      time.Time     // when the key first stood in a page
	silent     int           // pages that have the key and haven't said anything about it yet
	claimed    int           // pages that said it is theirs
	word       chan struct{} // closed when one of them says something
}

func (t *told) says() {
	t.silent--
	close(t.word)
	t.word = make(chan struct{})
}

// tell notes that someone's page is about to open itself anew. A page that says it again wasn't opened the first time. One
// that doesn't say what it looks like needs no key, or "Not you?" was pressed. Then the keys from before go, too: the next page
// mustn't go on as the same person. Another page of theirs that opens in this moment asks who they are.
func (s *Pages) tell(who, looks string) {
	if letters(looks) > 300 || who == store.Owner { // the owner is always recognised
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	one := s.at(who)
	if looks == "" {
		one.told = nil
		return
	}
	one.told = append(slices.DeleteFunc(one.told, func(t *told) bool { return t.looks == looks }), &told{key: rand.Text(), looks: looks, at: s.now(), word: make(chan struct{})})
}

// handed is a key as it stands in a page.
type handed struct {
	Key   string `json:"key"`
	Who   string `json:"who"`
	Looks string `json:"looks"`
}

// handOver gives a new page every key that may be its own.
func (s *Pages) handOver() []handed {
	out, now := []handed{}, s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for who, one := range s.people {
		one.told = slices.DeleteFunc(one.told, func(t *told) bool {
			return now.Sub(t.at) > handover && (t.given.IsZero() || now.Sub(t.given) > goodFor)
		})
		for _, t := range one.told {
			if now.Sub(t.at) > handover {
				continue
			}
			if t.given.IsZero() {
				t.given = now
			}
			t.silent++
			out = append(out, handed{t.key, who, t.looks})
		}
	}
	return out
}

// find gives the page that told this key, and whose it was. The caller holds mu.
func (s *Pages) find(key string) (who string, t *told) {
	for who, one := range s.people {
		for _, t := range one.told {
			if t.key == key && !t.given.IsZero() && s.now().Sub(t.given) <= goodFor {
				return who, t
			}
		}
	}
	return "", nil
}

// spend takes a key out of use. The caller holds mu.
func (s *Pages) spend(who string, t *told) {
	one := s.at(who)
	one.told = slices.DeleteFunc(one.told, func(x *told) bool { return x == t })
}

// hear takes a page's word about keys it doesn't need. Those that are its own are spent: it knows its person without them,
// or can't be sure any more. The others belong to another page.
func (s *Pages) hear(keys []string, own bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range keys {
		who, t := s.find(key)
		if t == nil {
			continue
		}
		if own {
			t.claimed++
			s.spend(who, t)
		}
		t.says()
	}
}

// goesOn says whether a page may go on as who, because it looks like the one that told this key. It waits a moment for the
// other pages with the key: a second one that looks the same, or one that says nothing, and it isn't clear any more whose it is.
func (s *Pages) goesOn(ctx context.Context, who, key string) bool {
	cx, stop := context.WithTimeout(ctx, min(s.patience, hush))
	defer stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	whose, t := s.find(key)
	if t == nil || whose != who {
		return false
	}
	t.claimed++
	t.says()
	for t.silent > 0 && t.claimed == 1 && cx.Err() == nil {
		word := t.word
		s.mu.Unlock()
		select {
		case <-word:
		case <-cx.Done():
		}
		s.mu.Lock()
	}
	s.spend(who, t) // it counts once
	return t.silent == 0 && t.claimed == 1
}

// remember notes in which browser someone said who they are, so that their name comes first there the next time.
func (s *Pages) remember(who, looks string) {
	if looks == "" || letters(looks) > 300 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	in := s.at(who).seenIn
	in[looks] = s.now()
	for len(in) > browsers {
		oldest := looks
		for l, at := range in {
			if at.Before(in[oldest]) {
				oldest = l
			}
		}
		delete(in, oldest)
	}
}

// lastIn gives who was last in each browser.
func (s *Pages) lastIn() map[string]string {
	out, when := map[string]string{}, map[string]time.Time{}
	s.mu.Lock()
	defer s.mu.Unlock()
	for who, one := range s.people {
		for looks, at := range one.seenIn {
			if at.After(when[looks]) {
				out[looks], when[looks] = who, at
			}
		}
	}
	return out
}

// account is someone who can say "that's me".
type account struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Old  bool   `json:"old,omitempty"` // from before, because HolyArrs didn't answer: somebody new may be missing
}

// others gives everyone on the server but the owner, in the order of the names. HolyArrs is asked again after a minute, and
// each time while there is only one: nobody is asked who they are then, so an account that was made a moment ago mustn't be
// missing. When it doesn't answer, such as when it is busy, the names from before are given, and marked as old. Nil when
// there are none.
func (s *Pages) others(ctx context.Context) []account {
	s.mu.Lock()
	l, asked := s.at(store.Owner).others, s.at(store.Owner).othersAt
	s.mu.Unlock()
	if s.now().Sub(asked) < time.Minute && len(l) > 1 {
		return l
	}
	cx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	all, err := s.Shows.Users(cx)
	s.mu.Lock()
	defer s.mu.Unlock()
	one := s.at(store.Owner)
	if err != nil || len(all) == 0 { // there is always the owner
		if one.othersAt != asked {
			return one.others // another page got an answer meanwhile
		}
		var old []account
		for _, a := range one.others {
			a.Old = true
			old = append(old, a)
		}
		one.others, one.othersAt = old, time.Time{} // it is asked again the next time
		return old
	}
	l = []account{}
	owner := slices.MinFunc(all, func(a, b model.Account) int { return cmp.Compare(a.ID, b.ID) }) // the first account there was
	for _, a := range all {
		if a.ID != owner.ID {
			l = append(l, account{ID: a.ID, Name: a.Name})
		}
	}
	one.others, one.othersAt = l, s.now()
	return l
}

// gone says whether HolyArrs has no such account any more. While its last answer is an old one, nobody counts as gone.
func (s *Pages) gone(who string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.at(store.Owner).others
	return l != nil && who != store.Owner && !slices.ContainsFunc(l, func(a account) bool { return a.Old || store.Person(a.ID) == who })
}

// speak gives everyone's own choice of a language, where there is one.
func (s *Pages) speak() map[string]string {
	out := map[string]string{}
	for _, who := range s.Store.People() {
		s.mu.Lock()
		code := s.at(who).language
		s.mu.Unlock()
		if code == nil { // looked up once: a profile can be big, and nothing but choose changes it
			p, err := s.Store.Read(who)
			if err != nil {
				continue
			}
			code = &p.Language
			s.mu.Lock()
			s.at(who).language = code
			s.mu.Unlock()
		}
		if lang.Has(*code) {
			out[who] = *code
		}
	}
	return out
}
