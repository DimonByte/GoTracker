package pcgamingwiki

import (
	"strings"
	"testing"
)

const hl2 = `{{Infobox game
|cover        = Half-Life 2 - cover.jpg
|developers   = 
{{Infobox game/row/developer|Valve Corporation}}
|publishers   = 
{{Infobox game/row/publisher|Sierra Entertainment|2004-2005}}
|engines      = 
{{Infobox game/row/engine|Source|Original|name=Source 2004}}
|release dates= 
{{Infobox game/row/date|Windows|November 16, 2004|ref=<ref>{{Refurl|url=https://example.org|title=x}}</ref>}}
|taxonomy     = 
{{Infobox game/row/taxonomy/modes             | Singleplayer }}
{{Infobox game/row/taxonomy/genres            | FPS, driving}}
{{Infobox game/row/taxonomy/series            | Half-Life }}
|steam appid  = 220
|steam appid side = 219, 323140
}}

{{Introduction
|introduction = x
}}
===Save game data location===
{{Game data|
{{Game data/saves|Steam|{{p|game}}\hl2\save\}}
{{Game data/saves|Windows|{{p|appdata}}\Game\Saves<ref>{{Refcheck|user=A|date=2024}}</ref>}}
}}
{{Game data/config|Windows|{{p|game}}\hl2\cfg\config.cfg}}
`

func TestParsePage(t *testing.T) {
	m := parsePage("Half-Life 2", hl2)
	if m.Year != 2004 || m.ReleaseDate != "2004-11-16" {
		t.Fatalf("date: %d %q", m.Year, m.ReleaseDate)
	}
	if len(m.Studios) != 1 || m.Studios[0] != "Valve Corporation" {
		t.Fatalf("studios: %v", m.Studios)
	}
	if m.Extra["engine"] != "Source" || m.Extra["modes"] != "Singleplayer" || m.Extra["series"] != "Half-Life" {
		t.Fatalf("extra: %v", m.Extra)
	}
	if len(m.Genres) != 2 || m.Genres[0] != "FPS" {
		t.Fatalf("genres: %v", m.Genres)
	}
	if !strings.HasSuffix(m.CoverURL, "/Special:FilePath/Half-Life_2_-_cover.jpg") {
		t.Fatalf("cover: %q", m.CoverURL)
	}
	want := `Steam: <game folder>\hl2\save\` + "\n" + `Windows: %APPDATA%\Game\Saves`
	if m.Extra["save_location"] != want {
		t.Fatalf("saves: %q", m.Extra["save_location"])
	}
	if m.Extra["config_location"] != `Windows: <game folder>\hl2\cfg\config.cfg` {
		t.Fatalf("config: %q", m.Extra["config_location"])
	}
}
