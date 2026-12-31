package hook_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"taste/internal/holyarrs"
	"taste/internal/hook"
)

type fake struct {
	mu       sync.Mutex
	jobs     []string          // file paths to hand out
	viewers  map[string]string // what HolyArrs says about who asks for some of them
	puts     int
	fail     int            // answer the next GETs with 502
	busy     map[string]int // answer the next calls of a method with 429
	broken   map[string]int // the same with 500
	answered map[string]time.Time
	status   map[string]int
	n        int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.busy[r.Method] > 0 {
		f.busy[r.Method]--
		w.WriteHeader(429)
		return
	}
	if f.broken[r.Method] > 0 {
		f.broken[r.Method]--
		w.WriteHeader(500)
		return
	}
	switch r.Method {
	case "PUT":
		f.puts++
		w.WriteHeader(204)
	case "GET":
		if f.fail > 0 {
			f.fail--
			w.WriteHeader(502)
			return
		}
		if len(f.jobs) == 0 {
			f.mu.Unlock()
			time.Sleep(30 * time.Millisecond)
			f.mu.Lock()
			w.WriteHeader(204)
			return
		}
		p := f.jobs[0]
		f.jobs = f.jobs[1:]
		f.n++
		viewer := ""
		if v, ok := f.viewers[p]; ok {
			viewer = `,"viewer":` + v
		}
		fmt.Fprintf(w, `{"id":%q,"op":"file","payload":{"path":%q%s}}`, p, p, viewer)
	case "POST":
		var a struct {
			Job  string
			Data hook.File
		}
		_ = json.NewDecoder(r.Body).Decode(&a)
		f.answered[a.Job], f.status[a.Job] = time.Now(), a.Data.Status
		w.WriteHeader(204)
	}
}

func run(t *testing.T, f *fake, loops int, d time.Duration, serve func(context.Context, string, hook.Viewer) hook.File) time.Time {
	t.Helper()
	f.answered, f.status = map[string]time.Time{}, map[string]int{}
	s := httptest.NewServer(f)
	defer s.Close()
	ctx, stop := context.WithTimeout(context.Background(), d)
	defer stop()
	begin := time.Now()
	_ = hook.Run(ctx, holyarrs.New(s.URL, "key", ""), []hook.Page{{ID: "home", Title: "x", File: "index.html"}}, loops, func(p string) bool { return strings.HasPrefix(p, "slow") }, serve)
	f.mu.Lock()
	defer f.mu.Unlock()
	return begin
}

func TestRunAnswersEachJob(t *testing.T) {
	f := &fake{jobs: []string{"a", "b"}}
	run(t, f, 2, 300*time.Millisecond, func(_ context.Context, p string, _ hook.Viewer) hook.File {
		return hook.File{Status: 200, Body: []byte(p)}
	})
	if f.status["a"] != 200 || f.status["b"] != 200 {
		t.Fatal(f.status)
	}
}

// Older HolyArrs doesn't say who is looking. Then it is nobody.
func TestWhoIsLooking(t *testing.T) {
	f := &fake{jobs: []string{"owner", "member", "slow", "nobody", "odd"}, viewers: map[string]string{"owner": `{"id":1,"owner":true}`, "member": `{"id":7,"owner":false}`, "slow": `{"id":9,"owner":false,"hidden":["movies","music"]}`, "odd": `null`}}
	var mu sync.Mutex
	got := map[string]hook.Viewer{}
	run(t, f, 2, 300*time.Millisecond, func(_ context.Context, p string, v hook.Viewer) hook.File {
		mu.Lock()
		defer mu.Unlock()
		got[p] = v
		return hook.File{Status: 200}
	})
	if want := map[string]hook.Viewer{"owner": {ID: 1, Owner: true}, "member": {ID: 7}, "slow": {ID: 9, Hidden: []string{"movies", "music"}}, "nobody": {}, "odd": {}}; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestRunDeclaresPagesAgainAfterFailure(t *testing.T) {
	f := &fake{fail: 1}
	run(t, f, 1, 1500*time.Millisecond, func(context.Context, string, hook.Viewer) hook.File { return hook.File{} })
	if f.puts != 2 {
		t.Fatalf("declared %d times", f.puts)
	}
}

// HolyArrs allows 600 calls a minute. Its minute ends on its own, so there is no use in waiting long or starting over.
func TestTooManyCallsIsAShortWait(t *testing.T) {
	for _, method := range []string{"PUT", "GET", "POST"} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			f := &fake{jobs: []string{"a"}, busy: map[string]int{method: 2}}
			begin := run(t, f, 1, 4300*time.Millisecond, func(context.Context, string, hook.Viewer) hook.File { return hook.File{Status: 200} })
			if at := f.answered["a"].Sub(begin); f.answered["a"].IsZero() || at < 1900*time.Millisecond || at > 4200*time.Millisecond {
				t.Errorf("answered after %s, want two waits of 1 to 2 seconds", at)
			}
			if f.puts != 1 {
				t.Errorf("declared the pages %d times", f.puts)
			}
		})
	}
}

