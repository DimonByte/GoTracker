package apis

import (
	"context"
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
	return "", fmt.Errorf("could not resolve Steam profile %q — use your SteamID64 (17 digits) or check the vanity name", input)
}

// SteamPull imports owned games (with playtime) using Steam's official Web API.
// A free key is required (steamcommunity.com/dev/apikey); GoTracker does not scrape
// Steam's website, which the Steam Subscriber Agreement does not allow.
func SteamPull(ctx context.Context, profile, key string, job *core.Job) ([]imports.Item, error) {
	if key == "" {
		return nil, errors.New("add a Steam Web API key (free at steamcommunity.com/dev/apikey) in Data Providers → Global metadata or on the Steam account card")
	}
	sid, err := steamResolve(ctx, profile, key)
	if err != nil {
		return nil, err
	}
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
	if len(r.Response.Games) == 0 {
		return nil, errors.New("no games returned — set Steam profile → Privacy → Game details to Public")
	}
	var out []imports.Item
	for _, g := range r.Response.Games {
		out = append(out, steamItem(g.AppID, g.Name, g.Playtime, g.RTimeLastPlayed))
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
	if last > 0 { // when it was last played: history, not a finish date
		it.Activity = []core.Activity{{Day: time.Unix(last, 0).Format("2006-01-02"), Kind: "import", Amount: 1, Minutes: playtime}}
	}
	it.AddID("steam", id, "https://store.steampowered.com/app/"+id+"/")
	return it
}
