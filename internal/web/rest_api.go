package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

func apiErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) apiMe(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	writeJSON(w, 200, map[string]any{"id": u.ID, "username": u.Username, "is_admin": u.IsAdmin, "rating_system": u.Settings.RatingSystem,
		"counts": s.Store.TypeCounts(u.ID)})
}

func (s *Server) apiEntries(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	f := core.EntryFilter{UserID: u.ID, Type: core.MediaType(q.Get("type")), Status: core.Status(q.Get("status")), Query: q.Get("q"),
		Sort: q.Get("sort"), Desc: q.Get("dir") != "asc", Limit: limit, Offset: offset, Owned: q.Get("owned") == "1", Favorite: q.Get("favorite") == "1"}
	entries, total, err := s.Store.ListEntries(f)
	if err != nil {
		apiErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"total": total, "limit": limit, "offset": offset, "entries": entries})
}

func (s *Server) apiEntry(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	e, err := s.Store.GetEntry(u.ID, pathID(r, "id"))
	if err != nil {
		apiErr(w, 404, "not found")
		return
	}
	writeJSON(w, 200, e)
}

type apiEntryInput struct {
	Type        core.MediaType    `json:"type"`
	Provider    string            `json:"provider"`
	ProviderID  string            `json:"provider_id"`
	IDs         map[string]string `json:"ids"`
	Title       string            `json:"title"`
	Year        int               `json:"year"`
	Description string            `json:"description"`
	CoverURL    string            `json:"cover_url"`
	Runtime     int               `json:"runtime"`
	TotalUnits  int               `json:"total_units"`
	Creators    []string          `json:"creators"`
	Genres      []string          `json:"genres"`

	Status        *core.Status `json:"status"`
	Score         *float64     `json:"score"`      // 0-100
	ScoreUser     *float64     `json:"score_user"` // in the user's rating system
	Progress      *int         `json:"progress"`
	ProgressDelta *int         `json:"progress_delta"`
	Repeats       *int         `json:"repeats"`
	Owned         *bool        `json:"owned"`
	OwnedFormat   *string      `json:"owned_format"`
	Favorite      *bool        `json:"favorite"`
	StartDate     *string      `json:"start_date"`
	EndDate       *string      `json:"end_date"`
	Playtime      *int         `json:"playtime_minutes"`
	Notes         *string      `json:"notes"`
	Tags          []string     `json:"tags"`
}

func (in *apiEntryInput) apply(e *core.Entry, rs core.RatingSystem) error {
	if in.Status != nil {
		if !validStatus(*in.Status) {
			return fmt.Errorf("invalid status %q (use planned, current, completed, paused, dropped, repeating)", *in.Status)
		}
		e.Status = *in.Status
	}
	if in.Score != nil {
		if *in.Score <= 0 {
			e.Score = nil
		} else {
			v := min(*in.Score, 100)
			e.Score = &v
		}
	}
	if in.ScoreUser != nil {
		if *in.ScoreUser <= 0 {
			e.Score = nil
		} else {
			v := rs.FromUser(*in.ScoreUser)
			e.Score = &v
		}
	}
	if in.Progress != nil {
		e.Progress = *in.Progress
	}
	if in.ProgressDelta != nil {
		e.Progress += *in.ProgressDelta
	}
	if in.Repeats != nil {
		e.Repeats = *in.Repeats
	}
	if in.Owned != nil {
		e.Owned = *in.Owned
	}
	if in.OwnedFormat != nil {
		e.OwnedFormat = *in.OwnedFormat
	}
	if in.Favorite != nil {
		e.Favorite = *in.Favorite
	}
	if in.StartDate != nil {
		e.StartDate = core.NormDate(*in.StartDate)
	}
	if in.EndDate != nil {
		e.EndDate = core.NormDate(*in.EndDate)
	}
	if in.Playtime != nil {
		e.PlaytimeMin = *in.Playtime
	}
	if in.Notes != nil {
		e.Notes = *in.Notes
	}
	if in.Tags != nil {
		e.Tags = in.Tags
	}
	return nil
}

