package web

import (
	"cmp"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Owned & inventory: every copy you own as a row with its number, place and
// state. Filters with counts down the side, and one window each for adding,
// changing and checking out. An entry marked owned without a copy is a row
// too, until its details are added.

// invRow is one row of the table.
type invRow struct {
	*core.InventoryItem
	Key   string // the copy's number, or "e" and the entry's for one without details
	Group string // the heading it starts, when grouped
}

// invStates are the choices under State.
// i18n: text
var invStates = [][2]string{{"here", "Here"}, {"lent", "Lent out"}, {"overdue", "Overdue"}, {"bare", "No details yet"}}

// invFilter is one group of filters: its key in the address and each row's value.
type invFilter struct {
	Key, Name string
	Of        func(*core.InventoryItem) []string
	Label     func(string) string
}

func plainOr(v, none string) []string {
	if core.IsEncrypted(v) {
		return nil
	}
	if v = strings.TrimSpace(v); v == "" {
		return []string{none}
	}
	return []string{v}
}

// invNone is a filter's value for copies that have nothing filled in there.
const invNone = "-"

// i18n: text
func invFilters() []invFilter {
	same := func(none string) func(string) string {
		return func(v string) string {
			if v == invNone {
				return none
			}
			return v
		}
	}
	return []invFilter{
		{"show", "Kind", func(i *core.InventoryItem) []string { return []string{core.CopyKind(i.Format)} }, func(v string) string {
			return map[string]string{"physical": "Physical copies", "digital": "Digital copies", "other": "Other copies"}[v]
		}},
		{"state", "State", func(i *core.InventoryItem) []string {
			switch {
			case i.Bare:
				return []string{"bare"}
			case i.Overdue():
				return []string{"lent", "overdue"}
			case i.LentOut():
				return []string{"lent"}
			}
			return []string{"here"}
		}, func(v string) string {
			for _, x := range invStates {
				if x[0] == v {
					return x[1]
				}
			}
			return v
		}},
		{"type", "Library", func(i *core.InventoryItem) []string { return []string{string(i.Type)} }, func(v string) string { return core.MediaType(v).Info().Name }},
		{"place", "Place", func(i *core.InventoryItem) []string { return plainOr(i.Location, invNone) }, same("No place set")},
		{"format", "Format", func(i *core.InventoryItem) []string { return plainOr(i.Format, invNone) }, same("No format")},
		{"store", "Store", func(i *core.InventoryItem) []string { return plainOr(i.Store, invNone) }, same("No store")},
	}
}

func (s *Server) ownedPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	at := r.URL.Query()
	link := func(kv ...string) template.URL { // the same page with these filters changed
		q := url.Values{}
		for _, k := range []string{"show", "state", "type", "place", "format", "store", "q", "sort", "dir", "group", "auto"} {
			if v := at.Get(k); v != "" {
				q.Set(k, v)
			}
		}
		for i := 0; i+1 < len(kv); i += 2 {
			q.Set(kv[i], kv[i+1])
			if kv[i+1] == "" {
				q.Del(kv[i])
			}
		}
		if len(q) == 0 {
			return "/owned"
		}
		return template.URL("/owned?" + q.Encode()) // #nosec G203 -- produced by url.Values.Encode, so every value is escaped
	}

	every := s.ownedRows(u)
	gone := s.goneAutoCopies(u, every)
	hideAuto, autos := at.Get("auto") == "hide", 0
	search := strings.ToLower(strings.TrimSpace(at.Get("q")))
	var all []*core.InventoryItem
	for _, i := range every {
		if i.Auto() {
			if autos++; hideAuto {
				continue
			}
		}
		if search == "" || invMatches(i, search) {
			all = append(all, i)
		}
	}

	// each group counts what the other groups leave, so a number is what a press gives
	filters := invFilters()
	passes := func(i *core.InventoryItem, except string) bool {
		for _, f := range filters {
			if v := at.Get(f.Key); v != "" && f.Key != except && !slices.Contains(f.Of(i), v) {
				return false
			}
		}
		return true
	}
	var groups []deskGroup
	picked := 0
	for _, f := range filters {
		n := map[string]int{}
		for _, i := range all {
			if passes(i, f.Key) {
				for _, v := range f.Of(i) {
					n[v]++
				}
			}
		}
		on := at.Get(f.Key)
		if on != "" {
			picked++
			if _, ok := n[on]; !ok {
				n[on] = 0 // the picked one stays, so it can be taken off
			}
		}
		var vals []string
		for v := range n {
			vals = append(vals, v)
		}
		switch f.Key {
		case "state", "show": // a fixed order
			order := []string{"physical", "digital", "other", "here", "lent", "overdue", "bare"}
			sort.Slice(vals, func(i, j int) bool { return slices.Index(order, vals[i]) < slices.Index(order, vals[j]) })
		default:
			sort.Slice(vals, func(i, j int) bool {
				if n[vals[i]] != n[vals[j]] {
					return n[vals[i]] > n[vals[j]]
				}
				return strings.ToLower(vals[i]) < strings.ToLower(vals[j])
			})
		}
		if len(vals) < 2 && on == "" {
			continue // one choice filters nothing
		}
		g := deskGroup{Name: f.Name}
		for i, v := range vals {
			x := deskFacet{Name: f.Label(v), N: n[v], On: v == on, Href: link(f.Key, v)}
			if x.Name == "" {
				x.Name = v
			}
			if x.On {
				x.Href = link(f.Key, "")
			}
			if i < 7 {
				g.Items = append(g.Items, x)
			} else {
				g.More, g.MoreOpen = append(g.More, x), g.MoreOpen || x.On
			}
		}
		groups = append(groups, g)
	}

	var keep []*core.InventoryItem
	for _, i := range all {
		if passes(i, "") {
			keep = append(keep, i)
		}
	}
	by, desc := at.Get("sort"), at.Get("dir") == "desc"
	if !slices.Contains([]string{"no", "format", "place", "condition", "bought", "price"}, by) {
		by = "title"
	}
	invSort(keep, by, desc)

	// grouped under headings: by place, format or library
	group := at.Get("group")
	rows := make([]invRow, 0, len(keep))
	for _, i := range keep {
		x := invRow{InventoryItem: i, Key: strconv.FormatInt(i.ID, 10)}
		if i.Bare {
			x.Key = "e" + strconv.FormatInt(i.EntryID, 10)
		}
		rows = append(rows, x)
	}
	groupN := map[string]int{}
	if gi := slices.IndexFunc(filters, func(f invFilter) bool { return f.Key == group }); gi >= 0 && (group == "place" || group == "format" || group == "type") {
		head := func(i *core.InventoryItem) string {
			if v := filters[gi].Of(i); len(v) > 0 {
				return filters[gi].Label(v[0])
			}
			return "Locked"
		}
		sort.SliceStable(rows, func(i, j int) bool {
			return strings.ToLower(head(rows[i].InventoryItem)) < strings.ToLower(head(rows[j].InventoryItem))
		})
		last := ""
		for i := range rows {
			h := head(rows[i].InventoryItem)
			if groupN[h]++; h != last {
				rows[i].Group, last = h, h
			}
		}
	} else {
		group = ""
	}

	// the numbers over the table, for what is listed
	titles, copies, lent, late, bare := map[int64]bool{}, 0, 0, 0, 0
	for _, i := range keep {
		titles[i.EntryID] = true
		copies += max(i.Quantity, 1)
		if i.LentOut() {
			lent++
		}
		if i.Overdue() {
			late++
		}
		if i.Bare {
			bare++
		}
	}
	var clear template.URL
	if picked > 0 || search != "" {
		clear = "/owned"
	}
	sorts := map[string]template.URL{}
	for _, k := range []string{"no", "title", "format", "place", "condition", "bought", "price"} {
		dir := ""
		if k == by && !desc {
			dir = "desc"
		}
		sorts[k] = link("sort", k, "dir", dir)
	}
	toggle := link("auto", "hide")
	if hideAuto {
		toggle = link("auto", "")
	}
	s.render(w, "inventory", s.page(r, "Owned & inventory", "owned", map[string]any{
		"Groups": groups, "Rows": rows, "GroupN": groupN, "Group": group, "Any": len(every) > 0, "Copies": copies, "Titles": len(titles), "Lent": lent, "Late": late, "Bare": bare,
		"Totals": core.InventoryTotals(keep), "Gone": gone, "Autos": autos, "HideAuto": hideAuto, "ToggleAuto": toggle, "Query": at.Get("q"), "Clear": clear,
		"Sorts": sorts, "By": by, "Desc": desc, "Keep": at, "Suggest": s.Store.InventorySuggestions(u.ID), "Today": core.Today(), "AddNow": at.Get("add") == "1",
		"LateURL": link("state", "overdue"), "LentURL": link("state", "lent"), "BareURL": link("state", "bare")}))
}

