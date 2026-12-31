package plex_test

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/watch"
)

const (
	hash    = ".00112233445566778899aabbccddeeff.plex.direct"
	seedbox = "203-0-113-4" + hash + ":13400"
)

// wayOut is HolyArrs' proxy for addons, the only way out. It answers 403 with nothing in it, and the same whether a name
// is not allowed, leads nowhere, or nothing answers there. See internal/plugins/netproxy.go in HolyArrs 1.4.16.
type wayOut struct {
	*httptest.Server
	mu      sync.Mutex
	allowed []string          // name:port
	to      map[string]string // name:port to where it really is
	refuse  string            // its answer then, if not that one
}

func (o *wayOut) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if !strings.Contains(host, ":") {
		host += ":80"
	}
	o.mu.Lock()
	to, there := o.to[host]
	ok, no := there && slices.Contains(o.allowed, host), cmp.Or(o.refuse, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
	o.mu.Unlock()
	c, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		panic(err)
	}
	defer c.Close()
	var out net.Conn
	if ok {
		out, err = net.Dial("tcp", to)
	}
	if !ok || err != nil {
		io.WriteString(c, no)
		return
	}
	defer out.Close()
	if r.Method != "CONNECT" {
		r.Close = true
		r.Write(out)
		go func() { io.Copy(io.Discard, buf); out.Close() }() // when the one who asked is gone
		res, err := http.ReadResponse(bufio.NewReader(out), r)
		if err == nil {
			res.Write(c)
		}
		return
	}
	io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
	go func() { io.Copy(out, buf); out.Close() }()
	io.Copy(c, out)
}

func (o *wayOut) allow(names ...string) { o.mu.Lock(); defer o.mu.Unlock(); o.allowed = names }

// out puts the proxy between this package and the servers. The names are those a person types, and Plex's own.
func out(t *testing.T, to map[string]string, allowed ...string) *wayOut {
	o := &wayOut{to: to, allowed: allowed}
	o.Server = httptest.NewServer(o)
	t.Cleanup(o.Close)
	tr, way := plex.Transport(), must(url.Parse(o.URL))
	tr.Proxy = func(r *http.Request) (*url.URL, error) {
		if r.URL.Hostname() == "127.0.0.1" { // plex.tv in these tests
			return nil, nil
		}
		return way, nil
	}
	tr.DisableKeepAlives = true
	tr.TLSClientConfig = &tls.Config{RootCAs: roots}
	t.Cleanup(plex.Through(tr))
	return o
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// The certificate of a Plex server is good for its names under plex.direct and nothing else.
var roots, certificate = func() (*x509.CertPool, tls.Certificate) {
	key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Plex"}, DNSNames: []string{"*" + hash},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	raw := must(x509.CreateCertificate(rand.Reader, c, c, key.Public(), key))
	pool := x509.NewCertPool()
	pool.AddCert(must(x509.ParseCertificate(raw)))
	return pool, tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}
}()

// named makes a pretend server that says it is this machine.
func named(t *testing.T, machine string, secure bool) *pretend {
	p := &pretend{t: t, tokens: map[string]string{}}
	p.first = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/identity" {
			fmt.Fprintf(w, `{"MediaContainer":{"machineIdentifier":%q}}`, machine)
		}
		return r.URL.Path == "/identity"
	}
	p.Server = httptest.NewUnstartedServer(p)
	p.Config.ErrorLog = log.New(io.Discard, "", 0)
	if p.TLS = (&tls.Config{Certificates: []tls.Certificate{certificate}}); secure {
		p.StartTLS()
	} else {
		p.Start()
	}
	t.Cleanup(p.Close)
	return p
}

func at(p *pretend) string { return p.Listener.Addr().String() }

func status(n int) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(n); return true }
}