func (s *Server) apiCreate(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in apiEntryInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apiErr(w, 400, "invalid JSON: "+err.Error())
		return
	}
	if !in.Type.Valid() {
		apiErr(w, 400, "type is required (movie, tv, anime, book, comic, manga, game, vn, mod, boardgame, music, podcast)")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var e *core.Entry
	var err error
	switch {
	case in.Provider != "" && in.ProviderID != "":
		e, err = s.AddFromProvider(ctx, u, in.Provider, in.ProviderID, in.Type, "")
	case len(in.IDs) > 0:
		e, err = s.addByIDs(ctx, u, in.Type, in.IDs, in.Title)
	case in.Title != "":
		m := &core.Media{Type: in.Type, Title: in.Title, Year: in.Year, Description: in.Description, CoverURL: in.CoverURL, Runtime: in.Runtime,
			TotalUnits: in.TotalUnits, Genres: in.Genres, Manual: true}
		for _, c := range in.Creators {
			m.Creators = append(m.Creators, core.Person{Name: c})
		}
		m.SetSource("title", "API", "")
		meta.CacheImages(ctx, m, s.Store.ImagesDir())
		if err = s.Store.SaveMedia(m); err == nil {
			e = &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, Media: m}
			err = s.Store.UpdateEntry(e)
		}
	default:
		apiErr(w, 400, "give provider+provider_id, ids, or title")
		return
	}
	if err != nil {
		apiErr(w, 400, err.Error())
		return
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	if err := in.apply(e, rs); err != nil {
		apiErr(w, 400, err.Error())
		return
	}
	e.Source = "api"
	if err := s.Store.UpdateEntry(e); err != nil {
		apiErr(w, 500, err.Error())
		return
	}
	s.afterUpdate(u, e)
	e, _ = s.Store.GetEntry(u.ID, e.ID)
	writeJSON(w, 201, e)
}

// addByIDs finds or creates media for external ids (e.g. {"imdb":"tt0111161"}).
func (s *Server) addByIDs(ctx context.Context, u *core.User, t core.MediaType, ids map[string]string, title string) (*core.Entry, error) {
	probe := &core.Media{Type: t, Title: title}
	for k, v := range ids {
		probe.AddID(k, v, "")
	}
	m, err := s.Store.FindMediaAny(probe)
	if err != nil {
		m, err = s.Reg.FetchByIDs(ctx, probe)
		if err != nil {
			if title == "" {
				return nil, fmt.Errorf("could not resolve ids: %w", err)
			}
			res := s.Reg.BestMatch(ctx, title, 0, t, u.Settings.ShowAdult)
			if len(res) == 0 {
				return nil, errors.New("no match found")
			}
			m, err = s.Reg.Fetch(ctx, res[0].Provider, res[0].ID, t)
			if err != nil {
				return nil, err
			}
		}
		for _, id := range probe.IDs {
			if m.ExtID(id.Provider) == "" {
				m.AddID(id.Provider, id.ID, "")
			}
		}
		if found, err := s.Store.FindMediaAny(m); err == nil {
			m = found
		} else {
			meta.CacheImages(ctx, m, s.Store.ImagesDir())
			if err := s.Store.SaveMedia(m); err != nil {
				return nil, err
			}
		}
	}
	if u.Limits.Hides(m) {
		return nil, errTooOld
	}
	if e, err := s.Store.GetEntryByMedia(u.ID, m.ID); err == nil {
		return e, nil
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, Media: m}
	return e, s.Store.UpdateEntry(e)
}

