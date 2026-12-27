package core

// ClearMetadata empties what metadata sites filled in for these titles
// (description, pictures, genres, tags, cast and staff, ratings, episodes,
// extra details) so they can be fetched again cleanly. The title, type, year,
// episode / chapter count, the ids on other sites and everything of the
// user's (status, score, progress, notes, own pictures) stay. Titles that
// other users also track are skipped unless allShared is set (admins).
// It returns how many titles were cleared.
func (s *Store) ClearMetadata(userID int64, mediaIDs []int64, allShared bool) (int, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n := 0
	for _, id := range mediaIDs {
		if !allShared {
			var others int
			if err := tx.QueryRow(`SELECT count(*) FROM entries WHERE media_id=? AND user_id<>?`, id, userID).Scan(&others); err != nil || others > 0 {
				continue
			}
		}
		res, err := tx.Exec(`UPDATE media SET original_title='', alt_titles='[]', description='', cover_url='', cover_local='', backdrop_url='', backdrop_local='',
			avg_rating=0, rating_count=0, ratings='{}', runtime=0, format='', air_status='', genres='[]', tags='[]', studios='[]', creators='[]',
			cast_json='[]', staff='[]', platforms='[]', country='', language='', next_air_at='', next_episode=0, sources='{}', extra='{}',
			seasons='[]', age_rating='', age_min=-1, meta_updated_at='', updated_at=? WHERE id=? AND manual=0`, Now(), id)
		if err != nil {
			return n, err
		}
		if k, _ := res.RowsAffected(); k > 0 {
			n++
			if _, err := tx.Exec(`DELETE FROM media_episodes WHERE media_id=?`, id); err != nil {
				return n, err
			}
			if _, err := tx.Exec(`DELETE FROM media_lookups WHERE media_id=?`, id); err != nil {
				return n, err
			}
			if _, err := tx.Exec(`DELETE FROM media_voices WHERE media_id=?`, id); err != nil {
				return n, err
			}
		}
	}
	return n, tx.Commit()
}
