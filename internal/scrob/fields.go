package scrob

import "taste/internal/media"

// Everything this package believes about Scrob's paths and field names is in this file and in call.go. It was checked
// against Scrob's own program (backend/routers/auth.py, media.py, shows.py, ratings.py), and a pretend server,
// tools/devhost/scrob.mjs.

const (
	pathUsers   = "/auth/has-users"        // answers without a sign-in: whether anyone signed up yet, which is enough to know it is Scrob
	pathCode    = "/auth/device/code"      // POST, makes a code to approve in Scrob
	pathToken   = "/auth/device/token"     // POST, for the tokens once the code was approved, and for a new pair from a refresh token
	pathHistory = "/history"               // every movie and episode this person watched, a page at a time
	pathShows   = "/shows?watched=watched" // the shows of the collection this person watched, with how many episodes each has
	pathRatings = "/ratings"               // every rating this person gave
)

// codeAnswer is what Scrob says about a code.
type codeAnswer struct {
	DeviceCode           media.Text   `json:"device_code"`
	UserCode             media.Text   `json:"user_code"`
	VerificationURI      media.Text   `json:"verification_uri"`
	VerificationComplete media.Text   `json:"verification_uri_complete"`
	ExpiresIn            media.Number `json:"expires_in"` // seconds
	Interval             media.Number `json:"interval"`   // seconds between two asks
}

// tokenAnswer is a pair of tokens, or why there is none yet: authorization_pending, slow_down, expired_token,
// access_denied or invalid_grant.
type tokenAnswer struct {
	AccessToken  media.Text   `json:"access_token"`
	RefreshToken media.Text   `json:"refresh_token"`
	ExpiresIn    media.Number `json:"expires_in"` // seconds
	Error        media.Text   `json:"error"`
}

// listed is one page of a list Scrob gives.
type listed[T any] struct {
	Results    []T `json:"results"`
	TotalPages int `json:"total_pages"`
}

// event is one completed play: a movie or an episode.
type event struct {
	Media struct {
		TMDB      media.Number `json:"tmdb_id"`
		Type      media.Text   `json:"type"`           // "movie" or "episode"
		Title     media.Text   `json:"title"`          // of the film, or of the episode
		Season    media.Number `json:"season_number"`  // on episodes
		Episode   media.Number `json:"episode_number"` // on episodes
		ShowTMDB  media.Number `json:"show_tmdb_id"`   // on episodes
		ShowTitle media.Text   `json:"show_title"`     // on episodes
	} `json:"media"`
	WatchedAt media.Text `json:"watched_at"` // such as 2026-11-30T20:15:00.000Z; null when nobody knows the day
	Completed bool       `json:"completed"`
}

// showRow is one show of the collection this person watched episodes of.
type showRow struct {
	TMDB    media.Number `json:"tmdb_id"`
	Title   media.Text   `json:"title"`
	Seasons []struct {
		Number   media.Number `json:"season_number"`
		Episodes media.Number `json:"episode_count"`
	} `json:"seasons_meta"`
}

// ratingRow is one rating this person gave: a film, a show, a season of a show or an episode.
type ratingRow struct {
	Media struct {
		TMDB  media.Number `json:"tmdb_id"`
		Type  media.Text   `json:"type"` // "movie", "series" or "episode"
		Title media.Text   `json:"title"`
	} `json:"media"`
	Season  *media.Number `json:"season_number"` // null or nothing for the show itself, a number for one of its seasons
	Rating  media.Number  `json:"rating"`        // 1 to 10
	RatedAt media.Text    `json:"rated_at"`
}
