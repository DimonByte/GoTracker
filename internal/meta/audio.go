package meta

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// ======================= iTunes / Apple Music (albums, no key) =======================

// ITunes provider for albums.
type ITunes struct{}

func (ITunes) Key() string             { return "itunes" }
func (ITunes) Name() string            { return "Apple Music" }
func (ITunes) Types() []core.MediaType { return []core.MediaType{core.Music} }
func (ITunes) KeySetting() string      { return "" }
func (ITunes) KeyRequired() bool       { return false }

type itItem struct {
	WrapperType     string   `json:"wrapperType"`
	Kind            string   `json:"kind"`
	CollectionID    int      `json:"collectionId"`
	TrackID         int      `json:"trackId"`
	ArtistName      string   `json:"artistName"`
	CollectionName  string   `json:"collectionName"`
	TrackName       string   `json:"trackName"`
	CollectionURL   string   `json:"collectionViewUrl"`
	ArtistURL       string   `json:"artistViewUrl"`
	Artwork100      string   `json:"artworkUrl100"`
	Artwork600      string   `json:"artworkUrl600"`
	ReleaseDate     string   `json:"releaseDate"`
	TrackCount      int      `json:"trackCount"`
	TrackTimeMillis int      `json:"trackTimeMillis"`
	PrimaryGenre    string   `json:"primaryGenreName"`
	Genres          []string `json:"genres"`
	Explicitness    string   `json:"collectionExplicitness"`
	Copyright       string   `json:"copyright"`
	FeedURL         string   `json:"feedUrl"`
	ContentAdvisory string   `json:"contentAdvisoryRating"`
	Country         string   `json:"country"`
}

func bigArt(u string) string {
	return strings.Replace(strings.Replace(u, "100x100bb", "1000x1000bb", 1), "600x600bb", "1000x1000bb", 1)
}

func (ITunes) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct{ Results []itItem }
	u := "https://itunes.apple.com/search?media=music&entity=album&limit=25&country=" + Region(ctx) + "&term=" + Q(q)
	if !adult {
		u += "&explicit=No"
	}
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, it := range out.Results {
		res = append(res, Result{ID: strconv.Itoa(it.CollectionID), Title: it.CollectionName, Creator: it.ArtistName, Year: core.YearOf(it.ReleaseDate),
			Cover: strings.Replace(it.Artwork100, "100x100bb", "600x600bb", 1), Units: it.TrackCount, Format: it.PrimaryGenre, URL: it.CollectionURL,
			IsAdult: false})
	}
	return res, nil
}

func (ITunes) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct{ Results []itItem }
	if err := GetJSON(ctx, "https://itunes.apple.com/lookup?entity=song&limit=200&id="+Q(id), &out, nil); err != nil {
		return nil, err
	}
	var md *core.Media
	totalMs, tracks := 0, 0
	for _, it := range out.Results {
		if it.WrapperType == "collection" {
			md = &core.Media{Type: core.Music, Title: it.CollectionName, ReleaseDate: core.NormDate(it.ReleaseDate), CoverURL: bigArt(it.Artwork100),
				TotalUnits: it.TrackCount, Format: "Album", Extra: map[string]string{}}
			md.Extra["cover_fallback"] = strings.Replace(it.Artwork100, "100x100bb", "600x600bb", 1)
			if it.PrimaryGenre != "" {
				md.Genres = []string{it.PrimaryGenre}
			}
			md.Creators = []core.Person{{Name: it.ArtistName, Role: "Artist", URL: it.ArtistURL}}
			if it.Copyright != "" {
				md.Extra["copyright"] = it.Copyright
			}
			md.AddID("itunes", strconv.Itoa(it.CollectionID), it.CollectionURL)
			if it.Explicitness == "explicit" {
				md.SetAge("Explicit", "Apple Music", it.CollectionURL)
			}
			for _, f := range []string{"title", "cover", "genres", "year", "total"} {
				md.SetSource(f, "Apple Music", it.CollectionURL)
			}
		} else if it.Kind == "song" {
			tracks++
			totalMs += it.TrackTimeMillis
			if md != nil && len(md.Staff) < 40 {
				md.Staff = append(md.Staff, core.Person{Name: it.TrackName, Role: fmtMs(it.TrackTimeMillis)})
			}
		}
	}
	if md == nil {
		return nil, fmt.Errorf("album %s not found", id)
	}
	if tracks > 0 {
		md.Runtime = (totalMs/tracks + 30000) / 60000 // minutes per track
		if md.Runtime == 0 {
			md.Runtime = 1
		}
		md.Extra["length"] = core.FormatMinutes((totalMs + 30000) / 60000)
		md.Extra["staff_label"] = "Tracks"
	}
	return md, nil
}

func fmtMs(ms int) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ======================= MusicBrainz + Cover Art Archive (no key) =======================

// MusicBrainz provider.
type MusicBrainz struct{}

