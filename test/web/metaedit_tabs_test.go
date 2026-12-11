package web_test

import (
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// The Add page is tabbed, and a game's developers, publishers, DLC and
// the ids it was filled from are saved.
func TestAddPageGameFields(t *testing.T) {
	c, st, u := newClient(t)
	b := c.do("GET", "/manual?type=game", nil).Body.String()
	for _, want := range []string{`data-me-tab="game"`, `id="meProv"`, `name="developers"`, `name="dlc"`} {
		if !strings.Contains(b, want) {
			t.Errorf("the Add page should have %s", want)
		}
	}
	c.do("POST", "/manual", url.Values{"type": {"game"}, "title": {"Test Quest"}, "status": {"planned"},
		"creators": {"Jane Doe (Composer)"}, "developers": {"Studio A, Studio B"}, "publishers": {"Pub Co"},
		"dlc": {"The Lost Isle"}, "modes": {"Single player"}, "ids": {"igdb:1234\n"}})
	es, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID, Type: core.Game})
	if len(es) != 1 {
		t.Fatalf("want 1 game, got %d", len(es))
	}
	m := es[0].Media
	devs := 0
	for _, p := range m.Creators {
		if p.Role == "Developer" {
			devs++
		}
	}
	if devs != 2 || len(m.Creators) != 3 {
		t.Errorf("creators = %+v", m.Creators)
	}
	if len(m.Staff) != 1 || m.Staff[0].Name != "Pub Co" || m.Staff[0].Role != "Publisher" {
		t.Errorf("staff = %+v", m.Staff)
	}
	if m.Extra["dlc"] != "The Lost Isle" || m.Extra["modes"] != "Single player" {
		t.Errorf("extra = %+v", m.Extra)
	}
	if full, err := st.GetEntry(u.ID, es[0].ID); err != nil || full.Media.ExtID("igdb") != "1234" {
		t.Errorf("the igdb id should be kept, ids = %+v", m.IDs)
	}
	// the entry page shows them
	page := c.do("GET", "/entry/"+itoa(es[0].ID), nil).Body.String()
	for _, want := range []string{"Pub Co", "The Lost Isle", "Game modes"} {
		if !strings.Contains(page, want) {
			t.Errorf("entry page should show %q", want)
		}
	}
}

// Play now lists nothing when no files are linked, without failing.
func TestPlayNowEmpty(t *testing.T) {
	c, _, _ := newClient(t)
	w := c.do("GET", "/playnow", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Play now") {
		t.Fatalf("play now: %d", w.Code)
	}
}

func TestCompanyNamesKeepTheirSuffix(t *testing.T) {
	c, st, u := newClient(t)
	c.do("POST", "/manual", url.Values{"type": {"game"}, "title": {"Climb"}, "developers": {"Maddy Makes Games Inc., Extremely OK Games, Ltd."}, "studios": {"Extremely OK Games, Ltd."}})
	es, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID, Type: core.Game})
	if len(es) != 1 {
		t.Fatal("not added")
	}
	var devs []string
	for _, p := range es[0].Media.Creators {
		devs = append(devs, p.Name)
	}
	if strings.Join(devs, "|") != "Maddy Makes Games Inc.|Extremely OK Games, Ltd." {
		t.Errorf("developers = %q", devs)
	}
	if len(es[0].Media.Studios) != 1 {
		t.Errorf("studios = %q", es[0].Media.Studios)
	}
}
