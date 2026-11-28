package imports

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Online fetches a user's list from a service. token is optional per provider.
func Online(ctx context.Context, provider, username, token string, setting func(string) string, job *core.Job) ([]Item, error) {
	switch provider {
	case "anilist":
		return AniListPull(ctx, username, token, job)
	case "malonline", "mal":
		return MALPull(ctx, username, job)
	case "vndb":
		return VNDBPull(ctx, username, token, job)
	case "steam":
		return SteamPull(ctx, username, firstNonEmpty(token, setting("steam_api_key")), job)
	case "psn":
		return PSNPull(ctx, firstNonEmpty(token, username), job)
	case "xbox":
		return XboxPull(ctx, firstNonEmpty(token, username), job)
	case "traktonline", "trakt":
		return TraktPull(ctx, username, setting("trakt_client_id"), job)
	}
	return nil, fmt.Errorf("unknown online source %q", provider)
}

func logf(job *core.Job, f string, a ...any) {
	if job != nil {
		job.Logf(f, a...)
	}
}

// ======================= AniList =======================

const alListQuery = `query($u:String,$t:MediaType){MediaListCollection(userName:$u,type:$t){lists{name isCustomList entries{
status score(format:POINT_100) progress progressVolumes repeat notes private hiddenFromStatusLists customLists
startedAt{year month day} completedAt{year month day} createdAt updatedAt
media{id idMal type format episodes chapters duration isAdult averageScore title{romaji english native} coverImage{extraLarge large} startDate{year month day}}
}}}}`

func alStatus(s string) core.Status {
	switch s {
	case "CURRENT":
		return core.Current
	case "PLANNING":
		return core.Planned
	case "COMPLETED":
		return core.Completed
	case "DROPPED":
		return core.Dropped
	case "PAUSED":
		return core.Paused
	case "REPEATING":
		return core.Repeating
	}
	return core.Planned
}

type alD struct{ Year, Month, Day int }

func (d alD) s() string {
	if d.Year == 0 {
		return ""
	}
	m, dd := d.Month, d.Day
	if m == 0 {
		m = 1
	}
	if dd == 0 {
		dd = 1
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, m, dd)
}

// AniListPull reads a public (or token-authorised) AniList list.
func AniListPull(ctx context.Context, username, token string, job *core.Job) ([]Item, error) {
	if username == "" && token != "" {
		var v struct {
			Viewer struct{ Name string }
		}
		if err := meta.AniListGQL(ctx, `{Viewer{name}}`, nil, token, &v); err != nil {
			return nil, err
		}
		username = v.Viewer.Name
	}
	if username == "" {
		return nil, errors.New("AniList username required")
	}
	var out []Item
	for _, typ := range []string{"ANIME", "MANGA"} {
		var res struct {
			MediaListCollection struct {
				Lists []struct {
					Name         string
					IsCustomList bool `json:"isCustomList"`
					Entries      []struct {
						Status      string
						Score       float64
						Progress    int
						Repeat      int
						Notes       string
						Private     bool
						CustomLists map[string]bool `json:"customLists"`
						StartedAt   alD             `json:"startedAt"`
						CompletedAt alD             `json:"completedAt"`
						CreatedAt   int64           `json:"createdAt"`
						Media       struct {
							ID         int `json:"id"`
							IDMal      int `json:"idMal"`
							Format     string
							Episodes   int
							Chapters   int
							Duration   int
							IsAdult    bool `json:"isAdult"`
							Title      struct{ Romaji, English, Native string }
							CoverImage struct{ ExtraLarge, Large string } `json:"coverImage"`
							StartDate  alD                                `json:"startDate"`
						}
					}
				}
			}
		}
		if err := meta.AniListGQL(ctx, alListQuery, map[string]any{"u": username, "t": typ}, token, &res); err != nil {
			return nil, err
		}
		seen := map[int]bool{}
		for _, l := range res.MediaListCollection.Lists {
			if l.IsCustomList {
				continue
			}
			for _, e := range l.Entries {
				if seen[e.Media.ID] {
					continue
				}
				seen[e.Media.ID] = true
				mt := core.Anime
				kind := "anime"
				if typ == "MANGA" {
					mt, kind = core.Manga, "manga"
				}
				it := Item{Type: mt, Title: firstNonEmpty(e.Media.Title.English, e.Media.Title.Romaji), OriginalTitle: e.Media.Title.Native, Year: e.Media.StartDate.Year,
					Status: alStatus(e.Status), Score: ScorePtr(e.Score), Progress: e.Progress, Repeats: e.Repeat, Notes: e.Notes,
					StartDate: e.StartedAt.s(), EndDate: e.CompletedAt.s(), Total: e.Media.Episodes + e.Media.Chapters, Runtime: e.Media.Duration,
					Cover: firstNonEmpty(e.Media.CoverImage.ExtraLarge, e.Media.CoverImage.Large), IsAdult: e.Media.IsAdult}
				if e.CreatedAt > 0 {
					it.AddedAt = time.Unix(e.CreatedAt, 0).UTC().Format(time.RFC3339)
				}
				for name, in := range e.CustomLists {
					if in {
						it.Lists = append(it.Lists, name)
					}
				}
				it.AddID("anilist", strconv.Itoa(e.Media.ID), fmt.Sprintf("https://anilist.co/%s/%d", kind, e.Media.ID))
				if e.Media.IDMal > 0 {
					it.AddID("mal", strconv.Itoa(e.Media.IDMal), fmt.Sprintf("https://myanimelist.net/%s/%d", kind, e.Media.IDMal))
				}
				out = append(out, it)
			}
		}
		logf(job, "AniList %s: %d entries", strings.ToLower(typ), len(seen))
	}
	return out, nil
}

