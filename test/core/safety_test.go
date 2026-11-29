package core_test

import (
	. "gotracker/internal/core"
	"path/filepath"
	"testing"
)

func TestSafeJoin(t *testing.T) {
	base := filepath.Join(t.TempDir(), "images")
	for _, bad := range []string{"../x", "a/../../x", "/etc/passwd", `C:\Windows\x`, "a\x00b", ""} {
		if _, err := SafeJoin(base, bad); err == nil {
			t.Errorf("SafeJoin accepted %q", bad)
		}
	}
	if p, err := SafeJoin(base, "covers/ab/c-ab12.jpg"); err != nil || filepath.Dir(filepath.Dir(p)) != filepath.Join(base, "covers") {
		t.Errorf("good path rejected: %v %v", p, err)
	}
	if LogSafe("a\nb\rc") != "a b c" {
		t.Error("LogSafe kept line breaks")
	}
}

func TestAgeRatings(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("ages", "password123", false)
	add := func(title, age string) *Entry {
		m := &Media{Type: Anime, Title: title}
		if age != "" {
			m.AgeRating, m.AgeMin = NormalizeAge(age)
		}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &Entry{UserID: u.ID, MediaID: m.ID, Status: Planned}
		if err := st.UpdateEntry(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	add("Unknown", "")
	add("Kids", "All")
	add("Teen", "PG-13")
	add("Mature", "R - 17+ (violence & profanity)")
	// "All" and "17+" are real ratings: not reported as missing
	for _, is := range st.FindIssues(u.ID, Anime) {
		if is.Kind == "missing-age" && is.Entry.Media.Title != "Unknown" {
			t.Errorf("%s reported as missing an age rating", is.Entry.Media.Title)
		}
	}
	for _, desc := range []bool{false, true} {
		list, _, _ := st.ListEntries(EntryFilter{UserID: u.ID, Sort: "age", Desc: desc})
		if list[len(list)-1].Media.Title != "Unknown" {
			t.Errorf("unknown age should sort last (desc=%v), got %s last", desc, list[len(list)-1].Media.Title)
		}
	}
	list, _, _ := st.ListEntries(EntryFilter{UserID: u.ID, Sort: "age"})
	if list[0].Media.Title != "Kids" || list[2].Media.Title != "Mature" {
		t.Errorf("age order: %s, %s, %s", list[0].Media.Title, list[1].Media.Title, list[2].Media.Title)
	}
	if AgeClass(17, "17+") != "age-mature" || AgeClass(0, "All") != "age-all" || AgeClass(-1, "") != "" {
		t.Error("AgeClass")
	}
}