func TestAddresses(t *testing.T) {
	for setting, want := range map[string]string{
		"":                                    "",
		" , ":                                 "",
		"http://plex:32400":                   "http://plex:32400",
		" plex:32400/ ":                       "http://plex:32400",
		"plex:32400,http://Plex:32400/":       "http://plex:32400",
		"http://plex:32400, https://b.c:1/x/": "http://plex:32400 https://b.c:1/x",
		"plex:32400 box:13400\n,\tthird:1":    "http://plex:32400 http://box:13400 http://third:1",
		"ftp://plex http://plex:port":         "ftp://plex http://plex:port", // kept, so that the page can say what is wrong with them
	} {
		if got := strings.Join(plex.Addresses(setting), " "); got != want {
			t.Errorf("%q: %q, want %q", setting, got, want)
		}
	}
	for address, want := range map[string]string{"http://plex:32400": "plex:32400", "http://plex": "plex:80", "https://plex.example.com/a": "plex.example.com:443", "ftp://plex": "ftp://plex", "http://plex:port": "http://plex:port"} {
		if got := plex.Name(address); got != want {
			t.Errorf("%q is called %q, want %q", address, got, want)
		}
	}
}

// What is wrong is found out before there is a code, without any key.
func TestCheck(t *testing.T) {
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	home, odd, slow := named(t, "machine-home", false), start(t), start(t)
	slow.first = func(_ http.ResponseWriter, r *http.Request) bool { <-r.Context().Done(); return true }
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	out(t, map[string]string{"plex:32400": at(home), "other:32400": at(home), "plex:32401": at(home), "odd:80": at(odd), "slow:1": at(slow), "off:1": gone.Listener.Addr().String(), "plex:443": at(home)},
		"plex:32400", "odd:80", "slow:1", "off:1", "gone:1", "plex:443")
	reply := func(status int, body string) func(http.ResponseWriter, *http.Request) bool {
		return func(w http.ResponseWriter, _ *http.Request) bool {
			w.Header().Set("Location", "http://odd/elsewhere")
			w.WriteHeader(status)
			io.WriteString(w, body)
			return true
		}
	}
	for _, c := range []struct {
		name, address string
		odd           func(http.ResponseWriter, *http.Request) bool
		want          error
	}{
		{"all is well", "http://plex:32400", nil, nil},
		{"the name is not allowed", "http://other:32400", nil, plex.Blocked},
		{"the port is not allowed", "http://plex:32401", nil, plex.Blocked},
		{"not allowed, with https", "https://other:32400", nil, plex.Blocked},
		{"switched off, which HolyArrs answers the same", "http://off:1", nil, plex.Blocked},
		{"no such name, the same", "http://gone:1", nil, plex.Blocked},
		{"a number", "http://192.168.1.5:32400", nil, plex.Unusable},
		{"a number in its other coat", "http://[fd00::5]:32400", nil, plex.Unusable},
		{"this very machine", "http://localhost:32400", nil, plex.Unusable},
		{"not an address", "http://plex:port", nil, plex.Unusable},
		{"not for the web", "ftp://plex", nil, plex.Unusable},
		{"no answer in time", "http://slow:1", nil, plex.Away},
		{"restarting", "http://odd", reply(503, ""), plex.Away},
		{"behind a proxy of its own that finds it off", "http://odd", reply(502, "<html>"), plex.Away},
		{"another page", "http://odd", reply(200, "<html>"), plex.Other},
		{"another program", "http://odd", reply(200, `{"name":"x"}`), plex.Other},
		{"half an answer", "http://odd", reply(200, `{"MediaContainer":{}}`), plex.Other},
		{"not found", "http://odd", reply(404, ""), plex.Other},
		{"asks for a password", "http://odd", reply(401, ""), plex.Other},
		{"refuses in its own words", "http://odd", reply(403, "no"), plex.Other},
		{"sends us elsewhere", "http://odd", reply(302, ""), plex.Other},
		{"https by mistake", "https://plex", nil, plex.HTTPS},
	} {
		odd.first = c.odd
		cx, stop := context.WithTimeout(ctx, 300*time.Millisecond)
		if err := plex.Check(cx, c.address, me); err != c.want && !(err == nil && c.want == nil) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
		stop()
	}
	if home.tokens["/identity"]+odd.tokens["/identity"] != "" || odd.asked("GET /elsewhere") != 0 {
		t.Error("a check needs no key, and follows nobody")
	}
	for _, word := range []string{"plex:32400", "other", "gone", "192.168", "example-client"} {
		if strings.Contains(said.String(), word) {
			t.Errorf("the log holds %q:\n%s", word, said.String())
		}
	}
}

