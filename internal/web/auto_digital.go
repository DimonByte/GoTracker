package web

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Automatic digital copies (Settings → Preferences → "Add a Digital copy…"):
// when the files linked to an entry are the whole thing (every episode of a
// show, the book's file, the film), a "Digital" copy is added to Owned &
// Inventory once. Nothing is added twice. When the files go, the Owned page
// asks whether to remove those copies or keep them.

// localComplete reports whether the linked files cover the whole entry.
func (s *Server) localComplete(u *core.User, e *core.Entry) (bool, int) {
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		return false, 0
	}
	files, err := s.entryFileList(e)
	if err != nil {
		return false, 0
	}
	want := map[core.MediaType][]string{core.Movie: {"video"}, core.TV: {"video"}, core.Anime: {"video"}, core.Theatre: {"video"}, core.Course: {"video", "audio", "pdf", "epub"},
		core.Book: {"epub", "pdf", "audio"}, core.Comic: {"comic", "pdf", "epub"}, core.Manga: {"comic", "pdf", "epub"}, core.Fanfic: {"epub", "pdf"},
		core.Music: {"audio"}, core.Podcast: {"audio"}}[e.Media.Type]
	// distinct episodes: "S01E01" and "S05E01" are two episodes (when the
	// show's episode list can't number them through, they count apart)
	n, eps := 0, map[[2]int]bool{}
	for _, f := range files {
		for _, k := range want {
			if f.Kind == k {
				n++
				switch {
				case f.Season > 0 && f.SeasonEp > 0 && f.Episode == f.SeasonEp && f.Season != 1:
					eps[[2]int{f.Season, f.SeasonEp}] = true // not numbered through
				case f.Episode > 0:
					eps[[2]int{0, f.Episode}] = true
				}
			}
		}
	}
	if len(want) == 0 {
		// games, mods, visual novels…: an installed or linked folder doesn't say
		// you own it (a subscription, a demo, a shared PC), so no copy is added
		return false, 0
	}
	if n == 0 {
		return false, 0
	}
	switch e.Media.Type {
	case core.Movie, core.Book, core.Music, core.Fanfic:
		return true, n // one file is the whole thing (a film, a book, an album folder)
	}
	total := e.Media.TotalUnits
	if e.Media.Type.Info().Unit == "" || total == 1 {
		return true, n
	}
	if total <= 0 {
		// how many episodes / volumes there are isn't known: some files
		// don't say you have all of it, so no copy (and no Owned)
		return false, n
	}
	if len(eps) > 0 {
		return len(eps) >= total, n
	}
	return n >= total, n
}

// ensureDigitalCopy adds the Digital copy when the setting is on and the
// files are complete. It reports whether it added one.
func (s *Server) ensureDigitalCopy(u *core.User, e *core.Entry) bool {
	if !u.Settings.AutoDigitalCopy || e == nil || e.Media == nil {
		return false
	}
	for _, it := range s.Store.Inventory(u.ID, e.ID) {
		if strings.EqualFold(it.Format, "Digital") {
			return false
		}
	}
	ok, n := s.localComplete(u, e)
	if !ok {
		return false
	}
	note := "Added automatically: the local files cover the whole entry"
	if n > 1 {
		note = fmt.Sprintf("Added automatically: all %d files are in your local files", n)
	}
	it := &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: "Digital", Edition: core.AutoLocalEdition, Location: e.LocalPath, Quantity: 1,
		Currency: u.Settings.Currency, PurchasedAt: core.Today(), Notes: note}
	if s.Store.SaveInventory(it) != nil {
		return false
	}
	if !e.Owned {
		e.Owned, e.OwnedFormat = true, core.FirstNonEmptyString(e.OwnedFormat, "Digital")
		_ = s.Store.UpdateEntry(e)
	}
	return true
}

// digitalCopyPass checks every entry with local files (after scans, links and
// when the setting is switched on). It returns how many copies it added.
func (s *Server) digitalCopyPass(u *core.User) int {
	if !u.Settings.AutoDigitalCopy {
		return 0
	}
	entries, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Limit: 100000})
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		full, err := s.Store.GetEntry(u.ID, e.ID)
		if err == nil && s.ensureDigitalCopy(u, full) {
			n++
		}
	}
	return n
}

// goneCopy is a Digital copy added from local files whose files are no
// longer there (unlinked, deleted, or on a drive that isn't plugged in), or
// no longer the whole thing.
type goneCopy struct {
	ID, EntryID int64
	Title, Why  string
}

// goneAutoCopies lists the automatic Digital copies whose files have gone.
// i18n: text
func (s *Server) goneAutoCopies(u *core.User, items []*core.InventoryItem) []goneCopy {
	var out []goneCopy
	for _, it := range items {
		if !it.Auto() {
			continue
		}
		e, err := s.Store.GetEntry(u.ID, it.EntryID)
		if err != nil || e.Media == nil {
			continue
		}
		why := ""
		switch {
		case e.LocalPath == "":
			why = "its local files were unlinked"
		default:
			if _, err := os.Stat(e.LocalPath); err != nil {
				why = "its folder can't be found (deleted, moved, or on a drive that isn't connected)"
			} else if files, err := s.entryFileList(e); err != nil || len(files) == 0 {
				why = "its folder has no playable or readable files any more"
			} else if ok, _ := s.localComplete(u, e); !ok {
				why = "its files don't cover every episode / volume (or how many there are isn't known)"
			}
		}
		if why != "" {
			out = append(out, goneCopy{ID: it.ID, EntryID: it.EntryID, Title: it.Title, Why: why})
		}
	}
	return out
}

// ownedGoneCopies: POST /owned/gone-copies — remove the automatic copies
// whose files have gone (do=remove), or keep them as ordinary copies
// that aren't asked about again (do=keep). ids picks some; none = all.
func (s *Server) ownedGoneCopies(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	pick := map[int64]bool{}
	for _, v := range r.Form["id"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			pick[id] = true
		}
	}
	act := r.FormValue("do")
	if act != "remove" && act != "keep" {
		redirectMsg(w, r, "/owned?show=digital", "", "Unknown choice")
		return
	}
	n := 0
	for _, g := range s.goneAutoCopies(u, s.Store.AllInventory(u.ID)) {
		if len(pick) > 0 && !pick[g.ID] {
			continue
		}
		if act == "keep" {
			for _, it := range s.Store.Inventory(u.ID, g.EntryID) {
				if it.ID == g.ID {
					it.Edition = ""
					it.Notes = strings.TrimSpace(it.Notes + "\nKept after its local files went (" + core.Today() + ")")
					_ = s.Store.SaveInventory(it)
				}
			}
		} else {
			s.Store.DeleteInventory(u.ID, g.ID)
			// the entry was owned only through that copy: not owned any more
			if e, err := s.Store.GetEntry(u.ID, g.EntryID); err == nil && e.Owned && len(s.Store.Inventory(u.ID, e.ID)) == 0 && strings.EqualFold(e.OwnedFormat, "Digital") {
				e.Owned, e.OwnedFormat = false, ""
				_ = s.Store.UpdateEntry(e)
			}
		}
		n++
	}
	msg := fmt.Sprintf("Removed %d digital %s", n, plural(n, "copy", "copies"))
	if act == "keep" {
		msg = fmt.Sprintf("Kept %d digital %s", n, plural(n, "copy", "copies"))
	}
	redirectMsg(w, r, "/owned?show=digital", msg, "")
}
