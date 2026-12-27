package apis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// PlayStation (NPSSO)

const psnClientID = "09515159-7237-4370-9b40-3806e67c0891"
const psnBasic = "MDk1MTUxNTktNzIzNy00MzcwLTliNDAtMzgwNmU2N2MwODkxOnVjUGprYTV0bnRCMktxc1A="
const psnRedirect = "com.scee.psxandroid.scecompcall://redirect"

func psnToken(ctx context.Context, npsso string) (string, error) {
	npsso = strings.TrimSpace(npsso)
	if strings.HasPrefix(npsso, "{") {
		var v struct {
			NPSSO string `json:"npsso"`
		}
		_ = json.Unmarshal([]byte(npsso), &v)
		npsso = v.NPSSO
	}
	if len(npsso) < 20 {
		return "", errors.New("paste the 64-character npsso value")
	}
	q := url.Values{"access_type": {"offline"}, "client_id": {psnClientID}, "redirect_uri": {psnRedirect}, "response_type": {"code"}, "scope": {"psn:mobile.v2.core psn:clientapp"}}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://ca.account.sony.com/api/authz/v3/oauth/authorize?"+q.Encode(), nil)
	req.Header.Set("Cookie", "npsso="+npsso)
	client := &http.Client{Timeout: 20 * time.Second, Transport: meta.HTTP.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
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
	_ = json.NewDecoder(resp.Body).Decode(&tok)
	if tok.AccessToken == "" {
		return "", fmt.Errorf("PlayStation token exchange failed (HTTP %d)", resp.StatusCode)
	}
	return tok.AccessToken, nil
}

// PSNPull imports played PlayStation games (with playtime) using an NPSSO token.
func PSNPull(ctx context.Context, npsso string, job *core.Job) ([]imports.Item, error) {
	tok, err := psnToken(ctx, npsso)
	if err != nil {
		return nil, err
	}
	h := map[string]string{"Authorization": "Bearer " + tok}
	seen := map[string]int{} // name → its place in out
	var out []imports.Item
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
			if at, ok := seen[name]; ok { // the PS4 and PS5 versions are one title: add the time up
				mins := meta.ParseRuntime(t.PlayDuration)
				out[at].PlaytimeMin += mins
				for i := range out[at].Activity {
					out[at].Activity[i].Minutes += mins
				}
				continue
			}
			seen[name] = len(out)
			platform := "PS4"
			if strings.Contains(t.Category, "ps5") {
				platform = "PS5"
			}
			it := imports.Item{Type: core.Game, Title: cleanGameName(name), PlaytimeMin: meta.ParseRuntime(t.PlayDuration), Status: core.Current, Owned: true,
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
