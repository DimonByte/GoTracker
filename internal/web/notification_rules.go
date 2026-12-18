package web

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// More notifications, checked by the background loop:
//
//   - "badge": you earned an achievement badge (Stats → Badges);
//   - "stalled": something you're in the middle of hasn't moved in a month
//     (at most three a day, each only once until you touch it again).

var (
	morePassMu    sync.Mutex
	lastBadgePass time.Time
	lastStallPass time.Time
)

func (s *Server) moreNotices() {
	morePassMu.Lock()
	badges := time.Since(lastBadgePass) >= 10*time.Minute
	stall := time.Since(lastStallPass) >= 24*time.Hour
	if badges {
		lastBadgePass = time.Now()
	}
	if stall {
		lastStallPass = time.Now()
	}
	morePassMu.Unlock()
	if !badges && !stall {
		return
	}
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		if badges {
			s.badgeNotices(u)
		}
		if stall {
			s.stalledNotices(u)
		}
	}
}

// badgeNotices tells a user about badges earned since the last check. The
// first check only remembers what they already have.
func (s *Server) badgeNotices(u *core.User) {
	if u.Settings.NoBadges || !notifyWanted(u, "badge") {
		return
	}
	key := "badges_seen:" + strconv.FormatInt(u.ID, 10)
	seen := map[string]bool{}
	raw := s.Store.GetSetting(key)
	first := raw == ""
	if !first {
		_ = json.Unmarshal([]byte(raw), &seen)
	}
	st := s.Store.ComputeStats(u.ID, "")
	x := s.moreStats(u, "", st.LongestStreak)
	seenLower := map[string]bool{}
	for k := range seen {
		seenLower[strings.ToLower(k)] = true
	}
	changed := false
	var fresh []badge
	for _, g := range x.AllBadges {
		for _, b := range g.Badges {
			if b.Earned && !seen[b.Name] && !seenLower[strings.ToLower(b.Name)] { // names once had capitals ("First Movie watched")
				seen[b.Name] = true
				changed = true
				fresh = append(fresh, b)
			}
		}
	}
	if !changed {
		return
	}
	if data, err := json.Marshal(seen); err == nil {
		_ = s.Store.SetSetting(key, string(data))
	}
	if first {
		return
	}
	if len(fresh) > 3 { // a big import: one notification for the lot
		s.notify(u.ID, core.Notification{Kind: "badge", Title: fmt.Sprintf("%d new badges earned", len(fresh)),
			Body: fresh[len(fresh)-1].Name + " and more", Link: "/stats#badges"}, "")
		return
	}
	for _, b := range fresh {
		s.notify(u.ID, core.Notification{Kind: "badge", Title: "Badge earned: " + b.Name, Body: b.Desc, Link: "/stats#badges"}, "badge:"+b.Name)
	}
}

// stalledNotices nudges about titles in progress that haven't been updated
// for 30 days.
func (s *Server) stalledNotices(u *core.User) {
	if !notifyWanted(u, "stalled") {
		return
	}
	es, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Status: core.Current, Sort: "updated", Desc: true, Limit: 500, NoHidden: true})
	if err != nil {
		return
	}
	cut := time.Now().AddDate(0, 0, -30)
	n := 0
	for i := len(es) - 1; i >= 0 && n < 3; i-- { // oldest first
		e := es[i]
		t, err := time.Parse(time.RFC3339, e.UpdatedAt)
		if err != nil {
			t, err = time.Parse("2006-01-02 15:04:05", e.UpdatedAt)
		}
		if err != nil || t.After(cut) || e.Media == nil {
			continue
		}
		days := int(time.Since(t).Hours() / 24)
		ok, _ := s.Store.AddNotification(u.ID, core.Notification{Kind: "stalled", Title: fmt.Sprintf("Still on %s? No progress in %d days", e.Media.Title, days),
			Body: "Carry on, pause or drop it, so your lists stay right.", Link: fmt.Sprintf("/entry/%d", e.ID)},
			fmt.Sprintf("stalled:%d:%s", e.ID, e.UpdatedAt))
		if ok {
			n++
		}
	}
}
