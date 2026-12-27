// Package local holds the data providers that read metadata from this
// computer instead of a website: a Calibre library, a Playnite export, the
// games installed through Steam, Epic and GOG, and the metadata files that sit
// next to media in the media folders (Kodi / Jellyfin / Emby .nfo files,
// ComicInfo.xml inside comic archives, and the details inside EPUB books).
//
// They work like any other provider: search a library and they're listed with
// the online ones, and "Find metadata" and the media-folder scan can use them
// (tags, descriptions, covers…). Nothing is sent anywhere, and the import
// pages (Data Providers → From a folder on this computer) still work as before.
//
// Which folders they read is set by an admin (Data Providers → Global
// metadata setup); covers are served by GoTracker at /localcover/<provider>/<id>
// and only for items these providers found.
package local

import (
	"context"
	"crypto/sha1" // #nosec G505 -- a short, stable id for a file path, not security
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// item is one title found on this computer.
type item struct {
	id    string
	m     core.Media
	cover func() ([]byte, string, error) // the cover picture (nil = none)
	path  string                         // the file or folder it came from
}

// prov is one local source. load lists everything it finds with cfg (the
// folder or file set by the admin, or its default).
type prov struct {
	key, name string
	types     []core.MediaType
	setting   string // admin setting with the folder / file ("" = none)
	pick      string // "folder" or "file": how the setting is chosen
	def       func() string
	load      func(ctx context.Context, cfg string) ([]*item, error)
	withRoots bool // the media folders are read too, not only the folders set
	about     string
	example   map[string]string // an example of the setting, per OS ("windows", "darwin", "" = others)
	noun      string            // what it finds: "books", "games"…
}

// PathExample is an example of the folder or file to set, for this computer's OS.
func (p *prov) PathExample() string {
	if v, ok := p.example[runtime.GOOS]; ok {
		return v
	}
	return p.example[""]
}

// SelfTest reads the folder or file (cfg, or the saved one when cfg is "")
// and says what it found — "Test" on Data Providers. It doesn't need the
// internet, and it isn't cached, so it also checks a path not saved yet.
func (p *prov) SelfTest(ctx context.Context, cfg string) (string, int, error) {
	cfg = strings.Trim(strings.TrimSpace(cfg), `"`)
	if cfg == "" {
		cfg = p.cfg()
	}
	if cfg == "" && p.setting != "" && p.def == nil {
		return "", 0, errors.New("no folder set yet")
	}
	items, err := p.load(ctx, cfg)
	if err != nil {
		return "", len(items), err
	}
	where := strings.ReplaceAll(cfg, "\n", ", ")
	if where == "" || where == "auto" {
		where = "the usual places"
	}
	noun := p.noun
	if noun == "" {
		noun = "titles"
	}
	if len(items) == 0 {
		return "", 0, errors.New("read " + where + ", but found no " + noun + " there")
	}
	return "found " + strconv.Itoa(len(items)) + " " + noun + " in " + where, len(items), nil
}

func (p *prov) Key() string             { return p.key }
func (p *prov) Name() string            { return p.name }
func (p *prov) Types() []core.MediaType { return p.types }
func (p *prov) KeySetting() string      { return p.setting }
func (p *prov) KeyRequired() bool       { return false }
func (p *prov) Caps() meta.Caps {
	return meta.Caps{Metadata: true, KeyFree: true, Libraries: p.types}
}

// PathSetting says the setting is a folder or file on this computer (the
// settings page shows a "Browse…" button instead of a password box).
func (p *prov) PathSetting() string { return p.pick }

// Local marks providers that read this computer, not the internet.
func (p *prov) Local() string { return p.about }

func (p *prov) cfg() string {
	v := ""
	if p.setting != "" {
		v = strings.Trim(strings.TrimSpace(meta.ServerSetting(p.setting)), `"`)
	}
	if v == "" && p.def != nil {
		v = p.def()
	}
	if p.withRoots {
		v = withMediaFolders(v)
	}
	return v
}

// ---------- the index of what each source found (kept for a few minutes) ----------

type index struct {
	cfg   string
	at    time.Time
	items []*item
	byID  map[string]*item
	err   error
}

var (
	idxMu sync.Mutex
	idx   = map[string]*index{}
	// one load at a time per provider
	loadMu = map[string]*sync.Mutex{}
)

const keepFor = 10 * time.Minute

func (p *prov) index(ctx context.Context) (*index, error) {
	cfg := p.cfg()
	idxMu.Lock()
	if x := idx[p.key]; x != nil && x.cfg == cfg && time.Since(x.at) < keepFor {
		idxMu.Unlock()
		return x, x.err
	}
	lm := loadMu[p.key]
	if lm == nil {
		lm = &sync.Mutex{}
		loadMu[p.key] = lm
	}
	idxMu.Unlock()
	lm.Lock()
	defer lm.Unlock()
	idxMu.Lock()
	if x := idx[p.key]; x != nil && x.cfg == cfg && time.Since(x.at) < keepFor {
		idxMu.Unlock()
		return x, x.err
	}
	idxMu.Unlock()
	var items []*item
	var err error
	if cfg == "" && p.setting != "" && p.def == nil {
		err = errors.New(p.name + ": no folder set (Data Providers → Global metadata setup)")
	} else {
		items, err = p.load(ctx, cfg)
	}
	x := &index{cfg: cfg, at: time.Now(), items: items, byID: map[string]*item{}, err: err}
	for _, it := range items {
		x.byID[it.id] = it
	}
	idxMu.Lock()
	idx[p.key] = x
	idxMu.Unlock()
	return x, err
}

// Search lists what matches every word of q (title, original title, people).
func (p *prov) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	x, err := p.index(ctx)
	if err != nil && x == nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(q))
	var out []meta.Result
	for _, it := range x.items {
		if t != "" && !fits(it.m.Type, t) {
			continue
		}
		if it.m.IsAdult && !adult {
			continue
		}
		hay := strings.ToLower(it.m.Title + " " + it.m.OriginalTitle + " " + strings.Join(it.m.AltTitles, " ") + " " + names(it.m.Creators))
		ok := len(words) > 0
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		r := meta.Result{Provider: p.key, ProviderName: p.name, ID: it.id, Type: it.m.Type, Title: it.m.Title, AltTitle: it.m.OriginalTitle,
			Year: it.m.Year, Description: short(it.m.Description), Format: it.m.Format, IsAdult: it.m.IsAdult}
		if len(it.m.Creators) > 0 {
			r.Creator = it.m.Creators[0].Name
		}
		if it.cover != nil {
			r.Cover = coverURL(p.key, it.id)
		}
		out = append(out, r)
		if len(out) >= 40 {
			break
		}
	}
	return out, nil
}

