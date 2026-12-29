package core

import (
	"encoding/json"
	"sort"
	"strings"
)

// GameStore is a shop or launcher a copy of a game can be from.
type GameStore struct {
	Key, Name string
	Words     []string // in a copy's format, or where it was bought
	ID        string   // the outside id its launcher takes ("" = none)
}

var GameStores = []GameStore{
	{"steam", "Steam", []string{"steam"}, "steam"},
	{"epic", "Epic Games", []string{"epic"}, "epic"},
	{"gog", "GOG", []string{"gog"}, "gog"},
	{"ubisoft", "Ubisoft Connect", []string{"ubisoft", "uplay"}, "ubisoft"},
	{"ea", "EA app", []string{"ea app", "ea play", "ea origin"}, ""},
	{"battlenet", "Battle.net", []string{"battle.net", "battlenet", "blizzard"}, ""},
	{"amazon", "Amazon Games", []string{"amazon"}, "amazon"},
	{"itch", "itch.io", []string{"itch"}, "itch"},
	{"xbox", "Xbox", []string{"xbox", "game pass", "microsoft store"}, ""},
	{"playstation", "PlayStation", []string{"playstation", "psn", "ps5", "ps4", "ps3", "ps2", "ps vita"}, ""},
	{"nintendo", "Nintendo", []string{"nintendo", "switch"}, ""},
}

// GameStoreByKey finds a store (nil when there is none).
func GameStoreByKey(key string) *GameStore {
	for i := range GameStores {
		if GameStores[i].Key == key {
			return &GameStores[i]
		}
	}
	return nil
}

// StoreOf is the store an entry's copy is from ("" when it isn't recorded).
func StoreOf(e *Entry) string {
	s := strings.ToLower(e.OwnedFormat)
	for _, g := range GameStores {
		for _, w := range g.Words {
			if strings.Contains(s, w) {
				return g.Key
			}
		}
	}
	return ""
}

// shopWord is what "where it was bought" must say to count as the store: a disc
// bought from Amazon isn't an Amazon Games copy.
func shopWord(w string) string {
	if w == "amazon" {
		return "amazon games"
	}
	return w
}

// storeWhere is the condition for copies from a store: the entry's format or
// one of its copies under Owned. Unknown stores match nothing.
func storeWhere(key string) (string, []any) {
	if key == ManyStores {
		return manyStoresWhere()
	}
	g := GameStoreByKey(key)
	if g == nil {
		return "0", nil
	}
	var or []string
	var args []any
	for _, w := range g.Words {
		or = append(or, "instr(lower(e.owned_format),?)>0",
			"EXISTS(SELECT 1 FROM inventory iv WHERE iv.entry_id=e.id AND (instr(lower(iv.format),?)>0 OR instr(lower(iv.store),?)>0 AND iv.store NOT LIKE 'enc:v1:%'))")
		args = append(args, w, w, shopWord(w))
	}
	return "(" + strings.Join(or, " OR ") + ")", args
}

// platformNames: sites write the same platform in several ways.
var platformNames = map[string][]string{
	"PC":          {"pc", "windows", "win", "pc (microsoft windows)", "microsoft windows", "pc windows"},
	"Mac":         {"mac", "macos", "mac os", "mac os x", "os x", "osx"},
	"Linux":       {"linux", "steamos"},
	"Xbox Series": {"xbox series x|s", "xbox series s/x", "xbox series x/s", "xbox series x", "xbox series"},
	"Switch":      {"nintendo switch", "switch"},
}

// PlatformName is the one name a platform is listed under.
func PlatformName(p string) string {
	low := strings.ToLower(strings.TrimSpace(p))
	for name, all := range platformNames {
		for _, x := range all {
			if low == x {
				return name
			}
		}
	}
	return strings.TrimSpace(p)
}

func platformWhere(p string) (string, []any) {
	names := []string{strings.ToLower(strings.TrimSpace(p))}
	if all, ok := platformNames[PlatformName(p)]; ok {
		names = all
	}
	args := make([]any, len(names))
	for i, n := range names {
		args[i] = n
	}
	return `EXISTS(SELECT 1 FROM json_each(CASE WHEN json_valid(m.platforms) THEN m.platforms ELSE '[]' END) pf WHERE lower(trim(pf.value)) IN (?` + strings.Repeat(",?", len(names)-1) + `))`, args
}

