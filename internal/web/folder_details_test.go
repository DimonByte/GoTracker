package web

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gotracker/internal/core"
)

// A folder ticked "Only this computer's details" fills new entries from the
// files themselves, and the nearest folder decides.
func TestTickedFolderUsesItsOwnDetails(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()
	inner := filepath.Join(root, "Look up")
	if err := os.MkdirAll(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting("media_roots", root+"\n"+inner)
	s, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	s.saveRootOptions(nil, []string{root})
	if !s.localOnlyPath(filepath.Join(root, "a.epub")) || s.localOnlyPath(filepath.Join(inner, "a.epub")) || s.localOnlyPath(t.TempDir()) {
		t.Fatal("the wrong folders count as ticked")
	}

	book := filepath.Join(root, "file-01.epub")
	f, err := os.Create(book)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, body := range map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>`,
		"c.opf":                  `<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>The Quiet Harbour</dc:title><dc:creator>Ann Example</dc:creator></metadata></package>`,
	} {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = z.Close()
	_ = f.Close()

	u, _ := st.CreateUser("reader", "password123", true)
	done := make(chan struct{})
	s.Jobs.Start(u.ID, "add", func(ctx context.Context, j *core.Job) error {
		defer close(done)
		s.addLocalItems(ctx, u, core.Book, []string{book}, true, false, j)
		return nil
	})
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("still adding")
	}
	es, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID, Type: core.Book})
	if len(es) != 1 || es[0].Media.Title != "The Quiet Harbour" || len(es[0].Media.Creators) == 0 || es[0].LocalPath != book {
		t.Fatalf("added: %+v", es)
	}
}