// ownedRows lists your copies, and the entries marked owned that have none yet.
func (s *Server) ownedRows(u *core.User) []*core.InventoryItem {
	rows := s.Store.AllInventory(u.ID)
	has := map[int64]bool{}
	for _, i := range rows {
		has[i.EntryID] = true
	}
	owned, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Owned: true, Limit: 100000})
	for _, e := range owned {
		if e.Owned && !has[e.ID] {
			rows = append(rows, &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: e.OwnedFormat, Quantity: 1,
				Title: e.Media.Title, Type: e.Media.Type, Cover: e.Cover(), Bare: true})
		}
	}
	return rows
}

// invMatches looks for the words in everything a copy says, and its number.
func invMatches(i *core.InventoryItem, q string) bool {
	if n, err := strconv.ParseInt(strings.TrimPrefix(q, "#"), 10, 64); err == nil && !i.Bare && n == i.ID {
		return true
	}
	hay := i.Title
	for _, v := range []string{i.Format, i.Edition, i.Location, i.Store, i.Condition, i.Notes, i.LentTo} {
		if !core.IsEncrypted(v) {
			hay += "\n" + v
		}
	}
	hay = strings.ToLower(hay)
	for _, w := range strings.Fields(q) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

func invSort(list []*core.InventoryItem, by string, desc bool) {
	text := func(v string) string {
		if core.IsEncrypted(v) {
			return ""
		}
		return strings.ToLower(v)
	}
	price := func(i *core.InventoryItem) float64 {
		if i.Price == nil {
			return -1
		}
		return *i.Price
	}
	slices.SortStableFunc(list, func(a, b *core.InventoryItem) int {
		c := 0
		switch by {
		case "no":
			c = cmp.Compare(a.ID, b.ID)
		case "format":
			c = cmp.Compare(text(a.Format), text(b.Format))
		case "place":
			c = cmp.Compare(text(a.Location), text(b.Location))
		case "condition":
			c = cmp.Compare(text(a.Condition), text(b.Condition))
		case "bought":
			c = cmp.Compare(a.PurchasedAt, b.PurchasedAt)
		case "price":
			c = cmp.Compare(price(a), price(b))
		default:
			c = cmp.Compare(text(a.Title), text(b.Title))
		}
		if desc {
			c = -c
		}
		if c == 0 {
			c = cmp.Compare(text(a.Title), text(b.Title))
		}
		return c
	})
}

// inventoryBulk: POST /inventory/bulk — one change to the ticked rows, or to a
// single one: check out or in, move, set a detail, copy, or remove. Every
// change can be undone for a minute.
func (s *Server) inventoryBulk(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	bad := func(msg string) { writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg}) }
	var items []*core.InventoryItem
	var bare []*core.Entry
	keys := strings.Split(r.FormValue("ids"), ",")
	if len(keys) > 2000 {
		bad("That's too many at once: pick up to 2,000 copies")
		return
	}
	for _, k := range keys {
		if e, ok := strings.CutPrefix(k, "e"); ok {
			id, _ := strconv.ParseInt(e, 10, 64)
			if x, err := s.Store.GetEntry(u.ID, id); err == nil {
				bare = append(bare, x)
			}
			continue
		}
		id, _ := strconv.ParseInt(k, 10, 64)
		if it, err := s.Store.InventoryByID(u.ID, id); err == nil {
			items = append(items, it)
		}
	}
	if len(items)+len(bare) == 0 {
		bad("Pick some copies first")
		return
	}
	do, val := r.FormValue("do"), strings.TrimSpace(r.FormValue("value"))
	if len(val) > 200 {
		bad("That's too long")
		return
	}
	// a name, place or store typed while the vault is locked couldn't be encrypted
	if on, open := s.Store.VaultState(u.ID); on && !open && (do == "out" || do == "place" || do == "store") {
		bad("Unlock the vault first")
		return
	}
	var change func(*core.InventoryItem)
	said := ""
	switch do {
	case "out":
		who, day, due := strings.TrimSpace(r.FormValue("lent_to")), core.NormDate(r.FormValue("lent_at")), core.NormDate(r.FormValue("due_at"))
		if who == "" || len(who) > 200 {
			bad("Type who has it")
			return
		}
		if day == "" {
			day = core.Today()
		}
		if due != "" && due < day {
			bad("It can't be due back before it was lent")
			return
		}
		change, said = func(i *core.InventoryItem) { i.LentTo, i.LentAt, i.DueAt = who, day, due }, "Checked out"
	case "in":
		change, said = func(i *core.InventoryItem) { i.LentTo = "" }, "Checked in"
	case "place":
		change, said = func(i *core.InventoryItem) { i.Location = val }, "Moved"
	case "format":
		change, said = func(i *core.InventoryItem) { i.Format = val }, "Changed"
	case "store":
		change, said = func(i *core.InventoryItem) { i.Store = val }, "Changed"
	case "condition":
		change, said = func(i *core.InventoryItem) { i.Condition = val }, "Changed"
	case "copy", "remove":
	default:
		bad("Unknown action")
		return
	}
	set := &bulkUndoSet{user: u.ID, what: "inventory", owned: map[int64]string{}}
	n := 0
	switch do {
	case "copy":
		if len(items) > 200 {
			bad("Copy up to 200 at a time")
			return
		}
		for _, it := range items {
			cp := *it
			cp.ID, cp.LentTo = 0, ""
			if s.Store.SaveInventory(&cp) == nil {
				set.made = append(set.made, cp.ID)
				n++
			}
		}
		said = "Copied"
	case "remove":
		for _, it := range items {
			set.inv = append(set.inv, it)
			s.Store.DeleteInventory(u.ID, it.ID)
			if f, ok := s.disown(u, it.EntryID); ok {
				set.owned[it.EntryID] = f
			}
			n++
		}
		for _, e := range bare {
			if f, ok := s.disown(u, e.ID); ok {
				set.owned[e.ID] = f
				n++
			}
		}
		said = "Removed"
	default:
		for _, e := range bare { // giving a detail to one that has none makes its copy
			it := &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: e.OwnedFormat, Quantity: 1, Currency: u.Settings.Currency}
			change(it)
			if do != "in" && s.Store.SaveInventory(it) == nil {
				set.made = append(set.made, it.ID)
				n++
			}
		}
		for _, it := range items {
			old := *it
			change(it)
			if s.Store.SaveInventory(it) == nil {
				set.inv = append(set.inv, &old)
				n++
			}
		}
	}
	if n == 0 {
		bad("Nothing to change")
		return
	}
	// the history says that copies changed, never who has them
	first := ""
	if len(items) > 0 {
		if e, err := s.Store.GetEntry(u.ID, items[0].EntryID); err == nil {
			first = e.Media.Title
		}
	} else {
		first = bare[0].Media.Title
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "update", Field: "inventory", Title: first, Detail: fmt.Sprintf("%s %d %s", strings.ToLower(said), n, plural(n, "copy", "copies"))})
	writeJSON(w, http.StatusOK, map[string]any{"ok": fmt.Sprintf("%s %d %s", said, n, plural(n, "copy", "copies")), "undo": keepUndo(set)})
}

// disown takes the Owned mark off an entry whose last copy has gone, and
// returns the format it was marked with.
func (s *Server) disown(u *core.User, entryID int64) (string, bool) {
	e, err := s.Store.GetEntry(u.ID, entryID)
	if err != nil || !e.Owned || len(s.Store.Inventory(u.ID, entryID)) > 0 {
		return "", false
	}
	f := e.OwnedFormat
	e.Owned, e.OwnedFormat, e.Source = false, "", "inventory"
	return f, s.Store.UpdateEntry(e) == nil
}

// undoInventory puts copies back as they were before inventoryBulk.
func (s *Server) undoInventory(u *core.User, set *bulkUndoSet) int {
	n := 0
	for _, id := range set.made {
		s.Store.DeleteInventory(u.ID, id)
		n++
	}
	for _, it := range set.inv {
		if s.Store.PutBackInventory(it) == nil {
			n++
		}
	}
	for id, f := range set.owned {
		if e, err := s.Store.GetEntry(u.ID, id); err == nil {
			e.Owned, e.OwnedFormat, e.Source = true, f, "undo"
			_ = s.Store.UpdateEntry(e)
			if len(set.inv) == 0 {
				n++
			}
		}
	}
	return n
}
