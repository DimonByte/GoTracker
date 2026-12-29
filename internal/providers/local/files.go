package local

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Metadata files that sit with the media in the media folders:
//   - .nfo files written by Kodi, Jellyfin, Emby, tinyMediaManager…
//     (movie.nfo, tvshow.nfo, "Film (2019).nfo") — films, shows and anime
//   - ComicInfo.xml inside .cbz comics (ComicRack, Komga, Kavita…)
//   - the details inside .epub books (title, authors, subjects, cover)

// i18n: text
func init() {
	register(&prov{key: "nfo", name: "NFO files (Kodi, Jellyfin, Emby)", types: []core.MediaType{core.Movie, core.TV, core.Anime},
		setting: "nfo_dirs", pick: "folder", withRoots: true, def: func() string { return "" }, noun: "films and shows",
		example: map[string]string{"windows": `D:\Videos\Movies;D:\Videos\TV`, "": "/media/videos"},

		load:  func(ctx context.Context, cfg string) ([]*item, error) { return loadNFO(ctx, cfg) },
		about: "The .nfo files next to films and shows in the media folders: plot, genres, studios, cast, ratings and posters."})
	register(&prov{key: "comicinfo", name: "ComicInfo.xml (comic files)", types: []core.MediaType{core.Comic, core.Manga},
		setting: "comicinfo_dirs", pick: "folder", withRoots: true, def: func() string { return "" }, noun: "comics",
		example: map[string]string{"windows": `D:\Comics`, "": "/media/comics"},

		load:  func(ctx context.Context, cfg string) ([]*item, error) { return loadComicInfo(ctx, cfg) },
		about: "The ComicInfo.xml inside .cbz comics in the media folders: series, writers, artists, publisher, genres and the cover."})
	register(&prov{key: "epublocal", name: "EPUB books", types: []core.MediaType{core.Book, core.Fanfic},
		setting: "epub_dirs", pick: "folder", withRoots: true, def: func() string { return "" }, noun: "books",
		example: map[string]string{"windows": `D:\Books`, "": "/media/books"},

		load:  func(ctx context.Context, cfg string) ([]*item, error) { return loadEPUB(ctx, cfg) },
		about: "The details inside .epub books in the media folders: title, authors, description, subjects, publisher and the cover."})
}

// ---------- one walk of the media folders, shared ----------

var (
	walkMu  sync.Mutex
	walkAt  time.Time
	walkKey string
	walked  map[string][]string // extension → files
)

// withMediaFolders adds the media folders to the extra folders set for a
// provider, leaving out a folder that is inside another one.
func withMediaFolders(dirs string) string {
	var all, keep []string
	for _, d := range strings.Split(strings.ReplaceAll(dirs, ";", "\n")+"\n"+meta.ServerSetting("media_roots"), "\n") {
		if d = strings.Trim(strings.TrimSpace(d), `"`); d != "" {
			all = append(all, filepath.Clean(d))
		}
	}
	for i, d := range all {
		inside := false
		for j, o := range all {
			rel, err := filepath.Rel(o, d)
			if i == j || err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			if rel != "." || j < i { // the same folder twice: the first one stays
				inside = true
			}
		}
		if !inside {
			keep = append(keep, d)
		}
	}
	return strings.Join(keep, "\n")
}

