package web

import (
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Episode types: one episode with more than one file ("… S01E01 Subbed.mp4"
// and "… S01E01 Dubbed.mp4"). On the entry page you keep one, or keep both
// under names of your own; the player then switches between them with
// "Episode type", and remembers the type you picked.

// VariantRef points at another file of the same episode.
type VariantRef struct {
	Index int
	Label string
}

var (
	reSeasonFolder = regexp.MustCompile(`(?i)(?:season|series|staffel|saison)\s*(\d{1,2})|^s(\d{1,2})$`)
	reWordSplit    = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	variantWords   = []struct {
		re    *regexp.Regexp
		label string
	}{
		{regexp.MustCompile(`(?i)\b(dub|dubbed|english dub|eng ?dub)\b`), "Dubbed"},
		{regexp.MustCompile(`(?i)\b(sub|subbed|subs|english sub|eng ?sub)\b`), "Subbed"},
		{regexp.MustCompile(`(?i)\b(raw)\b`), "Raw"},
		{regexp.MustCompile(`(?i)\b(uncensored|uncut)\b`), "Uncensored"},
		{regexp.MustCompile(`(?i)\b(censored|tv ?version)\b`), "TV version"},
		{regexp.MustCompile(`(?i)\b(director'?s ?cut)\b`), "Director's cut"},
		{regexp.MustCompile(`(?i)\b(extended)\b`), "Extended"},
		{regexp.MustCompile(`(?i)\b(2160p|4k|uhd)\b`), "4K"},
		{regexp.MustCompile(`(?i)\b(1080p)\b`), "1080p"},
		{regexp.MustCompile(`(?i)\b(720p)\b`), "720p"},
		{regexp.MustCompile(`(?i)\b(480p|sd)\b`), "SD"},
	}
)

// seasonOf finds a file's season: from SxxEyy in its name, else a "Season 2"
// folder, else 1.
func seasonOf(f MediaFile) int {
	base := strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
	if m := reSE.FindStringSubmatch(base); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(f.Rel)), "/") {
		if m := reSeasonFolder.FindStringSubmatch(part); m != nil {
			v := m[1]
			if v == "" {
				v = m[2]
			}
			n, _ := strconv.Atoi(v)
			return n
		}
	}
	return 1
}

// variantKey groups the files of one episode ("" when it has no number).
func variantKey(f MediaFile) string {
	if f.Kind != "video" || f.Episode <= 0 {
		return ""
	}
	return fmt.Sprintf("%d:%d", seasonOf(f), f.Episode)
}

// guessVariantLabel names one file among others of the same episode: a known
// word only it has (Dubbed, Subbed, 1080p…), else its folder, else the words
// only it has, else "Version n".
func guessVariantLabel(f MediaFile, others []MediaFile, n int) string {
	text := func(x MediaFile) string {
		return strings.TrimSuffix(x.Name, filepath.Ext(x.Name)) + " " + filepath.Base(filepath.Dir(x.Rel)) + linkedFolderName(x, append(others, f))
	}
	mine := text(f)
	for _, w := range variantWords {
		if !w.re.MatchString(mine) {
			continue
		}
		shared := false
		for _, o := range others {
			if w.re.MatchString(text(o)) {
				shared = true
				break
			}
		}
		if !shared {
			return w.label
		}
	}
	if d := filepath.Dir(f.Rel); d != "." {
		differs := true
		for _, o := range others {
			if filepath.Dir(o.Rel) == d {
				differs = false
			}
		}
		if differs {
			return filepath.Base(d)
		}
	}
	have := map[string]bool{}
	for _, o := range others {
		for _, w := range reWordSplit.Split(strings.ToLower(strings.TrimSuffix(o.Name, filepath.Ext(o.Name))), -1) {
			have[w] = true
		}
	}
	var own []string
	for _, w := range reWordSplit.Split(strings.TrimSuffix(f.Name, filepath.Ext(f.Name)), -1) {
		if w != "" && !have[strings.ToLower(w)] && len(own) < 3 {
			own = append(own, w)
		}
	}
	if len(own) > 0 {
		return strings.Join(own, " ")
	}
	return fmt.Sprintf("Version %d", n)
}

// variantGroup is one episode with more than one file, for the entry page.
type variantGroup struct {
	Key     string
	Season  int
	Episode int
	Files   []MediaFile
	Decided bool // you already chose (hid one or named them)
}

