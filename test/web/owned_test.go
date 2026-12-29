package web_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// Owned & inventory lists copies with a filter for each kind of format;
// an entry marked owned without a copy is listed under its format with a
// link to add details, and copies added from local files can be hidden.
func TestOwnedCopyTabs(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title string, owned bool, format string) *core.Entry {
		m := &core.Media{Type: core.Book, Title: title}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, Owned: owned, OwnedFormat: format}
		if err := st.SaveEntry(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	add("Marked Owned Only", true, "")
	paper := add("Has A Paperback", false, "")
	auto := add("Only On My Disk", true, "")
	ebook := add("An Ebook", false, "")
	if err := st.SaveInventory(&core.InventoryItem{UserID: u.ID, EntryID: paper.ID, Format: "Paperback", Quantity: 2}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveInventory(&core.InventoryItem{UserID: u.ID, EntryID: auto.ID, Format: "Digital", Edition: core.AutoLocalEdition, Quantity: 1}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveInventory(&core.InventoryItem{UserID: u.ID, EntryID: ebook.ID, Format: "eBook", Quantity: 1}); err != nil {
		t.Fatal(err)
	}
	page := func(u string) string {
		b := c.do("GET", u, nil).Body.String()
		// leave out the notice about copies whose local files are gone
		if i := strings.Index(b, `class="panel owned-gone"`); i >= 0 {
			if j := strings.Index(b[i:], "</form>"); j >= 0 {
				b = b[:i] + b[i+j:]
			}
		}
		return b
	}

	body := page("/owned") // every copy, of any kind
	for _, want := range []string{"Has A Paperback", "An Ebook", "Only On My Disk", "Marked Owned Only"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page should list %q", want)
		}
	}
	body = page("/owned?show=physical")
	if !strings.Contains(body, "Has A Paperback") || strings.Contains(body, "An Ebook") || strings.Contains(body, "Marked Owned Only") {
		t.Error("the physical filter should list only physical copies")
	}
	for _, want := range []string{"Physical copies", "Digital copies", "Other copies"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing the %q tab", want)
		}
	}
	body = page("/owned?show=digital")
	if !strings.Contains(body, "An Ebook") || !strings.Contains(body, "Only On My Disk") || !strings.Contains(body, "auto-chip") {
		t.Error("digital tab should list the ebook and the automatic copy")
	}
	body = page("/owned?show=digital&auto=hide")
	if strings.Contains(body, "Only On My Disk") || !strings.Contains(body, "An Ebook") {
		t.Error("hiding copies from local files should leave out only the automatic copy")
	}
	body = page("/owned?show=other")
	if !strings.Contains(body, "Marked Owned Only") || !strings.Contains(body, "Add details") {
		t.Error("an entry marked owned without a copy should be under Other, with Add details")
	}
	for f, want := range map[string]string{"Blu-ray": "physical", "Steam": "digital", "Xbox": "other", "": "other", "Xbox Store": "digital", "Hardcover": "physical"} {
		if got := core.CopyKind(f); got != want {
			t.Errorf("CopyKind(%q) = %s, want %s", f, got, want)
		}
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
