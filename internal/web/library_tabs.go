package web

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"gotracker/internal/core"
)

// libTab is one status tab above a library.
type libTab struct {
	Key, Label, Tip, Icon string
	Kind                  string // all, status, custom, unrated, noscore
	Href                  template.URL
	Color                 template.CSS
	Count                 int
	Active, Warn, Drop    bool
	Empty                 bool // a status tab with nothing in it (shown faint)
}

// defaultTabOrder is the built-in order of the library status tabs.
func defaultTabOrder() []string {
	out := []string{"all"}
	for _, s := range core.Statuses {
		out = append(out, string(s))
	}
	return append(out, "noscore", "strayend", "unrated")
}

// tabOrder is the user's order, with any tab they haven't placed yet added
// where it normally goes.
func tabOrder(st core.UserSettings) []string {
	seen := map[string]bool{}
	var out []string
	valid := map[string]bool{}
	for _, k := range defaultTabOrder() {
		valid[k] = true
	}
	for _, k := range st.TabOrder {
		if valid[k] && !seen[k] {
			out = append(out, k)
			seen[k] = true
		}
	}
	for _, k := range defaultTabOrder() {
		if !seen[k] {
			out = append(out, k)
		}
	}
	return out
}

// tabLabel names a tab for Settings → Statuses.
// i18n: text
func tabLabel(st core.UserSettings, key string) string {
	switch key {
	case "all":
		return "All"
	case "unrated":
		return "Unrated"
	case "noscore":
		return "Completed, no score"
	case "strayend":
		return "Finish date, not completed"
	}
	return st.StatusLabelFor(core.Status(key), core.Anime, "")
}

// buildTabs makes the status tabs for a library in the user's order.
// i18n: text
func buildTabs(st core.UserSettings, t core.MediaType, d *libData, noScore, strayEnd int) []libTab {
	keep := string(d.Keep)
	href := func(status string) template.URL {
		if status == "" {
			if d.DefaultTab != "" { // the library opens on another tab: "All" has to say so
				return template.URL("?status=all" + keep) // #nosec G203 -- Keep comes from url.Values.Encode
			}
			return template.URL("?" + keep) // #nosec G203 -- Keep comes from url.Values.Encode
		}
		return template.URL("?status=" + url.QueryEscape(status) + keep) // #nosec G203 -- the status is query-escaped; Keep comes from url.Values.Encode
	}
	var out []libTab
	for _, k := range tabOrder(st) {
		switch k {
		case "all":
			out = append(out, libTab{Key: k, Kind: "all", Label: "All", Icon: "layers", Href: href(""), Count: d.Counts["all"], Active: d.Status == "", Drop: true,
				Tip: "Everything in this library"})
		case "unrated":
			out = append(out, libTab{Key: k, Kind: "unrated", Label: "Unrated", Icon: "star", Href: href("unrated"), Active: d.Status == "unrated",
				Tip: "Entries you haven't scored yet, in any status"})
		case "noscore":
			if noScore > 0 || d.Status == "noscore" {
				out = append(out, libTab{Key: k, Kind: "noscore", Label: "Completed, no score", Icon: "info", Href: href("noscore"), Count: noScore,
					Active: d.Status == "noscore", Warn: true, Tip: "You finished these but haven't given them a score yet"})
			}
		case "strayend":
			if strayEnd > 0 || d.Status == "strayend" {
				out = append(out, libTab{Key: k, Kind: "strayend", Label: "Finish date, not completed", Icon: "calendar", Href: href("strayend"), Count: strayEnd,
					Active: d.Status == "strayend", Warn: true, Tip: "These have a finish date but aren't completed — the finish date is meant for completed entries"})
			}
		default:
			s := core.Status(k)
			n := d.Counts[k]
			// every status has its tab, even when nothing is in it yet ("Paused 0")
			out = append(out, libTab{Key: k, Kind: "status", Label: st.StatusLabelFor(s, t, ""), Href: href(k), Color: safeColor(st.StatusColorFor(s, "")),
				Count: n, Active: d.Status == k, Drop: true, Empty: n == 0})
			for _, c := range st.CustomStatuses {
				if c.Base != s {
					continue
				}
				key := string(c.Base) + ":" + c.Key
				out = append(out, libTab{Key: key, Kind: "custom", Label: c.Label, Href: href(key), Color: safeColor(c.Color), Count: d.Counts[key],
					Active: d.Status == key, Drop: true, Tip: uiText("Custom status inside " + st.StatusLabelFor(s, t, ""))})
			}
		}
	}
	return out
}