// AniListPush saves an entry to AniList (needs an access token).
func AniListPush(ctx context.Context, token string, e *core.Entry) error {
	if token == "" {
		return errors.New("no AniList token")
	}
	id, _ := strconv.Atoi(e.Media.ExtID("anilist"))
	if id == 0 {
		return errors.New("not linked to AniList")
	}
	status := map[core.Status]string{core.Current: "CURRENT", core.Planned: "PLANNING", core.Completed: "COMPLETED", core.Dropped: "DROPPED", core.Paused: "PAUSED", core.Repeating: "REPEATING"}[e.Status]
	vars := map[string]any{"id": id, "status": status, "progress": e.Progress, "repeat": e.Repeats, "notes": e.Notes}
	if e.Score != nil {
		vars["score"] = int(*e.Score + 0.5)
	} else {
		vars["score"] = 0
	}
	date := func(s string) map[string]any {
		if len(s) < 10 {
			return map[string]any{"year": nil, "month": nil, "day": nil}
		}
		y, _ := strconv.Atoi(s[:4])
		m, _ := strconv.Atoi(s[5:7])
		d, _ := strconv.Atoi(s[8:10])
		return map[string]any{"year": y, "month": m, "day": d}
	}
	vars["start"], vars["end"] = date(e.StartDate), date(e.EndDate)
	q := `mutation($id:Int,$status:MediaListStatus,$progress:Int,$score:Int,$repeat:Int,$notes:String,$start:FuzzyDateInput,$end:FuzzyDateInput){
SaveMediaListEntry(mediaId:$id,status:$status,progress:$progress,scoreRaw:$score,repeat:$repeat,notes:$notes,startedAt:$start,completedAt:$end){id}}`
	var out any
	return meta.AniListGQL(ctx, q, vars, token, &out)
}

// AniListDelete removes an entry from the AniList list.
func AniListDelete(ctx context.Context, token string, m *core.Media) error {
	id, _ := strconv.Atoi(m.ExtID("anilist"))
	if id == 0 || token == "" {
		return nil
	}
	var found struct {
		MediaList *struct{ ID int } `json:"MediaList"`
	}
	var v struct{ Viewer struct{ ID int } }
	if err := meta.AniListGQL(ctx, `{Viewer{id}}`, nil, token, &v); err != nil {
		return err
	}
	if err := meta.AniListGQL(ctx, `query($m:Int,$u:Int){MediaList(mediaId:$m,userId:$u){id}}`, map[string]any{"m": id, "u": v.Viewer.ID}, token, &found); err != nil || found.MediaList == nil {
		return err
	}
	var out any
	return meta.AniListGQL(ctx, `mutation($id:Int){DeleteMediaListEntry(id:$id){deleted}}`, map[string]any{"id": found.MediaList.ID}, token, &out)
}