// annotateVariants marks hidden files and names the types of episodes with
// more than one file. Indexes are not changed, so links stay valid.
func annotateVariants(files []MediaFile, prefs map[string]core.FilePref) []variantGroup {
	byKey := map[string][]int{}
	var order []string
	for i := range files {
		f := &files[i]
		if p, ok := prefs[filepath.ToSlash(f.Rel)]; ok {
			f.Hidden = p.Hidden
		}
		k := variantKey(*f)
		if k == "" {
			continue
		}
		if _, ok := byKey[k]; !ok {
			order = append(order, k)
		}
		byKey[k] = append(byKey[k], i)
	}
	var groups []variantGroup
	for _, k := range order {
		idx := byKey[k]
		if len(idx) < 2 {
			continue
		}
		g := variantGroup{Key: k, Episode: files[idx[0]].Episode, Season: seasonOf(files[idx[0]])}
		var visible []int
		for n, i := range idx {
			f := &files[i]
			var others []MediaFile
			for _, j := range idx {
				if j != i {
					others = append(others, files[j])
				}
			}
			p, ok := prefs[filepath.ToSlash(f.Rel)]
			if ok {
				g.Decided = true
			}
			if ok && p.Label != "" {
				f.Variant = p.Label
			} else {
				f.Variant = guessVariantLabel(*f, others, n+1)
			}
			if !f.Hidden {
				visible = append(visible, i)
			}
		}
		for _, i := range visible {
			for _, j := range visible {
				if i != j {
					files[i].Variants = append(files[i].Variants, VariantRef{files[j].Index, files[j].Variant})
				}
			}
		}
		for _, i := range idx {
			g.Files = append(g.Files, files[i])
		}
		groups = append(groups, g)
	}
	return groups
}

// entryMediaFiles lists an entry's files with your episode-type choices.
func (s *Server) entryMediaFiles(e *core.Entry) ([]MediaFile, []variantGroup, error) {
	files, err := s.entryFileList(e)
	if err != nil {
		return nil, nil, err
	}
	groups := annotateVariants(files, s.Store.FilePrefs(e.ID))
	return files, groups, nil
}

// preferVariant picks, among a file and its other types, the one of the
// type you prefer (or the file itself).
func preferVariant(files []MediaFile, f MediaFile, preferred string) MediaFile {
	if preferred == "" || f.Variant == preferred {
		return f
	}
	for _, v := range f.Variants {
		if strings.EqualFold(v.Label, preferred) && v.Index >= 0 && v.Index < len(files) {
			return files[v.Index]
		}
	}
	return f
}

// entryVariantsPost: POST /entry/{id}/variants — for one episode: keep only
// one file ("keep" = its path), or keep all with names ("label:<path>").
// With "prefer" it only saves the type the player should start with.
func (s *Server) entryVariantsPost(w http.ResponseWriter, r *http.Request) {
	_, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	back := fmt.Sprintf("/entry/%d#files", e.ID)
	if v := r.FormValue("prefer"); r.Form.Has("prefer") {
		_ = s.Store.SetFilePref(e.ID, core.FilePref{Rel: "", Label: strings.TrimSpace(v)})
		if r.Header.Get("Accept") == "application/json" {
			writeJSON(w, 200, map[string]any{"ok": true})
			return
		}
		redirectMsg(w, r, back, "Saved", "")
		return
	}
	key := r.FormValue("key")
	keep := r.FormValue("keep") // a path, or "all"
	var group []MediaFile
	for _, f := range files {
		if variantKey(f) == key && key != "" {
			group = append(group, f)
		}
	}
	if len(group) < 2 {
		redirectMsg(w, r, back, "", "That episode doesn't have more than one file any more")
		return
	}
	scope := r.FormValue("scope") // "all": do the same for every episode with the same types
	apply := func(g []MediaFile, keepRel string, labels map[string]string) {
		for _, f := range g {
			rel := filepath.ToSlash(f.Rel)
			p := core.FilePref{Rel: rel}
			if keepRel == "all" {
				p.Label = strings.TrimSpace(labels[f.Variant])
				if p.Label == "" {
					p.Label = f.Variant
				}
			} else {
				p.Hidden = rel != keepRel
			}
			_ = s.Store.SetFilePref(e.ID, p)
		}
	}
	// names typed for each guessed type ("Subbed" → "Japanese with subtitles")
	labels := map[string]string{}
	for _, f := range group {
		if v := r.FormValue("label:" + filepath.ToSlash(f.Rel)); v != "" {
			labels[f.Variant] = v
		}
	}
	keepVariant := ""
	for _, f := range group {
		if filepath.ToSlash(f.Rel) == keep {
			keepVariant = f.Variant
		}
	}
	n := 1
	if scope == "all" {
		_, groups, err := s.entryMediaFiles(e)
		if err == nil {
			n = 0
			for _, g := range groups {
				kr := keep
				if keep != "all" {
					kr = ""
					for _, f := range g.Files {
						if f.Variant == keepVariant {
							kr = filepath.ToSlash(f.Rel)
						}
					}
					if kr == "" {
						continue // this episode doesn't have that type
					}
				}
				apply(g.Files, kr, labels)
				n++
			}
		}
	} else {
		apply(group, keep, labels)
	}
	msg := "Kept both files"
	if keep != "all" {
		msg = "Kept one file; the other is hidden (it stays on disk)"
	}
	if n > 1 {
		msg += fmt.Sprintf(" for %d episodes", n)
	}
	redirectMsg(w, r, back, msg, "")
}

