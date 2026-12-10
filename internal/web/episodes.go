package web

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// episodeListData prepares the "eplist" template: episodes with thumbnails and
// synopses, the user's per-episode ratings and a play link where a local file
// for that episode exists.
func (s *Server) episodeListData(u *core.User, e *core.Entry, eps []core.Episode, errMsg string) map[string]any {
	src := map[string]bool{}
	var srcs []string
	for _, ep := range eps {
		if ep.Source != "" && !src[ep.Source] {
			src[ep.Source] = true
			srcs = append(srcs, ep.Source)
		}
	}
	d := map[string]any{"E": e, "Eps": eps, "RS": core.GetRatingSystem(u.Settings.RatingSystem), "Rate": u.Settings.EpisodeRatings,
		"Ratings": map[int]core.EpisodeRating{}, "Files": map[int]string{}, "Source": strings.Join(srcs, ", "), "Err": errMsg}
	if u.Settings.EpisodeRatings {
		d["Ratings"] = s.Store.EpisodeRatings(u.ID, e.ID)
	}
	if e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
		if files, _, err := s.entryMediaFiles(e); err == nil {
			visible := files[:0:0]
			for _, f := range files {
				if !f.Hidden {
					visible = append(visible, f)
				}
			}
			d["Files"] = episodeFileLinks(e.ID, eps, visible)
		}
	}
	return d
}

// episodeFileLinks maps absolute episode numbers to player links. Files named
// SxxEyy are matched by season and number; plain "Episode 12" by absolute number.
func episodeFileLinks(entryID int64, eps []core.Episode, files []MediaFile) map[int]string {
	bySE := map[[2]int]int{}
	for _, ep := range eps {
		bySE[[2]int{ep.Season, ep.Number}] = ep.Abs
	}
	out := map[int]string{}
	for _, f := range files {
		if f.Kind != "video" || f.Episode == 0 {
			continue
		}
		abs := f.Episode
		if m := reSE.FindStringSubmatch(strings.TrimSuffix(f.Name, filepath.Ext(f.Name))); m != nil {
			season, _ := strconv.Atoi(m[1])
			if a, ok := bySE[[2]int{season, f.Episode}]; ok {
				abs = a
			}
		}
		if _, taken := out[abs]; !taken {
			out[abs] = fmt.Sprintf("/play/%d?f=%d", entryID, f.Index)
		}
	}
	return out
}

// entryEpisodes returns the episode list fragment, fetching it from the linked
// sources when there is none yet (or ?refresh=1, or it is old and still airing).
func (s *Server) entryEpisodes(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	eps, errMsg := s.loadEpisodes(r, e)
	p := s.page(r, "", "", s.episodeListData(u, e, eps, errMsg))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.pages["entry"].ExecuteTemplate(w, "eplist", p.Data); err != nil {
		log.Printf("eplist: %v", err)
	}
}

// entrySeasons returns the Seasons tab fragment, fetching the episode list
// first when there is none yet.
func (s *Server) entrySeasons(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	eps, errMsg := s.loadEpisodes(r, e)
	d := map[string]any{"E": e, "Seasons": s.withSeasonScores(u, e, buildSeasons(u, e, eps, s.Store.EpisodeRatings(u.ID, e.ID))), "Err": errMsg}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.pages["entry"].ExecuteTemplate(w, "seasoncards", d); err != nil {
		log.Printf("seasoncards: %v", err)
	}
}

// loadEpisodes returns the stored episode list, fetching it from the linked
// sources when there is none yet (or ?refresh=1, or it is old and still airing).
func (s *Server) loadEpisodes(r *http.Request, e *core.Entry) ([]core.Episode, string) {
	eps := s.Store.MediaEpisodes(e.Media.ID)
	stale := time.Since(s.Store.EpisodesFetchedAt(e.Media.ID)) > 7*24*time.Hour && e.Media.NextAirAt != ""
	errMsg := ""
	if len(eps) == 0 || stale || r.URL.Query().Get("refresh") == "1" {
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		fresh, err := s.Reg.FetchEpisodes(ctx, e.Media)
		cancel()
		if err != nil {
			errMsg = err.Error()
			log.Printf("loading episodes for %q failed: %v", core.LogSafe(e.Media.Title), err)
		} else if len(fresh) > 0 {
			if err := s.Store.SaveMediaEpisodes(e.Media.ID, fresh); err != nil {
				log.Printf("saving episodes failed: %v", err)
			}
			eps = fresh
			if !imageCacheOff.Load() {
				var thumbs []string
				for _, ep := range fresh {
					for _, t := range []string{ep.Thumb, ep.ThumbAlt} {
						if strings.HasPrefix(t, "http") {
							thumbs = append(thumbs, t)
						}
					}
				}
				go func() { // #nosec G118 -- caching the thumbnails must outlive this request
					c, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
					defer cancel()
					s.cacheURLs(c, thumbs) // so the list still shows its pictures offline
				}()
			}
		}
	}
	return eps, errMsg
}
