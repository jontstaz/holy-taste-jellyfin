package scrob

import (
	"time"

	"taste/internal/media"
	"taste/internal/model"
)

// Apply puts what Scrob says into the profile, see media.Apply. Scrob's part of a profile is p.Scrob, and the ratings
// Scrob gave are p.ScrobSaid.
func Apply(p *model.Profile, read []media.Reading, now time.Time) {
	if p.ScrobSaid == nil {
		p.ScrobSaid = map[string]float64{}
	}
	media.Apply(p, media.Keep{Servers: &p.Scrob.Servers, Checked: &p.Scrob.Checked, Unmatched: &p.Scrob.Unmatched, Problem: &p.Scrob.Problem}, p.ScrobSaid, media.Scrob, read, now)
}