func TestUsesTheServerThatMatches(t *testing.T) {
	account, server := start(t), start(t)
	got, err := plex.ServerToken(ctx, account.URL, server.URL, me, "account-example")
	if want := (plex.Access{Token: "server-home", ID: "machine-home", Way: server.URL}); got != want || err != nil {
		t.Errorf("got %+v, %v", got, err)
	}
	if server.tokens["/identity"] != "" {
		t.Error("the account's token went to a server that was not checked yet")
	}
	if got := account.tokens["/api/v2/resources"]; got != "account-example" {
		t.Errorf("asked for the servers with %q", got)
	}
	server.first = func(w http.ResponseWriter, r *http.Request) bool {
		fmt.Fprint(w, `{"MediaContainer":{"machineIdentifier":"machine-nobody"}}`)
		return true
	}
	if got, err := plex.ServerToken(ctx, account.URL, server.URL, me, "account-example"); err != plex.NoAccess || got.Token != "" {
		t.Errorf("an account without this server: %+v, %v", got, err)
	}
}

// When only plex.tv is away, the caller learns which server is at the address, so it can tell whether an older token belongs there.
func TestTellsTheServerWhenPlexTvIsAway(t *testing.T) {
	account, server := start(t), start(t)
	for _, x := range []struct {
		name     string
		tv, home func(http.ResponseWriter, *http.Request) bool
		id       string
		err      error
	}{
		{"plex.tv is away", status(503), nil, "machine-home", plex.Service},
		{"plex.tv refuses the account", status(401), nil, "", plex.SignIn},
		{"the server is away", nil, status(503), "", plex.Away},
		{"both are away", status(503), status(503), "", plex.Away},
		{"something else is at the address", status(503), status(404), "", plex.Other},
	} {
		account.first, server.first = x.tv, x.home
		if got, err := plex.ServerToken(ctx, account.URL, server.URL, me, "account-example"); got != (plex.Access{ID: x.id}) || err != x.err {
			t.Errorf("%s: %+v, %v", x.name, got, err)
		}
	}
}

