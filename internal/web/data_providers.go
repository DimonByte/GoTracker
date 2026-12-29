package web

import (
	"net/http"
	"slices"
	"sort"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// catalogRow is one data provider on the Data Providers overview: what it can
// do and which libraries it serves.
type catalogRow struct {
	Key, Name, Libraries, Access, Status string
	Labels                               []string
	Linked, Off                          bool
	Anchor                               string // where to set it up on the page
	Shared, PerUser                      bool   // set up once for everyone (an admin) / by each account
}

// syncOnly describes the import/sync sources that are not metadata providers.
// i18n: text
var syncOnly = map[string]struct {
	caps meta.Caps
	libs string
}{
	"malonline":      {meta.Caps{Import: true, KeyFree: true}, "Anime, Manga"},
	"shikimori":      {meta.Caps{Import: true, KeyFree: true}, "Anime, Manga"},
	"psn":            {meta.Caps{Import: true, SignIn: true, Scrape: true}, "Games"},
	"xbox":           {meta.Caps{Import: true, APIKey: true}, "Games"},
	"calibre":        {meta.Caps{Import: true, KeyFree: true}, "Books, Comics, Manga"},
	"playnite":       {meta.Caps{Import: true, KeyFree: true}, "Games"},
	"traktonline":    {meta.Caps{Import: true, APIKey: true}, "Movies, TV Shows"},
	"plex":           {meta.Caps{Import: true, SignIn: true}, "Movies, TV Shows"},
	"jellyfin":       {meta.Caps{Import: true, APIKey: true}, "Movies, TV Shows"},
	"emby":           {meta.Caps{Import: true, APIKey: true}, "Movies, TV Shows"},
	"kodi":           {meta.Caps{Import: true, KeyFree: true}, "Movies, TV Shows"},
	"simkl":          {meta.Caps{Import: true, SignIn: true}, "Movies, TV Shows, Anime"},
	"mdblist":        {meta.Caps{Import: true, APIKey: true}, "Movies, TV Shows"},
	"plexwatchlist":  {meta.Caps{Import: true, SignIn: true}, "Movies, TV Shows"},
	"webhook":        {meta.Caps{KeyFree: true}, "Everything (push only)"},
	"jellyfin2":      {meta.Caps{Import: true, APIKey: true}, "Movies, TV Shows"},
	"plex2":          {meta.Caps{Import: true, SignIn: true}, "Movies, TV Shows"},
	"audiobookshelf": {meta.Caps{Import: true, APIKey: true}, "Books"},
	"komga":          {meta.Caps{Import: true, APIKey: true}, "Comics, Manga, Books"},
	"kavita":         {meta.Caps{Import: true, APIKey: true}, "Comics, Manga, Books"},
	"lastfm":         {meta.Caps{Import: true, APIKey: true}, "Music"},
	"listenbrainz":   {meta.Caps{Import: true, KeyFree: true}, "Music"},
}

// sameService maps a sync key to the metadata provider it belongs to.
var sameService = map[string]string{"malonline": "mal", "traktonline": "trakt", "calibre": "calibrelocal", "playnite": "playnitelocal"}

// i18n: text
func accessText(c meta.Caps) string {
	var parts []string
	if c.SignIn {
		parts = append(parts, "sign in")
	}
	if c.APIKey {
		parts = append(parts, "API key")
	}
	if c.KeyFree {
		parts = append(parts, "no key")
	}
	if c.Scrape {
		parts = append(parts, "unofficial")
	}
	return strings.Join(parts, " · ")
}

// dataCatalog lists every metadata and sync provider for the overview.
// i18n: text
func (s *Server) dataCatalog(r *http.Request, u *core.User, accounts map[string]core.SyncAccount) []catalogRow {
	rows := map[string]*catalogRow{}
	var order []string
	for _, p := range s.Reg.All() {
		c := meta.CapsOf(p)
		row := &catalogRow{Key: p.Key(), Name: p.Name(), Libraries: meta.TypeNames(c.Libraries), Labels: c.Labels(), Access: accessText(c), Anchor: "mymeta", Shared: true}
		if x, ok := p.(interface{ PathSetting() string }); ok && x.PathSetting() != "" {
			row.Anchor = "computer" // set up under This computer
		}
		row.Off = !s.Reg.Enabled(r.Context(), p)
		switch {
		case row.Off && p.KeyRequired() && meta.Setting(r.Context(), p.KeySetting()) == "":
			row.Status = "Needs a key"
		case row.Off:
			row.Status = "Off"
		default:
			row.Status = "On"
		}
		rows[p.Key()] = row
		order = append(order, p.Key())
	}
	for _, x := range meta.ExtraSources() {
		if _, ok := syncOnly[x.Key]; ok {
			continue // listed with the accounts below
		}
		row := &catalogRow{Key: x.Key, Name: x.Name, Libraries: meta.TypeNames(x.Types), Labels: []string{"Lookup"}, Anchor: "lookups", Shared: true, Status: "On"}
		if row.Off = !meta.On(r.Context(), x.Key); row.Off {
			row.Status = "Off"
		}
		rows[x.Key] = row
		order = append(order, x.Key)
	}
	for _, sp := range syncProviders {
		key := sp.Key
		if k, ok := sameService[key]; ok {
			key = k
		}
		row := rows[key]
		if row == nil {
			x := syncOnly[sp.Key]
			row = &catalogRow{Key: key, Name: sp.Name, Libraries: x.libs, Labels: x.caps.Labels(), Access: accessText(x.caps), Anchor: "sync", Status: "Not linked", PerUser: true}
			rows[key] = row
			order = append(order, key)
		} else {
			row.PerUser = true // a metadata site that also links your own account
			if !containsStr(row.Labels, "Import") {
				row.Labels = append(row.Labels, "Import")
			}
		}
		if sp.Push && !containsStr(row.Labels, "Two-way sync") {
			row.Labels = append(row.Labels, "Two-way sync")
		}
		if _, ok := accounts[sp.Key]; ok {
			row.Linked, row.Status = true, "Linked"
		}
	}
	out := make([]catalogRow, 0, len(order))
	for _, k := range order {
		out = append(out, *rows[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// syncGroup is a heading on the accounts tab and the accounts under it.
type syncGroup struct {
	Name  string
	Cards []syncCard
}

// syncGroups sorts the accounts by what they are for.
// i18n: text
var syncGroups = []struct {
	name string
	keys []string
}{
	{"Anime and manga", []string{"anilist", "malonline", "kitsu", "shikimori"}},
	{"Films and shows", []string{"traktonline", "simkl", "mdblist", "plexwatchlist"}},
	{"Your own media servers", []string{"plex", "plex2", "jellyfin", "jellyfin2", "emby", "kodi", "audiobookshelf", "komga", "kavita"}},
	{"Games and visual novels", []string{"steam", "psn", "xbox", "vndb"}},
	{"Books and music", []string{"openlibrary", "lastfm", "listenbrainz"}},
}

// groupSync puts the linked accounts first, then the others under what they
// are for. One in no group comes last, so none can go missing.
// i18n: text
func groupSync(cards []syncCard, accounts map[string]core.SyncAccount) []syncGroup {
	linked, other := syncGroup{Name: "Linked"}, syncGroup{Name: "Other"}
	rest := map[string]syncCard{}
	for _, c := range cards {
		if _, ok := accounts[c.Key]; ok {
			linked.Cards = append(linked.Cards, c)
		} else {
			rest[c.Key] = c
		}
	}
	out := []syncGroup{linked}
	for _, g := range syncGroups {
		sg := syncGroup{Name: g.name}
		for _, k := range g.keys {
			if c, ok := rest[k]; ok {
				sg.Cards = append(sg.Cards, c)
				delete(rest, k)
			}
		}
		out = append(out, sg)
	}
	for _, c := range cards {
		if _, ok := rest[c.Key]; ok {
			other.Cards = append(other.Cards, c)
		}
	}
	out = append(out, other)
	return slices.DeleteFunc(out, func(g syncGroup) bool { return len(g.Cards) == 0 })
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// dataPage is Data Providers: every source in one place — what each can do,
// your metadata sources and keys, the server's (admins), linked accounts and
// sync, import, export and the import history.
func (s *Server) dataPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	accounts := map[string]core.SyncAccount{}
	for _, a := range s.Store.SyncAccounts(u.ID) {
		accounts[a.Provider] = a
	}
	hist, _ := s.Store.ListHistory(core.HistoryFilter{UserID: u.ID, Action: "import", Limit: 30})
	syncs, _ := s.Store.ListHistory(core.HistoryFilter{UserID: u.ID, Action: "sync", Limit: 30})
	hist = append(hist, syncs...)
	sort.Slice(hist, func(i, j int) bool { return hist[i].TS > hist[j].TS })
	if len(hist) > 40 {
		hist = hist[:40]
	}
	var jobs []core.JobSnapshot
	for _, j := range s.Jobs.List(u.ID) {
		if strings.HasPrefix(j.Name, "Import") || strings.HasPrefix(j.Name, "Sync") {
			jobs = append(jobs, j)
		}
	}
	// linked accounts first, each with the libraries it fills
	types := map[string]string{}
	for _, f := range imports.Formats {
		types[f.Key] = f.Types
	}
	sp := make([]syncCard, 0, len(syncProviders))
	for _, p := range syncProviders {
		if p.Key == "calibre" || p.Key == "playnite" {
			continue // under This computer
		}
		sp = append(sp, syncCard{p, types[p.Key]})
	}
	catalog := s.dataCatalog(r, u, accounts)
	count := map[string]int{}
	for _, c := range catalog {
		count[c.Status]++
	}
	data := map[string]any{
		"Formats": imports.Formats, "Jobs": jobs, "SyncGroups": groupSync(sp, accounts), "Count": count, "Accounts": accounts,
		"Catalog": catalog, "History": hist, "S": u.Settings,
		"UserProvs": s.userProviders(u), "Lookups": s.lookupRows(r, u),
		"LocalOK":    u.IsAdmin || s.Store.GetSetting("media_servers_users") == "1",
		"MediaRoots": s.mediaRoots(), "MediaFolders": append(s.mediaFolderRows(), s.appFolderRows()...), "MediaExcludes": strings.Join(s.mediaExcludes(), "\n"), "WatchFolders": s.Store.GetSetting("watch_folders") == "1", "ArtToFolders": s.Store.GetSetting("art_to_folders") == "1", "ImagesDir": s.Store.ImagesDir(), "CacheDir": s.cacheDir(), "CalibrePath": s.appFolder("calibre"), "PlaynitePath": s.appFolder("playnite"),
		"PlexSignIn": true,
	}
	if len(hist) > 0 {
		data["LastImport"] = hist[0]
	}
	if u.IsAdmin {
		data["AdminProvs"] = s.adminProviderRows()
		data["AniList"] = map[string]string{"id": s.Store.GetSetting("anilist_client_id"), "secret": s.Store.GetSetting("anilist_client_secret"),
			"name": s.Store.GetSetting("anilist_client_name"), "redirect": s.Store.GetSetting("anilist_redirect_url"), "default": s.anilistRedirect(r)}
		data["SteamKey"] = s.Store.GetSetting("steam_api_key")
		data["LastFMKey"] = s.Store.GetSetting("lastfm_api_key")
		data["SyncKeys"] = map[string]string{}
		for _, k := range []string{"trakt_client_id", "trakt_client_secret", "simkl_client_id", "radarr_url", "radarr_api_key", "sonarr_url", "sonarr_api_key"} {
			data["SyncKeys"].(map[string]string)[k] = s.Store.GetSetting(k)
		}
		data["MediaServersUsers"] = s.Store.GetSetting("media_servers_users") == "1"
		data["YouTubeKey"] = s.Store.GetSetting("youtube_api_key") != ""
	}
	s.render(w, "import", s.page(r, "Data Providers", "import", data))
}

// dataAutoSync saves how often linked accounts sync by themselves.
func (s *Server) dataAutoSync(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.AutoSyncHours = formInt(r, "auto_sync_hours")
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		redirectMsg(w, r, "/data#sync", "", err.Error())
		return
	}
	redirectMsg(w, r, "/data#sync", "Automatic sync saved", "")
}
