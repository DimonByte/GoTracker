// Package pcgamingwiki is the PCGamingWiki data provider: PC games, with
// their engine, modes and where they keep save and config files. No key.
// Its text is CC BY-NC-SA 3.0: used non-commercially, each field linking
// back to the page it came from.
//
// Capabilities: metadata (search + details), no key, no sign-in.
// Libraries: Games.
package pcgamingwiki

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

type PCGamingWiki struct{}

func (PCGamingWiki) Key() string             { return "pcgamingwiki" }
func (PCGamingWiki) Name() string            { return "PCGamingWiki" }
func (PCGamingWiki) Types() []core.MediaType { return []core.MediaType{core.Game} }
func (PCGamingWiki) KeySetting() string      { return "" }
func (PCGamingWiki) KeyRequired() bool       { return false }

const api = "https://www.pcgamingwiki.com/w/api.php"

func pageURL(title string) string {
	return "https://www.pcgamingwiki.com/wiki/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
}

func (PCGamingWiki) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Query struct {
			Search []struct {
				Title   string `json:"title"`
				Snippet string `json:"snippet"`
			} `json:"search"`
		} `json:"query"`
	}
	u := api + "?action=query&list=search&srnamespace=0&srlimit=20&format=json&srsearch=" + meta.Q(q)
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, s := range out.Query.Search {
		if strings.HasPrefix(s.Snippet, "#REDIRECT") || strings.Contains(s.Title, "/") {
			continue
		}
		res = append(res, meta.Result{ID: s.Title, Title: s.Title, URL: pageURL(s.Title)})
	}
	return res, nil
}

var (
	reRef      = regexp.MustCompile(`(?s)<ref[^>]*/>|<ref[^>]*>.*?</ref>`)
	reRow      = regexp.MustCompile(`\{\{Infobox game/row/([a-z]+)\|([^|}]+)`)
	reTax      = regexp.MustCompile(`\{\{Infobox game/row/taxonomy/([a-z ]+?)\s*\|\s*([^}]*)\}\}`)
	reField    = regexp.MustCompile(`(?m)^\|([a-z ]+?)\s*=\s*(.*)$`)
	reDate     = regexp.MustCompile(`\{\{Infobox game/row/date\|[^|]+\|([^|}]+)`)
	reSave     = regexp.MustCompile(`\{\{Game data/(saves|config)\|([^|]+)\|(.*)`)
	rePath     = regexp.MustCompile(`\{\{[pP]\|([^}]+)\}\}`)
	reTemplate = regexp.MustCompile(`\{\{[^{}]*\}\}`)
)

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// path turns the wiki's {{p|appdata}}\Game into %APPDATA%\Game
func path(s string) string {
	s = reRef.ReplaceAllString(s, "")
	s = rePath.ReplaceAllStringFunc(s, func(m string) string {
		k := strings.ToLower(rePath.FindStringSubmatch(m)[1])
		switch k {
		case "game":
			return "<game folder>"
		case "appdata":
			return "%APPDATA%"
		case "localappdata":
			return "%LOCALAPPDATA%"
		case "userprofile":
			return "%USERPROFILE%"
		case `userprofile\documents`:
			return `%USERPROFILE%\Documents`
		case "programdata":
			return "%PROGRAMDATA%"
		case "steam":
			return "<Steam folder>"
		case "uid":
			return "<user id>"
		case "hkcu":
			return "HKEY_CURRENT_USER"
		case "hklm":
			return "HKEY_LOCAL_MACHINE"
		case "xdgdatahome":
			return "$XDG_DATA_HOME"
		case "xdgconfighome":
			return "$XDG_CONFIG_HOME"
		case "osxhome":
			return "~"
		case "linuxhome":
			return "~"
		}
		return "<" + k + ">"
	})
	s = reTemplate.ReplaceAllString(s, "")
	return strings.TrimSpace(strings.Trim(s, "|} "))
}

