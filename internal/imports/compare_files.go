package imports

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"gotracker/internal/core"
)

// Reading somebody's exported list to compare with (nothing is imported).
// Every file format GoTracker imports works, and so do AniList's own lists,
// which come in two shapes: what its API answers (MediaListCollection, as
// Automail and backup scripts save it) and the account data AniList gives you
// itself (gdpr_data.json), which has only ids and no titles.

// SharedList is a list read from a file.
type SharedList struct {
	Owner string // the name in the file, "" when it has none
	Items []Item
}

// maxCompare is how many titles are read from a file.
const maxCompare = 50000

var reMALOwner = regexp.MustCompile(`<user_name>(?:<!\[CDATA\[)?([^<\]]{1,60})`)

// ParseShared reads a list to compare with.
func ParseShared(files []File) (*SharedList, error) {
	out := &SharedList{}
	var rest []File
	for _, f := range files {
		l, ok, err := parseAniListJSON(f.Data)
		if err != nil {
			return nil, err
		}
		if !ok {
			rest = append(rest, f)
			continue
		}
		out.Items = append(out.Items, l.Items...)
		if out.Owner == "" {
			out.Owner = l.Owner
		}
	}
	if len(out.Items) == 0 {
		format := Detect(rest)
		switch format {
		case "":
			return nil, errors.New("GoTracker doesn't know this kind of file. Try a MyAnimeList export (.xml or .xml.gz), an AniList .json, or a .csv")
		case "yamtrackdb":
			return nil, errors.New("a whole database can hold several people's lists. Export the list as CSV and choose that")
		}
		items, err := Parse(format, rest, "")
		if err != nil {
			return nil, err
		}
		out.Items = items
	}
	for _, f := range rest {
		if m := reMALOwner.FindSubmatch(f.Data[:min(len(f.Data), 4000)]); m != nil && out.Owner == "" {
			out.Owner = strings.TrimSpace(string(m[1]))
		}
	}
	if len(out.Items) == 0 {
		return nil, errors.New("there are no titles in this file")
	}
	if len(out.Items) > maxCompare {
		return nil, fmt.Errorf("this list has more than %d titles", maxCompare)
	}
	return out, nil
}

type aniListEntry struct {
	MediaID  int64           `json:"mediaId"`
	SeriesID int64           `json:"series_id"`
	Type     json.RawMessage `json:"series_type"`
	Status   json.RawMessage `json:"status"`
	Score    float64         `json:"score"`
	Progress int             `json:"progress"`
	Media    *struct {
		ID     int64  `json:"id"`
		MAL    int64  `json:"idMal"`
		Type   string `json:"type"`
		Format string `json:"format"`
		Title  struct {
			Romaji  string `json:"romaji"`
			English string `json:"english"`
			Native  string `json:"native"`
		} `json:"title"`
		SeasonYear int  `json:"seasonYear"`
		Chapters   *int `json:"chapters"`
		StartDate  struct {
			Year int `json:"year"`
		} `json:"startDate"`
	} `json:"media"`
}

type aniListData struct {
	Type string `json:"type"` // ANIME or MANGA, when the whole file is one
	User struct {
		Name    string `json:"name"`
		Options struct {
			ScoreFormat string `json:"scoreFormat"`
		} `json:"mediaListOptions"`
	} `json:"User"`
	Collection *struct {
		Lists []struct {
			Entries []aniListEntry `json:"entries"`
		} `json:"lists"`
	} `json:"MediaListCollection"`
}

// aniListStatus is how gdpr_data.json numbers a status.
var aniListStatus = []core.Status{core.Current, core.Planned, core.Completed, core.Dropped, core.Paused, core.Repeating}

var aniListStatusNames = map[string]core.Status{"CURRENT": core.Current, "PLANNING": core.Planned, "COMPLETED": core.Completed,
	"DROPPED": core.Dropped, "PAUSED": core.Paused, "REPEATING": core.Repeating}

func (e aniListEntry) status() core.Status {
	var n int
	if json.Unmarshal(e.Status, &n) == nil && n >= 0 && n < len(aniListStatus) {
		return aniListStatus[n]
	}
	var s string
	_ = json.Unmarshal(e.Status, &s)
	return aniListStatusNames[strings.ToUpper(s)]
}