// mediaFiles lists the files with these extensions in dirs (separated by ";"
// or new lines) or, when none are given, in the media folders.
func mediaFiles(ctx context.Context, dirs string, exts ...string) ([]string, error) {
	roots := strings.TrimSpace(strings.ReplaceAll(dirs, ";", "\n"))
	if roots == "" {
		roots = strings.TrimSpace(meta.ServerSetting("media_roots"))
	}
	if roots == "" {
		return nil, errors.New("no media folders are set up (Data Providers → Media folders), and no folder is set for this provider")
	}
	walkMu.Lock()
	defer walkMu.Unlock()
	if walked == nil || walkKey != roots || time.Since(walkAt) > keepFor {
		found := map[string][]string{}
		deadline := time.Now().Add(25 * time.Second)
		n := 0
		for _, root := range strings.Split(roots, "\n") {
			root = filepath.Clean(strings.TrimSpace(root))
			if root == "." || root == "" {
				continue
			}
			depth0 := strings.Count(root, string(filepath.Separator))
			_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if ctx.Err() != nil || time.Now().After(deadline) || n > 50000 {
					return filepath.SkipAll
				}
				if err != nil {
					if d != nil && d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if d.IsDir() {
					if p != root && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "$") || strings.Count(p, string(filepath.Separator))-depth0 > 6) {
						return filepath.SkipDir
					}
					return nil
				}
				switch e := strings.ToLower(filepath.Ext(d.Name())); e {
				case ".nfo", ".cbz", ".epub":
					found[e] = append(found[e], p)
					n++
				}
				return nil
			})
		}
		walked, walkKey, walkAt = found, roots, time.Now()
	}
	var out []string
	for _, e := range exts {
		out = append(out, walked[e]...)
	}
	return out, nil
}

// ---------- .nfo (Kodi / Jellyfin / Emby) ----------

type nfoDoc struct {
	XMLName       xml.Name
	Title         string   `xml:"title"`
	OriginalTitle string   `xml:"originaltitle"`
	Year          int      `xml:"year"`
	Premiered     string   `xml:"premiered"`
	Aired         string   `xml:"aired"`
	Plot          string   `xml:"plot"`
	Outline       string   `xml:"outline"`
	Tagline       string   `xml:"tagline"`
	Runtime       int      `xml:"runtime"`
	MPAA          string   `xml:"mpaa"`
	Genres        []string `xml:"genre"`
	Tags          []string `xml:"tag"`
	Studios       []string `xml:"studio"`
	Countries     []string `xml:"country"`
	Directors     []string `xml:"director"`
	Writers       []string `xml:"credits"`
	Status        string   `xml:"status"`
	Rating        float64  `xml:"rating"`
	Ratings       []struct {
		Value float64 `xml:"value"`
		Max   float64 `xml:"max,attr"`
	} `xml:"ratings>rating"`
	Actors []struct {
		Name  string `xml:"name"`
		Role  string `xml:"role"`
		Thumb string `xml:"thumb"`
	} `xml:"actor"`
	UniqueIDs []struct {
		Type  string `xml:"type,attr"`
		Value string `xml:",chardata"`
	} `xml:"uniqueid"`
	IMDB  string   `xml:"imdbid"`
	TMDB  string   `xml:"tmdbid"`
	Thumb []string `xml:"thumb"`
}

var reYearNFO = regexp.MustCompile(`^(\d{4})`)