// Get returns the full record of one item.
func (p *prov) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	x, _ := p.index(ctx)
	if x == nil || x.byID[id] == nil {
		return nil, errors.New("not found on this computer (was it moved or deleted?)")
	}
	it := x.byID[id]
	m := it.m // a copy
	m.IDs = append([]core.ExternalID(nil), it.m.IDs...)
	m.AddID(p.key, id, "")
	if it.cover != nil {
		m.CoverURL = coverURL(p.key, id)
	}
	if m.Extra == nil {
		m.Extra = map[string]string{}
	} else {
		ex := map[string]string{}
		for k, v := range m.Extra {
			ex[k] = v
		}
		m.Extra = ex
	}
	if it.path != "" {
		m.Extra["local_path"] = it.path // linked as the entry's local files when it's added
	}
	if m.AgeMin == 0 && m.AgeRating == "" {
		m.AgeMin = -1
	}
	if t != "" && fits(m.Type, t) {
		m.Type = t
	}
	return &m, nil
}

// Cover returns the cover picture of an item a local provider found.
func Cover(ctx context.Context, provider, id string) ([]byte, string, error) {
	for _, p := range all {
		if p.key != provider {
			continue
		}
		x, _ := p.index(ctx)
		if x == nil || x.byID[id] == nil || x.byID[id].cover == nil {
			return nil, "", errors.New("no cover")
		}
		return x.byID[id].cover()
	}
	return nil, "", errors.New("unknown provider")
}

