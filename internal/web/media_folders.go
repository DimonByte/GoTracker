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
	Path string
	Type string // "" = every library
}

func (s *Server) mediaFolderRows() []mediaFolderRow {
	types := s.mediaRootTypes()
	var out []mediaFolderRow
	for _, p := range s.mediaRoots() {
		out = append(out, mediaFolderRow{Path: p, Type: string(types[filepath.Clean(p)])})
	}
	return out
}
