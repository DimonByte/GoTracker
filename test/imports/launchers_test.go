package imports_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	. "gotracker/internal/imports"

	_ "modernc.org/sqlite"
)

func makeDB(t *testing.T, stmts ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.db")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestAmazonAndItch(t *testing.T) {
	g, err := ScanAmazon(makeDB(t, `CREATE TABLE DbSet(Id TEXT, ProductTitle TEXT, InstallDirectory TEXT, Installed INTEGER)`,
		`INSERT INTO DbSet VALUES('amzn1.x','Fallout 3','C:\Games\Fallout 3',1),('amzn1.y','Gone','',0)`))
	if err != nil || len(g) != 1 || g[0].ID != "amzn1.x" || g[0].Store != "Amazon" || g[0].InstallTo == "" {
		t.Fatalf("%v %+v", err, g)
	}
	g, err = ScanItch(makeDB(t, `CREATE TABLE caves(id TEXT, game_id INTEGER, install_location_id TEXT, install_folder_name TEXT)`,
		`CREATE TABLE games(id INTEGER, title TEXT, classification TEXT)`, `CREATE TABLE install_locations(id TEXT, path TEXT)`,
		`INSERT INTO caves VALUES('c1',7,'l','celeste-classic'),('c2',8,'l','a-tool')`,
		`INSERT INTO games VALUES(7,'Celeste Classic','game'),(8,'A tool','tool')`, `INSERT INTO install_locations VALUES('l','D:\itch')`))
	if err != nil || len(g) != 1 || g[0].ID != "c1" || filepath.Base(g[0].InstallTo) != "celeste-classic" {
		t.Fatalf("%v %+v", err, g)
	}
}

func TestXboxGame(t *testing.T) {
	// Microsoft's own, well-known publisher id
	if id := PublisherID("CN=Microsoft Corporation, O=Microsoft Corporation, L=Redmond, S=Washington, C=US"); id != "8wekyb3d8bbwe" {
		t.Fatal(id)
	}
	root := t.TempDir()
	c := filepath.Join(root, "Halo", "Content")
	if err := os.MkdirAll(c, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := `<?xml version="1.0"?><Game><Identity Name="Microsoft.Halo" Publisher="CN=Microsoft Corporation, O=Microsoft Corporation, L=Redmond, S=Washington, C=US"/><ExecutableList><Executable Name="h.exe" Id="Halo"/></ExecutableList><ShellVisuals DefaultDisplayName="Halo Infinite"/></Game>`
	if err := os.WriteFile(filepath.Join(c, "MicrosoftGame.config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	g := ScanXbox(root)
	if len(g) != 1 || g[0].Name != "Halo Infinite" || g[0].ID != "Microsoft.Halo_8wekyb3d8bbwe!Halo" {
		t.Fatalf("%+v", g)
	}
}
