package web

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Linking a scanned entry to one you already have: the subbed and the dubbed
// folder of a show become one entry, or a folder goes to the entry that has the
// details. Later scans know it belongs there. See core/linked_files.go.

// linkedFiles adds the files of the folders linked to an entry to its own.
// They are listed under the folder's name, which is what tells the versions of
// an episode apart.
func (s *Server) linkedFiles(e *core.Entry, files []MediaFile) []MediaFile {
	links := s.Store.EntryLinks(e.UserID, e.ID)
	if len(links) == 0 {
		return files
	}
	u, err := s.Store.GetUser(e.UserID)
	if err != nil {
		return files
	}
	have := map[string]bool{}
	for _, f := range files {
		have[strings.ToLower(f.Path)] = true
	}
	for _, l := range links {
		if l.Path == "" || !s.pathAllowed(u, l.Path) {
			continue
		}
		more, err := listMediaFiles(l.Path)
		if err != nil {
			continue // a drive that isn't there now: the rest still plays
		}
		for _, f := range more {
			if have[strings.ToLower(f.Path)] {
				continue
			}
			have[strings.ToLower(f.Path)] = true
			f.Rel, f.Index = filepath.Join(l.Label, f.Rel), len(files)
			files = append(files, f)
		}
	}
	return files
}

// linkedFolderName is the real folder of a file at the top of an entry's
// folder, when other files come from elsewhere ("Show (Subbed)" says what they
// are, but isn't part of how the files are listed).
func linkedFolderName(f MediaFile, group []MediaFile) string {
	if f.Path == "" || filepath.Dir(f.Rel) != "." {
		return ""
	}
	dir := filepath.Dir(f.Path)
	for _, o := range group {
		if o.Path != "" && !pathUnder(o.Path, dir) {
			return " " + filepath.Base(dir)
		}
	}
	return ""
}

// linkedPaths are the folders and files linked to an account's entries.
func (s *Server) linkedPaths(u *core.User) scanIgnores {
	x := scanIgnores{keys: map[string]bool{}}
	for _, l := range s.Store.EntryLinks(u.ID, 0) {
		if l.Path != "" {
			x.paths = append(x.paths, l.Path)
		}
	}
	return x
}

// scanLink: POST /local/link-to — the entries in "ids" become part of the entry "to".
func (s *Server) scanLink(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	back := localBack(r.FormValue("back"), "/local/added")
	fail := func(code int, msg string) {
		if wantsJSON(r) {
			writeJSON(w, code, map[string]string{"error": msg})
			return
		}
		redirectMsg(w, r, back, "", msg)
	}
	id, _ := strconv.ParseInt(r.FormValue("to"), 10, 64)
	to, err := s.Store.GetEntry(u.ID, id) // only the person's own
	if err != nil {
		fail(http.StatusBadRequest, "Pick the title to link it to")
		return
	}
	n := 0
	for _, v := range r.Form["ids"] {
		from, err := strconv.ParseInt(v, 10, 64)
		if err != nil || from == to.ID {
			continue
		}
		e, err := s.Store.GetEntry(u.ID, from)
		if err != nil {
			continue
		}
		if err := s.Store.LinkEntry(u.ID, e.ID, to.ID, scanKeysOf(e)...); err != nil {
			if errors.Is(err, core.ErrLinkKinds) || errors.Is(err, core.ErrLinkLocked) {
				fail(http.StatusBadRequest, err.Error())
				return
			}
			core.RecordError("link entries: " + err.Error())
			fail(http.StatusInternalServerError, "That didn't work. Try again.")
			return
		}
		n++
	}
	if n == 0 {
		fail(http.StatusBadRequest, "Pick another title than the one you are linking")
		return
	}
	forgetMediaLists()
	forgetDupCount(u.ID)
	if to, err = s.Store.GetEntry(u.ID, to.ID); err == nil {
		s.ensureDigitalCopy(u, to)
		go s.queueEntryIntros(u, to, false)
	}
	msg := uiText("Linked. Scans know it belongs to this title now.")
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]string{"msg": TText(s.langOf(r), msg), "url": "/entry/" + itoa(id)})
		return
	}
	redirectMsg(w, r, "/entry/"+itoa(id)+"#files", msg, "")
}

// scanUnlink: POST /entry/{id}/links/remove — takes a linked folder or game
// off an entry. The next scan may add it as a title of its own.
func (s *Server) scanUnlink(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := "/entry/" + itoa(e.ID) + "#files"
	id, _ := strconv.ParseInt(r.FormValue("link"), 10, 64)
	if err := s.Store.RemoveEntryLink(u.ID, e.ID, id); err != nil {
		redirectMsg(w, r, back, "", "That isn't linked to this title any more")
		return
	}
	forgetMediaLists()
	redirectMsg(w, r, back, "Unlinked. The next scan can add it as a title of its own.", "")
}
