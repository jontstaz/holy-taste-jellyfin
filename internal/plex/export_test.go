package plex

import "net/http"

// Transport is how the program goes out, for a test to point somewhere else.
func Transport() *http.Transport { return transport() }

// Through sends every call through t until the function it gives back is called.
func Through(t http.RoundTripper) (back func()) {
	old := client.Transport
	client.Transport = t
	return func() { client.Transport = old }
}