// A key never goes over the internet in the clear: only a server at home gets it over plain http.
func TestTheKeyStaysSafe(t *testing.T) {
	tv, open, secure := start(t), named(t, "machine-seedbox", false), named(t, "machine-seedbox", true)
	typed := "http://box.example.com:13400"
	o := out(t, map[string]string{"box.example.com:13400": at(open), "tls.example.com:443": at(secure), seedbox: at(secure)}, "box.example.com:13400")
	ask := func() (plex.Access, error) { return plex.ServerToken(ctx, tv.URL, typed, me, "account-example") }
	want := plex.Access{Token: "server-seedbox", ID: "machine-seedbox", Way: "https://" + seedbox}

	if got, err := ask(); err != plex.Secure || got != want { // the first one that is open to everyone, no relay, no IPv6
		t.Errorf("not allowed yet: %+v, %v", got, err)
	}
	o.allow("box.example.com:13400", seedbox)
	if got, err := ask(); err != nil || got != want {
		t.Fatalf("allowed: %+v, %v", got, err)
	}
	r := plex.Read(ctx, me, []plex.Key{{Address: typed, Way: want.Way, Token: want.Token}})[0]
	if r.Err != nil || r.Address != typed || len(r.Shows) == 0 || secure.tokens["/library/sections"] != "server-seedbox" {
		t.Errorf("reading: %v, %d shows for %q", r.Err, len(r.Shows), r.Address)
	}
	if len(open.calls) != 2 || open.tokens["/identity"] != "" {
		t.Errorf("in the clear: %v with %v", open.calls, open.tokens)
	}

	secure.first = status(404) // its name leads to something else
	if got, err := ask(); err != plex.Secure || got != want {
		t.Errorf("nothing at its secure name: %+v, %v", got, err)
	}
	for _, c := range []struct {
		name, mine string
		way        string
		err        error
	}{
		{"plex.tv gives it another name", `"connections":[{"uri":"https://203-0-113-5` + hash + `:13400"}]`, "https://203-0-113-5" + hash + ":13400", plex.Secure},
		{"plex.tv sees it at home", `"publicAddressMatches":true`, typed, nil},
		{"it says so in a way we don't know", `"publicAddressMatches":"yes"`, "", plex.Unsafe},
		{"the connection in use is a local one", `"connections":[{"uri":"http://box.example.com:13400","local":true}]`, typed, nil},
		{"another connection is a local one", `"connections":[{"uri":"http://box.example.com:13401","local":true}]`, "", plex.Unsafe},
		{"the connection in use is not a local one", `"connections":[{"uri":"http://box.example.com:13400","local":false}]`, "", plex.Unsafe},
		{"no secure name but a relay", `"connections":[{"uri":"https://203-0-113-4` + hash + `:13400","relay":true}]`, "", plex.Unsafe},
		{"a secure name that isn't Plex's", `"connections":[{"uri":"https://plex.direct.example.com:13400"}]`, "", plex.Unsafe},
		{"only a secure name at its own home", `"connections":[{"uri":"https://10-8-0-2` + hash + `:1","local":true}]`, "https://10-8-0-2" + hash + ":1", plex.Secure},
	} {
		tv.first = func(w http.ResponseWriter, _ *http.Request) bool {
			fmt.Fprintf(w, `[{"clientIdentifier":"machine-seedbox","accessToken":"server-seedbox",%s}]`, c.mine)
			return true
		}
		if got, err := ask(); got.Way != c.way || err != c.err && !(err == nil && c.err == nil) || c.err == plex.Unsafe && got.Token != "" {
			t.Errorf("%s: %+v, %v, want %q, %v", c.name, got, err, c.way, c.err)
		}
	}
}

func TestReadingProblems(t *testing.T) {
	p, home := start(t), named(t, "machine-home", false)
	for name, x := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"restarting":      {503, "", plex.Away},
		"signed out":      {401, "<html>", plex.SignIn},
		"another page":    {200, "<html>", plex.Other},
		"another program": {200, `{"name":"x"}`, plex.Other},
	} {
		p.first = func(w http.ResponseWriter, r *http.Request) bool {
			w.WriteHeader(x.status)
			io.WriteString(w, x.body)
			return true
		}
		if _, err := one(ctx, p.URL, "secret"); err != x.want {
			t.Errorf("%s: %v, want %v", name, err, x.want)
		}
	}
	// HolyArrs lets nothing through in the middle of it. The server answered a moment ago, so it is allowed, and only away.
	// A single show's list of seasons may fail, but then it is the server that says so.
	out(t, map[string]string{"plex:32400": at(home)}, "plex:32400")
	var n atomic.Int32
	home.first = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/children") {
			n.Add(1)
			w.WriteHeader(403)
		}
		return strings.HasSuffix(r.URL.Path, "/children")
	}
	if shows, err := one(ctx, "http://plex:32400", "x"); err != plex.Away || shows != nil || n.Load() == 0 {
		t.Errorf("%d shows, %v", len(shows), err)
	}
}

const (
	first  = "http://plex:32400"
	second = "http://box:13400"
)

func ep(season, number int, day int) watch.Episode {
	return watch.Episode{Season: season, Number: number, Minutes: 40, At: time.Date(2026, 11, day, 20, 0, 0, 0, time.UTC)}
}

func eps(season, from, to, day int) (out []watch.Episode) {
	for i := from; i <= to; i++ {
		out = append(out, ep(season, i, day+i))
	}
	return out
}

func both(p *model.Profile, a, b []plex.Show) {
	plex.Apply(p, []plex.Reading{from(first, a...), from(second, b...)}, now)
}