// ======================= MyAnimeList (public list JSON) =======================

// MALPull reads a public MyAnimeList list via the list page's JSON endpoint (no key).
func MALPull(ctx context.Context, username string, job *core.Job) ([]Item, error) {
	if username == "" {
		return nil, errors.New("MyAnimeList username required")
	}
	var out []Item
	for _, kind := range []string{"anime", "manga"} {
		n := 0
		for offset := 0; offset < 20000; offset += 300 {
			var rows []map[string]any
			u := fmt.Sprintf("https://myanimelist.net/%slist/%s/load.json?status=7&offset=%d", kind, url.PathEscape(username), offset)
			if err := meta.GetJSON(ctx, u, &rows, nil); err != nil {
				var he *meta.HTTPError
				if errors.As(err, &he) && he.Status == 400 && offset == 0 && kind == "manga" {
					break
				}
				if offset == 0 && kind == "anime" {
					return nil, fmt.Errorf("could not read MAL list (is it public?): %w", err)
				}
				break
			}
			for _, r := range rows {
				out = append(out, malRow(kind, r))
				n++
			}
			if len(rows) < 300 {
				break
			}
		}
		logf(job, "MyAnimeList %s: %d entries", kind, n)
	}
	return out, nil
}

func anyStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "1"
		}
	}
	return ""
}

func anyInt(v any) int { n, _ := strconv.Atoi(strings.SplitN(anyStr(v), ".", 2)[0]); return n }

func malDate(s string) string {
	// MAL uses the user's date format (often MM-DD-YY)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if d := core.NormDate(s); d != "" {
		return d
	}
	if t, err := time.Parse("01-02-06", s); err == nil {
		return t.Format("2006-01-02")
	}
	if t, err := time.Parse("02-01-06", s); err == nil {
		return t.Format("2006-01-02")
	}
	return ""
}

func malRow(kind string, r map[string]any) Item {
	it := Item{Score: ScorePtr(float64(anyInt(r["score"])) * 10), Notes: anyStr(r["tags"]), IsAdult: false}
	statusMap := map[int]core.Status{1: core.Current, 2: core.Completed, 3: core.Paused, 4: core.Dropped, 6: core.Planned}
	it.Status = statusMap[anyInt(r["status"])]
	if it.Status == "" {
		it.Status = core.Planned
	}
	if kind == "anime" {
		it.Type = core.Anime
		it.Title = firstNonEmpty(anyStr(r["anime_title_eng"]), anyStr(r["anime_title"]))
		it.OriginalTitle = anyStr(r["anime_title"])
		it.Progress, it.Total = anyInt(r["num_watched_episodes"]), anyInt(r["anime_num_episodes"])
		id := anyStr(r["anime_id"])
		it.AddID("mal", id, "https://myanimelist.net/anime/"+id)
		it.Cover = anyStr(r["anime_image_path"])
		if anyStr(r["is_rewatching"]) == "1" {
			it.Status = core.Repeating
		}
		it.StartDate, it.EndDate = malDate(anyStr(r["start_date_string"])), malDate(anyStr(r["finish_date_string"]))
	} else {
		it.Type = core.Manga
		it.Title = firstNonEmpty(anyStr(r["manga_english"]), anyStr(r["manga_title"]))
		it.OriginalTitle = anyStr(r["manga_title"])
		it.Progress, it.Total = anyInt(r["num_read_chapters"]), anyInt(r["manga_num_chapters"])
		id := anyStr(r["manga_id"])
		it.AddID("mal", id, "https://myanimelist.net/manga/"+id)
		it.Cover = anyStr(r["manga_image_path"])
		if anyStr(r["is_rereading"]) == "1" {
			it.Status = core.Repeating
		}
		it.StartDate, it.EndDate = malDate(anyStr(r["start_date_string"])), malDate(anyStr(r["finish_date_string"]))
	}
	// image path is a small thumbnail; strip resize part for a larger one
	it.Cover = regexp.MustCompile(`/r/\d+x\d+`).ReplaceAllString(it.Cover, "")
	if i := strings.Index(it.Cover, "?"); i > 0 {
		it.Cover = it.Cover[:i]
	}
	if it.Status == core.Completed && it.Progress == 0 {
		it.Progress = it.Total
	}
	return it
}

