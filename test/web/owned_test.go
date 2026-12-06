package web_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// Owned & Inventory lists a title when it's marked owned or has a copy, shows
// either the titles or the copies, and can hide the copies GoTracker added by
// itself from local files.
func TestOwnedTitlesAndCopies(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title string, owned bool) *core.Entry {
		m := &core.Media{Type: core.Book, Title: title}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, Owned: owned}
		if err := st.SaveEntry(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	flagged := add("Marked Owned Only", true)
	_ = flagged
	copyOnly := add("Has A Paperback", false)
	auto := add("Only On My Disk", true)
	if err := st.SaveInventory(&core.InventoryItem{UserID: u.ID, EntryID: copyOnly.ID, Format: "Paperback", Quantity: 2}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveInventory(&core.InventoryItem{UserID: u.ID, EntryID: auto.ID, Format: "Digital", Edition: core.AutoLocalEdition, Quantity: 1}); err != nil {
		t.Fatal(err)
	}

	body := c.do("GET", "/owned", nil).Body.String()
	for _, want := range []string{"Marked Owned Only", "Has A Paperback", "Only On My Disk", "×2"} {
		if !strings.Contains(body, want) {
			t.Errorf("titles view is missing %q", want)
		}
	}
	if strings.Contains(body, "<th>Edition</th>") {
		t.Error("the titles view shouldn't also show the copies table")
	}

	body = c.do("GET", "/owned?auto=hide", nil).Body.String()
	if strings.Contains(body, "Only On My Disk") || !strings.Contains(body, "Has A Paperback") {
		t.Error("hiding copies from local files should hide only the title whose only copy is automatic")
	}

	body = c.do("GET", "/owned?show=copies", nil).Body.String()
	if !strings.Contains(body, "<th>Edition</th>") || !strings.Contains(body, "auto-chip") {
		t.Error("the copies view should list the copies and mark the automatic one")
	}
}

// Edit entry: ticking Owned can add a copy from one of your inventory
// templates at the same time (e.g. "Bedroom").
func TestOwnedWithTemplate(t *testing.T) {
	c, st, u := newClient(t)
	set := u.Settings
	set.InvTemplates = []core.InvTemplate{{Name: "Bedroom shelf", Format: "Blu-ray", Location: "Bedroom"}}
	if err := st.SaveUserSettings(u.ID, set); err != nil {
		t.Fatal(err)
	}
	m := &core.Media{Type: core.Movie, Title: "Shelf Movie"}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	page := c.do("GET", fmt.Sprintf("/entry/%d", e.ID), nil).Body.String()
	if !strings.Contains(page, `name="owned_tpl"`) || !strings.Contains(page, "Bedroom shelf") {
		t.Fatal("the edit form should offer the templates next to Owned")
	}
	// just marking it owned adds no copy
	c.do("POST", fmt.Sprintf("/entry/%d", e.ID), url.Values{"status": {"planned"}, "owned": {"on"}})
	if n := len(st.Inventory(u.ID, e.ID)); n != 0 {
		t.Fatalf("plain Owned added %d copies", n)
	}
	c.do("POST", fmt.Sprintf("/entry/%d", e.ID), url.Values{"status": {"planned"}, "owned": {"on"}, "owned_tpl": {"0"}})
	inv := st.Inventory(u.ID, e.ID)
	if len(inv) != 1 || inv[0].Location != "Bedroom" || inv[0].Format != "Blu-ray" {
		t.Fatalf("copies: %+v", inv)
	}
	got, _ := st.GetEntry(u.ID, e.ID)
	if !got.Owned || got.OwnedFormat != "Blu-ray" {
		t.Fatalf("owned=%v format=%q", got.Owned, got.OwnedFormat)
	}
}