// meanGrade describes a mean score (0-100) in a friendly way.
// i18n: text
func meanGrade(mean float64) string {
	switch {
	case mean <= 0:
		return ""
	case mean >= 85:
		return "Easy to please"
	case mean >= 77:
		return "Generous scorer"
	case mean >= 68:
		return "Balanced scorer"
	case mean >= 58:
		return "Thoughtful scorer"
	default:
		return "Selective scorer"
	}
}

// tabOrderRow is one line of the tab-order list in Settings → Statuses.
type tabOrderRow struct{ Key, Label string }

func tabOrderRows(st core.UserSettings) []tabOrderRow {
	var out []tabOrderRow
	for _, k := range tabOrder(st) {
		out = append(out, tabOrderRow{k, tabLabel(st, k)})
	}
	return out
}

// libraryDefaultTab saves the tab a library page opens on (POST /library/default-tab).
func (s *Server) libraryDefaultTab(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	path, status := r.FormValue("path"), r.FormValue("status")
	if !strings.HasPrefix(path, "/library/") && path != "/owned" && path != "/favorites" {
		writeJSON(w, 400, map[string]string{"error": "not a library page"})
		return
	}
	if len(status) > 80 || strings.ContainsAny(status, "&?#/") {
		writeJSON(w, 400, map[string]string{"error": "bad tab"})
		return
	}
	st := u.Settings
	m := map[string]string{}
	for k, v := range st.DefaultTabs {
		m[k] = v
	}
	if status == "" || status == "all" {
		delete(m, path)
	} else {
		m[path] = status
	}
	st.DefaultTabs = m
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": "saved"})
}

// statusBarOrder is the order of the statuses in Home → Status bars: the
// user's, else Watching, Rewatching, Completed, Paused, Dropped, Planned (as
// on MyAnimeList), each custom status after the status it lives in. Custom
// statuses not placed yet go after their status.
func statusBarOrder(st core.UserSettings) []string {
	base := []core.Status{core.Current, core.Repeating, core.Completed, core.Paused, core.Dropped, core.Planned}
	var def []string
	for _, b := range base {
		def = append(def, string(b))
		for _, c := range st.CustomStatuses {
			if c.Base == b {
				def = append(def, string(c.Base)+":"+c.Key)
			}
		}
	}
	valid := map[string]bool{}
	for _, k := range def {
		valid[k] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, k := range st.StatusBarOrder {
		if valid[k] && !seen[k] {
			out = append(out, k)
			seen[k] = true
		}
	}
	for i, k := range def {
		if seen[k] {
			continue
		}
		// a new one goes right after the one before it in the default order
		at := len(out)
		for j := i - 1; j >= 0; j-- {
			if p := indexOf(out, def[j]); p >= 0 {
				at = p + 1
				break
			}
		}
		out = append(out[:at], append([]string{k}, out[at:]...)...)
		seen[k] = true
	}
	return out
}

func indexOf(list []string, k string) int {
	for i, x := range list {
		if x == k {
			return i
		}
	}
	return -1
}

// statusBarLabel names a status or custom status ("base:key") for a library.
func statusBarLabel(st core.UserSettings, k string, t core.MediaType) (label, color string) {
	if b, c, ok := strings.Cut(k, ":"); ok {
		for _, x := range st.CustomStatuses {
			if string(x.Base) == b && x.Key == c {
				return x.Label, st.StatusColorFor(x.Base, x.Key)
			}
		}
		return c, st.StatusColorFor(core.Status(b), "")
	}
	return st.StatusLabelFor(core.Status(k), t, ""), st.StatusColorFor(core.Status(k), "")
}

// statusBarRows is the Settings → Statuses list for ordering the Status bars.
func statusBarRows(st core.UserSettings) []tabOrderRow {
	var out []tabOrderRow
	for _, k := range statusBarOrder(st) {
		l, _ := statusBarLabel(st, k, core.Anime)
		out = append(out, tabOrderRow{k, l})
	}
	return out
}
