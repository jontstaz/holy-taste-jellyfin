package pages

import (
	"context"
	"maps"
	"time"

	"taste/internal/engine"
	"taste/internal/importer"
	"taste/internal/jellyfin"
	"taste/internal/media"
	"taste/internal/model"
	"taste/internal/plex"
	"taste/internal/scrob"
)

// Store keeps the profiles: a *store.Store. The function given to Change must be quick and must not use the store.
type Store interface {
	People() []string
	Read(who string) (model.Profile, error)
	Change(who, op string, f func(*model.Profile) error) (model.Profile, error)
	Forget(who, op string, f func(*model.Profile) error) (model.Profile, error)
}

// Shows knows about shows and movies: a *holyarrs.Client. The kind of a single title follows from its id.
type Shows interface {
	Show(ctx context.Context, tmdb string) (model.Show, error)
	ShowNow(ctx context.Context, tmdb string) (model.Show, error)
	Peek(tmdb string) (model.Show, bool)
	Warm(ctx context.Context, ids []string)
	Words(lang, tmdb string) (w model.Words, asked bool)
	Translate(ctx context.Context, lang string, ids []string)
	TranslateNow(ctx context.Context, lang string, ids []string)
	Identify(ctx context.Context, ids []string)
	Owned(ctx context.Context) (map[string]bool, error)
	Search(ctx context.Context, kind, words string) ([]model.Show, error)
	WellKnown(ctx context.Context, kind string) ([]model.Show, error)
	Explore(ctx context.Context, kind string) ([]model.Show, error)
	Users(ctx context.Context) ([]model.Account, error)
	Parts(ctx context.Context) ([]string, error)
	Attend()
}

// Plex signs in and reads: a PlexAt.
type Plex interface {
	Servers() []string // the addresses in the setting. Without any, Plex says which servers there are
	Check(ctx context.Context, id plex.Identity, address string) error
	StartLink(ctx context.Context, id plex.Identity) (plex.Pin, error)
	CheckLink(ctx context.Context, id plex.Identity, pin plex.Pin) (string, error)
	ServerToken(ctx context.Context, id plex.Identity, address, token string) (plex.Access, error)
	Named(ctx context.Context, id plex.Identity, token string) ([]plex.Server, error)
	Open(ctx context.Context, id plex.Identity, s plex.Server) (way string, err error)
	Read(ctx context.Context, id plex.Identity, keys []plex.Key) []plex.Reading
	Apply(p *model.Profile, read []plex.Reading, now time.Time)
}

// Jellyfin signs in and reads: a JellyfinAt.
type Jellyfin interface {
	Servers() []string // the addresses in the setting
	Check(ctx context.Context, id jellyfin.Identity, address string) (jellyfin.Info, error)
	StartLink(ctx context.Context, id jellyfin.Identity, address string) (jellyfin.Code, error)
	CheckLink(ctx context.Context, id jellyfin.Identity, address string, code jellyfin.Code) (jellyfin.Session, error)
	Read(ctx context.Context, id jellyfin.Identity, keys []jellyfin.Key) []media.Reading
	Apply(p *model.Profile, read []media.Reading, now time.Time)
}

// Scrob signs in and reads: a ScrobAt.
type Scrob interface {
	Servers() []string // the addresses in the setting
	Check(ctx context.Context, id scrob.Identity, address string) error
	StartLink(ctx context.Context, id scrob.Identity, address string) (scrob.Code, error)
	CheckLink(ctx context.Context, id scrob.Identity, address string, code scrob.Code) (scrob.Session, error)
	Refresh(ctx context.Context, id scrob.Identity, address, refresh string) (scrob.Session, error)
	Read(ctx context.Context, id scrob.Identity, keys []scrob.Key) []media.Reading
	Apply(p *model.Profile, read []media.Reading, now time.Time)
}

// Earlier brings in earlier ratings: an EarlierIn.
type Earlier interface {
	Find(ctx context.Context) (*importer.Waiting, error)
	Add(p *model.Profile, w *importer.Waiting, now time.Time)
	Done() error
}

// PlexAt is the real Plex: the sign-in service at Base, the person's servers at Addresses.
type PlexAt struct {
	Base      string
	Addresses []string
}

// NewPlex takes the setting as the owner typed it: empty, or with one address or more.
func NewPlex(base, setting string) Plex { return PlexAt{base, plex.Addresses(setting)} }

