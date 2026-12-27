package web

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"

	"gotracker/internal/core"
)

// Media folder settings beyond the list of paths (media_roots):
//   - media_root_types: which library each folder is scanned for (JSON, path →
//     library key; missing or "" = every library, guessed from the files)
//   - media_root_local: the folders (JSON list) whose new entries take their
//     details only from this computer: nothing is looked up online for them
//   - media_excludes: folders and names a scan skips, one per line: a full path
//     ("D:\Movies\Extras") skips that folder; a plain name or pattern
//     ("Trailers", "*sample*") skips any folder or file called that

// mediaRootTypes returns the library chosen for each media folder.
func (s *Server) mediaRootTypes() map[string]core.MediaType {
	out := map[string]core.MediaType{}
	var raw map[string]string
	if json.Unmarshal([]byte(s.Store.GetSetting("media_root_types")), &raw) == nil {
		for p, t := range raw {
			if mt := core.MediaType(t); mt.Valid() {
				out[filepath.Clean(p)] = mt
			}
		}
	}
	return out
}

// localRoots are the media folders ticked "Only this computer's details".
func (s *Server) localRoots() []string {
	var out []string
	_ = json.Unmarshal([]byte(s.Store.GetSetting("media_root_local")), &out)
	return out
}

// localOnlyPath reports whether p is in a media folder whose entries take
// their details from this computer only. The nearest folder decides, so a
// folder inside a ticked one can still look things up.
func (s *Server) localOnlyPath(p string) bool {
	if p == "" {
		return false
	}
	ticked := map[string]bool{}
	for _, r := range s.localRoots() {
		ticked[filepath.Clean(r)] = true
	}
	if len(ticked) == 0 {
		return false
	}
	on, best := false, -1
	for _, r := range s.mediaRoots() {
		if r = filepath.Clean(r); pathUnder(p, r) && len(r) > best {
			on, best = ticked[r], len(r)
		}
	}
	return on
}

// saveRootOptions stores what each media folder is set to; folders that are
// gone drop out.
func (s *Server) saveRootOptions(types map[string]string, localOnly []string) {
	if b, err := json.Marshal(types); err == nil {
		_ = s.Store.SetSetting("media_root_types", string(b))
	}
	if localOnly == nil {
		localOnly = []string{}
	}
	if b, err := json.Marshal(localOnly); err == nil {
		_ = s.Store.SetSetting("media_root_local", string(b))
	}
}

// moveLocalMetaToFolders runs once: "Use only this computer's metadata" was
// one switch per person. Where someone had it on, every media folder is
// ticked, so scans keep doing what they did.
func (s *Server) moveLocalMetaToFolders() {
	if s.Store.GetSetting("media_root_local") != "" {
		return
	}
	var on []string
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		if u.Settings.SyncLocalMeta {
			on = s.mediaRoots()
			break
		}
	}
	if on == nil {
		on = []string{}
	}
	if b, err := json.Marshal(on); err == nil {
		_ = s.Store.SetSetting("media_root_local", string(b))
	}
}

// rootTypeFor is the library chosen for the media folder that holds p ("" when
// the folder takes everything, or p is in none of them).
func (s *Server) rootTypeFor(p string, types map[string]core.MediaType) core.MediaType {
	best, bestLen := core.MediaType(""), -1
	for root, t := range types {
		if pathUnder(p, root) && len(root) > bestLen {
			best, bestLen = t, len(root)
		}
	}
	return best
}