func (MusicBrainz) Key() string             { return "musicbrainz" }
func (MusicBrainz) Name() string            { return "MusicBrainz" }
func (MusicBrainz) Types() []core.MediaType { return []core.MediaType{core.Music} }
func (MusicBrainz) KeySetting() string      { return "" }
func (MusicBrainz) KeyRequired() bool       { return false }

type mbArtistCredit []struct {
	Name   string `json:"name"`
	Artist struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"artist"`
}

func (a mbArtistCredit) String() string {
	var n []string
	for _, x := range a {
		n = append(n, x.Name)
	}
	return strings.Join(n, ", ")
}

func (MusicBrainz) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		ReleaseGroups []struct {
			ID               string         `json:"id"`
			Title            string         `json:"title"`
			PrimaryType      string         `json:"primary-type"`
			FirstReleaseDate string         `json:"first-release-date"`
			ArtistCredit     mbArtistCredit `json:"artist-credit"`
		} `json:"release-groups"`
	}
	if err := GetJSON(ctx, "https://musicbrainz.org/ws/2/release-group/?fmt=json&limit=20&query="+Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, rg := range out.ReleaseGroups {
		res = append(res, Result{ID: rg.ID, Title: rg.Title, Creator: rg.ArtistCredit.String(), Year: core.YearOf(rg.FirstReleaseDate), Format: rg.PrimaryType,
			Cover: "https://coverartarchive.org/release-group/" + rg.ID + "/front-250", URL: "https://musicbrainz.org/release-group/" + rg.ID})
	}
	return res, nil
}

func (MusicBrainz) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var rg struct {
		ID               string         `json:"id"`
		Title            string         `json:"title"`
		PrimaryType      string         `json:"primary-type"`
		FirstReleaseDate string         `json:"first-release-date"`
		ArtistCredit     mbArtistCredit `json:"artist-credit"`
		Genres           []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"genres"`
		Rating struct {
			Value      float64 `json:"value"`
			VotesCount int     `json:"votes-count"`
		} `json:"rating"`
		Releases []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"releases"`
	}
	if err := GetJSON(ctx, "https://musicbrainz.org/ws/2/release-group/"+Q(id)+"?fmt=json&inc=artist-credits+genres+ratings+releases", &rg, nil); err != nil {
		return nil, err
	}
	page := "https://musicbrainz.org/release-group/" + rg.ID
	md := &core.Media{Type: core.Music, Title: rg.Title, ReleaseDate: core.NormDate(rg.FirstReleaseDate), Format: rg.PrimaryType,
		CoverURL: "https://coverartarchive.org/release-group/" + rg.ID + "/front-1200", Extra: map[string]string{"cover_fallback": "https://coverartarchive.org/release-group/" + rg.ID + "/front-500"}}
	for _, a := range rg.ArtistCredit {
		md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: "Artist", URL: "https://musicbrainz.org/artist/" + a.Artist.ID})
	}
	for _, g := range rg.Genres {
		if len(md.Genres) < 8 {
			md.Genres = append(md.Genres, strings.Title(g.Name))
		}
	}
	// tracklist from first official release
	for _, r := range rg.Releases {
		if r.Status != "" && r.Status != "Official" {
			continue
		}
		var rel struct {
			Media []struct {
				Tracks []struct {
					Title  string `json:"title"`
					Length int    `json:"length"`
				} `json:"tracks"`
			} `json:"media"`
			LabelInfo []struct {
				Label struct {
					Name string `json:"name"`
				} `json:"label"`
			} `json:"label-info"`
		}
		if GetJSON(ctx, "https://musicbrainz.org/ws/2/release/"+Q(r.ID)+"?fmt=json&inc=recordings+labels", &rel, nil) == nil {
			total := 0
			for _, m := range rel.Media {
				for _, tr := range m.Tracks {
					md.TotalUnits++
					total += tr.Length
					if len(md.Staff) < 40 {
						md.Staff = append(md.Staff, core.Person{Name: tr.Title, Role: fmtMs(tr.Length)})
					}
				}
			}
			if md.TotalUnits > 0 && total > 0 {
				md.Runtime = max(1, (total/md.TotalUnits+30000)/60000)
				md.Extra["length"] = core.FormatMinutes((total + 30000) / 60000)
				md.Extra["staff_label"] = "Tracks"
			}
			for _, l := range rel.LabelInfo {
				if l.Label.Name != "" && len(md.Studios) < 2 {
					md.Studios = append(md.Studios, l.Label.Name)
				}
			}
		}
		break
	}
	md.AddID("musicbrainz", rg.ID, page)
	for _, f := range []string{"title", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "MusicBrainz", page)
	}
	md.SetSource("cover", "Cover Art Archive", "https://coverartarchive.org/release-group/"+rg.ID)
	md.SetRating("MusicBrainz", rg.Rating.Value*20, rg.Rating.VotesCount, page)
	return md, nil
}

// ======================= Podcasts (iTunes directory + RSS, no key) =======================

// Podcasts provider.
type Podcasts struct{}

func (Podcasts) Key() string             { return "podcasts" }
func (Podcasts) Name() string            { return "Apple Podcasts" }
func (Podcasts) Types() []core.MediaType { return []core.MediaType{core.Podcast} }
func (Podcasts) KeySetting() string      { return "" }
func (Podcasts) KeyRequired() bool       { return false }

func (Podcasts) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct{ Results []itItem }
	u := "https://itunes.apple.com/search?media=podcast&entity=podcast&limit=25&country=" + Region(ctx) + "&term=" + Q(q)
	if !adult {
		u += "&explicit=No"
	}
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, it := range out.Results {
		res = append(res, Result{ID: strconv.Itoa(it.CollectionID), Title: it.CollectionName, Creator: it.ArtistName, Year: core.YearOf(it.ReleaseDate),
			Cover: firstNonEmpty(it.Artwork600, it.Artwork100), Units: it.TrackCount, Format: it.PrimaryGenre, URL: it.CollectionURL,
			IsAdult: it.Explicitness == "explicit" && false})
	}
	return res, nil
}

type rssFeed struct {
	Channel struct {
		Title       string `xml:"title"`
		Description string `xml:"description"`
		Summary     string `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd summary"`
		Author      string `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd author"`
		Link        string `xml:"link"`
		Language    string `xml:"language"`
		Explicit    string `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd explicit"`
		Image       struct {
			Href string `xml:"href,attr"`
		} `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd image"`
		Items []struct {
			Title    string `xml:"title"`
			PubDate  string `xml:"pubDate"`
			Duration string `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd duration"`
		} `xml:"item"`
	} `xml:"channel"`
}