// ======================= VNDB =======================

// VNDBPull reads a VNDB user list (public, or private with token).
func VNDBPull(ctx context.Context, username, token string, job *core.Job) ([]Item, error) {
	uid := username
	if !regexp.MustCompile(`^u\d+$`).MatchString(uid) {
		var users map[string]*struct {
			ID string `json:"id"`
		}
		if err := meta.GetJSON(ctx, "https://api.vndb.org/kana/user?q="+url.QueryEscape(username), &users, nil); err != nil {
			return nil, err
		}
		u := users[username]
		if u == nil {
			for _, v := range users {
				u = v
			}
		}
		if u == nil {
			return nil, fmt.Errorf("VNDB user %q not found", username)
		}
		uid = u.ID
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Token " + token
	}
	var out []Item
	for page := 1; page < 100; page++ {
		var res struct {
			More    bool `json:"more"`
			Results []struct {
				ID       string `json:"id"`
				Vote     int    `json:"vote"`
				Started  string `json:"started"`
				Finished string `json:"finished"`
				Notes    string `json:"notes"`
				Added    int64  `json:"added"`
				Labels   []struct {
					ID    int    `json:"id"`
					Label string `json:"label"`
				} `json:"labels"`
				VN struct {
					Title         string `json:"title"`
					Released      string `json:"released"`
					LengthMinutes int    `json:"length_minutes"`
					Image         *struct {
						URL    string  `json:"url"`
						Sexual float64 `json:"sexual"`
					} `json:"image"`
				} `json:"vn"`
			} `json:"results"`
		}
		body := map[string]any{"user": uid, "fields": "id,vote,started,finished,notes,added,labels.id,labels.label,vn.title,vn.released,vn.length_minutes,vn.image.url,vn.image.sexual", "results": 100, "page": page}
		if err := meta.PostJSON(ctx, "https://api.vndb.org/kana/ulist", body, &res, h); err != nil {
			return nil, err
		}
		for _, r := range res.Results {
			it := Item{Type: core.VN, Title: r.VN.Title, Year: core.YearOf(r.VN.Released), Score: ScorePtr(float64(r.Vote)), Notes: r.Notes,
				StartDate: core.NormDate(r.Started), EndDate: core.NormDate(r.Finished), Runtime: r.VN.LengthMinutes}
			if r.VN.Image != nil {
				it.Cover = r.VN.Image.URL
				it.IsAdult = r.VN.Image.Sexual >= 1.5
			}
			if r.Added > 0 {
				it.AddedAt = time.Unix(r.Added, 0).UTC().Format(time.RFC3339)
			}
			for _, l := range r.Labels {
				switch l.ID {
				case 1:
					it.Status = core.Current
				case 2:
					it.Status = core.Completed
				case 3:
					it.Status = core.Paused
				case 4:
					it.Status = core.Dropped
				case 5:
					if it.Status == "" {
						it.Status = core.Planned
					}
				case 6:
					// blacklist: skip label
				default:
					if l.ID > 10 {
						it.Lists = append(it.Lists, l.Label)
					}
				}
			}
			if it.Status == "" {
				if it.Score != nil {
					it.Status = core.Completed
				} else {
					it.Status = core.Planned
				}
			}
			it.AddID("vndb", r.ID, "https://vndb.org/"+r.ID)
			out = append(out, it)
		}
		if !res.More {
			break
		}
	}
	logf(job, "VNDB: %d entries", len(out))
	return out, nil
}