func (PCGamingWiki) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct {
		Parse struct {
			Title    string `json:"title"`
			Wikitext string `json:"wikitext"`
		} `json:"parse"`
		Error *struct {
			Info string `json:"info"`
		} `json:"error"`
	}
	u := api + "?action=parse&prop=wikitext&format=json&formatversion=2&redirects=1&page=" + meta.Q(id)
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, fmt.Errorf("pcgamingwiki: %s", out.Error.Info)
	}
	return parsePage(meta.FirstNonEmpty(out.Parse.Title, id), out.Parse.Wikitext), nil
}

// parsePage reads a game page's wikitext: its infobox and its save and
// config locations.
func parsePage(title, wt string) *core.Media {
	link := pageURL(title)
	box := wt
	if i := strings.Index(wt, "{{Introduction"); i > 0 {
		box = wt[:i]
	}
	md := &core.Media{Type: core.Game, Title: title, Extra: map[string]string{}}
	for _, m := range reRow.FindAllStringSubmatch(box, -1) {
		v := strings.TrimSpace(m[2])
		switch m[1] {
		case "developer":
			md.Creators = append(md.Creators, core.Person{Name: v, Role: "Developer"})
			md.Studios = append(md.Studios, v)
		case "publisher":
			md.Creators = append(md.Creators, core.Person{Name: v, Role: "Publisher"})
		case "engine":
			if md.Extra["engine"] == "" {
				md.Extra["engine"] = v
			}
		}
	}
	if m := reDate.FindStringSubmatch(box); m != nil {
		if d, err := time.Parse("January 2, 2006", strings.TrimSpace(m[1])); err == nil {
			md.Year, md.ReleaseDate = d.Year(), d.Format("2006-01-02")
		}
	}
	for _, m := range reTax.FindAllStringSubmatch(box, -1) {
		vals := split(m[2])
		switch strings.TrimSpace(m[1]) {
		case "genres":
			md.Genres = append(md.Genres, vals...)
		case "modes":
			md.Extra["modes"] = strings.Join(vals, ", ")
		case "series":
			md.Extra["series"] = strings.Join(vals, ", ")
		case "themes", "perspectives", "art styles", "pacing":
			md.Tags = append(md.Tags, vals...)
		}
	}
	for _, m := range reField.FindAllStringSubmatch(box, -1) {
		k, v := strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
		switch k {
		case "cover":
			if v != "" {
				md.CoverURL = "https://www.pcgamingwiki.com/wiki/Special:FilePath/" + url.PathEscape(strings.ReplaceAll(v, " ", "_"))
			}
		case "steam appid":
			if v != "" {
				md.AddID("steam", strings.TrimSpace(strings.Split(v, ",")[0]), "")
			}
		case "official site":
			if strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://") {
				md.Extra["website"] = v
			}
		}
	}
	// where it keeps saves and settings (Windows first)
	var saves, configs []string
	for _, line := range strings.Split(wt, "\n") {
		m := reSave.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		plat := strings.TrimSpace(m[2])
		var paths []string
		// templates and references first, so their own | don't split a path
		for _, p := range strings.Split(path(m[3]), "|") {
			if p = strings.TrimSpace(strings.Trim(p, "} ")); p != "" {
				paths = append(paths, p)
			}
		}
		if len(paths) == 0 {
			continue
		}
		entry := plat + ": " + strings.Join(paths, " ; ")
		if m[1] == "saves" {
			saves = append(saves, entry)
		} else {
			configs = append(configs, entry)
		}
	}
	if len(saves) > 0 {
		md.Extra["save_location"] = strings.Join(saves, "\n")
	}
	if len(configs) > 0 {
		md.Extra["config_location"] = strings.Join(configs, "\n")
	}
	md.AddID("pcgamingwiki", title, link)
	for _, f := range []string{"title", "cover", "year", "genres", "tags", "studios", "staff", "extra"} {
		md.SetSource(f, "PCGamingWiki", link)
	}
	return md
}

func init() { meta.Register(&PCGamingWiki{}) }