// pathUnder reports whether p is root or inside it (case-insensitive on Windows).
func pathUnder(p, root string) bool {
	p, root = filepath.Clean(p), filepath.Clean(root)
	if runtime.GOOS == "windows" {
		p, root = strings.ToLower(p), strings.ToLower(root)
	}
	if p == root {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(p, strings.TrimSuffix(root, sep)+sep)
}

// mediaExcludes are the exclusion lines, cleaned.
func (s *Server) mediaExcludes() []string {
	var out []string
	for _, l := range strings.Split(s.Store.GetSetting("media_excludes"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// excludedPath reports whether a scan should skip p: it is inside an excluded
// folder, or its name matches an excluded name or pattern.
func excludedPath(p string, excludes []string) bool {
	name := strings.ToLower(filepath.Base(p))
	for _, x := range excludes {
		if filepath.IsAbs(x) || strings.ContainsAny(x, `/\`) {
			if pathUnder(p, x) {
				return true
			}
			continue
		}
		if ok, _ := filepath.Match(strings.ToLower(x), name); ok {
			return true
		}
	}
	return false
}

// fitsLibrary reports whether a scan candidate may be added to library t: a
// folder set to one library only gives that library; otherwise the kind of
// files decides (videos for films and shows, ebooks for books…).
func fitsLibrary(c scanCandidate, t core.MediaType) bool {
	if c.RootType != "" {
		return c.RootType == t
	}
	return kindFits(c.Kind, t)
}

// mediaFolderRow is one media folder as the settings show it.
type mediaFolderRow struct {
	Path  string
	Type  string // "" = every library
	Local bool   // only this computer's details for its new entries
	App   string // "" = a media folder; otherwise whose library it is (appKinds)
}

// appKind is something a row of the folder list can be besides a media folder:
// another program's library, or files whose details are read but which aren't
// scanned for titles.
type appKind struct {
	Key     string // in the form: root_type "app:<key>"
	Setting string // the local source's own setting
	Part    string // for the games' setting: "steam=…;epic=…;gog=…"
	One     bool   // the setting holds one path, not several
}

var appKinds = []appKind{
	{Key: "calibre", Setting: "calibre_library"},
	{Key: "playnite", Setting: "playnite_export", One: true},
	{Key: "steam", Setting: "installed_games_dirs", Part: "steam", One: true},
	{Key: "epic", Setting: "installed_games_dirs", Part: "epic", One: true},
	{Key: "gog", Setting: "installed_games_dirs", Part: "gog", One: true},
	{Key: "nfo", Setting: "nfo_dirs"},
	{Key: "comicinfo", Setting: "comicinfo_dirs"},
	{Key: "epub", Setting: "epub_dirs"},
}

// appFolderRows are the apps' libraries, from the local sources' settings.
func (s *Server) appFolderRows() []mediaFolderRow {
	var out []mediaFolderRow
	for _, k := range appKinds {
		for _, p := range strings.Split(s.Store.GetSetting(k.Setting), ";") {
			p = strings.TrimSpace(p)
			if k.Part != "" {
				name, v, ok := strings.Cut(p, "=")
				if !ok { // a plain folder is Steam's
					name, v = "steam", p
				}
				if !strings.EqualFold(strings.TrimSpace(name), k.Part) {
					continue
				}
				p = strings.TrimSpace(v)
			}
			if p != "" && p != "auto" {
				out = append(out, mediaFolderRow{Path: p, App: k.Key})
			}
		}
	}
	return out
}

// saveAppFolders stores the rows that are an app's library. A kind with no row
// goes back to its usual place (Calibre, the launchers) or to the media
// folders (.nfo, ComicInfo and EPUB files). It returns what couldn't be kept.
func (s *Server) saveAppFolders(rows []mediaFolderRow) (skipped []string) {
	vals := map[string][]string{}
	for _, k := range appKinds {
		n := 0
		for _, r := range rows {
			if r.App != k.Key {
				continue
			}
			if strings.Contains(r.Path, ";") || (k.One && n > 0) { // ";" separates the paths
				skipped = append(skipped, r.Path)
				continue
			}
			n++
			p := r.Path
			if k.Part != "" {
				p = k.Part + "=" + p
			}
			vals[k.Setting] = append(vals[k.Setting], p)
		}
	}
	for _, k := range appKinds {
		_ = s.Store.SetSetting(k.Setting, strings.Join(vals[k.Setting], ";"))
	}
	return skipped
}

// appFolder is the first folder set for an app ("" = none).
func (s *Server) appFolder(key string) string {
	for _, r := range s.appFolderRows() {
		if r.App == key {
			return r.Path
		}
	}
	return ""
}

func (s *Server) mediaFolderRows() []mediaFolderRow {
	types := s.mediaRootTypes()
	local := map[string]bool{}
	for _, r := range s.localRoots() {
		local[filepath.Clean(r)] = true
	}
	var out []mediaFolderRow
	for _, p := range s.mediaRoots() {
		out = append(out, mediaFolderRow{Path: p, Type: string(types[filepath.Clean(p)]), Local: local[filepath.Clean(p)]})
	}
	return out
}
