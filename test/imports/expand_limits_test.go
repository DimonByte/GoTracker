package imports_test

import (
	"archive/zip"
	"bytes"
	"testing"

	"gotracker/internal/imports"
)

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write(data)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A zip inside a zip is opened, but not without end: a crafted archive (one
// that contains itself) must not recurse until the server falls over.
func TestExpandStopsNestedZips(t *testing.T) {
	csv := []byte("title\nOne\n")
	two := zipOf(t, "list.csv", csv)    // a zip with the file
	three := zipOf(t, "inner.zip", two) // one level down
	if got := imports.Expand("x.zip", three); len(got) != 1 || got[0].Name != "list.csv" {
		t.Fatalf("one zip inside another should still open: %v", got)
	}
	deep := two
	for i := 0; i < 6; i++ {
		deep = zipOf(t, "d.zip", deep)
	}
	for _, f := range imports.Expand("deep.zip", deep) {
		if f.Name == "list.csv" {
			t.Fatal("a file seven zips deep was unpacked")
		}
	}
}
