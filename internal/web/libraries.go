package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// Libraries (Admin → Libraries): rename or hide the built-in ones and add
// your own. They are shared by everyone on this server; each person can still
// hide libraries they don't use (Settings → Preferences).

const librariesSetting = "custom_libraries"

func (s *Server) customLibraries() []core.CustomLibrary {
	var cs []core.CustomLibrary
	_ = json.Unmarshal([]byte(s.Store.GetSetting(librariesSetting)), &cs)
	return cs
}

// loadLibraries applies the saved libraries (at start and after a change).
func (s *Server) loadLibraries() {
	core.SetCustomLibraries(s.customLibraries())
}

func (s *Server) saveLibraries(cs []core.CustomLibrary) error {
	b, err := json.Marshal(cs)
	if err != nil {
		return err
	}
	if err := s.Store.SetSetting(librariesSetting, string(b)); err != nil {
		return err
	}
	s.loadLibraries()
	return nil
}

// iconNames lists the icons a library can use.
func iconNames() []string {
	var out []string
	for k := range icons {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

var reSlug = regexp.MustCompile(`[^a-z0-9]+`)

// libraryCounts says how many entries each library holds (all users).
func (s *Server) libraryCounts() map[core.MediaType]int {
	out := map[core.MediaType]int{}
	rows, err := s.Store.DB.Query(`SELECT m.type, count(*) FROM entries e JOIN media m ON m.id=e.media_id GROUP BY m.type`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		var n int
		if rows.Scan(&t, &n) == nil {
			out[core.MediaType(t)] = n
		}
	}
	return out
}

// adminLibraries saves the libraries (POST /admin/libraries): renamed and
// hidden built-ins, edits to custom ones, and a new one when its name is filled in.
func (s *Server) adminLibraries(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	old := map[core.MediaType]core.CustomLibrary{}
	for _, c := range s.customLibraries() {
		old[c.Key] = c
	}
	var out []core.CustomLibrary
	keys := r.Form["key"]
	for _, k := range keys {
		key := core.MediaType(k)
		c := old[key]
		c.Key = key
		c.Name = strings.TrimSpace(r.FormValue("name_" + k))
		c.Singular = strings.TrimSpace(r.FormValue("singular_" + k))
		c.Icon = r.FormValue("icon_" + k)
		if _, ok := icons[c.Icon]; !ok {
			c.Icon = ""
		}
		c.Hidden = r.FormValue("hidden_"+k) == "on"
		if !key.IsBuiltin() {
			c.Unit = strings.TrimSpace(r.FormValue("unit_" + k))
			c.Consume = r.FormValue("consume_" + k)
			c.Like = core.MediaType(r.FormValue("like_" + k))
			if c.Like != "" && !c.Like.IsBuiltin() {
				c.Like = ""
			}
			c.Sources = s.knownProviders(r.Form["sources_"+k])
			c.Hidden = false
			if c.Name == "" {
				c.Name = old[key].Name
			}
		}
		// keep only what differs from the default
		if key.IsBuiltin() && c.Name == "" && c.Singular == "" && c.Icon == "" && !c.Hidden {
			continue
		}
		out = append(out, c)
	}
	if name := strings.TrimSpace(r.FormValue("new_name")); name != "" {
		slug := strings.Trim(reSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
		if slug == "" {
			slug = "library"
		}
		if len(slug) > 30 {
			slug = slug[:30]
		}
		key := core.MediaType("c-" + slug)
		for i := 2; key.Valid(); i++ { // a free key
			key = core.MediaType(fmt.Sprintf("c-%s-%d", slug, i))
		}
		c := core.CustomLibrary{Key: key, Name: name, Singular: strings.TrimSpace(r.FormValue("new_singular")), Unit: strings.TrimSpace(r.FormValue("new_unit")),
			Consume: r.FormValue("new_consume"), Like: core.MediaType(r.FormValue("new_like")), Icon: r.FormValue("new_icon")}
		if _, ok := icons[c.Icon]; !ok {
			c.Icon = "box"
		}
		if c.Like != "" && !c.Like.IsBuiltin() {
			c.Like = ""
		}
		c.Sources = s.knownProviders(r.Form["new_sources"])
		out = append(out, c)
	}
	if err := s.saveLibraries(out); err != nil {
		redirectMsg(w, r, "/admin#libraries", "", err.Error())
		return
	}
	redirectMsg(w, r, "/admin#libraries", "Libraries saved", "")
}

// adminLibraryDelete removes a custom library (POST /admin/libraries/delete);
// it must be empty first (Clear library, or move its entries elsewhere).
func (s *Server) adminLibraryDelete(w http.ResponseWriter, r *http.Request) {
	key := core.MediaType(r.FormValue("delete_key"))
	if key.IsBuiltin() {
		redirectMsg(w, r, "/admin#libraries", "", "Built-in libraries can be hidden, not deleted")
		return
	}
	if n := s.libraryCounts()[key]; n > 0 {
		redirectMsg(w, r, "/admin#libraries", "", fmt.Sprintf("%s still has %d entries — clear it or move them to another library first", key.Info().Name, n))
		return
	}
	var out []core.CustomLibrary
	for _, c := range s.customLibraries() {
		if c.Key != key {
			out = append(out, c)
		}
	}
	if err := s.saveLibraries(out); err != nil {
		redirectMsg(w, r, "/admin#libraries", "", err.Error())
		return
	}
	redirectMsg(w, r, "/admin#libraries", "Library deleted", "")
}

// libraryRows is what Admin → Libraries shows: every library, built-in or not.
type libraryRow struct {
	core.TypeInfo
	Builtin, Hidden bool
	Count           int
	Saved           core.CustomLibrary
}

func (s *Server) libraryRows() []libraryRow {
	saved := map[core.MediaType]core.CustomLibrary{}
	for _, c := range s.customLibraries() {
		saved[c.Key] = c
	}
	counts := s.libraryCounts()
	var out []libraryRow
	listed := map[core.MediaType]bool{}
	for _, t := range core.AllTypes() {
		listed[t.Key] = true
		out = append(out, libraryRow{TypeInfo: t, Builtin: t.Key.IsBuiltin(), Count: counts[t.Key], Saved: saved[t.Key]})
	}
	for _, c := range s.customLibraries() { // hidden built-ins
		if c.Hidden && !listed[c.Key] {
			out = append(out, libraryRow{TypeInfo: c.Key.Info(), Builtin: true, Hidden: true, Count: counts[c.Key], Saved: c})
		}
	}
	return out
}

// knownProviders keeps the provider keys that exist, once each, in order.
func (s *Server) knownProviders(keys []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			continue
		}
		for _, p := range s.Reg.All() {
			if p.Key() == k {
				seen[k] = true
				out = append(out, k)
				break
			}
		}
	}
	return out
}

// providerChoice is a metadata site offered for a custom library.
type providerChoice struct {
	Key, Name, Types string
}

// providerChoices lists every metadata site, with what it covers.
func (s *Server) providerChoices() []providerChoice {
	var out []providerChoice
	for _, p := range s.Reg.All() {
		var ts []string
		for _, t := range p.Types() {
			ts = append(ts, t.Info().Name)
		}
		out = append(out, providerChoice{p.Key(), p.Name(), strings.Join(ts, ", ")})
	}
	return out
}
