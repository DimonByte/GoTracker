package imports_test

import (
	. "gotracker/internal/imports"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanSteamAndEpic(t *testing.T) {
	root := t.TempDir()
	steam := filepath.Join(root, "Steam")
	lib2 := filepath.Join(root, "Games2")
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(steam, "steamapps"), 0o750))
	must(os.MkdirAll(filepath.Join(lib2, "steamapps"), 0o750))
	vdf := `"libraryfolders"
{
	"0" { "path"		"` + strings.ReplaceAll(steam, `\`, `\\`) + `" }
	"1" { "path"		"` + strings.ReplaceAll(lib2, `\`, `\\`) + `" }
}`
	must(os.WriteFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf"), []byte(vdf), 0o600))
	acf := func(id, name, dir string) string {
		return "\"AppState\"\n{\n\t\"appid\"\t\t\"" + id + "\"\n\t\"name\"\t\t\"" + name + "\"\n\t\"installdir\"\t\t\"" + dir + "\"\n}\n"
	}
	must(os.WriteFile(filepath.Join(steam, "steamapps", "appmanifest_620.acf"), []byte(acf("620", "Portal 2", "Portal 2")), 0o600))
	must(os.WriteFile(filepath.Join(lib2, "steamapps", "appmanifest_367520.acf"), []byte(acf("367520", "Hollow Knight", "Hollow Knight")), 0o600))
	must(os.WriteFile(filepath.Join(lib2, "steamapps", "appmanifest_228980.acf"), []byte(acf("228980", "Steamworks Common Redistributables", "Steamworks Shared")), 0o600))

	games, err := ScanSteam(steam)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 2 || games[0].Name != "Hollow Knight" || games[1].ID != "620" {
		t.Fatalf("steam: %+v", games)
	}
	if want := filepath.Join(lib2, "steamapps", "common", "Hollow Knight"); games[0].InstallTo != want {
		t.Fatalf("install folder %q, want %q", games[0].InstallTo, want)
	}

	epic := filepath.Join(root, "Manifests")
	must(os.MkdirAll(epic, 0o750))
	must(os.WriteFile(filepath.Join(epic, "a.item"), []byte(`{"DisplayName":"Celeste","InstallLocation":"D:\\Epic\\Celeste","AppName":"Salt","AppCategories":["public","games","applications"]}`), 0o600))
	must(os.WriteFile(filepath.Join(epic, "b.item"), []byte(`{"DisplayName":"Unreal Engine plugin","InstallLocation":"D:\\x","AppName":"Plug","AppCategories":["plugins"]}`), 0o600))
	eg, err := ScanEpic(epic)
	if err != nil || len(eg) != 1 || eg[0].Name != "Celeste" || eg[0].ID != "Salt" {
		t.Fatalf("epic: %+v err %v", eg, err)
	}
}
