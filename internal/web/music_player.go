package web

import (
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/imports"
)

// The music player: albums in your Music library that are linked to files on
// this computer, played in the browser with a queue, a waveform you can click
// to seek, and the system's media keys.

type playerTrack struct {
	N      int    `json:"n"` // file index for /media/{entry}/{n}
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	Track  int    `json:"track,omitempty"`
	Disc   int    `json:"disc,omitempty"`
	Src    string `json:"src"`
}

type playerAlbum struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	Year   int    `json:"year,omitempty"`
	Cover  string `json:"cover,omitempty"`
	First  bool   `json:"-"` // the first album of its artist (a heading goes above it)
}

// musicPage lists the playable albums (GET /music).
func (s *Server) musicPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Types: []core.MediaType{core.Music, core.Podcast}, HasLocal: true, Sort: "title", Limit: 5000})
	var albums []playerAlbum
	for _, e := range entries {
		if !s.pathAllowed(u, e.LocalPath) {
			continue
		}
		a := playerAlbum{ID: e.ID, Title: u.Settings.DisplayTitle(e.Media), Year: e.Media.Year, Cover: e.Cover()}
		if len(e.Media.Creators) > 0 {
			a.Artist = e.Media.Creators[0].Name
		}
		if a.Cover != "" {
			a.Cover = cacheImageURL(a.Cover)
		}
		albums = append(albums, a)
	}
	// by artist, then oldest album first ("Artist/Album/song.mp3")
	sort.SliceStable(albums, func(i, j int) bool {
		a, b := strings.ToLower(albums[i].Artist), strings.ToLower(albums[j].Artist)
		if a != b {
			return a != "" && (b == "" || a < b) // "Unknown artist" last
		}
		if albums[i].Year != albums[j].Year {
			return albums[i].Year < albums[j].Year
		}
		return strings.ToLower(albums[i].Title) < strings.ToLower(albums[j].Title)
	})
	artists := 0
	for i := range albums {
		if i == 0 || !strings.EqualFold(albums[i].Artist, albums[i-1].Artist) {
			albums[i].First = true
			artists++
		}
	}
	start := r.URL.Query().Get("album")
	s.render(w, "music", s.page(r, "Music player", "music", map[string]any{"Albums": albums, "Start": start, "Artists": artists}))
}

// musicAlbumJSON lists an album's tracks with their tags (GET /music/album/{id}).
func (s *Server) musicAlbumJSON(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		writeJSON(w, 404, map[string]string{"error": "this album has no files on this computer"})
		return
	}
	files, err := listMediaFiles(e.LocalPath)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	artist := ""
	if len(e.Media.Creators) > 0 {
		artist = e.Media.Creators[0].Name
	}
	var tracks []playerTrack
	for _, f := range files {
		if f.Kind != "audio" {
			continue
		}
		t := playerTrack{N: f.Index, Title: strings.TrimSuffix(f.Name, filepath.Ext(f.Name)), Src: fmt.Sprintf("/media/%d/%d", e.ID, f.Index)}
		if tg, err := imports.ReadAudioTags(f.Path); err == nil && tg != nil {
			if tg.Title != "" {
				t.Title = tg.Title
			}
			t.Artist, t.Track, t.Disc = firstNonEmptyStr(tg.Artist, tg.AlbumArtist), tg.Track, tg.Disc
		}
		if t.Artist == "" {
			t.Artist = artist
		}
		tracks = append(tracks, t)
	}
	// album order: disc, then track number, then file name
	sort.SliceStable(tracks, func(i, j int) bool {
		a, b := tracks[i], tracks[j]
		if a.Disc != b.Disc {
			return a.Disc < b.Disc
		}
		if a.Track != b.Track && a.Track > 0 && b.Track > 0 {
			return a.Track < b.Track
		}
		return false
	})
	cover := e.Cover()
	if cover != "" {
		cover = cacheImageURL(cover)
	}
	writeJSON(w, 200, map[string]any{"id": e.ID, "title": u.Settings.DisplayTitle(e.Media), "artist": artist, "year": e.Media.Year, "cover": cover,
		"backdrop": cacheImageURL(e.Media.Backdrop()), "tracks": tracks})
}