func TestOneShowOnTwoServers(t *testing.T) {
	p := model.New()
	both(&p, []plex.Show{
		{TMDB: "1", Total: 10, Seen: eps(1, 1, 5, 0), Rating: f(8), RatedAt: now.AddDate(0, 0, -9)},
		{TMDB: "2", Total: 6, Seen: eps(1, 1, 6, 0)},
		{TMDB: "4", Total: 6, Seen: []watch.Episode{{Season: 1, At: now}, {Season: 1, At: now}}},
	}, []plex.Show{
		{TMDB: "1", Total: 20, Seen: append(eps(1, 4, 7, 10), ep(2, 1, 2)), Rating: f(10), RatedAt: now.AddDate(0, 0, -2)},
		{TMDB: "3", Total: 3, Seen: eps(1, 1, 1, 0), Rating: f(3)},
		{TMDB: "4", Total: 6, Seen: []watch.Episode{{Season: 1, At: now}}},
	})
	for id, want := range map[string]model.Watched{
		"1": {Total: 20, Seen: 8, Last: ep(1, 7, 17).At, Played: ep(1, 7, 17).At}, // episodes 1 to 7 of season 1, and one of season 2
		"2": {Total: 6, Seen: 6, Last: ep(1, 6, 6).At, Played: ep(1, 6, 6).At},
		"3": {Total: 3, Seen: 1, Last: ep(1, 1, 1).At, Played: ep(1, 1, 1).At},
		"4": {Total: 6, Seen: 2, Last: now}, // without numbers nobody can tell, so none counts twice
	} {
		if got := p.Watched[id]; got != want {
			t.Errorf("%s: %+v, want %+v", id, got, want)
		}
	}
	if p.Entries["1"].Answer != model.Loved || p.Entries["3"].Answer != model.Disliked || p.PlexSaid["1"] != 10 {
		t.Errorf("the newest rating should win: %+v", p.Entries)
	}
}

func TestEpisodeRatingsOfTwoServers(t *testing.T) {
	p := model.New()
	a, b := rated(9, 10), rated(9, 10)
	both(&p, []plex.Show{{TMDB: "1", Seen: a}, {TMDB: "2", Seen: a}}, []plex.Show{{TMDB: "1", Seen: b}, {TMDB: "2", Seen: append(b, watch.Episode{Season: 1, Number: 3, Rating: 9})}})
	if _, there := p.Entries["1"]; there || p.Entries["2"].Answer != model.Loved {
		t.Errorf("two rated episodes are too few, also when both servers have them: %+v", p.Entries)
	}
}

func TestARatingIsOnlyGoneWhenNoServerHasOne(t *testing.T) {
	p, when := model.New(), now.AddDate(0, 0, -5)
	has, none := []plex.Show{{TMDB: "1", Rating: f(8), RatedAt: when}}, []plex.Show{{TMDB: "1"}}
	both(&p, has, has)
	both(&p, none, has)
	if p.Entries["1"].Answer != model.Liked || p.PlexSaid["1"] != 8 {
		t.Errorf("one server still has it: %+v", p.Entries)
	}
	both(&p, none, nil)
	if _, there := p.Entries["1"]; there || len(p.PlexSaid) != 0 {
		t.Errorf("nobody has it: %+v, %v", p.Entries, p.PlexSaid)
	}
}

