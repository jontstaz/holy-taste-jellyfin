package holyarrs

import (
	"slices"
	"time"

	"taste/internal/model"
)

// told is what is kept with a title's details although they don't say it.
type told struct {
	IMDb   *string  `json:"kept_imdb,omitempty"`   // from a lookup, see Identify. Empty: HolyArrs knows none
	Series []string `json:"kept_series,omitempty"` // from earlier details, when these name no series

	// What lookups said about a movie's series.
	InSeries *bool     `json:"kept_in_series,omitempty"` // whether there is one. Nil: none said so for sure
	Vague    int       `json:"kept_vague,omitempty"`     // on how many days one answered without a word about it
	Asked    time.Time `json:"kept_asked,omitzero"`      // when one answered last
}

// soon says whether a movie isn't out yet. Without a status only one from an earlier year is out for sure.
func soon(a answer) bool {
	if a.Status == "" {
		return a.Year == 0 || a.Year >= a.At.Year()
	}
	return a.Status != "Released"
}

// series lists the films of a movie's series in the order of HolyArrs: by year, those without one last. HolyArrs leaves out
// what someone hid or never wants added. When that is the movie itself, it goes where its year belongs. When HolyArrs can't
// read a series it names none, so an earlier answer still holds. The caller holds mu.
func (c *Client) series(a answer) []string {
	if a.Collection == nil {
		return a.Series
	}
	var out []string
	at := -1 // before the first film that is newer
	for _, i := range a.Collection.Parts {
		c.remember(i)
		id, ok := titleID("movie", i.TMDB) // also of one without a name: it comes before the next
		if !ok || slices.Contains(out, id) {
			continue
		}
		if at < 0 && a.Year > 0 && (i.Year == 0 || i.Year > a.Year) {
			at = len(out)
		}
		out = append(out, id)
	}
	if !slices.Contains(out, a.TMDB) {
		if at < 0 {
			at = len(out)
		}
		out = slices.Insert(out, at, a.TMDB)
	}
	return out
}

// unsure says whether a movie may have films before it that nobody told us about. The keyword "sequel" says there is one. So
// does a lookup that names a series when the details don't: then HolyArrs couldn't read it, or its other films are hidden.
// Without any sure answer the keyword counts until lookups said nothing on three more days.
func unsure(s model.Show, t told) bool {
	sequel := slices.Contains(s.Keywords, "sequel")
	switch {
	case len(s.Series) > 0:
		return sequel && s.Series[0] == s.TMDB
	case t.InSeries != nil:
		return *t.InSeries
	}
	return sequel && t.Vague <= 3
}
