package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// leaver makes an account with a comment, an answer to it and two pictures:
// a screenshot of its own, and a cover another entry uses too.
func leaver(t *testing.T) (c *tclient, st *core.Store, e *core.Entry, id int64, shot, shared string) {
	t.Helper()
	c, st, u := newClient(t)
	e = addTitle(t, st, u, "Shared Show", nil, core.Current, 0)
	o, ou := secondUser(t, c, st, "mika", false)
	theirs := &core.Entry{UserID: ou.ID, MediaID: e.MediaID, Status: core.Current}
	if err := st.SaveEntry(theirs); err != nil {
		t.Fatal(err)
	}
	o.do("POST", "/entry/"+itoa(theirs.ID)+"/comments", url.Values{"body": {"Best show ever"}})
	c.do("POST", "/comments/"+itoa(st.Comments(e.MediaID)[0].ID)+"/reply", url.Values{"body": {"It is"}})
	shot, shared = filepath.Join(st.DataDir, "users", "mika", "screenshots", "a.jpg"), filepath.Join(st.ImagesDir(), "uploads", "both.jpg")
	for _, p := range []string{shot, shared} {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SaveShot(&core.Shot{UserID: ou.ID, EntryID: theirs.ID, Image: "users/mika/screenshots/a.jpg"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveShot(&core.Shot{UserID: ou.ID, Image: "uploads/both.jpg"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveShot(&core.Shot{UserID: u.ID, Image: "uploads/both.jpg"}); err != nil {
		t.Fatal(err)
	}
	return c, st, e, ou.ID, shot, shared
}

func there(p string) bool { _, err := os.Stat(p); return err == nil }

func TestDeleteUserKeepsComments(t *testing.T) {
	c, st, e, id, shot, shared := leaver(t)
	if b := c.do("GET", "/admin", nil).Body.String(); !strings.Contains(b, "mika has posted 1 comment") {
		t.Error("the dialog doesn't say what they leave behind")
	}
	c.do("POST", "/admin/users/"+itoa(id), url.Values{"action": {"delete"}, "comments": {"keep"}, "files": {"keep"}})
	if _, err := st.GetUser(id); err == nil {
		t.Fatal("the account is still there")
	}
	cs := st.Comments(e.MediaID)
	if len(cs) != 2 || cs[0].UserID != 0 || cs[0].User != "Deleted user" || cs[1].ParentID != cs[0].ID {
		t.Fatalf("comments should stay without their author: %+v", cs)
	}
	if !there(shot) || !there(shared) {
		t.Error("files that were to stay are gone")
	}
	for _, p := range []string{"/comments", "/entry/" + itoa(e.ID)} {
		if b := c.do("GET", p, nil).Body.String(); !strings.Contains(b, "Deleted user") || strings.Contains(b, "mika") {
			t.Errorf("%s: wrong name on a kept comment", p)
		}
	}
	// it can still be answered, and nobody is told
	if w := c.do("POST", "/comments/"+itoa(cs[0].ID)+"/reply", url.Values{"body": {"Still true"}}); w.Code >= 400 || len(st.Comments(e.MediaID)) != 3 {
		t.Errorf("answering a deleted user's comment: %d", w.Code)
	}
}

func TestDeleteUserDeletesAll(t *testing.T) {
	c, st, e, id, shot, shared := leaver(t)
	c.do("POST", "/admin/users/"+itoa(id), url.Values{"action": {"delete"}, "comments": {"delete"}, "files": {"delete"}})
	if n := len(st.Comments(e.MediaID)); n != 0 {
		t.Errorf("%d comments left", n)
	}
	if there(shot) {
		t.Error("their screenshot is still on disk")
	}
	if !there(shared) {
		t.Error("deleted a picture someone else uses")
	}
}
