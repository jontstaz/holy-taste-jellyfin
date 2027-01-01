// Command taste is the addon: HolyArrs starts it, and it asks HolyArrs for page files to serve.
package main

import (
	"cmp"
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"taste/internal/holyarrs"
	"taste/internal/hook"
	"taste/internal/imdb"
	"taste/internal/lang"
	"taste/internal/pages"
	"taste/internal/store"
)

func main() {
	log.SetFlags(0) // HolyArrs adds the time
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// HolyArrs gives 5 seconds to stop. A save is never cut in half: the new file replaces the old one in one step.
	context.AfterFunc(ctx, func() { time.Sleep(4 * time.Second); os.Exit(0) })

	target, token, data := os.Getenv("HOLYARRS_PLUGIN_TARGET"), os.Getenv("HOLYARRS_PLUGIN_TOKEN"), os.Getenv("HOLYARRS_PLUGIN_DATA")
	if target == "" || token == "" || data == "" {
		log.Fatal("this program is started by HolyArrs")
	}
	people, err := store.Open(data)
	if err != nil {
		log.Fatalf("the data folder can't be used: %v", err)
	}
	h := holyarrs.New(target, token, filepath.Join(data, "shows"))
	p := pages.New(pages.Parts{
		Store:    people,
		Shows:    h,
		Plex:     pages.NewPlex(cmp.Or(os.Getenv("TASTE_PLEXTV_BASE"), "https://plex.tv"), os.Getenv("HOLYARRS_PLUGIN_SETTING_PLEX_URL")),
		Jellyfin: pages.NewJellyfin(os.Getenv("HOLYARRS_PLUGIN_SETTING_JELLYFIN_URL")),
		Scrob:    pages.NewScrob(os.Getenv("HOLYARRS_PLUGIN_SETTING_SCROB_URL")),
		Earlier:  pages.EarlierIn{Dir: data, Finder: h},
		Ratings:  imdb.New(data, cmp.Or(os.Getenv("TASTE_IMDB_BASE"), "https://datasets.imdbws.com")),
		Data:     data,
		Images:   cmp.Or(os.Getenv("TASTE_IMAGE_BASE"), "https://image.tmdb.org/t/p"),
	})
	page := hook.Page{ID: "home", Title: lang.T("app.name", nil), File: "index.html", Sidebar: &hook.Place{Section: "top", Weight: 50}}

	var all sync.WaitGroup
	all.Go(func() { p.Work(ctx) })
	_ = hook.Run(ctx, h, []hook.Page{page}, 4, pages.Slow, p.Serve) // until it is told to stop
	all.Wait()
}
