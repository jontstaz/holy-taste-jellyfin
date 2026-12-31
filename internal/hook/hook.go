// Package hook asks HolyArrs for page files to serve, and answers.
package hook

import (
	"context"
	"encoding/json"
	"log"
	"math/rand/v2"
	"sync"
	"time"
)

const path = "/api/v1/plugin-hooks/pages"

// Caller sends one call to HolyArrs. Aside does the same for what isn't urgent: it waits for a place among the calls that
// only the program itself needs.
type Caller interface {
	Do(ctx context.Context, method, path string, body, into any) (int, error)
	Aside(ctx context.Context, method, path string, body, into any) (int, error)
}

// Page is one page HolyArrs lists.
type Page struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	File    string `json:"file"`
	Sidebar *Place `json:"sidebar,omitempty"`
}

// Place suggests where the page goes in HolyArrs' sidebar.
type Place struct {
	Section string `json:"section"`
	Weight  int    `json:"weight"`
}

// File is one answer. Type is only a hint: HolyArrs goes by the file name.
type File struct {
	Status int    `json:"status"`
	Type   string `json:"type,omitempty"`
	Body   []byte `json:"body,omitempty"`
}

// Viewer is who has the page open. HolyArrs takes it from their sign-in, so the page can't make it up.
type Viewer struct {
	ID    int64 `json:"id"` // the number of their account, 0 when HolyArrs doesn't say
	Owner bool  `json:"owner"`
	// Hidden names the parts of HolyArrs this person may not see: shows, movies, music. Up to 1.4.26 it never says so.
	Hidden []string `json:"hidden"`
}

// atOnce is how many slow files are made at the same time: each takes memory, and connections to the outside, of which
// HolyArrs lets an addon have 64.
const atOnce = 3

// tooMany is HolyArrs' answer after 600 calls in a minute. Its minute ends by itself and a refused call isn't counted,
// so the only thing to do is to ask again soon. The pages stay declared.
const tooMany = 429

// sleep waits, and says whether ctx still goes on.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func soon() time.Duration { return time.Second + rand.N(time.Second) }

// Run declares the pages and answers file requests with several loops until ctx ends. The files that slow names are made
// beside the loops, so that nothing else ever waits for them.
func Run(ctx context.Context, c Caller, pages []Page, loops int, slow func(path string) bool, serve func(ctx context.Context, path string, viewer Viewer) File) error {
	var mu sync.Mutex
	declared := false
	declare := func() (ok bool, code int) {
		mu.Lock()
		defer mu.Unlock()
		if declared {
			return true, 0
		}
		cx, stop := context.WithTimeout(ctx, 12*time.Second)
		defer stop()
		code, err := c.Do(cx, "PUT", path, pages, nil)
		declared = err == nil && code < 300
		if !declared && code != tooMany && ctx.Err() == nil {
			log.Printf("could not show the page yet (%d, %v)", code, err)
		}
		return declared, code
	}
	forget := func() { mu.Lock(); declared = false; mu.Unlock() }
	// send gives HolyArrs what it asked for with a job.
	send := func(do func(ctx context.Context, method, path string, body, into any) (int, error), job json.RawMessage, f File) {
		cx, stop := context.WithTimeout(ctx, 12*time.Second)
		defer stop()
		for tries := 1; ; {
			code, err := do(cx, "POST", path, map[string]any{"job": job, "data": f}, nil)
			if err == nil && (code < 300 || code == 404) { // 404: nobody waits for it any more
				return
			}
			// HolyArrs waits 10 seconds for it, and without it the page is broken.
			if code == tooMany && sleep(cx, soon()) {
				continue
			}
			if tries++; tries > 3 || !sleep(cx, 300*time.Millisecond) {
				if ctx.Err() == nil {
					log.Printf("answering failed (%d, %v)", code, err)
				}
				return
			}
		}
	}
	var all sync.WaitGroup
	hands := make(chan struct{}, atOnce)
	for range loops {
		all.Go(func() {
			wait := time.Second
			rest := func(code int) {
				if code == tooMany {
					sleep(ctx, soon())
					return
				}
				sleep(ctx, wait)
				wait = min(2*wait, 5*time.Second) // the page is dead for as long as this after the trouble has ended
			}
			for ctx.Err() == nil {
				if ok, code := declare(); !ok {
					rest(code)
					continue
				}
				var job struct {
					ID      json.RawMessage `json:"id"`
					Op      string          `json:"op"`
					Payload struct {
						Path   string `json:"path"`
						Viewer Viewer `json:"viewer"`
					} `json:"payload"`
				}
				cx, stop := context.WithTimeout(ctx, 40*time.Second)
				code, err := c.Do(cx, "GET", path, nil, &job)
				stop()
				if err != nil || code != 200 && code != 204 {
					if code != tooMany && ctx.Err() == nil {
						log.Printf("waiting for HolyArrs failed (%d, %v)", code, err)
						forget()
					}
					rest(code)
					continue
				}
				wait = time.Second
				if code == 204 || len(job.ID) == 0 {
					continue
				}
				if job.Op != "file" {
					send(c.Do, job.ID, File{Status: 404})
					continue
				}
				cx, stop = context.WithTimeout(ctx, 9*time.Second)
				if !slow(job.Payload.Path) {
					send(c.Do, job.ID, serve(cx, job.Payload.Path, job.Payload.Viewer))
					stop()
					continue
				}
				all.Go(func() {
					defer stop()
					select {
					case hands <- struct{}{}:
						defer func() { <-hands }()
					case <-cx.Done(): // it is too late, and the page asks again
					}
					send(c.Aside, job.ID, serve(cx, job.Payload.Path, job.Payload.Viewer))
				})
			}
		})
	}
	all.Wait()
	return ctx.Err()
}