// HolyArrs waits 10 seconds for an answer, so one failed call must not cost the page its file.
func TestAnAnswerIsSentAgain(t *testing.T) {
	f := &fake{jobs: []string{"a"}, broken: map[string]int{"POST": 2}}
	begin := run(t, f, 1, 1500*time.Millisecond, func(context.Context, string, hook.Viewer) hook.File { return hook.File{Status: 200} })
	if at := f.answered["a"].Sub(begin); f.answered["a"].IsZero() || at > time.Second {
		t.Errorf("answered after %v", at)
	}
}

// away answers nothing but 500 until a point in time. Time is virtual here.
type away struct {
	until time.Time
	back  time.Time // the first good call after that
}

func (a *away) Do(ctx context.Context, method, _ string, _, _ any) (int, error) {
	if time.Now().Before(a.until) {
		return 500, nil
	}
	if a.back.IsZero() {
		a.back = time.Now()
	}
	if method == "GET" {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	return 204, nil
}

func (a *away) Aside(ctx context.Context, method, path string, body, into any) (int, error) {
	return a.Do(ctx, method, path, body, into)
}

func TestBackSoonAfterTrouble(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &away{until: time.Now().Add(1185 * time.Second)}
		ctx, stop := context.WithTimeout(t.Context(), 30*time.Minute)
		defer stop()
		_ = hook.Run(ctx, a, nil, 1, nil, nil)
		if late := a.back.Sub(a.until); a.back.IsZero() || late > 5*time.Second {
			t.Errorf("back %v after the trouble ended", late)
		}
	})
}

// Five people load pictures, and somebody clicks. The clicks get through at once, and the pictures come three files at a time.
func TestSlowFilesDontHoldUpTheOthers(t *testing.T) {
	f := &fake{jobs: []string{"slow1", "slow2", "slow3", "slow4", "slow5", "1", "slow6", "slow7", "slow8", "slow9", "2", "3"}}
	var now, most atomic.Int32
	begin := run(t, f, 2, 1200*time.Millisecond, func(_ context.Context, p string, _ hook.Viewer) hook.File {
		if strings.HasPrefix(p, "slow") {
			most.Store(max(most.Load(), now.Add(1)))
			defer now.Add(-1)
			time.Sleep(200 * time.Millisecond)
		}
		return hook.File{Status: 200}
	})
	for _, p := range []string{"1", "2", "3"} {
		if at := f.answered[p]; at.IsZero() || at.Sub(begin) > 150*time.Millisecond {
			t.Errorf("%s waited %s", p, at.Sub(begin))
		}
	}
	for i := range 9 {
		if p := fmt.Sprintf("slow%d", i+1); f.status[p] != 200 {
			t.Errorf("%s was never answered", p)
		}
	}
	if n := most.Load(); n != 3 {
		t.Errorf("%d at a time", n)
	}
}

// One that gets no turn in time is answered all the same, before HolyArrs stops waiting: the page asks for it again.
func TestASlowFileThatComesTooLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &line{jobs: []string{"slow1", "slow2", "slow3", "slow4", "click"}, at: map[string]time.Duration{}, begin: time.Now()}
		ctx, stop := context.WithTimeout(t.Context(), time.Minute)
		defer stop()
		_ = hook.Run(ctx, a, nil, 1, func(p string) bool { return p != "click" }, func(ctx context.Context, p string, _ hook.Viewer) hook.File {
			if p != "click" && p != "slow4" {
				time.Sleep(20 * time.Second) // whatever its time says
			}
			return hook.File{Status: 200}
		})
		if a.at["click"] > time.Second || a.at["slow4"] > 9500*time.Millisecond || a.at["slow4"] == 0 {
			t.Errorf("%v", a.at)
		}
	})
}

// line hands out jobs and notes when each was answered. Time is virtual here.
type line struct {
	mu    sync.Mutex
	jobs  []string
	begin time.Time
	at    map[string]time.Duration
}

func (l *line) Aside(ctx context.Context, method, path string, body, into any) (int, error) {
	return l.Do(ctx, method, path, body, into)
}

func (l *line) Do(ctx context.Context, method, _ string, body, into any) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch method {
	case "GET":
		if len(l.jobs) == 0 {
			l.mu.Unlock()
			<-ctx.Done()
			l.mu.Lock()
			return 0, ctx.Err()
		}
		_ = json.Unmarshal(fmt.Appendf(nil, `{"id":%q,"op":"file","payload":{"path":%q}}`, l.jobs[0], l.jobs[0]), into)
		l.jobs = l.jobs[1:]
		return 200, nil
	case "POST":
		var id string
		_ = json.Unmarshal(body.(map[string]any)["job"].(json.RawMessage), &id)
		l.at[id] = max(time.Since(l.begin), time.Microsecond)
	}
	return 204, nil
}