// parseAniListJSON reads either shape. ok is false for any other file.
func parseAniListJSON(data []byte) (l *SharedList, ok bool, err error) {
	data = bytes.TrimPrefix(bytes.TrimSpace(data), []byte("\xef\xbb\xbf"))
	if len(data) == 0 || data[0] != '{' {
		return nil, false, nil
	}
	if bytes.Contains(data, []byte(`"MediaListCollection"`)) {
		var x struct {
			aniListData
			Data *aniListData `json:"data"`
		}
		if err := json.Unmarshal(data, &x); err != nil {
			return nil, true, errors.New("this AniList file is damaged or cut off")
		}
		d := x.aniListData
		if x.Data != nil {
			d = *x.Data
		}
		if d.Collection == nil {
			return nil, false, nil
		}
		var es []aniListEntry
		seen := map[int64]bool{} // a title is also in each custom list it was put on
		for _, li := range d.Collection.Lists {
			for _, e := range li.Entries {
				if id := e.id(); id > 0 && !seen[id] {
					seen[id] = true
					es = append(es, e)
				}
			}
		}
		return &SharedList{Owner: d.User.Name, Items: aniListItems(es, d.User.Options.ScoreFormat, d.Type)}, true, nil
	}
	if !bytes.Contains(data, []byte(`"series_id"`)) {
		return nil, false, nil
	}
	var x struct {
		User struct {
			Name string `json:"display_name"`
		} `json:"user"`
		Lists []aniListEntry `json:"lists"`
	}
	if err := json.Unmarshal(data, &x); err != nil {
		return nil, true, errors.New("this AniList file is damaged or cut off")
	}
	return &SharedList{Owner: x.User.Name, Items: aniListItems(x.Lists, "", "")}, true, nil
}

func (e aniListEntry) id() int64 {
	switch {
	case e.MediaID > 0:
		return e.MediaID
	case e.SeriesID > 0:
		return e.SeriesID
	case e.Media != nil:
		return e.Media.ID
	}
	return 0
}

// aniListScale turns a score in the account's own system into 0-100. Without
// its name the highest score in the list tells tens from hundreds.
func aniListScale(format string, es []aniListEntry) func(float64) float64 {
	switch format {
	case "POINT_100":
		return func(v float64) float64 { return v }
	case "POINT_10", "POINT_10_DECIMAL":
		return func(v float64) float64 { return v * 10 }
	case "POINT_5":
		return func(v float64) float64 { return v * 20 }
	case "POINT_3":
		return core.GetRatingSystem("point3").FromUser
	}
	for _, e := range es {
		if e.Score > 10 {
			return func(v float64) float64 { return v }
		}
	}
	return func(v float64) float64 { return v * 10 }
}

func aniListItems(es []aniListEntry, format, kind string) []Item {
	scale := aniListScale(format, es)
	var out []Item
	for _, e := range es {
		id := e.id()
		if id <= 0 {
			continue
		}
		it := Item{Status: e.status(), Progress: e.Progress}
		if e.Score > 0 {
			it.Score = ScorePtr(scale(e.Score))
		}
		it.AddID("anilist", fmt.Sprint(id), "")
		k := strings.ToUpper(kind)
		if m := e.Media; m != nil {
			it.Title, it.OriginalTitle, it.Year = m.Title.English, m.Title.Romaji, max(m.SeasonYear, m.StartDate.Year)
			if it.Title == "" {
				it.Title = m.Title.Romaji
			}
			if m.MAL > 0 {
				it.AddID("mal", fmt.Sprint(m.MAL), "")
			}
			if m.Type != "" {
				k = strings.ToUpper(m.Type)
			}
			switch {
			case k != "":
			case m.Format == "MANGA" || m.Format == "NOVEL" || m.Format == "ONE_SHOT" || m.Chapters != nil:
				k = "MANGA"
			case m.Format != "":
				k = "ANIME"
			}
		}
		var n int // gdpr_data.json: 0 anime, 1 manga
		if len(e.Type) > 0 && json.Unmarshal(e.Type, &n) == nil {
			k = map[int]string{0: "ANIME", 1: "MANGA"}[n]
		}
		switch k {
		case "ANIME":
			it.Type = core.Anime
		case "MANGA":
			it.Type = core.Manga
		} // otherwise unknown: AniList's ids are enough to find it
		out = append(out, it)
	}
	return out
}