// ======================= Steam =======================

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
func SteamPull(ctx context.Context, profile, key string, job *core.Job) ([]Item, error) {
	sid, err := steamResolve(ctx, profile, key)
	if err != nil {
		return nil, err
	}
	var out []Item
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

func steamItem(appid int, name string, playtime int, last int64) Item {
	id := strconv.Itoa(appid)
	it := Item{Type: core.Game, Title: name, PlaytimeMin: playtime, Owned: true, OwnedFormat: "Steam", Platforms: []string{"PC"},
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

// ======================= PlayStation (NPSSO) =======================

const psnClientID = "09515159-7237-4370-9b40-3806e67c0891"
const psnBasic = "MDk1MTUxNTktNzIzNy00MzcwLTliNDAtMzgwNmU2N2MwODkxOnVjUGprYTV0bnRCMktxc1A="
const psnRedirect = "com.scee.psxandroid.scecompcall://redirect"

func psnToken(ctx context.Context, npsso string) (string, error) {
	npsso = strings.TrimSpace(npsso)
	if strings.HasPrefix(npsso, "{") {
		var v struct {
			NPSSO string `json:"npsso"`
		}
		json.Unmarshal([]byte(npsso), &v)
		npsso = v.NPSSO
	}
	if len(npsso) < 20 {
		return "", errors.New("paste the 64-character npsso value")
	}
	q := url.Values{"access_type": {"offline"}, "client_id": {psnClientID}, "redirect_uri": {psnRedirect}, "response_type": {"code"}, "scope": {"psn:mobile.v2.core psn:clientapp"}}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://ca.account.sony.com/api/authz/v3/oauth/authorize?"+q.Encode(), nil)
	req.Header.Set("Cookie", "npsso="+npsso)
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	lu, _ := url.Parse(loc)
	code := ""
	if lu != nil {
		code = lu.Query().Get("code")
	}
	if code == "" {
		return "", errors.New("PlayStation rejected the NPSSO token (it may have expired — get a fresh one)")
	}
	form := url.Values{"code": {code}, "redirect_uri": {psnRedirect}, "grant_type": {"authorization_code"}, "token_format": {"jwt"}}
	req, _ = http.NewRequestWithContext(ctx, "POST", "https://ca.account.sony.com/api/authz/v3/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+psnBasic)
	resp, err = client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	json.NewDecoder(resp.Body).Decode(&tok)
	if tok.AccessToken == "" {
		return "", fmt.Errorf("PlayStation token exchange failed (HTTP %d)", resp.StatusCode)
	}
	return tok.AccessToken, nil
}

// PSNPull imports played PlayStation games (with playtime) using an NPSSO token.
func PSNPull(ctx context.Context, npsso string, job *core.Job) ([]Item, error) {
	tok, err := psnToken(ctx, npsso)
	if err != nil {
		return nil, err
	}
	h := map[string]string{"Authorization": "Bearer " + tok}
	seen := map[string]bool{}
	var out []Item
	for offset := 0; offset < 5000; offset += 200 {
		var r struct {
			Titles []struct {
				TitleID      string `json:"titleId"`
				Name         string `json:"name"`
				ImageURL     string `json:"imageUrl"`
				Category     string `json:"category"`
				PlayCount    int    `json:"playCount"`
				FirstPlayed  string `json:"firstPlayedDateTime"`
				LastPlayed   string `json:"lastPlayedDateTime"`
				PlayDuration string `json:"playDuration"`
				Concept      struct {
					Name  string `json:"name"`
					Media struct {
						Images []struct {
							URL  string `json:"url"`
							Type string `json:"type"`
						} `json:"images"`
					} `json:"media"`
				} `json:"concept"`
			} `json:"titles"`
			NextOffset     int `json:"nextOffset"`
			TotalItemCount int `json:"totalItemCount"`
		}
		u := fmt.Sprintf("https://m.np.playstation.com/api/gamelist/v2/users/me/titles?categories=ps4_game,ps5_native_game&limit=200&offset=%d", offset)
		if err := meta.GetJSON(ctx, u, &r, h); err != nil {
			return nil, err
		}
		for _, t := range r.Titles {
			name := firstNonEmpty(t.Concept.Name, t.Name)
			if seen[name] {
				continue
			}
			seen[name] = true
			platform := "PS4"
			if strings.Contains(t.Category, "ps5") {
				platform = "PS5"
			}
			it := Item{Type: core.Game, Title: cleanGameName(name), PlaytimeMin: meta.ParseRuntime(t.PlayDuration), Status: core.Current, Owned: true,
				OwnedFormat: "PlayStation", Platforms: []string{platform}, StartDate: core.NormDate(t.FirstPlayed), EndDate: "", Cover: t.ImageURL}
			for _, img := range t.Concept.Media.Images {
				if img.Type == "MASTER" || img.Type == "GAMEHUB_COVER_ART" {
					it.Cover = img.URL
				}
			}
			it.AddID("psn", t.TitleID, "")
			if d := core.NormDate(t.LastPlayed); d != "" {
				it.Activity = []core.Activity{{Day: d, Kind: "import", Amount: 1, Minutes: it.PlaytimeMin}}
			}
			out = append(out, it)
		}
		if r.NextOffset == 0 || len(r.Titles) == 0 {
			break
		}
		offset = r.NextOffset - 200
	}
	logf(job, "PlayStation: %d games", len(out))
	return out, nil
}

var reTM = regexp.MustCompile(`[™®©]`)

func cleanGameName(s string) string { return strings.TrimSpace(reTM.ReplaceAllString(s, "")) }

// ======================= Xbox (OpenXBL) =======================

// XboxPull imports Xbox title history using an OpenXBL API key.
func XboxPull(ctx context.Context, key string, job *core.Job) ([]Item, error) {
	if key == "" {
		return nil, errors.New("OpenXBL API key required (xbl.io)")
	}
	var r struct {
		Titles []struct {
			TitleID      string   `json:"titleId"`
			Name         string   `json:"name"`
			DisplayImage string   `json:"displayImage"`
			Devices      []string `json:"devices"`
			Type         string   `json:"type"`
			Achievement  struct {
				ProgressPercentage float64 `json:"progressPercentage"`
			} `json:"achievement"`
			TitleHistory struct {
				LastTimePlayed string `json:"lastTimePlayed"`
			} `json:"titleHistory"`
		} `json:"titles"`
	}
	if err := meta.GetJSON(ctx, "https://xbl.io/api/v2/achievements", &r, map[string]string{"X-Authorization": key, "Accept": "application/json"}); err != nil {
		return nil, err
	}
	var out []Item
	for _, t := range r.Titles {
		if t.Type != "" && t.Type != "Game" {
			continue
		}
		it := Item{Type: core.Game, Title: cleanGameName(t.Name), Status: core.Current, Owned: true, OwnedFormat: "Xbox", Platforms: t.Devices, Cover: t.DisplayImage}
		if t.Achievement.ProgressPercentage >= 100 {
			it.Status = core.Completed
		}
		if d := core.NormDate(t.TitleHistory.LastTimePlayed); d != "" {
			it.Activity = []core.Activity{{Day: d, Kind: "import", Amount: 1}}
			if it.Status == core.Completed {
				it.EndDate = d
			}
		}
		it.AddID("xbox", t.TitleID, "")
		out = append(out, it)
	}
	logf(job, "Xbox: %d games", len(out))
	return out, nil
}

// ======================= Trakt (client id) =======================

// TraktPull reads a public Trakt profile using a Trakt API client id.
func TraktPull(ctx context.Context, username, clientID string, job *core.Job) ([]Item, error) {
	if clientID == "" {
		return nil, errors.New("add a Trakt API client ID in Settings → Providers (free at trakt.tv/oauth/applications)")
	}
	h := map[string]string{"trakt-api-key": clientID, "trakt-api-version": "2", "Content-Type": "application/json"}
	groups := map[string][]traktRow{}
	paths := map[string]string{
		"watched-movies": "/watched/movies", "watched-shows": "/watched/shows?extended=full",
		"ratings-movies": "/ratings/movies", "ratings-shows": "/ratings/shows",
		"watchlist-movies": "/watchlist/movies", "watchlist-shows": "/watchlist/shows",
	}
	for k, p := range paths {
		var rows []traktRow
		if err := meta.GetJSON(ctx, "https://api.trakt.tv/users/"+url.PathEscape(username)+p, &rows, h); err != nil {
			return nil, fmt.Errorf("trakt %s: %w", k, err)
		}
		groups[k] = rows
		logf(job, "Trakt %s: %d", k, len(rows))
	}
	return ParseTraktRows(groups), nil
}
