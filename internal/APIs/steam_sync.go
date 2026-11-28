package apis

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// Steam

var reSteamID = regexp.MustCompile(`\d{17}`)

func steamResolve(ctx context.Context, input, key string) (string, error) {
	input = strings.TrimSpace(strings.TrimSuffix(input, "/"))
	if m := reSteamID.FindString(input); m != "" {
		return m, nil
	}
	if i := strings.LastIndex(input, "/id/"); i >= 0 {
		input = input[i+4:]
	}
	input = strings.Trim(input, "/")
	if key != "" {
		var r struct {
			Response struct {
				SteamID string `json:"steamid"`
				Success int    `json:"success"`
			} `json:"response"`
		}
		if err := meta.GetJSON(ctx, "https://api.steampowered.com/ISteamUser/ResolveVanityURL/v1/?key="+url.QueryEscape(key)+"&vanityurl="+url.QueryEscape(input), &r, nil); err == nil && r.Response.Success == 1 {
			return r.Response.SteamID, nil
		}
	}
	data, err := meta.Do(ctx, "GET", "https://steamcommunity.com/id/"+url.PathEscape(input)+"/?xml=1", nil, map[string]string{"Accept": "text/xml"})
	if err != nil {
		return "", err
	}
	var p struct {
		SteamID64 string `xml:"steamID64"`
	}
	xml.Unmarshal(data, &p)
	if p.SteamID64 == "" {
		return "", fmt.Errorf("could not resolve Steam profile %q", input)
	}
	return p.SteamID64, nil
}

// SteamPull imports owned games. Uses the Web API when a key is configured,
// otherwise the public community games page.
func SteamPull(ctx context.Context, profile, key string, job *core.Job) ([]imports.Item, error) {
	sid, err := steamResolve(ctx, profile, key)
	if err != nil {
		return nil, err
	}
	var out []imports.Item
	if key != "" {
		var r struct {
			Response struct {
				Games []struct {
					AppID           int    `json:"appid"`
					Name            string `json:"name"`
					Playtime        int    `json:"playtime_forever"`
					RTimeLastPlayed int64  `json:"rtime_last_played"`
				} `json:"games"`
			} `json:"response"`
		}
		u := "https://api.steampowered.com/IPlayerService/GetOwnedGames/v1/?include_appinfo=1&include_played_free_games=1&key=" + url.QueryEscape(key) + "&steamid=" + sid
		if err := meta.GetJSON(ctx, u, &r, nil); err != nil {
			return nil, err
		}
		for _, g := range r.Response.Games {
			out = append(out, steamItem(g.AppID, g.Name, g.Playtime, g.RTimeLastPlayed))
		}
	} else {
		data, err := meta.Do(ctx, "GET", "https://steamcommunity.com/profiles/"+sid+"/games/?tab=all", nil, map[string]string{"Accept": "text/html"})
		if err != nil {
			return nil, err
		}
		// The page embeds the game list as JSON in a data attribute (rgGames / data-profile-gameslist).
		s := string(data)
		var games []struct {
			AppID    int    `json:"appid"`
			Name     string `json:"name"`
			Playtime int    `json:"playtime_forever"`
			Last     int64  `json:"rtime_last_played"`
		}
		if m := regexp.MustCompile(`data-profile-gameslist="([^"]+)"`).FindStringSubmatch(s); m != nil {
			raw := htmlUnescape(m[1])
			var wrap struct {
				RgGames []struct {
					AppID    int    `json:"appid"`
					Name     string `json:"name"`
					Playtime int    `json:"playtime_forever"`
					Last     int64  `json:"rtime_last_played"`
				} `json:"rgGames"`
			}
			if json.Unmarshal([]byte(raw), &wrap) == nil {
				for _, g := range wrap.RgGames {
					games = append(games, struct {
						AppID    int    `json:"appid"`
						Name     string `json:"name"`
						Playtime int    `json:"playtime_forever"`
						Last     int64  `json:"rtime_last_played"`
					}(g))
				}
			}
		} else if m := regexp.MustCompile(`(?s)var rgGames = (\[.*?\]);`).FindStringSubmatch(s); m != nil {
			json.Unmarshal([]byte(m[1]), &games)
		}
		if len(games) == 0 {
			return nil, errors.New("no games found — make your Steam profile and game details public, or add a Steam Web API key in Settings → Providers")
		}
		for _, g := range games {
			out = append(out, steamItem(g.AppID, g.Name, g.Playtime, g.Last))
		}
	}
	logf(job, "Steam: %d games", len(out))
	return out, nil
}

func htmlUnescape(s string) string {
	return strings.NewReplacer("&quot;", `"`, "&amp;", "&", "&lt;", "<", "&gt;", ">", "&#39;", "'").Replace(s)
}

func steamItem(appid int, name string, playtime int, last int64) imports.Item {
	id := strconv.Itoa(appid)
	it := imports.Item{Type: core.Game, Title: name, PlaytimeMin: playtime, Owned: true, OwnedFormat: "Steam", Platforms: []string{"PC"},
		Cover: "https://cdn.cloudflare.steamstatic.com/steam/apps/" + id + "/library_600x900.jpg"}
	if playtime > 0 {
		it.Status = core.Current
	} else {
		it.Status = core.Planned
	}
	if last > 0 {
		it.EndDate = time.Unix(last, 0).Format("2006-01-02")
		if it.Status == core.Current {
			it.StartDate = ""
		}
	}
	it.AddID("steam", id, "https://store.steampowered.com/app/"+id+"/")
	return it
}
