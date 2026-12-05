package web

import (
	"fmt"
	"strings"

	"gotracker/internal/core"
)

// Automatic digital copies (Settings → Preferences → "Add a Digital copy…"):
// when the files linked to an entry are the whole thing (every episode of a
// show, the book's file, the film), a "Digital" copy is added to Owned &
// Inventory once. Nothing is added twice, and copies are never removed.

// localComplete reports whether the linked files cover the whole entry.
func (s *Server) localComplete(u *core.User, e *core.Entry) (bool, int) {
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		return false, 0
	}
	files, err := listMediaFiles(e.LocalPath)
	if err != nil {
		return false, 0
	}
	want := map[core.MediaType][]string{core.Movie: {"video"}, core.TV: {"video"}, core.Anime: {"video"}, core.Theatre: {"video"}, core.Course: {"video", "audio", "pdf", "epub"},
		core.Book: {"epub", "pdf", "audio"}, core.Comic: {"comic", "pdf", "epub"}, core.Manga: {"comic", "pdf", "epub"}, core.Fanfic: {"epub", "pdf"},
		core.Music: {"audio"}, core.Podcast: {"audio"}}[e.Media.Type]
	n, eps := 0, map[int]bool{}
	for _, f := range files {
		for _, k := range want {
			if f.Kind == k {
				n++
				if f.Episode > 0 {
					eps[f.Episode] = true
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
	total := e.Media.TotalUnits
	unit := e.Media.Type.Info().Unit != ""
	if !unit || total <= 1 || e.Media.Type == core.Book || e.Media.Type == core.Music || e.Media.Type == core.Fanfic {
		return true, n // one file is the whole thing (a film, a book, an album folder)
	}
	return len(eps) >= total || n >= total, n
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
