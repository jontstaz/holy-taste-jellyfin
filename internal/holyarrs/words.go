package holyarrs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"taste/internal/model"
)

// spoken are the words of one show in one language, as they are kept in <dir>/<language>/<id>.json.
type spoken struct {
	Name     string    `json:"name"`
	Overview string    `json:"overview"`
	At       time.Time `json:"kept_at"`
}

// language is where a context says in which language a call is answered. Without it HolyArrs answers in English.
type language struct{}

// Words gives a show's name and description in a language, as far as they are kept. asked says whether HolyArrs was asked
// for them within a month. It gives its English ones where it has no others.
func (c *Client) Words(lang, tmdb string) (w model.Words, asked bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.wordsIn(lang)[tmdb]
	return model.Words{Name: k.Name, Overview: k.Overview}, ok && c.now().Sub(k.At).Abs() < keepFor
}

// Translate asks for the words of shows in the background, in order, one at a time and in step with Warm, and returns at once.
func (c *Client) Translate(ctx context.Context, lang string, ids []string) {
	var line []string
	for _, id := range c.unasked(lang, ids) {
		c.mu.Lock()
		if key := lang + " " + id; !c.warming[key] {
			c.warming[key] = true
			line = append(line, id)
		}
		c.mu.Unlock()
	}
	if len(line) == 0 {
		return
	}
	go func() {
		c.naming <- struct{}{}
		defer func() { <-c.naming }()
		for _, id := range line {
			if ctx.Err() == nil {
				if c.turn(ctx) == nil {
					c.translate(ctx, lang, id)
					<-c.warm
				}
			}
			c.mu.Lock()
			delete(c.warming, lang+" "+id)
			c.mu.Unlock()
		}
	}()
}

// TranslateNow asks right away and waits for the answers until ctx ends: for the few shows that are about to be looked at.
// When several people are busy it asks for few of them, and leaves the rest to Translate.
func (c *Client) TranslateNow(ctx context.Context, lang string, ids []string) {
	line := make(chan string)
	var all sync.WaitGroup
	for range cap(c.slots) {
		all.Go(func() {
			for id := range line {
				c.translate(ctx, lang, id)
			}
		})
	}
	for _, id := range c.unasked(lang, ids) {
		c.mu.Lock()
		wait, busy := c.room(c.now(), names)
		c.mu.Unlock()
		if wait > 0 && busy > lone || ctx.Err() != nil {
			break
		}
		line <- id
	}
	close(line)
	all.Wait()
}

func (c *Client) unasked(lang string, ids []string) (out []string) {
	for _, id := range ids {
		if _, asked := c.Words(lang, id); !asked && model.IsID(id) {
			out = append(out, id)
		}
	}
	return out
}

// translate asks for the words of one show and keeps them. A show that is gone has none. When HolyArrs doesn't answer,
// nothing is kept.
func (c *Client) translate(ctx context.Context, lang, tmdb string) {
	var a answer
	err := c.get(context.WithValue(ctx, language{}, lang), about(tmdb), &a)
	if err != nil && !errors.Is(err, refused(404)) || a.Partial {
		return
	}
	k := spoken{Name: a.Name, Overview: a.Overview, At: c.now()}
	c.mu.Lock()
	c.wordsIn(lang)[tmdb] = k
	c.mu.Unlock()
	c.put(lang, tmdb, k)
}

// wordsIn gives what is kept in a language. It reads the files the first time. The caller holds mu.
func (c *Client) wordsIn(lang string) map[string]spoken {
	if l, ok := c.words[lang]; ok {
		return l
	}
	l := map[string]spoken{}
	c.words[lang] = l
	if c.dir == "" {
		return l
	}
	files, _ := os.ReadDir(filepath.Join(c.dir, lang))
	for _, f := range files {
		if strings.HasPrefix(f.Name(), halfway) { // stopped while saving
			_ = os.Remove(filepath.Join(c.dir, lang, f.Name()))
			continue
		}
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !model.IsID(id) {
			continue
		}
		var k spoken
		raw, err := os.ReadFile(filepath.Join(c.dir, lang, f.Name()))
		if err == nil && json.Unmarshal(raw, &k) == nil {
			l[id] = k
		}
	}
	return l
}
