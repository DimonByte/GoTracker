package web

import (
	"gotracker/internal/core"
	"math/rand/v2"
)

// bannerFor picks a random background from the user's library for a type.
func (s *Server) bannerFor(u *core.User, t core.MediaType) string {
	if l := s.bannersFor(u, t, 1); len(l) > 0 {
		return l[0]
	}
	return ""
}

// bannersFor: up to n different backgrounds from the user's library, in a
// random order (the first is shown; the rest are faded to in turn when
// "Switch background every…" is set).
func (s *Server) bannersFor(u *core.User, t core.MediaType, n int) []string {
	if !u.Settings.Banner {
		return nil
	}
	allowAdult := u.Settings.ShowAdult && !u.Settings.BlurAdult
	q := `SELECT CASE WHEN e.custom_backdrop<>'' THEN '/img/'||e.custom_backdrop WHEN m.backdrop_local<>'' THEN '/img/'||m.backdrop_local ELSE m.backdrop_url END
		FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND (m.backdrop_local<>'' OR m.backdrop_url<>'' OR e.custom_backdrop<>'')`
	args := []any{u.ID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	if !allowAdult {
		q += ` AND m.is_adult=0 AND m.age_min<18`
	}
	rows, err := s.Store.DB.Query(q+` LIMIT 400`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			continue
		}
		list = append(list, v)
	}
	rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] }) // #nosec G404 -- picking random banner images, not security
	seen := map[string]bool{}
	var out []string
	for _, v := range list {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
			if len(out) >= n {
				break
			}
		}
	}
	return out
}