func (a PlexAt) Servers() []string { return a.Addresses }
func (a PlexAt) Check(ctx context.Context, id plex.Identity, address string) error {
	return plex.Check(ctx, address, id)
}
func (a PlexAt) StartLink(ctx context.Context, id plex.Identity) (plex.Pin, error) {
	return plex.StartLink(ctx, a.Base, id)
}
func (a PlexAt) CheckLink(ctx context.Context, id plex.Identity, pin plex.Pin) (string, error) {
	return plex.CheckLink(ctx, a.Base, id, pin)
}
func (a PlexAt) ServerToken(ctx context.Context, id plex.Identity, address, token string) (plex.Access, error) {
	return plex.ServerToken(ctx, a.Base, address, id, token)
}
func (a PlexAt) Named(ctx context.Context, id plex.Identity, token string) ([]plex.Server, error) {
	return plex.Servers(ctx, a.Base, id, token)
}
func (a PlexAt) Open(ctx context.Context, id plex.Identity, s plex.Server) (string, error) {
	return plex.Open(ctx, id, s)
}
func (a PlexAt) Read(ctx context.Context, id plex.Identity, keys []plex.Key) []plex.Reading {
	return plex.Read(ctx, id, keys)
}
func (a PlexAt) Apply(p *model.Profile, read []plex.Reading, now time.Time) { plex.Apply(p, read, now) }

// JellyfinAt is the real Jellyfin: the person's servers at Addresses.
type JellyfinAt struct {
	Addresses []string
}

// NewJellyfin takes the setting as the owner typed it: empty, or with one address or more.
func NewJellyfin(setting string) Jellyfin { return JellyfinAt{media.Addresses(setting)} }

func (a JellyfinAt) Servers() []string { return a.Addresses }
func (a JellyfinAt) Check(ctx context.Context, id jellyfin.Identity, address string) (jellyfin.Info, error) {
	return jellyfin.Check(ctx, address, id)
}
func (a JellyfinAt) StartLink(ctx context.Context, id jellyfin.Identity, address string) (jellyfin.Code, error) {
	return jellyfin.StartLink(ctx, address, id)
}
func (a JellyfinAt) CheckLink(ctx context.Context, id jellyfin.Identity, address string, code jellyfin.Code) (jellyfin.Session, error) {
	return jellyfin.CheckLink(ctx, address, id, code)
}
func (a JellyfinAt) Read(ctx context.Context, id jellyfin.Identity, keys []jellyfin.Key) []media.Reading {
	return jellyfin.Read(ctx, id, keys)
}
func (a JellyfinAt) Apply(p *model.Profile, read []media.Reading, now time.Time) {
	jellyfin.Apply(p, read, now)
}

// ScrobAt is the real Scrob: the person's instances at Addresses.
type ScrobAt struct {
	Addresses []string
}

// NewScrob takes the setting as the owner typed it: empty, or with one address or more.
func NewScrob(setting string) Scrob { return ScrobAt{media.Addresses(setting)} }

func (a ScrobAt) Servers() []string { return a.Addresses }
func (a ScrobAt) Check(ctx context.Context, id scrob.Identity, address string) error {
	return scrob.Check(ctx, address, id)
}
func (a ScrobAt) StartLink(ctx context.Context, id scrob.Identity, address string) (scrob.Code, error) {
	return scrob.StartLink(ctx, address, id)
}
func (a ScrobAt) CheckLink(ctx context.Context, id scrob.Identity, address string, code scrob.Code) (scrob.Session, error) {
	return scrob.CheckLink(ctx, address, id, code)
}
func (a ScrobAt) Refresh(ctx context.Context, id scrob.Identity, address, refresh string) (scrob.Session, error) {
	return scrob.Refresh(ctx, address, id, refresh)
}
func (a ScrobAt) Read(ctx context.Context, id scrob.Identity, keys []scrob.Key) []media.Reading {
	return scrob.Read(ctx, id, keys)
}
func (a ScrobAt) Apply(p *model.Profile, read []media.Reading, now time.Time) {
	scrob.Apply(p, read, now)
}

// EarlierIn is the real importer, looking in Dir.
type EarlierIn struct {
	Dir    string
	Finder importer.Finder
}

func (e EarlierIn) Find(ctx context.Context) (*importer.Waiting, error) {
	return importer.Find(ctx, e.Dir, e.Finder)
}
func (e EarlierIn) Add(p *model.Profile, w *importer.Waiting, now time.Time) { importer.Add(p, w, now) }
func (e EarlierIn) Done() error                                              { return importer.Done(e.Dir) }

// pick asks the engine for a side's picks and rows of the day. known are the person's own titles of both sides.
func pick(p model.Profile, side string, known map[string]model.Show, candidates []model.Show) ([]model.Card, []model.Row) {
	t := engine.Read(p, known, side)
	picks := engine.Picks(t, p, candidates)
	all := maps.Clone(known)
	for _, c := range candidates {
		all[c.TMDB] = c
	}
	return picks, engine.Rows(t, p, picks, all)
}
