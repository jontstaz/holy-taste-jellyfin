package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"taste/internal/model"
)

// readShows loads the details of shows or movies as HolyArrs sends them, by id. The second map gives the id for a file's name.
func readShows(t *testing.T, dir string) (map[string]model.Show, map[string]string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Fatal("no shows found")
	}
	shows, byFile := map[string]model.Show{}, map[string]string{}
	for _, f := range files {
		var d struct {
			TMDB     string `json:"tmdb_id"`
			Kind     string
			Name     string
			Status   string
			Year     int
			Minutes  int `json:"runtime_minutes"`
			Votes    int
			Genres   []string
			Keywords []string
			Seasons  []struct{ Number int }
			Similar  []struct {
				TMDB string `json:"tmdb_id"`
				Kind string
				Name string
			}
			Collection *struct {
				Parts []struct {
					TMDB string `json:"tmdb_id"`
				}
			}
		}
		readJSON(t, f, &d)
		s := model.Show{TMDB: model.ID(d.Kind, d.TMDB), Kind: d.Kind, Name: d.Name, Year: d.Year, Votes: d.Votes, Genres: d.Genres, Keywords: d.Keywords,
			Minutes: d.Minutes, Soon: d.Status != "" && d.Status != "Released", Unsure: d.Collection == nil && slices.Contains(d.Keywords, "sequel")}
		for _, n := range d.Seasons {
			if n.Number > 0 {
				s.Seasons++
			}
		}
		if d.Collection != nil {
			for _, o := range d.Collection.Parts {
				s.Series = append(s.Series, model.ID(d.Kind, o.TMDB))
			}
		}
		for _, o := range d.Similar {
			if o.Kind == d.Kind {
				id := model.ID(o.Kind, o.TMDB)
				s.Similar = append(s.Similar, id)
				if _, known := shows[id]; !known {
					shows[id] = model.Show{TMDB: id, Kind: o.Kind, Name: o.Name} // bare
				}
			}
		}
		shows[s.TMDB] = s
		byFile[filepath.Base(f)] = s.TMDB
	}
	return shows, byFile
}

func readJSON(t *testing.T, file string, to any) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("a test file can't be read")
	}
	if err := json.Unmarshal(raw, to); err != nil {
		t.Fatal(err)
	}
}

type person struct {
	Name    string
	Answers map[string]model.Answer
}

func people(t *testing.T) []person {
	t.Helper()
	var all []person
	readJSON(t, "../../testdata/people.json", &all)
	return all
}

func groups(t *testing.T) map[string][]string {
	t.Helper()
	var all map[string][]string
	readJSON(t, "../../testdata/groups.json", &all)
	return all
}

func answered(answers map[string]model.Answer) model.Profile {
	p := model.New()
	for id, a := range answers {
		p.Entries[id] = model.Entry{Answer: a, From: "page"}
	}
	return p
}

func byID(shows ...model.Show) map[string]model.Show {
	m := map[string]model.Show{}
	for _, s := range shows {
		m[s.TMDB] = s
	}
	return m
}

func ids(cards []model.Card) []string {
	var out []string
	for _, c := range cards {
		out = append(out, c.TMDB)
	}
	return out
}
