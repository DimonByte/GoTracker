package web

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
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
	msg, movedTo := "", ""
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
	case "give": // one more title for a tag, from the tag's page
		e, err := s.Store.GetEntry(u.ID, int64(formInt(r, "title")))
		if err == nil && core.IsEncrypted(e.Notes) {
			redirectMsg(w, r, back, "", "Unlock the vault first")
			return
		}
		if err != nil || name == "" || len(name) > 60 {
			redirectMsg(w, r, back, "", "Pick one of your titles")
			return
		}
		if !hasFold(e.Tags, name) {
			e.Tags, e.Source = append(e.Tags, name), "tags"
			if err := s.Store.SaveEntry(e); err != nil {
				redirectMsg(w, r, back, "", err.Error())
				return
			}
		}
		back, msg = tagURL("mine", name), fmt.Sprintf("Tagged %s", st.DisplayTitle(e.Media))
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
	case "color":
		c := strings.TrimSpace(r.FormValue("color"))
		if st.TagColors == nil {
			st.TagColors = map[string]string{}
		}
		if c == "" || r.FormValue("clear") != "" {
			delete(st.TagColors, strings.ToLower(name))
			msg = fmt.Sprintf("“%s” has no colour of its own now", name)
		} else if reHex.MatchString(c) {
			st.TagColors[strings.ToLower(name)] = strings.ToLower(c)
			msg = fmt.Sprintf("Coloured “%s”", name)
		}
	case "parent":
		parent := strings.Trim(strings.TrimSpace(r.FormValue("parent")), "/")
		leaf := name
		if i := strings.LastIndex(name, "/"); i >= 0 {
			leaf = name[i+1:]
		}
		to := leaf
		if parent != "" {
			to = parent + "/" + leaf
		}
		if strings.EqualFold(parent, name) || strings.HasPrefix(strings.ToLower(parent)+"/", strings.ToLower(name)+"/") {
			redirectMsg(w, r, back, "", "A tag can't go under itself")
			return
		}
		if len(to) > 60 || strings.EqualFold(to, name) {
			redirectMsg(w, r, back, "", "Nothing to change")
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
		if !hasFold(st.SavedTags, to) {
			st.SavedTags = append(st.SavedTags, to)
		}
		if c := st.TagColors[strings.ToLower(name)]; c != "" {
			delete(st.TagColors, strings.ToLower(name))
			st.TagColors[strings.ToLower(to)] = c
		}
		movedTo = to
		msg = fmt.Sprintf("Moved “%s” to “%s” on %d entries", name, to, n)
	case "autotag-add":
		rule := core.AutoTagRule{Field: r.FormValue("field"), Op: r.FormValue("op"), Value: strings.TrimSpace(r.FormValue("value")), Tag: strings.TrimSpace(r.FormValue("tag"))}
		if core.AutoTagNumeric(rule.Field) && rule.Op == "has" {
			rule.Op = "eq"
		}
		if !core.AutoTagNumeric(rule.Field) && (rule.Op == "lt" || rule.Op == "gt") {
			rule.Op = "has"
		}
		if !rule.Valid() || len(st.AutoTags) >= 50 {
			redirectMsg(w, r, "/tags#autotags", "", "Fill in the rule: a number for length, episodes and year, and the tag to give")
			return
		}
		st.AutoTags = append(st.AutoTags, rule)
		if !hasFold(st.SavedTags, rule.Tag) {
			st.SavedTags = append(st.SavedTags, rule.Tag)
		}
		back, msg = "/tags#autotags", fmt.Sprintf("New titles that match get “%s”. Run the rules to tag the titles you have.", rule.Tag)
	case "autotag-del":
		i := formInt(r, "i")
		if i >= 0 && i < len(st.AutoTags) {
			st.AutoTags = append(st.AutoTags[:i], st.AutoTags[i+1:]...)
		}
		back, msg = "/tags#autotags", "Rule removed (the tags it gave stay)"
	case "autotag-run":
		es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000})
		n := 0
		for _, e := range es {
			if core.ApplyAutoTags(st.AutoTags, e) {
				e.Source = "auto-tag"
				if s.Store.SaveEntry(e) == nil {
					n++
				}
			}
		}
		back, msg = "/tags#autotags", fmt.Sprintf("Tagged %d entr%s", n, map[bool]string{true: "y", false: "ies"}[n == 1])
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
	if st.TagDesign != "classic" { // the tag has a page of its own to go back to
		switch r.FormValue("action") {
		case "add", "color":
			back = tagURL("mine", name)
		case "rename":
			back = tagURL("mine", strings.TrimSpace(r.FormValue("to")))
		case "parent":
			back = tagURL("mine", movedTo)
		case "delete":
			back = "/tags?kind=mine"
		}
	}
	if v := r.FormValue("back"); strings.HasPrefix(v, "/tags") {
		if pu, err := url.Parse(v); err == nil && pu.Host == "" {
			back = pu.RequestURI()
		}
	}
	redirectMsg(w, r, back, msg, "")
}

var reHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// autoTagNew gives a just-added entry the tags of the user's rules.
func (s *Server) autoTagNew(e *core.Entry) {
	u, err := s.Store.GetUser(e.UserID)
	if err != nil || len(u.Settings.AutoTags) == 0 {
		return
	}
	tmp := *e
	if tmp.Media == nil {
		if m, err := s.Store.GetMedia(e.MediaID); err == nil && m != nil {
			tmp.Media = m
		}
	}
	tmp.Tags = append([]string(nil), e.Tags...)
	if core.ApplyAutoTags(u.Settings.AutoTags, &tmp) {
		e.Tags = tmp.Tags
		_ = s.Store.SaveEntry(e)
	}
}