// NameCount is a filter choice and how many titles it has.
type NameCount struct {
	Key, Name string
	N         int
}

// GameFacets lists the stores and platforms of the games in one library, most
// titles first, for its filters.
// i18n: text
func (s *Store) GameFacets(userID int64, t MediaType, adult bool) (stores, platforms []NameCount) {
	ad := ""
	if !adult {
		ad = " AND m.is_adult=0"
	}
	const from = ` FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + ` WHERE e.user_id=? AND m.type=? AND e.visibility<>'hidden'`
	var cols []string
	var args []any
	for _, g := range GameStores {
		w, a := storeWhere(g.Key)
		cols = append(cols, "coalesce(sum(CASE WHEN "+w+" THEN 1 ELSE 0 END),0)")
		args = append(args, a...)
	}
	ns := make([]int, len(GameStores))
	ptr := make([]any, len(ns))
	for i := range ns {
		ptr[i] = &ns[i]
	}
	if s.DB.QueryRow("SELECT "+strings.Join(cols, ",")+from+ad, append(args, userID, t)...).Scan(ptr...) == nil { // #nosec G202 -- the conditions are fixed text; values are bound
		for i, g := range GameStores {
			if ns[i] > 0 {
				stores = append(stores, NameCount{g.Key, g.Name, ns[i]})
			}
		}
	}
	many := 0
	if w, a := manyStoresWhere(); len(stores) > 1 {
		_ = s.DB.QueryRow("SELECT count(*)"+from+ad+" AND "+w, append([]any{userID, t}, a...)...).Scan(&many) // #nosec G202 -- the conditions are fixed text; values are bound
	}
	rows, err := s.DB.Query(`SELECT m.platforms`+from+ad, userID, t) // #nosec G202 -- fixed text
	if err != nil {
		return stores, nil
	}
	defer rows.Close()
	by := map[string]int{}
	for rows.Next() {
		var raw string
		var ps []string
		if rows.Scan(&raw) != nil || json.Unmarshal([]byte(raw), &ps) != nil {
			continue
		}
		seen := map[string]bool{}
		for _, p := range ps {
			if p = PlatformName(p); p != "" && !seen[p] {
				seen[p] = true
				by[p]++
			}
		}
	}
	for p, n := range by {
		platforms = append(platforms, NameCount{p, p, n})
	}
	for _, l := range [][]NameCount{stores, platforms} {
		sort.Slice(l, func(i, j int) bool {
			if l[i].N != l[j].N {
				return l[i].N > l[j].N
			}
			return l[i].Name < l[j].Name
		})
	}
	if many > 0 {
		stores = append(stores, NameCount{ManyStores, "In two or more stores", many})
	}
	return stores, platforms
}

// GameType reports the libraries whose makers are developers and publishers.
func GameType(t MediaType) bool { return t == Game || t == VN || t == Mod }

// makersOf lists who made a title. For games, the developers and publishers
// some sites list as creators count too; role "dev" or "pub" keeps only
// those ("" = everyone).
func makersOf(t MediaType, studios []string, creators []Person, role string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(n string) {
		n = strings.TrimSpace(n)
		if k := strings.ToLower(n); n != "" && !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	if !GameType(t) {
		if role == "" {
			for _, n := range studios {
				add(n)
			}
		}
		return out
	}
	devs, pubs := map[string]bool{}, map[string]bool{}
	for _, c := range creators {
		switch strings.ToLower(c.Role) {
		case "", "developer":
			devs[strings.ToLower(strings.TrimSpace(c.Name))] = true
		case "publisher":
			pubs[strings.ToLower(strings.TrimSpace(c.Name))] = true
		}
	}
	for _, n := range studios {
		k := strings.ToLower(strings.TrimSpace(n))
		// without developers of their own, the studios are them
		dev := devs[k] || len(devs) == 0 && !pubs[k]
		if role == "" || role == "dev" && dev || role == "pub" && !dev {
			add(n)
		}
	}
	for _, c := range creators {
		k := strings.ToLower(strings.TrimSpace(c.Name))
		if role != "pub" && devs[k] || role != "dev" && pubs[k] {
			add(c.Name)
		}
	}
	return out
}
