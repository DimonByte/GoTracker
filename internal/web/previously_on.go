package web

import (
	"fmt"
	"strings"
	"time"

	"gotracker/internal/core"
)

// prevOnGap is how long since you last watched before the player shows
// "Previously on" (what you thought of the last episode, your notes).
const prevOnGap = 14 * 24 * time.Hour

// prevOn is the player's "Previously on" card.
type prevOn struct {
	Since   string // "5 weeks"
	Episode int    // the last one you watched (0 = none)
	EpScore *float64
	EpNote  string
	Score   *float64 // your score for the title
	Notes   []prevNote
	Review  string // the start of your notes on the entry
}

type prevNote struct {
	When string // "12:04"
	Text string
	Href string // the player at that moment
}

// previouslyOn returns the card when you come back to a title after more
// than two weeks and there is something to remind you of; nil otherwise.
func (s *Server) previouslyOn(u *core.User, e *core.Entry, now time.Time) *prevOn {
	acts := s.Store.ListActivity(u.ID, e.ID, 1)
	if len(acts) == 0 || len(acts[0].Day) < 10 || e.Progress <= 0 {
		return nil
	}
	last, err := time.ParseInLocation("2006-01-02", acts[0].Day[:10], now.Location())
	if err != nil || now.Sub(last) < prevOnGap {
		return nil
	}
	p := &prevOn{Since: sinceWords(now.Sub(last)), Episode: e.Progress, Score: e.Score}
	if r, ok := s.Store.EpisodeRatings(u.ID, e.ID)[e.Progress]; ok {
		p.EpScore, p.EpNote = r.Score, r.Note
	}
	if shots, err := s.Store.ListShots(core.ShotFilter{UserID: u.ID, EntryID: e.ID, Markers: true, Sort: "new", Limit: 40}); err == nil {
		var notes []*core.Shot
		for _, sh := range shots {
			if sh.Title == "Note" && sh.Description != "" && sh.At >= 0 {
				notes = append(notes, sh)
			}
		}
		for _, v := range s.shotViews(u, notes) {
			p.Notes = append(p.Notes, prevNote{When: v.When, Text: v.Description, Href: v.Play})
			if len(p.Notes) == 3 {
				break
			}
		}
	}
	if !core.IsEncrypted(e.Notes) {
		if r := []rune(strings.TrimSpace(e.Notes)); len(r) > 240 {
			p.Review = strings.TrimSpace(string(r[:240])) + "…"
		} else {
			p.Review = string(r)
		}
	}
	if p.EpScore == nil && p.EpNote == "" && len(p.Notes) == 0 && p.Review == "" && p.Score == nil {
		return nil
	}
	return p
}

// sinceWords: "16 days", "5 weeks", "3 months", "over a year".
// i18n: text
func sinceWords(d time.Duration) string {
	days := int(d.Hours() / 24)
	switch {
	case days < 28:
		return fmt.Sprintf("%d days", days)
	case days < 90:
		return fmt.Sprintf("%d weeks", days/7)
	case days < 365:
		return fmt.Sprintf("%d months", days/30)
	}
	return "over a year"
}