// entryVariantsReset: POST /entry/{id}/variants/reset — forget the choices.
func (s *Server) entryVariantsReset(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	_, _ = s.Store.DB.Exec(`DELETE FROM file_prefs WHERE entry_id=?`, e.ID)
	redirectMsg(w, r, fmt.Sprintf("/entry/%d#files", e.ID), "Every file is shown again", "")
}

// fileGroups names the group of every file: its episode type (Dubbed,
// Subbed…), else the type of the other files in its folder, so an episode
// that only exists dubbed still sits with the dubbed ones. "" = no groups.
func fileGroups(files []MediaFile) []string {
	out := make([]string, len(files))
	byDir := map[string]string{}
	mixed := map[string]bool{}
	for i, f := range files {
		if f.Variant == "" {
			continue
		}
		out[i] = f.Variant
		d := filepath.Dir(f.Rel)
		if l, ok := byDir[d]; ok && l != f.Variant {
			mixed[d] = true
		}
		byDir[d] = f.Variant
	}
	for i, f := range files {
		if out[i] == "" && f.Kind == "video" {
			if d := filepath.Dir(f.Rel); !mixed[d] {
				out[i] = byDir[d]
			}
		}
	}
	return out
}

// stepInGroup finds the file before (dir -1) or after (dir 1) cur: by
// season and episode when cur has a number, choosing the file of the same
// group (else the type you prefer, else any); by position in the list
// otherwise. -1 when there is none.
func stepInGroup(files []MediaFile, groups []string, cur MediaFile, dir int, preferred string) int {
	if cur.Index < 0 || cur.Index >= len(files) {
		return -1
	}
	if cur.Episode <= 0 || cur.Kind != "video" {
		ck := variantKey(cur)
		for i := cur.Index + dir; i >= 0 && i < len(files); i += dir {
			if f := files[i]; !f.Hidden && (ck == "" || variantKey(f) != ck) {
				return preferVariant(files, f, cur.Variant).Index
			}
		}
		return -1
	}
	key := func(f MediaFile) int { return seasonOf(f)*100000 + f.Episode }
	mine, group := key(cur), groups[cur.Index]
	best := -1
	for _, f := range files {
		if f.Hidden || f.Kind != "video" || f.Episode <= 0 {
			continue
		}
		k := key(f)
		if (dir > 0 && k <= mine) || (dir < 0 && k >= mine) {
			continue
		}
		if best < 0 {
			best = f.Index
			continue
		}
		bk := key(files[best])
		if (dir > 0 && k < bk) || (dir < 0 && k > bk) {
			best = f.Index
			continue
		}
		if k == bk && groupRank(f, groups, group, preferred) < groupRank(files[best], groups, group, preferred) {
			best = f.Index
		}
	}
	return best
}

// groupRank: lower is better — the group you're in, then the type you
// prefer, then files of no group, then the rest.
func groupRank(f MediaFile, groups []string, group, preferred string) int {
	g := groups[f.Index]
	switch {
	case group != "" && g == group:
		return 0
	case preferred != "" && strings.EqualFold(g, preferred):
		return 1
	case g == "":
		return 2
	}
	return 3
}

// playGroup is one group of the player's file list.
type playGroup struct {
	Label string
	Files []MediaFile
	On    bool // the file playing is in it
}

// playlistGroups splits the player's file list by group (only when there is
// more than one); files of no group come last, as "Other files".
func playlistGroups(files []MediaFile, groups []string, cur MediaFile) []playGroup {
	var out []playGroup
	at := map[string]int{}
	for _, f := range files {
		if f.Hidden {
			continue
		}
		g := groups[f.Index]
		n, ok := at[g]
		if !ok {
			n = len(out)
			at[g] = n
			out = append(out, playGroup{Label: g})
		}
		out[n].Files = append(out[n].Files, f)
		if f.Index == cur.Index {
			out[n].On = true
		}
	}
	if n, ok := at[""]; ok && n != len(out)-1 {
		other := out[n]
		out = append(append(out[:n:n], out[n+1:]...), other)
	}
	for i := range out {
		if out[i].Label == "" {
			out[i].Label = "Other files"
		}
		sort.SliceStable(out[i].Files, func(a, b int) bool {
			fa, fb := out[i].Files[a], out[i].Files[b]
			if fa.Episode > 0 && fb.Episode > 0 {
				return seasonOf(fa)*100000+fa.Episode < seasonOf(fb)*100000+fb.Episode
			}
			return fa.Index < fb.Index
		})
	}
	return out
}
