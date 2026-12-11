package web

import (
	"net/http"
	"sort"

	"gotracker/internal/core"
)

// styleguidePage renders the live style guide: the design kit's tokens and the
// real components, drawn with the real CSS (docs/design/README.md describes them).
func (s *Server) styleguidePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Sort: "updated", Desc: true, Limit: 6, NoAdult: true, NoHidden: true})
	names := make([]string, 0, len(icons))
	for k := range icons {
		names = append(names, k)
	}
	sort.Strings(names)
	p := s.page(r, "Style guide", "settings", map[string]any{"Entries": entries, "Icons": names})
	s.render(w, "styleguide", p)
}
