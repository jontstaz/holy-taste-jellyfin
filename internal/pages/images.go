package pages

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"taste/internal/hook"
)

var (
	picturesFile = regexp.MustCompile(`\Apics/(w185|w342|w780|w1280)/([A-Za-z0-9_.~-]+)\.js\z`)
	pictureName  = regexp.MustCompile(`\A[A-Za-z0-9_-]{1,100}\.(jpg|png)\z`)
)

const manyPictures = 24 // in one file: as many as the posters a first visit begins with

// Slow says whether a file of the page can take long. Only pictures do: they come from far away.
func Slow(file string) bool { return strings.HasPrefix(file, "pics/") }

// images fetches pictures from TMDB and keeps the last used ones on disk.
type images struct {
	dir, base string
	limit     int64
	wait      time.Duration
	http      *http.Client

	mu    sync.Mutex
	kept  map[string]picture
	total int64
	away  time.Time // TMDB didn't answer: don't ask before this time
}

type picture struct {
	size int64
	used time.Time
}

func newImages(dir, base string, limit int64) *images {
	m := &images{dir: dir, base: strings.TrimRight(base, "/"), limit: limit, wait: 4 * time.Second, kept: map[string]picture{},
		http: &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConnsPerHost: 16, MaxConnsPerHost: 48, IdleConnTimeout: time.Minute},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	_ = os.MkdirAll(dir, 0o700)
	l, _ := os.ReadDir(dir)
	for _, f := range l {
		i, err := f.Info()
		if err != nil || strings.HasSuffix(f.Name(), ".tmp") {
			_ = os.Remove(filepath.Join(dir, f.Name()))
			continue
		}
		m.kept[f.Name()] = picture{i.Size(), i.ModTime()}
		m.total += i.Size()
	}
	m.makeRoom(0)
	return m
}

// serve gives up to 24 pictures of one size in one file: a data address for each, or null when there is no such
// picture. One that can't be had right now is left out, and the page asks for it again later.
func (m *images) serve(ctx context.Context, file string) hook.File {
	part := picturesFile.FindStringSubmatch(file)
	if part == nil {
		return hook.File{Status: 404}
	}
	names := strings.Split(part[2], "~")
	if len(names) > manyPictures || slices.ContainsFunc(names, func(n string) bool { return !pictureName.MatchString(n) }) {
		return hook.File{Status: 404}
	}
	var mu sync.Mutex
	var all sync.WaitGroup
	out := map[string]*string{}
	for _, name := range names {
		all.Go(func() {
			raw, status := m.get(ctx, part[1], name)
			if raw == nil && status != 404 {
				return
			}
			var data *string
			if raw != nil {
				s := "data:" + http.DetectContentType(raw) + ";base64," + base64.StdEncoding.EncodeToString(raw)
				data = &s
			}
			mu.Lock()
			out[name] = data
			mu.Unlock()
		})
	}
	all.Wait()
	return script(`taste.reply("`+strings.TrimSuffix(file, ".js")+`",`, out, ");")
}

// get gives one picture, from disk when it is there. Status 404 means that there is none, 503 that TMDB didn't answer.
func (m *images) get(ctx context.Context, size, name string) (raw []byte, status int) {
	if raw = m.read(size + "-" + name); raw != nil {
		return raw, 200
	}
	if raw, status = m.fetch(ctx, size+"/"+name); raw != nil {
		m.keep(size+"-"+name, raw)
	}
	return raw, status
}

func (m *images) read(name string) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.kept[name]
	if !ok {
		return nil
	}
	file := filepath.Join(m.dir, name)
	raw, err := os.ReadFile(file)
	if err != nil {
		m.total -= p.size
		delete(m.kept, name)
		return nil
	}
	p.used = time.Now()
	m.kept[name] = p
	_ = os.Chtimes(file, p.used, p.used) // so the order survives a restart
	return raw
}

// fetch gives up soon, and after a failure it doesn't try for a while, so that a page without pictures stays quick.
func (m *images) fetch(ctx context.Context, file string) ([]byte, int) {
	m.mu.Lock()
	away := time.Now().Before(m.away)
	m.mu.Unlock()
	if away {
		return nil, 503
	}
	cx, stop := context.WithTimeout(ctx, m.wait)
	defer stop()
	r, err := http.NewRequestWithContext(cx, "GET", m.base+"/"+file, nil)
	if err != nil {
		return nil, 404
	}
	res, err := m.http.Do(r)
	if err == nil {
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, 404
		}
		var raw []byte
		if raw, err = io.ReadAll(io.LimitReader(res.Body, 8<<20)); err == nil {
			if !strings.HasPrefix(http.DetectContentType(raw), "image/") {
				return nil, 404
			}
			return raw, 200
		}
	}
	if ctx.Err() == nil {
		m.mu.Lock()
		m.away = time.Now().Add(30 * time.Second)
		m.mu.Unlock()
	}
	return nil, 503
}

func (m *images) keep(name string, raw []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, twice := m.kept[name]; twice {
		return
	}
	m.makeRoom(int64(len(raw)))
	file := filepath.Join(m.dir, name)
	if err := os.WriteFile(file+".tmp", raw, 0o600); err != nil {
		_ = os.Remove(file + ".tmp")
		return
	}
	if os.Rename(file+".tmp", file) == nil {
		m.kept[name] = picture{int64(len(raw)), time.Now()}
		m.total += int64(len(raw))
	}
}

// makeRoom removes the least recently used pictures until size more bytes fit.
func (m *images) makeRoom(size int64) {
	for m.total+size > m.limit && len(m.kept) > 0 {
		oldest := ""
		for n, p := range m.kept {
			if oldest == "" || p.used.Before(m.kept[oldest].used) {
				oldest = n
			}
		}
		_ = os.Remove(filepath.Join(m.dir, oldest))
		m.total -= m.kept[oldest].size
		delete(m.kept, oldest)
	}
}
