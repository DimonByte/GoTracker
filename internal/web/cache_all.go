package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// "Download everything for offline use": covers and backgrounds of every
// title, plus cast, character, voice actor and staff pictures, episode
// thumbnails and recommendation covers, so the whole library works offline.

// mediaImageURLs lists the pictures an entry page can show besides the cover
// and background (those are stored with the title).
func (s *Server) mediaImageURLs(m *core.Media) []string {
	var urls []string
	add := func(u string) {
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			urls = append(urls, u)
		}
	}
	for _, list := range [][]core.Person{m.Cast, m.Staff, m.Creators} {
		for _, p := range list {
			add(p.Image)
			add(p.ActorImage)
		}
	}
	add(m.Extra["cover_fallback"])
	var recs []map[string]any
	if json.Unmarshal([]byte(m.Extra["recs"]), &recs) == nil {
		for _, r := range recs {
			if c, ok := r["c"].(string); ok {
				add(c)
			}
		}
	}
	if m.ID != 0 {
		for _, e := range s.Store.MediaEpisodes(m.ID) {
			add(e.Thumb)
			add(e.ThumbAlt)
		}
	}
	return urls
}

// adminCacheAll: POST /admin/images/cache-all — runs as a job you can watch.
func (s *Server) adminCacheAll(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if meta.Offline() {
		redirectMsg(w, r, "/admin#cache", "", "Online services are off. Turn them on in the network menu at the top first, then download everything for offline use.")
		return
	}
	job := s.Jobs.Start(u.ID, "Download images for offline use", func(ctx context.Context, j *core.Job) error {
		var ids []int64
		rows, err := s.Store.DB.Query(`SELECT DISTINCT media_id FROM entries`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		_ = rows.Close()
		j.Logf("%d titles to go through", len(ids))
		covers, others := 0, 0
		for i, id := range ids {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if meta.Offline() {
				return errors.New("online services were turned off, so the download stopped")
			}
			j.SetProgress(i, len(ids))
			m, err := s.Store.GetMedia(id)
			if err != nil {
				continue
			}
			j.SetCurrent(m.Title)
			hadC, hadB := m.CoverLocal, m.BackdropLocal
			meta.CacheImages(ctx, m, s.Store.ImagesDir())
			if m.CoverLocal != hadC || m.BackdropLocal != hadB {
				if err := s.Store.SaveMedia(m); err == nil {
					covers++
				}
			}
			if !imageCacheOff.Load() {
				urls := s.mediaImageURLs(m)
				missing := urls[:0]
				for _, x := range urls {
					if s.cachedFile(x) == "" && s.savedPicture(cacheKey(x)) == "" {
						missing = append(missing, x)
					}
				}
				if len(missing) > 0 {
					s.cacheURLs(ctx, missing)
					others += len(missing)
				}
			}
		}
		j.SetProgress(len(ids), len(ids))
		j.Logf("Done: %d covers or backgrounds saved, %d other pictures fetched", covers, others)
		if imageCacheOff.Load() {
			j.Logf("Cast, character and episode pictures were skipped: “Keep an offline copy of every image” is off")
		}
		return nil
	})
	redirect(w, r, "/jobs/"+job.ID)
}
