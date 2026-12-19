package core_test

import (
	"testing"
	"time"

	. "gotracker/internal/core"
)

func TestWatchOrdersTiersBacklog(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("alice", "password123", true)
	bob, _ := st.CreateUser("bob", "password123", false)
	var ids []int64
	for _, title := range []string{"Show", "Show 2", "Show Movie"} {
		m := &Media{Type: Anime, Title: title, TotalUnits: 12}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &Entry{UserID: u.ID, MediaID: m.ID, Status: Planned}
		if err := st.UpdateEntry(e); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ID)
	}
	// someone else's title can't be put in your order or tier list
	om := &Media{Type: Anime, Title: "Other"}
	_ = st.SaveMedia(om)
	oe := &Entry{UserID: bob.ID, MediaID: om.ID, Status: Planned}
	_ = st.UpdateEntry(oe)

	id, err := st.SaveWatchOrder(u.ID, WatchOrder{Name: "Show", Items: []int64{ids[2], ids[0], oe.ID, ids[1], ids[0]}})
	if err != nil {
		t.Fatal(err)
	}
	w := st.WatchOrderFor(u.ID, ids[1])
	if w == nil || w.ID != id || len(w.Items) != 3 || w.Items[0] != ids[2] {
		t.Fatalf("watch order = %+v", w)
	}
	if st.WatchOrderFor(bob.ID, ids[1]) != nil {
		t.Fatal("another user sees the order")
	}
	// a title moves to a new order and leaves the old one (which, left with
	// one title, goes away)
	if _, err := st.SaveWatchOrder(u.ID, WatchOrder{Items: []int64{ids[0], ids[1]}}); err != nil {
		t.Fatal(err)
	}
	if n := len(st.WatchOrders(u.ID)); n != 1 {
		t.Fatalf("orders = %d, want 1", n)
	}
	if _, err := st.SaveWatchOrder(u.ID, WatchOrder{Items: []int64{ids[0]}}); err == nil {
		t.Fatal("one-title order accepted")
	}

	if err := st.SetTierRow(u.ID, "S", []int64{ids[1], ids[0], oe.ID}); err != nil {
		t.Fatal(err)
	}
	tr := st.Tiers(u.ID)
	if len(tr) != 2 || tr[ids[1]].Tier != "S" || tr[ids[1]].Pos != 0 || tr[ids[0]].Pos != 1 {
		t.Fatalf("tiers = %+v", tr)
	}
	if err := st.SetTierRow(u.ID, "Z", ids); err == nil {
		t.Fatal("unknown tier accepted")
	}
	_ = st.SetTierRow(u.ID, "", []int64{ids[0]})
	if _, ok := st.Tiers(u.ID)[ids[0]]; ok {
		t.Fatal("still on the tier list")
	}

	if err := st.KeepBacklog(u.ID, ids[2], time.Now().AddDate(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if st.KeepBacklog(u.ID, oe.ID, time.Now()) == nil {
		t.Fatal("kept someone else's title")
	}
	if _, ok := st.BacklogKept(u.ID)[ids[2]]; !ok {
		t.Fatal("keep not saved")
	}

	// on this day: earlier years only
	today := time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local)
	for _, day := range []string{"2024-12-18", "2025-12-18", "2026-12-18", "2025-12-17"} {
		_, _ = st.DB.Exec(`INSERT INTO activity(user_id,entry_id,media_id,day,kind,amount,minutes,detail,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			u.ID, ids[0], 0, day, "progress", 1, 0, "0 → 1", day+"T10:00:00Z")
	}
	got := st.ActivityOnThisDay(u.ID, today)
	if len(got) != 2 || got[0].Day[:4] != "2025" || got[1].Day[:4] != "2024" {
		t.Fatalf("on this day = %+v", got)
	}
}
