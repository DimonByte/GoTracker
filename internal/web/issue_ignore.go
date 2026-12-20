package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"gotracker/internal/core"
)

// Metadata Quality: an issue can be ignored for entries that really have no
// such data anywhere (an old film with no background picture, a book with no
// rating). Only the entries that have the issue now are ignored, and only for
// that issue; the list of ignored ones can be shown and undone.

func ignoreKey(uid int64) string { return "issues_ignored:" + itoa(uid) }

// ignoredIssues: issue kind → entry IDs ignored for it.
func (s *Server) ignoredIssues(uid int64) map[string]map[int64]bool {
	var raw map[string][]int64
	_ = json.Unmarshal([]byte(s.Store.GetSetting(ignoreKey(uid))), &raw)
	out := map[string]map[int64]bool{}
	for k, ids := range raw {
		out[k] = map[int64]bool{}
		for _, id := range ids {
			out[k][id] = true
		}
	}
	return out
}

func (s *Server) saveIgnoredIssues(uid int64, m map[string]map[int64]bool) {
	raw := map[string][]int64{}
	for k, ids := range m {
		for id, on := range ids {
			if on {
				raw[k] = append(raw[k], id)
			}
		}
	}
	b, _ := json.Marshal(raw)
	_ = s.Store.SetSetting(ignoreKey(uid), string(b))
}

// issueIgnore: POST /metadata/ignore — ignore (or, with undo=1, stop
// ignoring) an issue for the selected entries, every entry the page's filter
// shows, or every entry with that issue. issue "" means every issue the
// chosen entries have.
func (s *Server) issueIgnore(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	kind := r.FormValue("issue")
	t := core.MediaType(r.FormValue("type"))
	if !t.Valid() {
		t = ""
	}
	scope := r.FormValue("scope")
	undo := r.FormValue("undo") == "1"
	picked := map[int64]bool{}
	for _, v := range r.Form["id"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			picked[id] = true
		}
	}
	back := "/metadata?" + url.Values{"issue": {kind}, "type": {string(t)}}.Encode()
	if undo {
		back += "&ignored=1"
	}
	if scope == "selected" && len(picked) == 0 {
		redirectMsg(w, r, back, "", "Tick the entries first.")
		return
	}
	if scope == "all" {
		t = "" // every library
	}
	ign := s.ignoredIssues(u.ID)
	n, entries := 0, map[int64]bool{}
	if undo {
		for k, ids := range ign {
			if kind != "" && k != kind {
				continue
			}
			for id := range ids {
				if scope != "selected" || picked[id] {
					delete(ids, id)
					n++
					entries[id] = true
				}
			}
		}
	} else {
		// only entries that have the issue now: an issue that's fixed isn't ignored ahead
		for _, is := range s.Store.FindIssues(u.ID, t) {
			if (kind != "" && is.Kind != kind) || (scope == "selected" && !picked[is.Entry.ID]) || ign[is.Kind][is.Entry.ID] {
				continue
			}
			if ign[is.Kind] == nil {
				ign[is.Kind] = map[int64]bool{}
			}
			ign[is.Kind][is.Entry.ID] = true
			n++
			entries[is.Entry.ID] = true
		}
	}
	s.saveIgnoredIssues(u.ID, ign)
	label := "issues"
	if kind != "" {
		label = "“" + core.IssueLabels[kind] + "”"
		if core.IssueLabels[kind] == "" {
			label = "that issue"
		}
	}
	if undo {
		redirectMsg(w, r, back, fmt.Sprintf("Showing %s again for %d entries.", label, len(entries)), "")
		return
	}
	redirectMsg(w, r, back, fmt.Sprintf("Ignoring %s for %d entries (%d issues). “Show ignored” brings them back.", label, len(entries), n), "")
}
