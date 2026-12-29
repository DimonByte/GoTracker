package web_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// Owned & inventory: check out and in, move, copy, remove, and undo.
func TestInventoryActions(t *testing.T) {
	c, st, u := newClient(t)
	e := addEntry(t, st, u.ID, "Harbour Lights")
	it := &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: "Blu-ray", Location: "Shelf", Quantity: 1}
	if err := st.SaveInventory(it); err != nil {
		t.Fatal(err)
	}
	bob, _ := st.CreateUser("bob", "bob-pass-12", false)
	be := addEntry(t, st, bob.ID, "Private Reel")
	bi := &core.InventoryItem{UserID: bob.ID, EntryID: be.ID, Format: "DVD", Location: "Hidden drawer", Quantity: 1}
	if err := st.SaveInventory(bi); err != nil {
		t.Fatal(err)
	}
	bulk := func(want int, kv ...string) string {
		t.Helper()
		f := url.Values{}
		for i := 0; i < len(kv); i += 2 {
			f.Set(kv[i], kv[i+1])
		}
		w := c.do("POST", "/inventory/bulk", f)
		if w.Code != want {
			t.Fatalf("%v: status %d (%s), want %d", kv, w.Code, w.Body, want)
		}
		var out struct{ Undo string }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out.Undo
	}
	undo := func(tok string) {
		t.Helper()
		if w := c.do("POST", "/entries/bulk/undo", url.Values{"token": {tok}}); w.Code != 200 {
			t.Fatalf("undo: %d %s", w.Code, w.Body)
		}
	}
	get := func() *core.InventoryItem {
		t.Helper()
		x, err := st.InventoryByID(u.ID, it.ID)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	id := itoa(it.ID)

	bulk(400, "ids", id, "do", "out")                                                                    // nobody named
	bulk(400, "ids", id, "do", "out", "lent_to", "Sam", "lent_at", "2026-05-02", "due_at", "2026-05-01") // back before it left
	bulk(400, "ids", id, "do", "burn")
	bulk(200, "ids", id, "do", "out", "lent_to", "Sam", "lent_at", "2020-05-01", "due_at", "2020-06-01")
	if x := get(); !x.LentOut() || !x.Overdue() || x.LentTo != "Sam" || x.LentAt != "2020-05-01" {
		t.Errorf("checked out: %+v", x)
	}
	if b := c.do("GET", "/owned?state=overdue", nil).Body.String(); !strings.Contains(b, "Harbour Lights") || !strings.Contains(b, "Sam") {
		t.Error("the overdue filter should list it, with who has it")
	}
	events, _ := st.ListHistory(core.HistoryFilter{UserID: u.ID, Limit: 50})
	for _, h := range events {
		if strings.Contains(fmt.Sprintf("%+v", h), "Sam") {
			t.Error("the history shouldn't say who has a copy")
		}
	}
	bulk(200, "ids", id, "do", "in")
	if x := get(); x.LentOut() || x.LentAt != "" || x.DueAt != "" {
		t.Errorf("checked in: %+v", x)
	}

	tok := bulk(200, "ids", id, "do", "place", "value", "Attic")
	if get().Location != "Attic" {
		t.Error("not moved")
	}
	undo(tok)
	if get().Location != "Shelf" {
		t.Error("undo didn't move it back")
	}

	tok = bulk(200, "ids", id, "do", "copy")
	if n := len(st.Inventory(u.ID, e.ID)); n != 2 {
		t.Errorf("%d copies after copying", n)
	}
	undo(tok)
	if n := len(st.Inventory(u.ID, e.ID)); n != 1 {
		t.Errorf("%d copies after undoing it", n)
	}

	tok = bulk(200, "ids", id, "do", "remove")
	if x, _ := st.GetEntry(u.ID, e.ID); x.Owned || len(st.Inventory(u.ID, e.ID)) != 0 {
		t.Error("the last copy is gone, so the title isn't owned any more")
	}
	undo(tok)
	if x, _ := st.GetEntry(u.ID, e.ID); !x.Owned || get().Location != "Shelf" {
		t.Error("undo should bring the copy back under its number")
	}

	// somebody else's copy can't be touched
	theirs := itoa(bi.ID)
	for _, do := range []string{"in", "place", "copy", "remove"} {
		bulk(400, "ids", theirs, "do", do, "value", "Mine now")
	}
	bulk(400, "ids", theirs+",e"+itoa(be.ID), "do", "out", "lent_to", "Sam")
	c.do("POST", "/inventory/"+theirs+"/delete", url.Values{})
	if x, err := st.InventoryByID(bob.ID, bi.ID); err != nil || x.Location != "Hidden drawer" || x.LentOut() {
		t.Errorf("somebody else's copy changed: %+v %v", x, err)
	}
	if strings.Contains(c.do("GET", "/owned", nil).Body.String(), "Hidden drawer") {
		t.Error("the page shows somebody else's copy")
	}
}

// While the vault is locked nobody's name is written down in the open.
func TestLendingNeedsOpenVault(t *testing.T) {
	c, st, u := newClient(t)
	e := addEntry(t, st, u.ID, "Harbour Lights")
	it := &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: "Blu-ray", Quantity: 1}
	if err := st.SaveInventory(it); err != nil {
		t.Fatal(err)
	}
	if err := st.EnableVault(u.ID, "password123"); err != nil {
		t.Fatal(err)
	}
	st.LockVault(u.ID)
	if w := c.do("POST", "/inventory/bulk", url.Values{"ids": {itoa(it.ID)}, "do": {"out"}, "lent_to": {"Sam"}}); w.Code != 400 {
		t.Errorf("checking out with the vault locked: %d", w.Code)
	}
	c.do("POST", fmt.Sprintf("/entry/%d/inventory", e.ID), url.Values{"inv_id": {itoa(it.ID)}, "format": {"Blu-ray"}, "lent_to": {"Sam"}})
	var raw string
	if err := st.DB.QueryRow(`SELECT lent_to FROM inventory WHERE id=?`, it.ID).Scan(&raw); err != nil || raw != "" {
		t.Errorf("stored %q (%v)", raw, err)
	}
}
