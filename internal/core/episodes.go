package core

import (
	"strconv"
	"time"
)

// Episode is one episode of a show (or chapter of something with chapter data).
type Episode struct {
	Abs      int    `json:"abs"`    // absolute number, 1-based (matches entry progress)
	Season   int    `json:"season"` // 0 when the source has no seasons
	Number   int    `json:"number"` // number within the season
	Title    string `json:"title,omitempty"`
	Synopsis string `json:"synopsis,omitempty"`
	Thumb    string `json:"thumb,omitempty"`
	ThumbAlt string `json:"thumb_alt,omitempty"` // fallback image from another source
	Aired    string `json:"aired,omitempty"`
	Runtime  int    `json:"runtime,omitempty"`
	Source   string `json:"source,omitempty"`
}

// MediaEpisodes returns the stored episode list of a media item.
func (s *Store) MediaEpisodes(mediaID int64) []Episode {
	rows, err := s.DB.Query(`SELECT abs,season,number,title,synopsis,thumb,thumb_alt,aired,runtime,source FROM media_episodes WHERE media_id=? ORDER BY abs`, mediaID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Episode
	for rows.Next() {
		var e Episode
		if rows.Scan(&e.Abs, &e.Season, &e.Number, &e.Title, &e.Synopsis, &e.Thumb, &e.ThumbAlt, &e.Aired, &e.Runtime, &e.Source) == nil {
			out = append(out, e)
		}
	}
	return out
}

// SaveMediaEpisodes replaces the stored episode list.
func (s *Store) SaveMediaEpisodes(mediaID int64, eps []Episode) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM media_episodes WHERE media_id=?`, mediaID); err != nil {
		return err
	}
	for _, e := range eps {
		if e.Abs <= 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO media_episodes(media_id,abs,season,number,title,synopsis,thumb,thumb_alt,aired,runtime,source) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
			mediaID, e.Abs, e.Season, e.Number, e.Title, e.Synopsis, e.Thumb, e.ThumbAlt, e.Aired, e.Runtime, e.Source); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.SetSetting("episodes_fetched_"+strconv.FormatInt(mediaID, 10), time.Now().UTC().Format(time.RFC3339))
}

// EpisodesFetchedAt says when the episode list was last fetched (zero = never).
func (s *Store) EpisodesFetchedAt(mediaID int64) time.Time {
	t, _ := time.Parse(time.RFC3339, s.GetSetting("episodes_fetched_"+strconv.FormatInt(mediaID, 10)))
	return t
}
