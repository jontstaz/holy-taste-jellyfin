package plex

import (
	"time"

	"taste/internal/media"
	"taste/internal/model"
)

// Apply puts what the servers say into the profile, see media.Apply. Plex's part of a profile is p.Plex, and the ratings
// Plex gave are p.PlexSaid.
func Apply(p *model.Profile, read []Reading, now time.Time) {
	if p.PlexSaid == nil {
		p.PlexSaid = map[string]float64{}
	}
	media.Apply(p, media.Keep{Servers: &p.Plex.Servers, Checked: &p.Plex.Checked, Unmatched: &p.Plex.Unmatched, Problem: &p.Plex.Problem}, p.PlexSaid, media.Plex, read, now)
}
