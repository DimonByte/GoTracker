package imports

import (
	"archive/zip"
	"bytes"
	"context"
	"testing"

	"gotracker/internal/core"
)

const malSample = `<?xml version="1.0" encoding="UTF-8" ?>
<myanimelist><myinfo><user_export_type>1</user_export_type></myinfo>
<anime><series_animedb_id>52991</series_animedb_id><series_title><![CDATA[Sousou no Frieren]]></series_title><series_type>TV</series_type><series_episodes>28</series_episodes>
<my_watched_episodes>28</my_watched_episodes><my_start_date>2023-09-29</my_start_date><my_finish_date>2024-03-22</my_finish_date><my_score>10</my_score><my_status>Completed</my_status><my_times_watched>0</my_times_watched><my_comments><![CDATA[]]></my_comments><my_tags><![CDATA[fav]]></my_tags></anime>
<anime><series_animedb_id>1</series_animedb_id><series_title>Cowboy Bebop</series_title><series_episodes>26</series_episodes><my_watched_episodes>5</my_watched_episodes><my_start_date>0000-00-00</my_start_date><my_finish_date>0000-00-00</my_finish_date><my_score>0</my_score><my_status>Watching</my_status></anime>
</myanimelist>`

const yamSample = `media_id,source,media_type,title,image,season_number,episode_number,score,status,notes,start_date,end_date,progress,created_at
1396,tmdb,tv,Breaking Bad,https://img/x.jpg,,,9.5,In progress,,2024-01-01,,0,2024-01-01T00:00:00Z
1396,tmdb,season,Breaking Bad,,1,,,In progress,,,,7,
1396,tmdb,episode,Breaking Bad,,1,1,,,,,2024-01-02,,
1396,tmdb,episode,Breaking Bad,,1,2,,,,,2024-01-02,,
1396,tmdb,episode,Breaking Bad,,1,3,,,,,2024-01-05,,
603,tmdb,movie,The Matrix,,,,8,Completed,great,,2023-05-01,1,
21,mal,anime,One Piece,,,,,Planning,,,,0,
`

const goodreadsSample = `Book Id,Title,Author,Author l-f,Additional Authors,ISBN,ISBN13,My Rating,Average Rating,Publisher,Binding,Number of Pages,Year Published,Original Publication Year,Date Read,Date Added,Bookshelves,Bookshelves with positions,Exclusive Shelf,My Review,Spoiler,Private Notes,Read Count,Owned Copies
234225,Dune,Frank Herbert,"Herbert, Frank",,"=""0441013597""","=""9780441013593""",5,4.27,Ace,Paperback,604,2005,1965,2023/04/02,2022/12/01,"scifi, classics","scifi (#1)",read,,,,1,1
`

const imdbSample = `Const,Your Rating,Date Rated,Title,Original Title,URL,Title Type,IMDb Rating,Runtime (mins),Year,Genres,Num Votes,Release Date,Directors
tt0111161,10,2024-02-01,The Shawshank Redemption,The Shawshank Redemption,https://www.imdb.com/title/tt0111161/,Movie,9.3,142,1994,Drama,3000000,1994-10-14,Frank Darabont
tt0903747,9,2024-02-02,Breaking Bad,Breaking Bad,https://www.imdb.com/title/tt0903747/,TV Series,9.5,49,2008,"Crime, Drama",2000000,2008-01-20,
`

const genericSample = `Name;Type;Status;Rating;Hours played;Finished
Hades;game;completed;9;42;2021-03-01
Skyrim Together;mod;playing;;5;
`

func TestDetectAndParse(t *testing.T) {
	cases := []struct {
		name, data, format string
		n                  int
	}{
		{"animelist.xml", malSample, "mal", 2},
		{"yamtrack.csv", yamSample, "yamtrack", 3},
		{"goodreads_library_export.csv", goodreadsSample, "goodreads", 1},
		{"ratings.csv", imdbSample, "imdb", 2},
		{"games.csv", genericSample, "csv", 2},
	}
	for _, c := range cases {
		files := []File{{c.name, []byte(c.data)}}
		if f := Detect(files); f != c.format {
			t.Errorf("%s: detected %q want %q", c.name, f, c.format)
		}
		items, err := Parse(c.format, files, core.Game)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(items) != c.n {
			t.Errorf("%s: %d items want %d", c.name, len(items), c.n)
		}
	}
	items, _ := Parse("yamtrack", []File{{"y.csv", []byte(yamSample)}}, "")
	bb := items[0]
	if bb.Title != "Breaking Bad" || bb.Progress != 3 || bb.Status != core.Current || bb.Score == nil || *bb.Score != 95 || len(bb.Activity) != 2 {
		t.Errorf("yamtrack tv aggregate wrong: %+v", bb)
	}
	items, _ = Parse("mal", []File{{"a.xml", []byte(malSample)}}, "")
	if items[0].Status != core.Completed || items[0].Progress != 28 || *items[0].Score != 100 || items[1].StartDate != "" {
		t.Errorf("mal parse wrong: %+v", items[0])
	}
	items, _ = Parse("goodreads", []File{{"g.csv", []byte(goodreadsSample)}}, "")
	if items[0].ExtID("isbn") != "9780441013593" || !items[0].Owned || items[0].EndDate != "2023-04-02" {
		t.Errorf("goodreads parse wrong: %+v", items[0])
	}
	items, _ = Parse("csv", []File{{"g.csv", []byte(genericSample)}}, core.Game)
	if items[0].PlaytimeMin != 42*60 || *items[0].Score != 90 || items[1].Type != core.Mod || items[1].Status != core.Current {
		t.Errorf("generic parse wrong: %+v / %+v", items[0], items[1])
	}
}

func (it Item) ExtID(p string) string {
	for _, id := range it.IDs {
		if id.Provider == p {
			return id.ID
		}
	}
	return ""
}

func TestApplyAndRoundTrip(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("bob", "password123", false)
	ctx := context.Background()
	items, _ := Parse("mal", []File{{"a.xml", []byte(malSample)}}, "")
	sum := Apply(ctx, st, nil, items, Options{UserID: u.ID}, nil)
	if sum.Added != 2 {
		t.Fatalf("apply: %s", sum)
	}
	// re-import merges, no duplicates
	sum = Apply(ctx, st, nil, items, Options{UserID: u.ID}, nil)
	if sum.Added != 0 || sum.Skipped != 2 {
		t.Fatalf("re-apply: %s", sum)
	}
	// export zip and import into another user
	var buf bytes.Buffer
	if err := ExportZip(st, u, &buf); err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if len(zr.File) < 3 {
		t.Fatalf("zip has %d files", len(zr.File))
	}
	u2, _ := st.CreateUser("carol", "password123", false)
	files := Expand("backup.zip", buf.Bytes())
	if Detect(files) != "gotracker" {
		t.Fatalf("detect backup: %q", Detect(files))
	}
	items2, err := Parse("gotracker", files, "")
	if err != nil {
		t.Fatal(err)
	}
	sum = Apply(ctx, st, nil, items2, Options{UserID: u2.ID}, nil)
	if sum.Added != 2 {
		t.Fatalf("roundtrip apply: %s", sum)
	}
	list, _, _ := st.ListEntries(core.EntryFilter{UserID: u2.ID, Sort: "title"})
	if len(list) != 2 || list[1].Media.Title != "Sousou no Frieren" || list[1].Score == nil || *list[1].Score != 100 || list[1].Progress != 28 {
		t.Errorf("roundtrip data wrong: %+v", list[1])
	}
	if len(st.ListActivity(u2.ID, 0, 50)) == 0 {
		t.Error("history not restored")
	}
}
