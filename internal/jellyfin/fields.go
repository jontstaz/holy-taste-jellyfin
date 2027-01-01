package jellyfin

import "taste/internal/media"

// Everything this package believes about Jellyfin's paths and field names is in this file and in call.go. It was checked
// against Jellyfin's API, and a pretend server, tools/devhost/jellyfin.mjs.

const (
	pathInfo       = "/System/Info/Public"                      // answers without a sign-in: who the server is
	pathQuickStart = "/QuickConnect/Initiate"                   // POST, makes a code to type in Jellyfin
	pathQuick      = "/QuickConnect/Connect?secret="            // GET, says whether the code was typed
	pathQuickAuth  = "/Users/AuthenticateWithQuickConnect"      // POST {Secret}, gives a token for the user
	pathItems      = "/Items?Recursive=true&Fields=ProviderIds" // every item of one kind the person may see, a page at a time
)

// public is what a server says about itself before anyone is signed in.
type public struct {
	ID          media.Text `json:"Id"`
	ServerName  media.Text `json:"ServerName"`
	Version     media.Text `json:"Version"`
	ProductName media.Text `json:"ProductName"`
}

// quick is what Quick Connect says about a code.
type quick struct {
	Code          media.Text `json:"Code"`
	Secret        media.Text `json:"Secret"`
	Authenticated bool       `json:"Authenticated"`
}

// auth is a sign-in: the token the server opens with from now on, and the user it is for.
type auth struct {
	AccessToken media.Text `json:"AccessToken"`
	ServerID    media.Text `json:"ServerId"`
	User        *struct {
		ID   media.Text `json:"Id"`
		Name media.Text `json:"Name"`
	} `json:"User"`
}

// listed is one page of items, and how many there are in all.
type listed struct {
	Items            []item       `json:"Items"`
	TotalRecordCount media.Number `json:"TotalRecordCount"`
}

// item is a movie, a series or an episode.
type item struct {
	ID                media.Text            `json:"Id"`
	Name              media.Text            `json:"Name"`
	Type              media.Text            `json:"Type"`
	ProviderIds       map[string]media.Text `json:"ProviderIds"`       // such as {"Tmdb": "1396"}
	UserData          *userData             `json:"UserData"`          // what this person did with it
	SeriesID          media.Text            `json:"SeriesId"`          // on episodes
	SeriesName        media.Text            `json:"SeriesName"`        // on episodes
	ParentIndexNumber media.Number          `json:"ParentIndexNumber"` // the season on episodes; 0 for specials
	IndexNumber       media.Number          `json:"IndexNumber"`       // the number on episodes
	RunTimeTicks      media.Number          `json:"RunTimeTicks"`      // on episodes; a minute is 600 000 000 of them
}

// userData is what Jellyfin says one person did with an item.
type userData struct {
	Played         bool          `json:"Played"`
	LastPlayedDate media.Text    `json:"LastPlayedDate"` // such as 2026-11-30T20:15:00.0000000Z; also there when it was only started
	IsFavorite     bool          `json:"IsFavorite"`     // the heart
	Likes          *bool         `json:"Likes"`          // null when nobody said
	Rating         *media.Number `json:"Rating"`         // the person's own, from 1 to 10; null when there is none
}
