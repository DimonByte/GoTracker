package web

import (
	"fmt"
	"net/http"

	"gotracker/internal/core"
)

// libraryClearMeta: POST /library/clear-metadata — empties the fetched
// metadata of every title in one library (Library → Export / Import menu).
// Titles that other users also track are kept unless you're an admin, and
// manual entries (metadata you typed) are never touched.
func (s *Server) libraryClearMeta(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.FormValue("type"))
	if !t.Valid() {
		redirectMsg(w, r, "/", "", "Unknown library")
		return
	}
	var mids []int64
	rows, err := s.Store.DB.Query(`SELECT DISTINCT e.media_id FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND m.type=?`, u.ID, string(t))
	if err == nil {
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				mids = append(mids, id)
			}
		}
		_ = rows.Close()
	}
	n, err := s.Store.ClearMetadata(u.ID, mids, u.IsAdmin)
	if err != nil {
		redirectMsg(w, r, "/library/"+string(t), "", "Couldn't clear the metadata: "+err.Error())
		return
	}
	core.Logf("Cleared the metadata of %d %s titles", n, t)
	redirectMsg(w, r, "/library/"+string(t), fmt.Sprintf("Cleared the metadata of %d of %d titles. Use Metadata scanner (or Refresh on an entry) to fetch it again.", n, len(mids)), "")
}
