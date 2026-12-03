package imports_test

import (
	. "gotracker/internal/imports"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"gotracker/internal/core"
)

func mkdb(t *testing.T, path string, stmts ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func TestCalibre(t *testing.T) {
	dir := t.TempDir()
	mkdb(t, filepath.Join(dir, "metadata.db"),
		`CREATE TABLE books(id INTEGER PRIMARY KEY, title TEXT, pubdate TEXT, path TEXT, has_cover INT, timestamp TEXT)`,
		`CREATE TABLE authors(id INTEGER PRIMARY KEY, name TEXT)`, `CREATE TABLE books_authors_link(id INTEGER PRIMARY KEY, book INT, author INT)`,
		`CREATE TABLE tags(id INTEGER PRIMARY KEY, name TEXT)`, `CREATE TABLE books_tags_link(id INTEGER PRIMARY KEY, book INT, tag INT)`,
		`CREATE TABLE ratings(id INTEGER PRIMARY KEY, rating INT)`, `CREATE TABLE books_ratings_link(id INTEGER PRIMARY KEY, book INT, rating INT)`,
		`CREATE TABLE comments(id INTEGER PRIMARY KEY, book INT, text TEXT)`,
		`CREATE TABLE publishers(id INTEGER PRIMARY KEY, name TEXT)`, `CREATE TABLE books_publishers_link(id INTEGER PRIMARY KEY, book INT, publisher INT)`,
		`CREATE TABLE series(id INTEGER PRIMARY KEY, name TEXT)`, `CREATE TABLE books_series_link(id INTEGER PRIMARY KEY, book INT, series INT)`,
		`CREATE TABLE data(id INTEGER PRIMARY KEY, book INT, format TEXT, name TEXT)`,
		`CREATE TABLE identifiers(id INTEGER PRIMARY KEY, book INT, type TEXT, val TEXT)`,
		`CREATE TABLE custom_columns(id INTEGER PRIMARY KEY, label TEXT, datatype TEXT)`,
		`CREATE TABLE custom_column_1(id INTEGER PRIMARY KEY, book INT, value INT)`,
		`INSERT INTO books VALUES(1,'Dune','1965-08-01','Frank Herbert/Dune (1)',1,'2024-01-02 10:00:00')`,
		`INSERT INTO authors VALUES(1,'Frank Herbert')`, `INSERT INTO books_authors_link VALUES(1,1,1)`,
		`INSERT INTO tags VALUES(1,'Science Fiction')`, `INSERT INTO books_tags_link VALUES(1,1,1)`,
		`INSERT INTO ratings VALUES(1,10)`, `INSERT INTO books_ratings_link VALUES(1,1,1)`,
		`INSERT INTO comments VALUES(1,1,'<p>Desert <b>planet</b>.</p>')`,
		`INSERT INTO data VALUES(1,1,'PDF','Dune - Frank Herbert')`, `INSERT INTO data VALUES(2,1,'EPUB','Dune - Frank Herbert')`,
		`INSERT INTO identifiers VALUES(1,1,'isbn','9780441013593')`,
		`INSERT INTO custom_columns VALUES(1,'read','bool')`, `INSERT INTO custom_column_1 VALUES(1,1,1)`,
	)
	bookDir := filepath.Join(dir, "Frank Herbert", "Dune (1)")
	os.MkdirAll(bookDir, 0o750)
	os.WriteFile(filepath.Join(bookDir, "cover.jpg"), append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 500)...), 0o600) // JPEG magic: covers must really be images
	items, err := ParseCalibre(dir)
	if err != nil || len(items) != 1 {
		t.Fatalf("parse: %v %d", err, len(items))
	}
	it := items[0]
	if it.Status != core.Completed || it.Score == nil || *it.Score != 100 || filepath.Ext(it.LocalPath) != ".epub" || it.ExtID("isbn") == "" || it.CoverFile == "" {
		t.Fatalf("calibre item wrong: %+v", it)
	}
	st, _ := core.Open(t.TempDir())
	defer st.Close()
	u, _ := st.CreateUser("reader", "password123", false)
	sum := Apply(context.Background(), st, nil, items, Options{UserID: u.ID, ImagesDir: st.ImagesDir()}, nil)
	if sum.Added != 1 {
		t.Fatalf("apply %s", sum)
	}
	list, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID})
	if list[0].LocalPath == "" || list[0].Media.CoverLocal == "" || list[0].Media.Description != "Desert planet." {
		t.Errorf("calibre apply wrong: path=%q cover=%q desc=%q", list[0].LocalPath, list[0].Media.CoverLocal, list[0].Media.Description)
	}
	// moved to another library (e.g. Fanfiction), a re-sync finds it there:
	// it is neither moved back nor added a second time
	e, _ := st.GetEntry(u.ID, list[0].ID)
	if err := st.MoveEntryType(u.ID, e, core.Fanfic); err != nil {
		t.Fatal(err)
	}
	again, _ := ParseCalibre(dir)
	sum = Apply(context.Background(), st, nil, again, Options{UserID: u.ID, ImagesDir: st.ImagesDir()}, nil)
	if sum.Added != 0 {
		t.Fatalf("re-sync after moving added a copy: %s", sum)
	}
	list, _, _ = st.ListEntries(core.EntryFilter{UserID: u.ID})
	if len(list) != 1 || list[0].Media.Type != core.Fanfic {
		t.Fatalf("after re-sync: %d entries, type %s", len(list), list[0].Media.Type)
	}
}

