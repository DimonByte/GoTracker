package imports_test

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/imports"
)

func parseAuto(t *testing.T, want string, files ...File) []Item {
	t.Helper()
	if got := Detect(files); got != want {
		t.Fatalf("detected %q, want %q", got, want)
	}
	items, err := Parse(want, files, "")
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestKindleClippings(t *testing.T) {
	txt := "FeffThe Hobbit (J. R. R. Tolkien)\r\n- Your Highlight on page 12 | Location 170-171 | Added on Monday, June 5, 2023 10:01:02 PM\r\n\r\nIn a hole in the ground there lived a hobbit.\r\n==========\r\n" +
		"The Hobbit (J. R. R. Tolkien)\r\n- Your Note on page 12 | Added on Sunday, 4 June 2023 09:00:00\r\n\r\nLovely start\r\n==========\r\n" +
		"The Hobbit (J. R. R. Tolkien)\r\n- Your Bookmark on page 30 | Added on Tuesday, June 6, 2023 8:00:00 AM\r\n\r\n\r\n==========\r\n"
	items := parseAuto(t, "kindle", File{Name: "documents/My Clippings.txt", Data: []byte(txt)})
	if len(items) != 1 {
		t.Fatalf("got %d books", len(items))
	}
	b := items[0]
	if b.Title != "The Hobbit" || b.Type != core.Book || len(b.Creators) != 1 || b.Creators[0] != "J. R. R. Tolkien" {
		t.Fatalf("book: %+v", b)
	}
	if b.StartDate != "2023-06-04" {
		t.Fatalf("start %q", b.StartDate)
	}
	if !strings.Contains(b.Notes, "“In a hole in the ground there lived a hobbit.”") || !strings.Contains(b.Notes, "Note: Lovely start") {
		t.Fatalf("notes %q", b.Notes)
	}
}

func TestSpotifyExtendedHistory(t *testing.T) {
	js := `[{"ts":"2024-01-02T10:00:00Z","ms_played":200000,"master_metadata_track_name":"A","master_metadata_album_artist_name":"Daft Punk","master_metadata_album_album_name":"Discovery"},
{"ts":"2024-01-03T10:00:00Z","ms_played":240000,"master_metadata_track_name":"B","master_metadata_album_artist_name":"Daft Punk","master_metadata_album_album_name":"Discovery"},
{"ts":"2024-01-03T11:00:00Z","ms_played":5000,"master_metadata_track_name":"C","master_metadata_album_artist_name":"X","master_metadata_album_album_name":"Skipped"},
{"ts":"2024-01-04T09:00:00Z","ms_played":1800000,"episode_show_name":"Some Podcast"}]`
	items := parseAuto(t, "spotify", File{Name: "Spotify Extended Streaming History/Streaming_History_Audio_2024.json", Data: []byte(js)})
	if len(items) != 2 {
		t.Fatalf("got %d: %+v", len(items), items)
	}
	if items[0].Title != "Discovery" || items[0].Type != core.Music || items[0].PlaytimeMin != 7 || items[0].StartDate != "2024-01-02" || items[0].EndDate != "2024-01-03" || len(items[0].Activity) != 2 {
		t.Fatalf("album: %+v", items[0])
	}
	if items[1].Type != core.Podcast || items[1].Title != "Some Podcast" {
		t.Fatalf("podcast: %+v", items[1])
	}
}

func TestRYMAndDiscogs(t *testing.T) {
	rym := "RYM Album,First Name,Last Name,First Name localized,Last Name localized,Title,Release_Date,Rating,Ownership,Purchase Date,Media Type,Review\n" +
		"123,,Radiohead,,,OK Computer,1997,10,o,,CD,Great\n"
	items := parseAuto(t, "rym", File{Name: "user_music_export.csv", Data: []byte(rym)})
	if len(items) != 1 || items[0].Creators[0] != "Radiohead" || *items[0].Score != 100 || !items[0].Owned || items[0].OwnedFormat != "CD" || items[0].Year != 1997 {
		t.Fatalf("rym: %+v", items)
	}
	dc := "Catalog#,Artist,Title,Label,Format,Rating,Released,release_id,CollectionFolder,Date Added,Collection Media Condition,Collection Sleeve Condition,Collection Notes\n" +
		"ABC 1,Boards Of Canada (2),Geogaddi,Warp,\"Vinyl, LP, Album\",4,2002,555,Uncategorized,2023-01-01 10:00:00,Mint (M),,\n"
	items = parseAuto(t, "discogs", File{Name: "me-collection-20240101.csv", Data: []byte(dc)})
	if len(items) != 1 || items[0].Creators[0] != "Boards Of Canada" || items[0].OwnedFormat != "Vinyl" || !items[0].Owned || *items[0].Score != 80 {
		t.Fatalf("discogs: %+v", items)
	}
}

func TestLastfmCSVNoHeader(t *testing.T) {
	csv := "Daft Punk,Discovery,One More Time,02 Jan 2024 10:00\nDaft Punk,Discovery,Aerodynamic,02 Jan 2024 10:05\nDaft Punk,Discovery,Digital Love,05 Jan 2024 09:00\n"
	items := parseAuto(t, "lastfmcsv", File{Name: "scrobbles-me.csv", Data: []byte(csv)})
	if len(items) != 1 || items[0].Title != "Discovery" || len(items[0].Activity) != 2 || items[0].Activity[0].Amount != 2 || items[0].EndDate != "2024-01-05" {
		t.Fatalf("lastfm: %+v", items)
	}
}

func TestBackloggdAndText(t *testing.T) {
	bl := "Name,Status,Rating,Platform,Review\nHades,Completed,4.5,PC,So good\nCeleste,Backlog,,Switch,\n"
	items := parseAuto(t, "backloggd", File{Name: "backloggd-export.csv", Data: []byte(bl)})
	if len(items) != 2 || items[0].Status != core.Completed || *items[0].Score != 90 || items[1].Status != core.Planned {
		t.Fatalf("backloggd: %+v", items)
	}
	txt := "# Books\nDune (1965)\n- Hyperion\n\n# Movies\n1. Heat [1995]\n"
	items, err := Parse("txt", []File{{Name: "list.txt", Data: []byte(txt)}}, "")
	if err != nil || len(items) != 3 {
		t.Fatalf("txt: %v %+v", err, items)
	}
	if items[0].Type != core.Book || items[0].Year != 1965 || items[1].Title != "Hyperion" || items[2].Type != core.Movie || items[2].Title != "Heat" || items[2].Year != 1995 {
		t.Fatalf("txt items: %+v", items)
	}
}

func TestXLSXAndNotion(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	put := func(n, s string) { w, _ := z.Create(n); _, _ = w.Write([]byte(s)) }
	put("xl/workbook.xml", `<workbook/>`)
	put("xl/sharedStrings.xml", `<sst><si><t>Title</t></si><si><t>Status</t></si><si><t>Score</t></si><si><t>Arrival</t></si><si><t>Completed</t></si><si><r><t>Dune </t></r><r><t>Part Two</t></r></si><si><t>Planned</t></si><si><t>Finished date</t></si></sst>`)
	put("xl/worksheets/sheet1.xml", `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>7</v></c></row><row r="2"><c r="A2" t="s"><v>3</v></c><c r="B2" t="s"><v>4</v></c><c r="C2"><v>9</v></c><c r="D2"><v>45000</v></c></row><row r="3"><c r="A3" t="s"><v>5</v></c><c r="C3" t="s"><v>6</v></c></row></sheetData></worksheet>`)
	_ = z.Close()
	files := Expand("films.xlsx", buf.Bytes())
	items := parseAuto(t, "xlsx", files...)
	if len(items) != 2 || items[0].Title != "Arrival" || items[0].Status != core.Completed || items[0].EndDate != "2023-03-15" || items[1].Title != "Dune Part Two" {
		t.Fatalf("xlsx: %+v", items)
	}
	nt := "Name,Status,Rating\nArrival,Completed,⭐⭐⭐⭐\n"
	items = parseAuto(t, "notion", File{Name: "Films 0123456789abcdef0123456789abcdef.csv", Data: []byte(nt)})
	if len(items) != 1 || items[0].Score == nil || *items[0].Score != 80 {
		t.Fatalf("notion: %+v", items)
	}
}
