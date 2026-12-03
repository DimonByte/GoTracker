package web

import (
	"context"
	"errors"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Trailer lookup for hover previews (Settings → Playback & sound).
//
// When a title has no trailer and no local files, GoTracker can look up a video
// for it: "<title> <words for that library>" ("Violet Evergarden: The Movie
// Trailer", "VRChat Gameplay Trailer"). Only official interfaces are used:
//
//   - YouTube: the YouTube Data API (search.list) with an API key an admin
//     adds. YouTube's terms forbid scraping its pages, so without a key
//     GoTracker doesn't search YouTube. The found video plays in YouTube's own
//     embedded player. Found ids are looked up again after 30 days, as
//     YouTube's developer policies ask for stored API data.
//   - Niconico: its public Snapshot Search API, played in Niconico's own
//     embedded player.
//
// The result is kept with the title ("auto_trailer" in its extra data), so a
// title is looked up at most once a month (a miss is retried after a week).

const autoTrailerKey = "auto_trailer"

// defaultTrailerSuffix are the words added to the title when the user hasn't
// chosen any for that library.
func defaultTrailerSuffix(t core.MediaType) string {
	if like := t.Info().Like; like != "" {
		t = like
	}
	switch t {
	case core.Game:
		return "Gameplay Trailer"
	case core.VN:
		return "Gameplay"
	case core.Book, core.Fanfic:
		return "Book Review"
	case core.Manga:
		return "Manga Review"
	case core.Comic:
		return "Comic Review"
	case core.Music:
		return "Official Audio"
	case core.Course:
		return "Lecture"
	case core.Theatre:
		return "Trailer"
	}
	switch string(t) {
	case "podcast":
		return "Podcast"
	case "mod":
		return "Showcase"
	case "boardgame":
		return "How to Play"
	}
	return "Trailer"
}

func trailerSuffix(set core.UserSettings, t core.MediaType) string {
	if v := strings.TrimSpace(set.TrailerSuffix[string(t)]); v != "" {
		if v == "-" { // nothing added
			return ""
		}
		return v
	}
	return defaultTrailerSuffix(t)
}

type trailerRow struct {
	Key, Name, Icon, Value, Default string
}

func trailerRows(set core.UserSettings) []trailerRow {
	var out []trailerRow
	for _, t := range core.AllTypes() {
		out = append(out, trailerRow{string(t.Key), t.Name, t.Icon, set.TrailerSuffix[string(t.Key)], defaultTrailerSuffix(t.Key)})
	}
	return out
}

type foundTrailer struct {
	URL, Title string
}

// autoTrailer returns a stored or freshly found video for m ("" when none).
func (s *Server) autoTrailer(ctx context.Context, set core.UserSettings, m *core.Media) foundTrailer {
	site := set.TrailerSearch
	if site != "youtube" && site != "niconico" {
		return foundTrailer{}
	}
	if site == "youtube" && s.Store.GetSetting("youtube_api_key") == "" {
		return foundTrailer{}
	}
	q := strings.TrimSpace(m.Title + " " + trailerSuffix(set, m.Type))
	// stored: "site|query|url|title|date"
	if parts := strings.SplitN(m.Extra[autoTrailerKey], "|", 5); len(parts) == 5 && parts[0] == site && parts[1] == q {
		if d, err := time.Parse("2006-01-02", parts[4]); err == nil {
			keep := 30 * 24 * time.Hour
			if parts[2] == "" {
				keep = 7 * 24 * time.Hour
			}
			if time.Since(d) < keep {
				return foundTrailer{parts[2], parts[3]}
			}
		}
	}
	if meta.Offline() {
		return foundTrailer{}
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var f foundTrailer
	var err error
	if site == "youtube" {
		f, err = youtubeSearch(ctx, s.Store.GetSetting("youtube_api_key"), q)
	} else {
		f, err = niconicoSearch(ctx, q)
	}
	if err != nil {
		core.Logf("Trailer lookup on %s for %q failed: %v", site, q, err)
		return foundTrailer{}
	}
	core.Logf("Trailer lookup on %s for %q: %s", site, q, map[bool]string{true: "found " + f.Title, false: "nothing found"}[f.URL != ""])
	if m.Extra == nil {
		m.Extra = map[string]string{}
	}
	clean := func(v string) string { return strings.ReplaceAll(v, "|", "/") }
	m.Extra[autoTrailerKey] = strings.Join([]string{site, clean(q), f.URL, clean(f.Title), time.Now().Format("2006-01-02")}, "|")
	_, _ = s.Store.DB.Exec(`UPDATE media SET extra=json_set(CASE WHEN json_valid(extra) THEN extra ELSE '{}' END, '$.auto_trailer', ?) WHERE id=?`, m.Extra[autoTrailerKey], m.ID)
	return f
}

var (
	reYouTubeID = regexp.MustCompile(`^[\w-]{11}$`)
	reNicoID    = regexp.MustCompile(`^(sm|so|nm)\d{1,12}$`)
)

func youtubeSearch(ctx context.Context, key, q string) (foundTrailer, error) {
	var res struct {
		Items []struct {
			ID struct {
				VideoID string `json:"videoId"`
			} `json:"id"`
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	u := "https://www.googleapis.com/youtube/v3/search?part=snippet&type=video&videoEmbeddable=true&maxResults=1&safeSearch=moderate&q=" + meta.Q(q) + "&key=" + meta.Q(key)
	if err := meta.GetJSON(ctx, u, &res, nil); err != nil {
		var he *meta.HTTPError
		if errors.As(err, &he) && he.Status == http.StatusForbidden {
			return foundTrailer{}, errors.New("the YouTube API key was refused or its daily quota is used up")
		}
		return foundTrailer{}, err
	}
	for _, it := range res.Items {
		if reYouTubeID.MatchString(it.ID.VideoID) {
			return foundTrailer{"https://www.youtube-nocookie.com/embed/" + it.ID.VideoID, html.UnescapeString(it.Snippet.Title)}, nil
		}
	}
	return foundTrailer{}, nil
}

func niconicoSearch(ctx context.Context, q string) (foundTrailer, error) {
	var res struct {
		Data []struct {
			ContentID string `json:"contentId"`
			Title     string `json:"title"`
		} `json:"data"`
	}
	u := "https://snapshot.search.nicovideo.jp/api/v2/snapshot/video/contents/search?targets=title,tags&fields=contentId,title&_sort=-viewCounter&_limit=1&_context=GoTracker&q=" + meta.Q(q)
	if err := meta.GetJSON(ctx, u, &res, nil); err != nil {
		return foundTrailer{}, err
	}
	for _, it := range res.Data {
		if reNicoID.MatchString(it.ContentID) {
			return foundTrailer{"https://embed.nicovideo.jp/watch/" + it.ContentID, it.Title}, nil
		}
	}
	return foundTrailer{}, nil
}