// A server that is away takes nothing back: neither what was watched there nor its rating.
func TestOneServerAway(t *testing.T) {
	p, old := model.New(), now.AddDate(0, 0, -5)
	a := []plex.Show{{TMDB: "1", Total: 10, Seen: eps(1, 1, 8, 0), Rating: f(9), RatedAt: old}, {TMDB: "2", Total: 9, Seen: eps(1, 1, 9, 0)}, {TMDB: "5"}}
	b := func(last int) []plex.Show {
		return []plex.Show{{TMDB: "1", Total: 12, Seen: eps(1, 1, last, 10), Rating: f(4), RatedAt: old.AddDate(0, 0, -1)}, {TMDB: "2"}, {TMDB: "3", Total: 2, Seen: eps(1, 1, 2, 0)}, {TMDB: "5", Total: 3, Seen: eps(1, 1, 3, 0)}}
	}
	both(&p, a, b(3))
	away := []plex.Reading{{Address: first, Err: plex.Away}, from(second, b(4)...)}
	plex.Apply(&p, away, now.Add(time.Hour))
	if got, want := p.Watched["1"], (model.Watched{Total: 12, Seen: 8, Last: ep(1, 4, 14).At, Played: ep(1, 4, 14).At}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if p.Entries["1"].Answer != model.Loved || p.PlexSaid["1"] != 9 || p.Watched["2"].Seen != 9 {
		t.Errorf("something was taken back: %+v, %+v", p.Entries, p.Watched)
	}
	if s := p.Plex.Servers[first]; s.Problem != "away" || !s.Checked.Equal(now) || p.Plex.Problem != "plex.problem.some" || !p.Plex.Checked.Equal(now.Add(time.Hour)) {
		t.Errorf("got %+v and %q", s, p.Plex.Problem)
	}
	plex.Apply(&p, []plex.Reading{{Address: first, Err: plex.Away}, from(second, plex.Show{TMDB: "1"}, plex.Show{TMDB: "3"}, plex.Show{TMDB: "5"})}, now)
	if _, there := p.Watched["3"]; there || p.Watched["1"].Seen != 8 {
		t.Errorf("only what the other one never had can be unmarked now: %+v", p.Watched)
	}
	if _, there := p.Watched["5"]; there {
		t.Error("the one that is away had it, but nothing of it was watched there")
	}
	both(&p, a, b(4)) // back again
	if p.Watched["1"].Seen != 8 || p.Plex.Problem != "" || p.Entries["1"].Answer != model.Loved {
		t.Errorf("%+v, %q", p.Watched["1"], p.Plex.Problem)
	}
	both(&p, a[:0:0], b(4)) // the show left that server; now the other one counts alone
	if p.Watched["1"].Seen != 4 || p.Entries["1"].Answer != model.Disliked {
		t.Errorf("%+v, %+v", p.Watched["1"], p.Entries["1"])
	}
}

// The version before kept no list of what a server had, so until it answers it may have had anything.
func TestAwayAndNothingKnownAboutIt(t *testing.T) {
	p := profile()
	p.Watched["2"] = model.Watched{Total: 6, Seen: 6}
	p.Plex.Servers = map[string]model.Server{first: {ID: "machine-home", Checked: now}}
	plex.Apply(p, []plex.Reading{{Address: first, Err: plex.Away}, from(second, plex.Show{TMDB: "1"}, plex.Show{TMDB: "2", Total: 6, Seen: eps(1, 1, 2, 0)})}, now)
	if p.Watched["1"].Seen != 6 || p.Watched["2"].Seen != 6 || p.Entries["1"].Answer != model.Liked {
		t.Errorf("%+v, %+v", p.Watched, p.Entries)
	}
	p.Plex.Servers[first] = model.Server{Problem: "blocked"} // while one that never answered can't have had anything
	plex.Apply(p, []plex.Reading{{Address: first, Err: plex.Blocked}, from(second, plex.Show{TMDB: "1"})}, now)
	if _, there := p.Watched["1"]; there {
		t.Error("it was unmarked")
	}
}

func TestWhatIsWrongInOneLine(t *testing.T) {
	good, bad := from(first), func(address string, p plex.Problem) plex.Reading { return plex.Reading{Address: address, Err: p} }
	for want, read := range map[string][]plex.Reading{
		"":                     {good, from(second)},
		"plex.problem.some":    {good, bad(second, plex.Secure)},
		"plex.problem.away":    {bad(first, plex.Away), bad(second, plex.Other)},
		"plex.problem.service": {bad(first, plex.Service)},
		"plex.problem.signin":  {bad(first, plex.Away), bad(second, plex.SignIn)},
		"plex.problem.blocked": {bad(first, plex.Blocked)},
		"plex.problem.secure":  {bad(first, plex.Secure)},
		"plex.problem.address": {bad(first, plex.NoAccess)},
	} {
		p := model.New()
		if plex.Apply(&p, read, now); p.Plex.Problem != want {
			t.Errorf("%q, want %q", p.Plex.Problem, want)
		}
	}
}

func TestReadsManyAtOnce(t *testing.T) {
	good, slow, off := start(t), start(t), httptest.NewServer(http.NotFoundHandler())
	off.Close()
	free := make(chan struct{})
	slow.first = func(w http.ResponseWriter, r *http.Request) bool { <-free; w.WriteHeader(503); return true }
	done := make(chan []plex.Reading)
	go func() {
		done <- plex.Read(ctx, me, []plex.Key{{Address: "slow", Way: slow.URL}, {Address: "off", Way: off.URL}, {Address: "good", Way: good.URL}})
	}()
	for end := time.Now().Add(3 * time.Second); good.asked("GET /library/sections/5/all") < 2; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a slow server holds up the others")
		}
	}
	close(free)
	r := <-done
	if r[0].Address != "slow" || r[0].Err != plex.Away || r[1].Err != plex.Away || r[2].Err != nil || len(r[2].Shows) != 8 {
		t.Errorf("%v, %v, %v with %d shows", r[0].Err, r[1].Err, r[2].Err, len(r[2].Shows))
	}
}