func (Podcasts) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct{ Results []itItem }
	if err := GetJSON(ctx, "https://itunes.apple.com/lookup?entity=podcast&id="+Q(id), &out, nil); err != nil {
		return nil, err
	}
	if len(out.Results) == 0 {
		return nil, fmt.Errorf("podcast %s not found", id)
	}
	it := out.Results[0]
	md := &core.Media{Type: core.Podcast, Title: it.CollectionName, CoverURL: bigArt(firstNonEmpty(it.Artwork600, it.Artwork100)), TotalUnits: it.TrackCount,
		Genres: filterOut(it.Genres, "Podcasts"), Extra: map[string]string{"cover_fallback": it.Artwork600}}
	md.Creators = []core.Person{{Name: it.ArtistName, Role: "Host / Publisher", URL: it.ArtistURL}}
	md.AddID("podcast", strconv.Itoa(it.CollectionID), it.CollectionURL)
	for _, f := range []string{"title", "cover", "genres", "total"} {
		md.SetSource(f, "Apple Podcasts", it.CollectionURL)
	}
	md.IsAdult = it.ContentAdvisory == "Explicit" && false
	if it.FeedURL != "" {
		md.Extra["feed"] = it.FeedURL
		if data, err := Do(ctx, "GET", it.FeedURL, nil, map[string]string{"Accept": "application/rss+xml, application/xml, text/xml"}); err == nil {
			var f rssFeed
			dec := xml.NewDecoder(bytes.NewReader(data))
			dec.Strict = false
			dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
			if dec.Decode(&f) == nil {
				md.Description = firstNonEmpty(f.Channel.Summary, f.Channel.Description)
				md.Language = f.Channel.Language
				if f.Channel.Link != "" {
					md.Extra["homepage"] = f.Channel.Link
				}
				if len(f.Channel.Items) > 0 {
					md.TotalUnits = len(f.Channel.Items)
					total, n := 0, 0
					for _, item := range f.Channel.Items {
						if d := podDuration(item.Duration); d > 0 {
							total += d
							n++
						}
					}
					if n > 0 {
						md.Runtime = total / n
					}
					last := f.Channel.Items[len(f.Channel.Items)-1]
					md.ReleaseDate = core.NormDate(last.PubDate)
					if first := f.Channel.Items[0]; first.PubDate != "" {
						md.Extra["latest_episode"] = core.NormDate(first.PubDate) + " — " + first.Title
					}
				}
				md.SetSource("description", "RSS feed", it.FeedURL)
				md.SetSource("runtime", "RSS feed", it.FeedURL)
			}
		}
	}
	if md.ReleaseDate == "" {
		md.ReleaseDate = core.NormDate(it.ReleaseDate)
	}
	return md, nil
}

// podDuration parses itunes:duration ("3600", "1:02:03", "45:10") into minutes.
func podDuration(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if !strings.Contains(s, ":") {
		sec, _ := strconv.Atoi(s)
		return (sec + 30) / 60
	}
	return ParseRuntime(s)
}

func filterOut(in []string, drop string) []string {
	var out []string
	for _, s := range in {
		if s != drop {
			out = append(out, s)
		}
	}
	return out
}
