package plex

import (
	"net/http"

	"taste/internal/media"
)

// Transport is how the program goes out, for a test to point somewhere else.
func Transport() *http.Transport { return media.Transport() }

// Through sends every call through t until the function it gives back is called.
func Through(t http.RoundTripper) (back func()) {
	old := media.Client.Transport
	media.Client.Transport = t
	return func() { media.Client.Transport = old }
}