func (s *Server) apiPatch(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	e, err := s.Store.GetEntry(u.ID, pathID(r, "id"))
	if err != nil {
		apiErr(w, 404, "not found")
		return
	}
	var in apiEntryInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apiErr(w, 400, "invalid JSON: "+err.Error())
		return
	}
	if err := in.apply(e, core.GetRatingSystem(u.Settings.RatingSystem)); err != nil {
		apiErr(w, 400, err.Error())
		return
	}
	e.Source = "api"
	if err := s.Store.UpdateEntry(e); err != nil {
		apiErr(w, 500, err.Error())
		return
	}
	s.afterUpdate(u, e)
	e, _ = s.Store.GetEntry(u.ID, e.ID)
	writeJSON(w, 200, e)
}

func (s *Server) apiDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if err := s.Store.DeleteEntryBy(u.ID, pathID(r, "id"), "api"); err != nil {
		apiErr(w, 404, "not found")
		return
	}
	w.WriteHeader(204)
}

func (s *Server) apiSearch(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	t := core.MediaType(q.Get("type"))
	if !t.Valid() || q.Get("q") == "" {
		apiErr(w, 400, "type and q are required")
		return
	}
	adult := u.Settings.ShowAdult
	if v := q.Get("adult"); v != "" {
		adult = v == "1" || v == "true"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	groups := s.Reg.SearchAll(ctx, q.Get("q"), t, adult, q.Get("provider"))
	out := []map[string]any{}
	for _, g := range groups {
		out = append(out, map[string]any{"provider": g.Provider.Key(), "name": g.Provider.Name(), "error": g.Err, "results": g.Results})
	}
	writeJSON(w, 200, out)
}

func (s *Server) apiStats(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	writeJSON(w, 200, s.Store.ComputeStats(u.ID, core.MediaType(r.URL.Query().Get("type"))))
}

// ---------- scrobbling ----------

// ScrobbleInput identifies something that was just watched/played.
type ScrobbleInput struct {
	Type    core.MediaType    `json:"type"`
	Title   string            `json:"title"`
	Year    int               `json:"year"`
	IDs     map[string]string `json:"ids"`
	Season  int               `json:"season"`
	Episode int               `json:"episode"`
}

func (s *Server) scrobble(ctx context.Context, u *core.User, in ScrobbleInput, source string) (*core.Entry, error) {
	if !in.Type.Valid() {
		in.Type = core.Movie
	}
	e, err := s.addByIDs(ctx, u, in.Type, in.IDs, in.Title)
	if err != nil {
		return nil, err
	}
	if e.Media == nil {
		e, _ = s.Store.GetEntry(u.ID, e.ID)
	}
	switch {
	case in.Type == core.Movie:
		if e.Status == core.Completed {
			e.Repeats++
			s.Store.AddActivity(core.Activity{UserID: u.ID, EntryID: e.ID, MediaID: e.MediaID, Kind: "progress", Amount: 1, Minutes: e.Media.Runtime, Detail: "rewatch"})
		} else {
			e.Status = core.Completed
		}
	case in.Episode > 0:
		// For multi-season shows the absolute number is unknown; count one more episode.
		if in.Season <= 1 && in.Episode > e.Progress {
			e.Progress = in.Episode
		} else {
			e.Progress++
		}
	default:
		e.Progress++
	}
	e.Source = source
	if err := s.Store.UpdateEntry(e); err != nil {
		return nil, err
	}
	s.afterUpdate(u, e)
	return e, nil
}

func (s *Server) apiScrobble(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in ScrobbleInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apiErr(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	e, err := s.scrobble(ctx, u, in, "api")
	if err != nil {
		apiErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, e)
}

var reGuid = regexp.MustCompile(`^(imdb|tmdb|tvdb)://(.+)$`)

// webhook accepts Plex / Jellyfin / Emby playback webhooks: /api/v1/webhooks/plex?token=gt_...
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	tok := r.URL.Query().Get("token")
	if tok == "" {
		tok = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	u, err := s.Store.APITokenUser(tok)
	if err != nil {
		apiErr(w, 401, "invalid token")
		return
	}
	if !u.Can(core.FeatApps) {
		apiErr(w, 403, offText(core.FeatApps))
		return
	}
	var in ScrobbleInput
	switch r.PathValue("kind") {
	case "plex":
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			apiErr(w, 400, err.Error())
			return
		}
		var p struct {
			Event    string `json:"event"`
			Metadata struct {
				Type             string `json:"type"`
				Title            string `json:"title"`
				GrandparentTitle string `json:"grandparentTitle"`
				ParentIndex      int    `json:"parentIndex"`
				Index            int    `json:"index"`
				Year             int    `json:"year"`
				PlexID           string `json:"guid"` // Plex sends "guid" (text) and "Guid" (a list)
				Guid             []struct {
					ID string `json:"id"`
				} `json:"Guid"`
			} `json:"Metadata"`
		}
		if err := json.Unmarshal([]byte(r.FormValue("payload")), &p); err != nil {
			apiErr(w, 400, err.Error())
			return
		}
		if p.Event != "media.scrobble" {
			writeJSON(w, 200, map[string]string{"ignored": p.Event})
			return
		}
		in.IDs = map[string]string{}
		for _, g := range p.Metadata.Guid {
			if m := reGuid.FindStringSubmatch(g.ID); m != nil {
				in.IDs[m[1]] = m[2]
			}
		}
		switch p.Metadata.Type {
		case "movie":
			in.Type, in.Title, in.Year = core.Movie, p.Metadata.Title, p.Metadata.Year
			if v := in.IDs["tmdb"]; v != "" {
				in.IDs["tmdb"] = "movie:" + v
			}
		case "episode":
			in.Type, in.Title, in.Season, in.Episode = core.TV, p.Metadata.GrandparentTitle, p.Metadata.ParentIndex, p.Metadata.Index
			// episode guids identify the episode, not the show
			in.IDs = map[string]string{}
		default:
			writeJSON(w, 200, map[string]string{"ignored": p.Metadata.Type})
			return
		}
	case "jellyfin", "emby":
		body, _ := io.ReadAll(r.Body)
		var p map[string]any
		if err := json.Unmarshal(body, &p); err != nil {
			apiErr(w, 400, err.Error())
			return
		}
		str := func(keys ...string) string {
			for _, k := range keys {
				if v, ok := p[k]; ok && v != nil {
					switch x := v.(type) {
					case string:
						if x != "" {
							return x
						}
					case float64:
						return strconv.Itoa(int(x))
					}
				}
			}
			return ""
		}
		ev := str("NotificationType", "Event")
		if ev != "" && ev != "PlaybackStop" && ev != "playback.stop" && ev != "UserDataSaved" && ev != "MarkPlayed" && ev != "item.markplayed" {
			writeJSON(w, 200, map[string]string{"ignored": ev})
			return
		}
		if v := str("PlayedToCompletion"); v == "false" {
			writeJSON(w, 200, map[string]string{"ignored": "not completed"})
			return
		}
		if b, ok := p["PlayedToCompletion"].(bool); ok && !b {
			writeJSON(w, 200, map[string]string{"ignored": "not completed"})
			return
		}
		in.IDs = map[string]string{}
		switch strings.ToLower(str("ItemType", "Type")) {
		case "movie":
			in.Type, in.Title = core.Movie, str("Name", "Title")
			in.Year, _ = strconv.Atoi(str("Year"))
			if v := str("Provider_imdb"); v != "" {
				in.IDs["imdb"] = v
			}
			if v := str("Provider_tmdb"); v != "" {
				in.IDs["tmdb"] = "movie:" + v
			}
		case "episode":
			in.Type, in.Title = core.TV, str("SeriesName")
			in.Season, _ = strconv.Atoi(str("SeasonNumber", "ParentIndexNumber"))
			in.Episode, _ = strconv.Atoi(str("EpisodeNumber", "IndexNumber"))
			if v := str("SeriesProvider_imdb", "Series_imdb"); v != "" {
				in.IDs["imdb"] = v
			}
			if v := str("SeriesProvider_tvdb", "Series_tvdb"); v != "" {
				in.IDs["tvdb"] = v
			}
		default:
			writeJSON(w, 200, map[string]string{"ignored": "item type"})
			return
		}
	case "kodi", "generic":
		// Kodi has no webhooks of its own: an add-on such as Kodi Callbacks or
		// a script sends what Kodi's Player.GetItem returns when playback ends,
		// or the plain scrobble JSON {type,title,year,ids,season,episode}.
		var k struct {
			Event string `json:"event"`
			Item  struct {
				Type      string            `json:"type"`
				Title     string            `json:"title"`
				ShowTitle string            `json:"showtitle"`
				Year      int               `json:"year"`
				Season    int               `json:"season"`
				Episode   int               `json:"episode"`
				UniqueID  map[string]string `json:"uniqueid"`
			} `json:"item"`
			Percent float64 `json:"percent"`
			ScrobbleInput
		}
		if err := json.NewDecoder(r.Body).Decode(&k); err != nil {
			apiErr(w, 400, err.Error())
			return
		}
		if ev := strings.ToLower(k.Event); ev != "" && ev != "stop" && ev != "onstop" && ev != "player.onstop" && ev != "watched" && ev != "scrobble" {
			writeJSON(w, 200, map[string]string{"ignored": k.Event})
			return
		}
		if k.Percent > 0 && k.Percent < 80 {
			writeJSON(w, 200, map[string]string{"ignored": "not finished"})
			return
		}
		in = k.ScrobbleInput
		if it := k.Item; it.Title != "" || it.ShowTitle != "" {
			in = ScrobbleInput{Type: core.Movie, Title: it.Title, Year: it.Year, IDs: map[string]string{}}
			if strings.EqualFold(it.Type, "episode") {
				in.Type, in.Title, in.Season, in.Episode = core.TV, it.ShowTitle, it.Season, it.Episode
			}
			for _, key := range []string{"imdb", "tvdb"} {
				if v := it.UniqueID[key]; v != "" {
					in.IDs[key] = v
				}
			}
			if v := it.UniqueID["tmdb"]; v != "" && in.Type == core.Movie {
				in.IDs["tmdb"] = "movie:" + v
			}
		}
		if in.Title == "" && len(in.IDs) == 0 {
			apiErr(w, 400, "nothing to scrobble: send a title or ids")
			return
		}
	default:
		apiErr(w, 404, "unknown webhook kind (plex, jellyfin, emby, kodi, generic)")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	e, err := s.scrobble(ctx, u, in, "webhook:"+r.PathValue("kind"))
	if err != nil {
		log.Printf("webhook scrobble %q: %s", core.LogSafe(in.Title), core.LogSafe(err.Error())) // #nosec G706 -- both values pass through core.LogSafe (line breaks removed)
		apiErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "entry": e.ID, "title": e.Media.Title, "progress": e.Progress})
}

// ---------- scheduler ----------

// RunScheduler performs periodic work: auto sync, refreshing airing shows, auto backups.
func (s *Server) RunScheduler(ctx context.Context) {
	tick := time.NewTicker(20 * time.Minute)
	defer tick.Stop()
	time.Sleep(15 * time.Second)
	s.startFolderWatch() // with "Watch the media folders" on
	for {
		s.schedulerPass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) schedulerPass(ctx context.Context) {
	debugf("scheduler: checking for updates, due scans, intros and reminders")
	offline := meta.Offline()
	if !offline && s.Store.GetSetting("update_check") != "0" {
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		s.CheckUpdate(c, false)
		cancel()
	}
	// auto backups
	if h, _ := strconv.Atoi(s.Store.GetSetting("auto_backup_hours")); h > 0 {
		last := s.Store.GetSetting("last_auto_backup")
		t, _ := time.Parse(time.RFC3339, last)
		if time.Since(t) > time.Duration(h)*time.Hour {
			if _, err := s.Store.Backup("auto"); err == nil {
				_ = s.Store.SetSetting("last_auto_backup", core.Now())
			} else {
				s.errNotify("Automatic backup failed: " + err.Error())
			}
		}
	}
	s.expirePass()      // once a day: cached pictures past the time the admin keeps them
	s.cleanupPass()     // once a day: unused titles, images and cached pictures
	s.dataCheckPass()   // once a week: damaged pictures, garbled text, database problems
	s.compressPass(ctx) // scheduled image compression (Admin → Storage → Images)
	s.autoScanPass(ctx) // installed games and media folders, at startup and/or every few hours
	go s.introSweep()   // intros and credits of episodes not listened to yet (every 6 hours)
	s.releaseNotices()  // planned titles coming out soon (each one only once)
	s.radarPass(ctx)    // followed studios and people: anything new (every 12 hours each)
	s.moreNotices()     // badges earned, titles that stalled
	if offline {
		return // sync and refreshing airing titles need the internet
	}
	// auto sync
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		if u.Settings.AutoSyncHours <= 0 {
			continue
		}
		if on, unlocked := s.Store.VaultState(u.ID); on && !unlocked {
			continue // imported notes couldn't be encrypted while the vault is locked
		}
		for _, a := range s.Store.SyncAccounts(u.ID) {
			last, _ := time.Parse(time.RFC3339, a.LastSync)
			if time.Since(last) < time.Duration(u.Settings.AutoSyncHours)*time.Hour {
				continue
			}
			core.Logf("Automatically syncing data provider (%s) for %s", a.Provider, u.Username)
			s.startOnlineJob(u.ID, a.Provider, a.Username, a.Token, imports.Options{UserID: u.ID, Mode: "merge", FetchMeta: true, ImagesDir: s.Store.ImagesDir()}, false)
		}
	}
	s.refreshAiring(ctx)
	s.refreshOldTMDB(ctx)
}

// tmdbRetry: titles that couldn't be refreshed, left alone for a day (only
// the scheduler uses it).
var tmdbRetry = map[int64]time.Time{}

// refreshOldTMDB fetches details from TMDB again when they are five months
// old: TMDB's API terms allow keeping them for six. A few at a time, so a
// large library is spread over the day.
func (s *Server) refreshOldTMDB(ctx context.Context) {
	if !s.Reg.SiteOn("tmdb") || !s.Reg.LookupOn("tmdb_fresh") {
		return
	}
	done := 0
	for _, id := range s.Store.MediaOldFrom("TMDB", 150, 400) {
		if done >= 40 || ctx.Err() != nil {
			break
		}
		if time.Since(tmdbRetry[id]) < 24*time.Hour {
			continue
		}
		m, err := s.Store.GetMedia(id)
		if err != nil {
			continue
		}
		done++
		c, cancel := context.WithTimeout(ctx, 40*time.Second)
		if s.refreshMedia(c, m) != nil {
			tmdbRetry[id] = time.Now()
		}
		cancel()
	}
	if done > 0 {
		core.Logf("Refreshed %d titles whose TMDB details were five months old", done)
	}
}

// refreshAiring refreshes titles that are airing (next episode dates,
// episode counts), 40 at a time; the scheduler runs it every 20 minutes.
func (s *Server) refreshAiring(ctx context.Context) {
	_ = s.Store.SetSetting("last_airing_refresh", core.Now())
	ids := s.Store.MediaAiringIDs()
	if len(ids) > 0 {
		core.Logf("Refreshing %d airing titles (next episodes, episode counts)…", len(ids))
	}
	for i, id := range ids {
		if i >= 40 || ctx.Err() != nil {
			break
		}
		m, err := s.Store.GetMedia(id)
		if err != nil {
			continue
		}
		c, cancel := context.WithTimeout(ctx, 40*time.Second)
		if err := s.refreshMedia(c, m); err != nil {
			m.MetaUpdatedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
			_ = s.Store.SaveMedia(m)
		}
		cancel()
	}
}
