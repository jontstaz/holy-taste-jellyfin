package jellyfin

import (
	"time"

	"taste/internal/media"
	"taste/internal/model"
)

// Apply puts what the servers say into the profile, see media.Apply. Jellyfin's part of a profile is p.Jellyfin, and the
// ratings Jellyfin gave are p.JellyfinSaid.
func Apply(p *model.Profile, read []media.Reading, now time.Time) {
	if p.JellyfinSaid == nil {
		p.JellyfinSaid = map[string]float64{}
	}
	media.Apply(p, media.Keep{Servers: &p.Jellyfin.Servers, Checked: &p.Jellyfin.Checked, Unmatched: &p.Jellyfin.Unmatched, Problem: &p.Jellyfin.Problem}, p.JellyfinSaid, media.Jellyfin, read, now)
}