// A server where nothing of a show was watched still tells how long it is, and specials don't make it longer.
func TestTheLongestCountsWithoutSpecials(t *testing.T) {
	library := func(p *pretend, seasons, views string) {
		p.first = func(w http.ResponseWriter, r *http.Request) bool {
			body := `{"MediaContainer":{"Directory":[{"key":"2","type":"show"}]}}`
			switch {
			case r.URL.Query().Get("type") == "2":
				body = `{"MediaContainer":{"Metadata":[{"ratingKey":"7","leafCount":99,"Guid":[{"id":"tmdb://1"}]},{"ratingKey":"8","leafCount":99,"Guid":[{"id":"tmdb://2"}]}]}}`
			case r.URL.Query().Get("type") == "4":
				body = `{"MediaContainer":{"Metadata":[` + views + `]}}`
			case strings.HasSuffix(r.URL.Path, "/children"):
				body = `{"MediaContainer":{"Metadata":[{"index":0,"leafCount":50},` + seasons + `]}}`
			}
			io.WriteString(w, body)
			return true
		}
	}
	a, b, who := start(t), start(t), model.New()
	library(a, `{"index":1,"leafCount":10}`, `{"grandparentRatingKey":"7","parentIndex":1,"index":1,"viewCount":1}`)
	library(b, `{"index":1,"leafCount":10},{"index":2,"leafCount":12}`, "")
	plex.Apply(&who, plex.Read(ctx, me, []plex.Key{{Address: first, Way: a.URL}, {Address: second, Way: b.URL}}), now)
	if got := who.Watched["1"]; got != (model.Watched{Total: 22, Seen: 1}) {
		t.Errorf("got %+v", got)
	}
	if a.asked("GET /library/metadata/8/children")+b.asked("GET /library/metadata/8/children") != 0 {
		t.Error("nobody watched the other one, so nobody needs to know")
	}
}

func TestWhatIsKeptAboutAServer(t *testing.T) {
	p := model.New()
	p.Plex.Servers = map[string]model.Server{first: {Token: "key", ID: "machine-home", Way: first, Problem: "away"}}
	both(&p, []plex.Show{{TMDB: "1", Rating: f(8), RatedAt: now}, {TMDB: "2", Seen: eps(1, 1, 1, 0)}, {TMDB: "3"}, {Seen: eps(1, 1, 1, 0)}}, []plex.Show{{Rating: f(2)}, {}})
	raw, _ := json.Marshal(p.Plex.Servers[first])
	if want := `{"token":"key","id":"machine-home","way":"http://plex:32400","checked":"2026-12-27T20:00:00Z","unmatched":1,"problem":"","shows":{"1":{"rating":8,"at":"2026-12-27T20:00:00Z"},"2":{}}}`; string(raw) != want {
		t.Errorf("got %s", raw)
	}
	if p.Plex.Unmatched != 2 {
		t.Errorf("%d without a match", p.Plex.Unmatched)
	}
}
