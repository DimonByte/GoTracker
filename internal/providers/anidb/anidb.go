// Package anidb is the AniDB data provider (HTTP API with a registered
// client name): anime ratings, age ratings and details.
//
// Capabilities: metadata (details), registered client.
// Libraries: Anime.
package anidb

import (
	"context"
	"encoding/xml"
	"errors"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ======================= AniDB (registered client name) =======================

// AniDB provider (anime). AniDB's HTTP API needs a client registered at
// anidb.net (Account → Settings → "HTTP client"); its terms allow at most one
// request every 2 seconds and ask clients to cache, so GoTracker waits between
// requests and keeps answers for a day. AniDB has no search API: it is used to
// fetch by id (ids come from the ARM mapping or from links you add).
type AniDB struct{}

func (AniDB) Key() string             { return "anidb" }
func (AniDB) Name() string            { return "AniDB" }
func (AniDB) Types() []core.MediaType { return []core.MediaType{core.Anime} }
func (AniDB) KeySetting() string      { return "anidb_client" }
func (AniDB) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Data Providers → Global metadata.
func (AniDB) ExtraKeys() []string { return []string{"anidb_clientver"} }

// i18n: text
func (AniDB) Notice() string {
	return "Needs your own registered AniDB HTTP client (name + version). Used for ratings, 18+ flags and details by id; it has no search."
}

// Search: AniDB's API has no title search (only a daily title dump), so it
// returns nothing; AniDB data arrives through ids.
func (AniDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	return nil, nil
}

type anidbAnime struct {
	XMLName    xml.Name `xml:"anime"`
	ID         string   `xml:"id,attr"`
	Restricted bool     `xml:"restricted,attr"`
	Type       string   `xml:"type"`
	Episodes   int      `xml:"episodecount"`
	StartDate  string   `xml:"startdate"`
	Titles     []struct {
		Lang string `xml:"lang,attr"`
		Type string `xml:"type,attr"`
		Text string `xml:",chardata"`
	} `xml:"titles>title"`
	Description string `xml:"description"`
	Picture     string `xml:"picture"`
	Ratings     struct {
		Permanent struct {
			Count int     `xml:"count,attr"`
			Value float64 `xml:",chardata"`
		} `xml:"permanent"`
	} `xml:"ratings"`
	Tags []struct {
		Weight int    `xml:"weight,attr"`
		Name   string `xml:"name"`
	} `xml:"tags>tag"`
}

// AniDB descriptions link names like "http://anidb.net/ch123 [Name]".
var anidbLinks = regexp.MustCompile(`https?://anidb\.net/\S+ \[([^\]]+)\]`)

var (
	anidbMu    sync.Mutex
	anidbCache = map[string]struct {
		a   *anidbAnime
		exp time.Time
	}{}
)

func anidbFetch(ctx context.Context, aid string) (*anidbAnime, error) {
	client := meta.Setting(ctx, "anidb_client")
	if client == "" {
		return nil, meta.ErrNeedsKey
	}
	if _, err := strconv.Atoi(aid); err != nil {
		return nil, errors.New("invalid AniDB id")
	}
	anidbMu.Lock()
	if c, ok := anidbCache[aid]; ok && time.Now().Before(c.exp) {
		anidbMu.Unlock()
		return c.a, nil
	}
	anidbMu.Unlock()
	ver := strings.TrimSpace(meta.Setting(ctx, "anidb_clientver"))
	if ver == "" {
		ver = "1"
	}
	u := "http://api.anidb.net:9001/httpapi?request=anime&protover=1&client=" + url.QueryEscape(client) + "&clientver=" + url.QueryEscape(ver) + "&aid=" + aid
	data, err := meta.Do(ctx, "GET", u, nil, nil) // Go asks for gzip and unpacks it, as AniDB requires
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(data[:min(len(data), 200)]), "<error") {
		return nil, errors.New("AniDB: " + strings.TrimSpace(xmlText(data)))
	}
	var a anidbAnime
	if err := xml.Unmarshal(data, &a); err != nil {
		return nil, err
	}
	anidbMu.Lock()
	anidbCache[aid] = struct {
		a   *anidbAnime
		exp time.Time
	}{&a, time.Now().Add(24 * time.Hour)}
	anidbMu.Unlock()
	return &a, nil
}

func xmlText(b []byte) string {
	var e struct {
		Text string `xml:",chardata"`
	}
	_ = xml.Unmarshal(b, &e) // best effort: only used for an error message
	return e.Text
}

func (AniDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	a, err := anidbFetch(ctx, id)
	if err != nil {
		return nil, err
	}
	page := "https://anidb.net/anime/" + id
	md := &core.Media{Type: core.Anime, Description: meta.CleanText(anidbLinks.ReplaceAllString(a.Description, "$1")), TotalUnits: a.Episodes, Format: a.Type}
	for _, ti := range a.Titles {
		switch {
		case ti.Type == "main":
			md.Title = ti.Text
		case ti.Type == "official" && ti.Lang == "en" && len(md.AltTitles) < 8:
			md.AltTitles = append(md.AltTitles, ti.Text)
		case ti.Type == "official" && ti.Lang == "ja" && md.OriginalTitle == "":
			md.OriginalTitle = ti.Text
		}
	}
	if len(a.StartDate) >= 4 {
		md.Year = meta.Atoi(a.StartDate[:4])
	}
	if a.Picture != "" {
		md.CoverURL = "https://cdn.anidb.net/images/main/" + a.Picture
	}
	for _, tg := range a.Tags {
		if tg.Weight >= 400 && len(md.Genres) < 8 {
			md.Genres = append(md.Genres, tg.Name)
		}
	}
	if a.Ratings.Permanent.Value > 0 {
		md.SetRating("AniDB", a.Ratings.Permanent.Value*10, a.Ratings.Permanent.Count, page)
	}
	if a.Restricted {
		md.SetAge("18+", "AniDB", page)
	}
	md.AddID("anidb", id, page)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "AniDB", page)
	}
	return md, nil
}

func init() { meta.Register(&AniDB{}) }