// Forget drops what the providers remember, so the next search reads again.
func Forget() {
	idxMu.Lock()
	idx = map[string]*index{}
	idxMu.Unlock()
	walkMu.Lock()
	walked = nil
	walkMu.Unlock()
}

func coverURL(key, id string) string { return "/localcover/" + key + "/" + id }

// fits: a book provider also answers for comics and manga, and so on.
func fits(have, want core.MediaType) bool {
	if have == want {
		return true
	}
	group := func(t core.MediaType) int {
		switch t {
		case core.Book, core.Comic, core.Manga, core.Fanfic, core.VN:
			return 1
		case core.Movie, core.TV, core.Anime:
			return 2
		case core.Game, core.Mod:
			return 3
		}
		return 0
	}
	return group(have) != 0 && group(have) == group(want)
}

func names(ps []core.Person) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.Name)
		b.WriteByte(' ')
	}
	return b.String()
}

func short(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 300 {
		return string(r[:300]) + "…"
	}
	return string(r)
}

// pathID is a short, stable id for a file path.
func pathID(p string) string {
	h := sha1.Sum([]byte(strings.ToLower(filepath.Clean(p)))) // #nosec G401 -- an id, not security
	return hex.EncodeToString(h[:8])
}

// fileCover reads a picture file as a cover.
func fileCover(p string) func() ([]byte, string, error) {
	if p == "" {
		return nil
	}
	if fi, err := os.Stat(p); err != nil || fi.IsDir() {
		return nil
	}
	return func() ([]byte, string, error) {
		b, err := os.ReadFile(p) // #nosec G304 -- a picture a local provider found next to its titles
		return b, mimeOf(p), err
	}
}

func mimeOf(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	}
	return "image/jpeg"
}

func person(name, role string) core.Person {
	return core.Person{Name: strings.TrimSpace(name), Role: role}
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		x = strings.TrimSpace(x)
		if x != "" && !seen[strings.ToLower(x)] {
			seen[strings.ToLower(x)] = true
			out = append(out, x)
		}
	}
	return out
}

var all []*prov

func register(p *prov) {
	all = append(all, p)
	meta.Register(p)
}

// AtPath finds what the local sources say about a file or folder: its own
// EPUB or ComicInfo details, the .nfo in it, or the Calibre book, Playnite or
// installed game kept there. on says which sources may be used.
func AtPath(ctx context.Context, p string, t core.MediaType, on func(key string) bool) *core.Media {
	p = filepath.Clean(p)
	same := func(a, b string) bool {
		if runtime.GOOS == "windows" {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	inside := func(a string) bool {
		pre := strings.TrimSuffix(p, string(filepath.Separator)) + string(filepath.Separator)
		return len(a) > len(pre) && same(a[:len(pre)], pre)
	}
	id := pathID(p)
	var best *item
	var from *prov
	rank := 0
	for _, src := range all {
		if on != nil && !on(src.key) {
			continue
		}
		x, _ := src.index(ctx)
		if x == nil {
			continue
		}
		for _, it := range x.items {
			if it.path == "" || !fits(it.m.Type, t) {
				continue
			}
			at, r := filepath.Clean(it.path), 0
			switch {
			case it.id == id: // the file itself
				r = 1 << 20
			case same(at, p):
				r = 1 << 19
			case inside(at): // in the folder: the nearest one
				r = 1<<18 - len(at)
			}
			if r > rank {
				best, from, rank = it, src, r
			}
		}
	}
	if best == nil {
		return nil
	}
	m, err := from.Get(ctx, best.id, t)
	if err != nil {
		return nil
	}
	return m
}