func TestYamtrackDB(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite3")
	mkdb(t, p,
		`CREATE TABLE users_user(id INTEGER PRIMARY KEY, username TEXT)`,
		`CREATE TABLE app_item(id INTEGER PRIMARY KEY, media_id TEXT, source TEXT, media_type TEXT, title TEXT, image TEXT, season_number INT, episode_number INT)`,
		`CREATE TABLE app_anime(id INTEGER PRIMARY KEY, item_id INT, user_id INT, score REAL, status TEXT, notes TEXT, progress INT, start_date TEXT, end_date TEXT, repeats INT, created_at TEXT)`,
		`CREATE TABLE app_tv(id INTEGER PRIMARY KEY, item_id INT, user_id INT, score REAL, status TEXT, notes TEXT, created_at TEXT)`,
		`CREATE TABLE app_season(id INTEGER PRIMARY KEY, item_id INT, user_id INT, related_tv_id INT, status TEXT)`,
		`CREATE TABLE app_episode(id INTEGER PRIMARY KEY, item_id INT, related_season_id INT, end_date TEXT)`,
		`INSERT INTO users_user VALUES(1,'alice'),(2,'bob')`,
		`INSERT INTO app_item VALUES(1,'52991','mal','anime','Frieren','https://x/img.jpg',NULL,NULL)`,
		`INSERT INTO app_item VALUES(2,'1396','tmdb','tv','Breaking Bad','',NULL,NULL)`,
		`INSERT INTO app_item VALUES(3,'1396','tmdb','season','Breaking Bad','',1,NULL)`,
		`INSERT INTO app_item VALUES(4,'1396','tmdb','episode','Breaking Bad','',1,1)`,
		`INSERT INTO app_item VALUES(5,'1396','tmdb','episode','Breaking Bad','',1,2)`,
		`INSERT INTO app_anime VALUES(1,1,1,9.5,'Completed','',28,'2023-09-29','2024-03-22',0,'2023-09-29')`,
		`INSERT INTO app_anime VALUES(2,1,2,5,'Dropped','',3,NULL,NULL,0,'2023-09-29')`,
		`INSERT INTO app_tv VALUES(1,2,1,NULL,'In progress','','2024-01-01')`,
		`INSERT INTO app_season VALUES(1,3,1,1,'In progress')`,
		`INSERT INTO app_episode VALUES(1,4,1,'2024-01-02'),(2,5,1,'2024-01-03')`,
	)
	if !IsYamtrackDB(p) {
		t.Fatal("not detected")
	}
	if _, err := ParseYamtrackDB(p, ""); err == nil {
		t.Fatal("expected error asking which user")
	}
	items, err := ParseYamtrackDB(p, "alice")
	if err != nil || len(items) != 2 {
		t.Fatalf("parse: %v %d", err, len(items))
	}
	var anime, tv Item
	for _, it := range items {
		if it.Type == core.Anime {
			anime = it
		} else {
			tv = it
		}
	}
	if anime.Status != core.Completed || *anime.Score != 95 || anime.ExtID("mal") != "52991" {
		t.Errorf("anime wrong: %+v", anime)
	}
	if tv.Progress != 2 || tv.Status != core.Current || len(tv.Activity) != 2 || tv.ExtID("tmdb") != "tv:1396" {
		t.Errorf("tv wrong: %+v", tv)
	}
}

func TestPlaynite(t *testing.T) {
	js := `[{"Id":"a1b2","Name":"Hades","Platforms":"PC (Windows)","Source":"Steam","PluginId":"CB91DFC9-B977-43BF-8E70-55F46E410FAB","GameId":"1145360",
	"Playtime":36000,"CompletionStatus":"Beaten","Favorite":true,"IsInstalled":true,"InstallDirectory":"D:/Games/Hades","ReleaseYear":2020,"UserScore":95,
	"Genres":["Action","Roguelike"],"Developers":"Supergiant Games","LastActivity":"2024-02-03T10:00:00","CoverImage":"","AgeRatings":["ESRB Teen"]},
	{"Id":"c3","Name":"Celeste","CompletionStatus":"Plan to Play","PluginId":"00000000-0000-0000-0000-000000000000","Playtime":null,"Platforms":null}]`
	files := []File{{Name: "playnite-export.json", Data: []byte(js)}}
	if f := Detect(files); f != "playnite" {
		t.Fatalf("detected %q", f)
	}
	items, err := Parse("playnite", files, "")
	if err != nil || len(items) != 2 {
		t.Fatalf("%v %d", err, len(items))
	}
	h := items[0]
	if h.Status != core.Completed || h.PlaytimeMin != 600 || *h.Score != 95 || h.LocalPath != "D:/Games/Hades" || h.ExtID("steam") != "1145360" || !h.Favorite || len(h.Platforms) != 1 {
		t.Errorf("hades wrong: %+v", h)
	}
	if items[1].Status != core.Planned {
		t.Errorf("celeste status %s", items[1].Status)
	}
}
