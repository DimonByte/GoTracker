package core_test

import (
	. "gotracker/internal/core"
	"os"
	"path/filepath"
	"testing"
)

func TestRatingRoundTrip(t *testing.T) {
	for _, rs := range RatingSystems {
		for _, v := range []float64{0, 1, rs.Step, rs.Max} {
			got := rs.ToUser(rs.FromUser(v))
			if rs.Key != "point3" && abs(int(got*10)-int(v*10)) > 1 {
				t.Errorf("%s: %v -> %v", rs.Key, v, got)
			}
		}
	}
	if s := GetRatingSystem("stars5").Format(90); s != "★★★★½" {
		t.Errorf("stars format = %q", s)
	}
}

func TestStoreFlow(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, err := st.CreateUser("alice", "password123", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Authenticate("alice", "password123"); err != nil {
		t.Fatal("auth failed")
	}
	if _, err := st.Authenticate("alice", "wrong"); err == nil {
		t.Fatal("bad password accepted")
	}
	m := &Media{Type: Anime, Title: "Test Show", TotalUnits: 3, Runtime: 24, Genres: []string{"Drama"}}
	m.AddID("anilist", "1", "https://anilist.co/anime/1")
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &Entry{UserID: u.ID, MediaID: m.ID, Status: Planned}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	// progress drives status
	e.Progress = 1
	st.UpdateEntry(e)
	if e.Status != Current || e.StartDate == "" {
		t.Fatalf("expected current with start date, got %s %q", e.Status, e.StartDate)
	}
	e.Progress = 3
	st.UpdateEntry(e)
	if e.Status != Completed || e.EndDate == "" {
		t.Fatalf("expected completed, got %s", e.Status)
	}
	got, _ := st.GetEntry(u.ID, e.ID)
	if got.WatchedMinutes() != 72 {
		t.Errorf("watched minutes = %d", got.WatchedMinutes())
	}
	stats := st.ComputeStats(u.ID, "")
	if stats.TotalCompleted != 1 || stats.TotalMinutes != 72 {
		t.Errorf("stats = %+v", stats)
	}
	hm := st.Heatmap(u.ID, "", 365, 1)
	found := false
	for _, w := range hm {
		for _, d := range w {
			if d.Count > 0 {
				found = true
			}
		}
	}
	if !found {
		t.Error("heatmap empty")
	}
	// duplicates + merge
	m2 := &Media{Type: Anime, Title: "Test Show!", Year: 0}
	st.SaveMedia(m2)
	e2 := &Entry{UserID: u.ID, MediaID: m2.ID, Status: Planned, Notes: "dup"}
	st.UpdateEntry(e2)
	d := st.FindDuplicates(u.ID)
	if len(d) != 1 {
		t.Fatalf("duplicates = %d", len(d))
	}
	if err := st.MergeEntries(u.ID, e.ID, []int64{e2.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetEntry(u.ID, e2.ID); err == nil {
		t.Error("merged entry still exists")
	}
	// backup / check / repair / restore
	p, err := st.Backup("test")
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() == 0 {
		t.Fatal("backup missing")
	}
	if r := st.Check(); !r.OK {
		t.Errorf("check: %v", r.Messages)
	}
	if r := st.Repair(); !r.OK {
		t.Errorf("repair: %v", r.Messages)
	}
	st.DeleteEntry(u.ID, e.ID)
	cp := filepath.Join(dir, "copy.db")
	data, _ := os.ReadFile(p)
	os.WriteFile(cp, data, 0o600)
	if err := st.RestoreFrom(cp); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetEntry(u.ID, e.ID); err != nil {
		t.Error("restore did not bring back the entry")
	}
}

func TestParse(t *testing.T) {
	if ParseStatus("Plan to Watch") != Planned || ParseStatus("On-Hold") != Paused || ParseStatus("currently-reading") != Current {
		t.Error("status parsing")
	}
	if NormDate("2024/03/05") != "2024-03-05" || NormDate("0000-00-00") != "" {
		t.Error("date parsing")
	}
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// Characters that only have the character's picture get the voice actor's
// photo from another source with the same character.
func TestFillActorImages(t *testing.T) {
	cast := []Person{{Name: "Atsumi Tanezaki", Character: "Frieren", Image: "char.jpg"}, {Name: "Kana Ichinose", Character: "Fern", Image: "fern.jpg", ActorImage: "keep.jpg"}, {Name: "Director", Role: "Director"}}
	from := []Person{{Name: "Atsumi Tanezaki", Character: "Frieren", ActorImage: "va.jpg"}, {Name: "Kana Ichinose", Character: "Fern", ActorImage: "other.jpg"}}
	FillActorImages(cast, from)
	if cast[0].ActorImage != "va.jpg" || cast[1].ActorImage != "keep.jpg" || cast[2].ActorImage != "" {
		t.Fatalf("%+v", cast)
	}
}

// A finish date belongs to completed entries: the others are found and the
// date can be cleared without touching anything else.
func TestStrayEndDates(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("dates", "password123", false)
	mk := func(title string, s Status, start, end string) *Entry {
		m := &Media{Type: TV, Title: title}
		_ = st.SaveMedia(m)
		e := &Entry{UserID: u.ID, MediaID: m.ID, Status: s, StartDate: start, EndDate: end}
		if err := st.SaveEntry(e); err != nil { // stored as given, like an import would
			t.Fatal(err)
		}
		return e
	}
	done := mk("Done", Completed, "2025-01-01", "2025-02-01")
	rewatch := mk("Rewatch", Repeating, "2025-01-01", "2025-02-01")
	planned := mk("Planned", Planned, "", "2025-03-01")
	watching := mk("Watching", Current, "2025-03-02", "2025-03-05")
	es, _, _ := st.ListEntries(EntryFilter{UserID: u.ID, StrayEndDate: true})
	if len(es) != 2 {
		t.Fatalf("found %d entries with a stray finish date, want 2", len(es))
	}
	if n := st.ClearStrayEndDates(u.ID, TV); n != 2 {
		t.Fatalf("cleared %d, want 2", n)
	}
	for _, c := range []struct {
		e        *Entry
		end      string
		status   Status
		startKep string
	}{{done, "2025-02-01", Completed, "2025-01-01"}, {rewatch, "2025-02-01", Repeating, "2025-01-01"}, {planned, "", Planned, ""}, {watching, "", Current, "2025-03-02"}} {
		got, _ := st.GetEntry(u.ID, c.e.ID)
		if got.EndDate != c.end || got.Status != c.status || got.StartDate != c.startKep {
			t.Errorf("%s: status %s, start %q, end %q", got.Media.Title, got.Status, got.StartDate, got.EndDate)
		}
	}
}

// Admins can rename and hide built-in libraries and add their own.
func TestCustomLibraries(t *testing.T) {
	defer SetCustomLibraries(nil)
	SetCustomLibraries([]CustomLibrary{
		{Key: "c-light-novels", Name: "Light Novels", Singular: "Light Novel", Unit: "Volumes", Consume: "read", Like: Book},
		{Key: Podcast, Hidden: true},
		{Key: Movie, Name: "Films"},
		{Key: "bad key!", Name: "Nope"},
	})
	ln := MediaType("c-light-novels")
	if !ln.Valid() || ln.Info().Like != Book || ln.Info().Verb != "Reading" || ln.Info().Unit != "Volumes" || !ln.Info().Custom {
		t.Fatalf("custom library: %+v", ln.Info())
	}
	if Movie.Info().Name != "Films" {
		t.Fatalf("renamed built-in: %q", Movie.Info().Name)
	}
	listed := map[MediaType]bool{}
	for _, ti := range AllTypes() {
		listed[ti.Key] = true
	}
	if listed[Podcast] || !Podcast.Valid() || listed["bad key!"] || !listed[Fanfic] || !listed[Theatre] || !listed[Course] {
		t.Fatalf("libraries listed: %v", listed)
	}
}
