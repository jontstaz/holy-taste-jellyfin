package plex_test

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"taste/internal/plex"
)

// The list of plex.tv is where the servers and their addresses come from when nobody typed one.
func TestServers(t *testing.T) {
	tv := start(t)
	got, err := plex.Servers(ctx, tv.URL, me, "account-example")
	want := []plex.Server{ // no phone, no relay, and no IPv6 while there is another way
		{ID: "machine-friend", Name: "A friend's server", Token: "server-friend", Ways: []string{"https://203-0-113-7.0123456789abcdef0123456789abcdef.plex.direct:32400"}},
		{ID: "machine-home", Name: "Home", Token: "server-home", Mine: true, Ways: []string{"https://192-168-1-5.fedcba9876543210fedcba9876543210.plex.direct:32400"}},
		{ID: "machine-seedbox", Name: "Seedbox", Token: "server-seedbox", Mine: true, Off: true, Ways: []string{"https://" + seedbox, "https://10-8-0-2" + hash + ":32400"}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	if tv.tokens["/api/v2/resources"] != "account-example" {
		t.Errorf("asked with %q", tv.tokens["/api/v2/resources"])
	}

	reply := ""
	tv.first = func(w http.ResponseWriter, _ *http.Request) bool { fmt.Fprint(w, reply); return true }
	for name, c := range map[string]struct {
		connections string
		want        []string
	}{
		"its own name on the internet": {`{"uri":"https://Plex.Example.com"}`, []string{"https://plex.example.com"}},
		"only over IPv6":               {`{"uri":"https://2001-db8--4.abc.plex.direct:32400","IPv6":true}`, []string{"https://2001-db8--4.abc.plex.direct:32400"}},
		"at home first":                {`{"uri":"https://a.example.com:1"},{"uri":"https://b.example.com:1","local":true},{"uri":"https://b.example.com:1","local":true}`, []string{"https://b.example.com:1", "https://a.example.com:1"}},
		"nothing that can be allowed":  {`{"uri":"http://192.168.1.5:32400","local":true},{"uri":"https://192.168.1.5:32400","local":true},{"uri":"http://plex.example.com:32400"},{"uri":"https://[2001:db8::4]:32400"},{"uri":"https://localhost:32400","local":true},{"uri":"%%"}`, nil},
	} {
		reply = `[{"name":"Home","provides":"server","clientIdentifier":"m","accessToken":"t","publicAddressMatches":true,"connections":[` + c.connections + `]}]`
		if got, err := plex.Servers(ctx, tv.URL, me, "account-example"); err != nil || len(got) != 1 || !reflect.DeepEqual(got[0].Ways, c.want) || got[0].Off {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	for code, want := range map[int]error{503: plex.Service, 401: plex.SignIn} {
		tv.first = status(code)
		if got, err := plex.Servers(ctx, tv.URL, me, "account-example"); got != nil || err != want {
			t.Errorf("%d: %v, %v", code, got, err)
		}
	}
}

func TestOpen(t *testing.T) {
	const near, far, other = "192-168-1-5" + hash + ":32400", seedbox, "10-8-0-2" + hash + ":32400"
	home, stranger := named(t, "machine-home", true), named(t, "machine-other", true)
	gone := named(t, "machine-home", true)
	gone.Close()
	o := out(t, map[string]string{near: at(home), far: at(home), other: at(stranger)})
	s := plex.Server{ID: "machine-home", Token: "server-home", Ways: []string{"https://" + near, "https://" + far, "https://" + other}}
	for _, c := range []struct {
		name    string
		allowed []string
		moved   map[string]string // where names lead now
		off     bool
		way     string
		err     error
	}{
		{"nothing is allowed yet", nil, nil, false, "", plex.Blocked},
		{"nothing is allowed, and it is off", nil, nil, true, "", plex.Blocked},
		{"one is enough", []string{far}, nil, false, "https://" + far, nil},
		{"another server at one of them", []string{near, other}, nil, false, "https://" + near, nil},
		{"only another server", []string{other}, nil, false, "", plex.Blocked},
		{"all allowed, and it is at none", []string{near, far, other}, map[string]string{near: at(stranger), far: at(stranger)}, false, "", plex.Lost},
		{"the same, but plex.tv knows why", []string{near, far, other}, map[string]string{near: at(stranger), far: at(stranger)}, true, "", plex.Away},
	} {
		o.allow(c.allowed...)
		o.mu.Lock()
		o.to = map[string]string{near: at(home), far: at(home), other: at(stranger)}
		for k, v := range c.moved {
			o.to[k] = v
		}
		o.mu.Unlock()
		s.Off = c.off
		if way, err := plex.Open(ctx, me, s); way != c.way || err != c.err {
			t.Errorf("%s: %q, %v", c.name, way, err)
		}
	}
	if way, err := plex.Open(ctx, me, plex.Server{ID: "machine-home"}); way != "" || err != plex.Lost {
		t.Errorf("without any address: %q, %v", way, err)
	}
	if home.tokens["/identity"]+stranger.tokens["/identity"] != "" {
		t.Error("the key went out before it was known who is there")
	}

	// What HolyArrs 1.4.26 says when a name is allowed: nothing there, or its own computer.
	for why, answer := range map[string]int{"name not found": 502, "could not connect": 502, "name points to a private or local address": 403} {
		o.mu.Lock()
		o.refuse = fmt.Sprintf("HTTP/1.1 %d No\r\nX-HolyArrs-Refused: %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", answer, why)
		o.mu.Unlock()
		o.allow()
		if way, err := plex.Open(ctx, me, plex.Server{ID: "machine-home", Ways: s.Ways}); way != "" || err != plex.Lost {
			t.Errorf("%s: %q, %v", why, way, err)
		}
		if err := plex.Check(ctx, s.Ways[0], me); answer == 403 && err != plex.Blocked || answer == 502 && err != plex.Away { // for one from the setting
			t.Errorf("%s: %v", why, err)
		}
	}
}
