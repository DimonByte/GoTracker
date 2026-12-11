package web

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// myTag is one of the user's own tags in the tag manager.
type myTag struct {
	Name  string
	Count int
	// tag hierarchy: "Genre/Sci-fi" sits under "Genre"
	Depth   int    // 0 for a top-level tag
	Leaf    string // the last part of the name ("Sci-fi")
	Virtual bool   // a parent no entry has by itself (only its children)
	Total   int    // with all its children
}

// tagPathLess sorts "A/B" right after "A", before "A B".
func tagPathLess(a, b string) bool {
	pa, pb := strings.Split(strings.ToLower(a), "/"), strings.Split(strings.ToLower(b), "/")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

// tagTree orders tags as a tree ("A", "A/B", "A/B/C", "B" …), adding the
// parents that only exist through their children.
func tagTree(tags []myTag) []myTag {
	have := map[string]int{}
	for i, t := range tags {
		have[strings.ToLower(t.Name)] = i
	}
	for _, t := range tags {
		parts := strings.Split(t.Name, "/")
		for d := 1; d < len(parts); d++ {
			p := strings.Join(parts[:d], "/")
			if _, ok := have[strings.ToLower(p)]; !ok && strings.TrimSpace(p) != "" {
				have[strings.ToLower(p)] = len(tags)
				tags = append(tags, myTag{Name: p, Virtual: true})
			}
		}
	}
	for i := range tags {
		parts := strings.Split(tags[i].Name, "/")
		tags[i].Depth, tags[i].Leaf = len(parts)-1, strings.TrimSpace(parts[len(parts)-1])
		tags[i].Total = 0
	}
	for i := range tags {
		for j := range tags {
			if strings.EqualFold(tags[j].Name, tags[i].Name) || strings.HasPrefix(strings.ToLower(tags[j].Name), strings.ToLower(tags[i].Name)+"/") {
				tags[i].Total += tags[j].Count
			}
		}
	}
	sort.SliceStable(tags, func(i, j int) bool {
		return tagPathLess(tags[i].Name, tags[j].Name)
	})
	return tags
}

// myTags lists the user's tags: those on entries plus saved ones not used yet.
// With auto-remove on, saved tags nobody uses are dropped as it goes.
func (s *Server) myTags(u *core.User) []myTag {
	counts := s.Store.UserTagCounts(u.ID)
	names := map[string]string{}
	for _, c := range s.Store.TagCounts(u.ID, "") {
		if c.Kind == "mine" {
			names[strings.ToLower(c.Name)] = c.Name
		}
	}
	var keep []string
	for _, t := range u.Settings.SavedTags {
		k := strings.ToLower(t)
		if counts[k] == 0 && u.Settings.AutoPruneTags {
			continue
		}
		keep = append(keep, t)
		if names[k] == "" {
			names[k] = t
		}
	}
	if u.Settings.AutoPruneTags && len(keep) != len(u.Settings.SavedTags) {
		st := u.Settings
		st.SavedTags = keep
		_ = s.Store.SaveUserSettings(u.ID, st)
		u.Settings = st
	}
	var out []myTag
	for k, n := range names {
		out = append(out, myTag{Name: n, Count: counts[k]})
	}
	return tagTree(out)
}

// tagsManage: POST /tags/manage — add, rename / merge, remove your tags,
// remove unused ones, remove a genre or metadata tag, or switch auto-remove.
func (s *Server) tagsManage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	name := strings.TrimSpace(r.FormValue("name"))
	back := "/tags#manage"
	msg := ""
	switch r.FormValue("action") {
	case "add":
		if name == "" || len(name) > 60 {
			redirectMsg(w, r, back, "", "Type a tag name (up to 60 characters)")
			return
		}
		if !hasFold(st.SavedTags, name) {
			st.SavedTags = append(st.SavedTags, name)
		}
		msg = fmt.Sprintf("Added the tag “%s”. Give it to entries from their Edit page or with Select → Add a tag.", name)
	case "rename":
		to := strings.TrimSpace(r.FormValue("to"))
		if to == "" || len(to) > 60 {
			redirectMsg(w, r, back, "", "Type the new name (up to 60 characters)")
			return
		}
		n, err := s.Store.RenameUserTag(u.ID, name, to)
		if err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		for i, t := range st.SavedTags {
			if strings.EqualFold(t, name) {
				st.SavedTags[i] = to
			}
		}
		msg = fmt.Sprintf("Renamed “%s” to “%s” on %d entries", name, to, n)
	case "delete":
		n, err := s.Store.RenameUserTag(u.ID, name, "")
		if err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		var keep []string
		for _, t := range st.SavedTags {
			if !strings.EqualFold(t, name) {
				keep = append(keep, t)
			}
		}
		st.SavedTags = keep
		msg = fmt.Sprintf("Removed the tag “%s” from %d entries", name, n)
	case "prune":
		counts := s.Store.UserTagCounts(u.ID)
		var keep []string
		for _, t := range st.SavedTags {
			if counts[strings.ToLower(t)] > 0 {
				keep = append(keep, t)
			}
		}
		msg = fmt.Sprintf("Removed %d unused tags", len(st.SavedTags)-len(keep))
		st.SavedTags = keep
	case "auto":
		st.AutoPruneTags = r.FormValue("on") == "1"
		msg = map[bool]string{true: "Unused tags are now removed automatically", false: "Unused tags are kept"}[st.AutoPruneTags]
	case "remove-meta":
		kind := r.FormValue("kind")
		n, err := s.Store.RemoveMediaTag(u.ID, kind, name, u.IsAdmin)
		if err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		back = "/tags"
		msg = fmt.Sprintf("Removed “%s” from %d titles", name, n)
		if !u.IsAdmin {
			msg += " (titles other users also track keep it)"
		}
	default:
		redirectMsg(w, r, back, "", "Unknown action")
		return
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if v := r.FormValue("back"); strings.HasPrefix(v, "/tags") {
		if pu, err := url.Parse(v); err == nil && pu.Host == "" {
			back = pu.RequestURI()
		}
	}
	redirectMsg(w, r, back, msg, "")
}