func loadNFO(ctx context.Context, dirs string) ([]*item, error) {
	files, err := mediaFiles(ctx, dirs, ".nfo")
	if err != nil {
		return nil, err
	}
	var out []*item
	for _, f := range files {
		base := strings.ToLower(filepath.Base(f))
		if base == "season.nfo" || strings.HasPrefix(base, "s0") || strings.Contains(base, "episode") {
			continue // episodes and seasons belong to the show's tvshow.nfo
		}
		b, err := os.ReadFile(f) // #nosec G304 -- an .nfo file inside an admin's media folder
		if err != nil || len(b) > 2<<20 {
			continue
		}
		var d nfoDoc
		if xml.Unmarshal(b, &d) != nil || strings.TrimSpace(d.Title) == "" {
			continue
		}
		root := d.XMLName.Local
		if root != "movie" && root != "tvshow" {
			continue
		}
		m := core.Media{Type: core.Movie, Title: strings.TrimSpace(d.Title), OriginalTitle: strings.TrimSpace(d.OriginalTitle), Year: d.Year,
			Description: strings.TrimSpace(firstOf(d.Plot, d.Outline)), Runtime: d.Runtime, Genres: uniq(d.Genres), Tags: uniq(d.Tags),
			Studios: uniq(d.Studios), AgeRating: strings.TrimSpace(d.MPAA), AgeMin: -1, AirStatus: d.Status}
		if root == "tvshow" {
			m.Type = core.TV
			for _, g := range m.Genres {
				if strings.EqualFold(g, "anime") {
					m.Type = core.Anime
				}
			}
		}
		if len(d.Countries) > 0 {
			m.Country = d.Countries[0]
		}
		m.ReleaseDate = core.NormDate(firstOf(d.Premiered, d.Aired))
		if m.Year == 0 {
			if y := reYearNFO.FindString(m.ReleaseDate); y != "" {
				m.Year, _ = strconv.Atoi(y)
			}
		}
		if m.OriginalTitle == m.Title {
			m.OriginalTitle = ""
		}
		for _, a := range d.Actors {
			if len(m.Cast) < 40 && strings.TrimSpace(a.Name) != "" {
				p := core.Person{Name: strings.TrimSpace(a.Name), Character: strings.TrimSpace(a.Role)}
				if strings.HasPrefix(a.Thumb, "https://") {
					p.Image = a.Thumb
				}
				m.Cast = append(m.Cast, p)
			}
		}
		for _, n := range uniq(d.Directors) {
			m.Staff = append(m.Staff, person(n, "Director"))
		}
		for _, n := range uniq(d.Writers) {
			m.Staff = append(m.Staff, person(n, "Writer"))
		}
		rating := d.Rating
		for _, r := range d.Ratings {
			if r.Value > 0 {
				rating = r.Value
				if r.Max > 0 && r.Max != 10 {
					rating = r.Value / r.Max * 10
				}
				break
			}
		}
		if rating > 0 && rating <= 10 {
			m.AvgRating = rating * 10
		}
		for _, u := range d.UniqueIDs {
			addKnownID(&m, u.Type, strings.TrimSpace(u.Value))
		}
		addKnownID(&m, "imdb", d.IMDB)
		addKnownID(&m, "tmdb", d.TMDB)
		dir := filepath.Dir(f)
		stem := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		x := &item{id: pathID(f), m: m, path: dir}
		if root == "movie" && base != "movie.nfo" {
			// "Film (2019).nfo" next to "Film (2019).mkv": the folder may hold several films
			for _, ext := range []string{".mkv", ".mp4", ".avi", ".m4v", ".mov", ".webm"} {
				if _, err := os.Stat(filepath.Join(dir, stem+ext)); err == nil {
					x.path = filepath.Join(dir, stem+ext)
					break
				}
			}
		}
		for _, c := range []string{stem + "-poster.jpg", stem + "-poster.png", "poster.jpg", "poster.png", "folder.jpg", "folder.png", "cover.jpg"} {
			if fc := fileCover(filepath.Join(dir, c)); fc != nil {
				x.cover = fc
				break
			}
		}
		if x.cover == nil {
			for _, t := range d.Thumb {
				if t = strings.TrimSpace(t); strings.HasPrefix(t, "https://") {
					x.m.CoverURL = t
					break
				}
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func addKnownID(m *core.Media, kind, v string) {
	if v == "" {
		return
	}
	switch strings.ToLower(kind) {
	case "imdb":
		m.AddID("imdb", v, "https://www.imdb.com/title/"+v+"/")
	case "tmdb":
		m.AddID("tmdb", v, "")
	case "tvdb":
		m.AddID("tvdb", v, "")
	case "anidb":
		m.AddID("anidb", v, "https://anidb.net/anime/"+v)
	case "anilist":
		m.AddID("anilist", v, "https://anilist.co/anime/"+v)
	case "mal", "myanimelist":
		m.AddID("mal", v, "https://myanimelist.net/anime/"+v)
	}
}

func firstOf(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// ---------- ComicInfo.xml inside .cbz ----------

type comicInfo struct {
	Title, Series, Number, Summary, Writer, Penciller, Inker, Colorist, CoverArtist, Editor string
	Publisher, Imprint, Genre, Tags, Web, LanguageISO, Format, AgeRating, Manga, Characters string
	Year, PageCount, Count, Volume                                                          int
}

func loadComicInfo(ctx context.Context, dirs string) ([]*item, error) {
	files, err := mediaFiles(ctx, dirs, ".cbz")
	if err != nil {
		return nil, err
	}
	// one entry per series (its folder); the first issue's details stand for it
	bySeries := map[string]*item{}
	var order []string
	for _, f := range files {
		if ctx.Err() != nil {
			break
		}
		ci, cover, err := readComicInfo(f)
		if err != nil {
			continue
		}
		title := strings.TrimSpace(firstOf(ci.Series, ci.Title))
		if title == "" {
			continue
		}
		key := strings.ToLower(filepath.Dir(f) + "|" + title)
		if x := bySeries[key]; x != nil {
			x.m.TotalUnits++
			continue
		}
		m := core.Media{Type: core.Comic, Title: title, Year: ci.Year, Description: strings.TrimSpace(ci.Summary), AgeRating: ci.AgeRating, AgeMin: -1,
			Genres: uniq(strings.Split(ci.Genre, ",")), Tags: uniq(strings.Split(ci.Tags, ",")), Format: ci.Format, Language: ci.LanguageISO, TotalUnits: 1}
		if strings.HasPrefix(strings.ToLower(ci.Manga), "yes") {
			m.Type = core.Manga
		}
		if ci.Count > 0 {
			m.TotalUnits = ci.Count
		}
		if ci.Publisher != "" {
			m.Studios = []string{ci.Publisher}
		}
		for _, x := range []struct{ v, role string }{{ci.Writer, "Writer"}, {ci.Penciller, "Artist"}, {ci.Inker, "Inker"}, {ci.Colorist, "Colourist"}, {ci.CoverArtist, "Cover artist"}} {
			for _, n := range uniq(strings.Split(x.v, ",")) {
				if x.role == "Writer" || x.role == "Artist" {
					m.Creators = append(m.Creators, person(n, x.role))
				} else {
					m.Staff = append(m.Staff, person(n, x.role))
				}
			}
		}
		for _, c := range uniq(strings.Split(ci.Characters, ",")) {
			if len(m.Cast) < 30 {
				m.Cast = append(m.Cast, core.Person{Name: c, Character: c})
			}
		}
		if strings.Contains(strings.ToLower(ci.AgeRating), "adult") || strings.Contains(ci.AgeRating, "18+") || strings.EqualFold(ci.AgeRating, "X18+") {
			m.IsAdult = true
		}
		file := f
		x := &item{id: pathID(f), m: m, path: filepath.Dir(f)}
		if cover != "" {
			x.cover = func() ([]byte, string, error) { return zipFile(file, cover) }
		}
		bySeries[key] = x
		order = append(order, key)
	}
	out := make([]*item, 0, len(order))
	for _, k := range order {
		out = append(out, bySeries[k])
	}
	return out, nil
}

// readComicInfo reads ComicInfo.xml and finds the cover (the first picture).
func readComicInfo(f string) (comicInfo, string, error) {
	var ci comicInfo
	z, err := zip.OpenReader(f)
	if err != nil {
		return ci, "", err
	}
	defer z.Close()
	var pics []string
	found := false
	for _, zf := range z.File {
		name := zf.Name
		switch strings.ToLower(path.Ext(name)) {
		case ".jpg", ".jpeg", ".png", ".webp", ".gif":
			pics = append(pics, name)
		}
		if strings.EqualFold(path.Base(name), "comicinfo.xml") && zf.UncompressedSize64 < 1<<20 {
			rc, err := zf.Open()
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(rc, 1<<20))
			_ = rc.Close()
			if xml.Unmarshal(b, &ci) == nil {
				found = true
			}
		}
	}
	if !found {
		return ci, "", errors.New("no ComicInfo.xml")
	}
	sort.Strings(pics)
	cover := ""
	if len(pics) > 0 {
		cover = pics[0]
	}
	return ci, cover, nil
}

// zipFile reads one file from a zip (a cover inside a comic or book).
func zipFile(archive, name string) ([]byte, string, error) {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return nil, "", err
	}
	defer z.Close()
	for _, zf := range z.File {
		if zf.Name == name {
			if zf.UncompressedSize64 > 30<<20 {
				return nil, "", errors.New("cover too large")
			}
			rc, err := zf.Open()
			if err != nil {
				return nil, "", err
			}
			defer rc.Close()
			b, err := io.ReadAll(io.LimitReader(rc, 30<<20))
			return b, mimeOf(name), err
		}
	}
	return nil, "", errors.New("not found")
}

// ---------- EPUB ----------

type opfDoc struct {
	Metadata struct {
		Titles      []string `xml:"title"`
		Creators    []string `xml:"creator"`
		Description string   `xml:"description"`
		Subjects    []string `xml:"subject"`
		Publisher   string   `xml:"publisher"`
		Date        string   `xml:"date"`
		Language    string   `xml:"language"`
		IDs         []struct {
			Scheme string `xml:"scheme,attr"`
			Value  string `xml:",chardata"`
		} `xml:"identifier"`
		Metas []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Items []struct {
		ID         string `xml:"id,attr"`
		Href       string `xml:"href,attr"`
		Type       string `xml:"media-type,attr"`
		Properties string `xml:"properties,attr"`
	} `xml:"manifest>item"`
}

var reTags = regexp.MustCompile(`<[^>]+>`)

func loadEPUB(ctx context.Context, dirs string) ([]*item, error) {
	files, err := mediaFiles(ctx, dirs, ".epub")
	if err != nil {
		return nil, err
	}
	var out []*item
	for _, f := range files {
		if ctx.Err() != nil {
			break
		}
		opf, base, err := readOPF(f)
		if err != nil || len(opf.Metadata.Titles) == 0 {
			continue
		}
		md := opf.Metadata
		m := core.Media{Type: core.Book, Title: strings.TrimSpace(md.Titles[0]), AgeMin: -1, Genres: uniq(md.Subjects), Language: md.Language,
			Description: strings.TrimSpace(reTags.ReplaceAllString(md.Description, ""))}
		if d := core.NormDate(md.Date); d != "" {
			m.ReleaseDate = d
			m.Year, _ = strconv.Atoi(d[:4])
		}
		for _, c := range uniq(md.Creators) {
			m.Creators = append(m.Creators, person(c, "Author"))
		}
		if md.Publisher != "" {
			m.Studios = []string{strings.TrimSpace(md.Publisher)}
		}
		for _, id := range md.IDs {
			v := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(id.Value), "urn:isbn:"))
			if strings.EqualFold(id.Scheme, "isbn") || (len(v) == 13 || len(v) == 10) && strings.Trim(v, "0123456789x") == "" {
				m.AddID("isbn", v, "")
			}
		}
		for _, s := range m.Genres {
			if strings.EqualFold(s, "fanfiction") || strings.EqualFold(s, "fan fiction") {
				m.Type = core.Fanfic
			}
		}
		// the cover: the manifest item marked cover-image, or named by <meta name="cover">
		coverID := ""
		for _, mt := range md.Metas {
			if mt.Name == "cover" {
				coverID = mt.Content
			}
		}
		cover := ""
		for _, it := range opf.Items {
			if strings.Contains(it.Properties, "cover-image") || (coverID != "" && it.ID == coverID && strings.HasPrefix(it.Type, "image/")) {
				cover = path.Join(base, it.Href)
				break
			}
		}
		file := f
		x := &item{id: pathID(f), m: m, path: f}
		if cover != "" {
			x.cover = func() ([]byte, string, error) { return zipFile(file, cover) }
		}
		out = append(out, x)
	}
	return out, nil
}

// readOPF reads an EPUB's package file (where its details are).
func readOPF(f string) (opfDoc, string, error) {
	var opf opfDoc
	z, err := zip.OpenReader(f)
	if err != nil {
		return opf, "", err
	}
	defer z.Close()
	read := func(name string) []byte {
		for _, zf := range z.File {
			if zf.Name == name && zf.UncompressedSize64 < 4<<20 {
				rc, err := zf.Open()
				if err != nil {
					return nil
				}
				defer rc.Close()
				b, _ := io.ReadAll(io.LimitReader(rc, 4<<20))
				return b
			}
		}
		return nil
	}
	var container struct {
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if xml.Unmarshal(read("META-INF/container.xml"), &container) != nil || len(container.Rootfiles) == 0 {
		return opf, "", errors.New("not an EPUB")
	}
	p := container.Rootfiles[0].Path
	if err := xml.Unmarshal(read(p), &opf); err != nil {
		return opf, "", err
	}
	return opf, path.Dir(p), nil
}
