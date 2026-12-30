package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/intro"
)

// Local media: entries can point at a file or folder on the machine running
// GoTracker. Admins may link anything; other users only paths inside the
// "media folders" an admin configured (Data Providers → Media folders), so nobody can read
// arbitrary files off the server.

func (s *Server) mediaRoots() []string {
	var out []string
	for _, l := range strings.Split(s.Store.GetSetting("media_roots"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, filepath.Clean(l))
		}
	}
	return out
}

func (s *Server) pathAllowed(u *core.User, p string) bool {
	if p == "" {
		return false
	}
	abs, err := core.CleanAbs(p)
	if err != nil {
		return false
	}
	if u != nil && u.IsAdmin {
		return true
	}
	for _, root := range s.mediaRoots() {
		cr, err := core.CleanAbs(root)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(cr, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

// MediaFile is one playable/readable file of an entry.
type MediaFile struct {
	Index    int
	Name     string
	Rel      string
	Path     string
	Kind     string // video, audio, pdf, epub, comic, image, other
	Episode  int    // the show's absolute episode number when it's known (see entryFileList)
	Season   int    // from "S05E01" / "S05EP01" / a "Season 5" folder; 0 when the name has none
	SeasonEp int    // the number within that season
	Size     int64
	Subs     []string // sidecar subtitle files
	// episode types (see variants.go)
	Hidden   bool         // you chose another file for this episode
	Variant  string       // its type when the episode has more than one file
	Variants []VariantRef // the other types of the same episode
}

var mediaKinds = map[string]string{
	".mp4": "video", ".m4v": "video", ".webm": "video", ".mkv": "video", ".mov": "video", ".avi": "video", ".ts": "video", ".wmv": "video",
	".mp3": "audio", ".flac": "audio", ".m4a": "audio", ".ogg": "audio", ".opus": "audio", ".wav": "audio", ".aac": "audio", ".m4b": "audio",
	".wma": "audio", ".aiff": "audio", ".aif": "audio", ".alac": "audio", ".ape": "audio", ".wv": "audio", ".mka": "audio", ".oga": "audio", ".weba": "audio",
	".pdf": "pdf", ".epub": "epub", ".kepub": "epub", ".cbz": "comic", ".zip": "comic",
	".mobi": "other", ".azw3": "other", ".cbr": "other", ".cb7": "other", ".djvu": "other", ".fb2": "other",
}

var (
	reSE  = regexp.MustCompile(`(?i)s(\d{1,2})[ ._-]?ep?[ ._-]?(\d{1,4})`) // S05E01, S05EP01, S05 E01, s5.ep1
	reEp  = regexp.MustCompile(`(?i)(?:episode|ep|e|第)[ ._-]?(\d{1,4})`)
	reNum = regexp.MustCompile(`(?:^|[ ._\-\[(])(\d{1,4})(?:v\d)?(?:[ ._\-\])]|$)`)
)

func episodeOf(name string) int {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if m := reSE.FindStringSubmatch(base); m != nil {
		n, _ := strconv.Atoi(m[2])
		return n
	}
	if m := reEp.FindStringSubmatch(base); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	// last standalone number that isn't a resolution/year
	all := reNum.FindAllStringSubmatch(base, -1)
	for i := len(all) - 1; i >= 0; i-- {
		n, _ := strconv.Atoi(all[i][1])
		if n > 0 && n < 2000 && n != 480 && n != 720 && n != 1080 && n != 264 && n != 265 {
			return n
		}
	}
	return 0
}

var (
	reChapter = regexp.MustCompile(`(?i)(?:chapter|chap|ch|第)[ ._#-]*(\d{1,4})`)
	reVolume  = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:volume|vol|v|tome|巻)[ ._#-]*\d`)
)

// readerKind: files read in the built-in reader (books, PDFs, comics).
func readerKind(kind string) bool { return kind == "epub" || kind == "pdf" || kind == "comic" }

// chapterOf reads the chapter number from a book or comic file name:
// "Ch. 12", "Chapter 012", "Show - 12". A file named only by its volume
// ("Vol 3") has none: its number isn't a chapter.
func chapterOf(name string) int {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if m := reChapter.FindStringSubmatch(base); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if reVolume.MatchString(base) {
		return 0
	}
	return episodeOf(name)
}

// naturalLess sorts "Ep 2" before "Ep 10".
func naturalLess(a, b string) bool {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		ca, cb := ra[i], rb[j]
		if ca >= '0' && ca <= '9' && cb >= '0' && cb <= '9' {
			si := i
			for i < len(ra) && ra[i] >= '0' && ra[i] <= '9' {
				i++
			}
			sj := j
			for j < len(rb) && rb[j] >= '0' && rb[j] <= '9' {
				j++
			}
			na, _ := strconv.Atoi(string(ra[si:i]))
			nb, _ := strconv.Atoi(string(rb[sj:j]))
			if na != nb {
				return na < nb
			}
			continue
		}
		if ca != cb {
			return ca < cb
		}
		i++
		j++
	}
	return len(ra) < len(rb)
}

// listMediaFiles lists playable files under an entry's local path.
// The files of a folder are kept for a few seconds: playing a video asks for
// it many times (every part of the file, the pictures of the seek bar, the
// intro times) and reading a big folder, on a network share above all, takes
// a while each time. Renaming a file or a scan forgets them.
var mediaLists struct {
	mu sync.Mutex
	m  map[string]mediaList
}

type mediaList struct {
	files []MediaFile
	at    time.Time
}

const mediaListTTL = 15 * time.Second

func listMediaFiles(root string) ([]MediaFile, error) {
	now := time.Now()
	mediaLists.mu.Lock()
	if c, ok := mediaLists.m[root]; ok && now.Sub(c.at) < mediaListTTL {
		mediaLists.mu.Unlock()
		return copyFiles(c.files), nil
	}
	mediaLists.mu.Unlock()
	files, err := readMediaFiles(root)
	if err != nil {
		return nil, err
	}
	mediaLists.mu.Lock()
	if mediaLists.m == nil || len(mediaLists.m) > 300 {
		mediaLists.m = map[string]mediaList{}
	}
	mediaLists.m[root] = mediaList{files: copyFiles(files), at: now}
	mediaLists.mu.Unlock()
	return files, nil
}

// copyFiles is a copy callers may change (their own Subs lists included).
func copyFiles(in []MediaFile) []MediaFile {
	out := make([]MediaFile, len(in))
	for i, f := range in {
		f.Subs = append([]string(nil), f.Subs...)
		out[i] = f
	}
	return out
}

// forgetMediaLists drops the kept folder listings (a file was renamed, a scan ran).
func forgetMediaLists() {
	mediaLists.mu.Lock()
	mediaLists.m = nil
	mediaLists.mu.Unlock()
}

func readMediaFiles(root string) ([]MediaFile, error) {
	root, ok := localFile(root)
	if !ok {
		return nil, core.ErrUnsafePath
	}
	fi, err := os.Stat(root) // #nosec G703 -- root passed localFile (a cleaned absolute path on this computer's drives or shares)
	if err != nil {
		return nil, err
	}
	var out []MediaFile
	var subsAll []string // every subtitle file under the folder, wherever it is
	cache := dirCache{}
	add := func(p string, size int64) {
		ext := strings.ToLower(filepath.Ext(p))
		kind, ok := mediaKinds[ext]
		if !ok {
			return
		}
		rel, _ := filepath.Rel(root, p)
		if !fi.IsDir() {
			rel = filepath.Base(p)
		}
		mf := MediaFile{Name: filepath.Base(p), Rel: rel, Path: p, Kind: kind, Size: size}
		if readerKind(kind) {
			mf.Episode = chapterOf(mf.Name)
		}
		if kind == "video" {
			mf.Episode = episodeOf(mf.Name)
			if m := reSE.FindStringSubmatch(strings.TrimSuffix(mf.Name, filepath.Ext(mf.Name))); m != nil {
				mf.Season, _ = strconv.Atoi(m[1])
				mf.SeasonEp = mf.Episode
			} else if mf.Episode > 0 {
				for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/") {
					if sm := reSeasonFolder.FindStringSubmatch(part); sm != nil {
						mf.Season, _ = strconv.Atoi(sm[1] + sm[2])
						mf.SeasonEp = mf.Episode
					}
				}
			}
			mf.Subs = subsFor(p, cache)
		}
		out = append(out, mf)
	}
	if !fi.IsDir() {
		add(root, fi.Size())
	} else {
		depth0 := strings.Count(filepath.Clean(root), string(filepath.Separator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error { // #nosec G703 -- root passed localFile above
			if err != nil {
				return nil
			}
			if d.IsDir() {
				// a "Subs" folder holds subtitles, unless it holds videos ("Sub" next to "Dub")
				if strings.Count(p, string(filepath.Separator))-depth0 > 3 || strings.HasPrefix(d.Name(), ".") && p != root || subDirNames[strings.ToLower(d.Name())] && !hasVideos(p) {
					return filepath.SkipDir
				}
				return nil
			}
			if isSub(d.Name()) && len(subsAll) < 5000 {
				subsAll = append(subsAll, p)
			}
			if info, err := d.Info(); err == nil {
				add(p, info.Size())
			}
			if len(out) > 2000 {
				return errors.New("too many files")
			}
			return nil
		})
	}
	// subtitles named like the video, in any folder of the entry (not only
	// next to it or in a Subs folder): "Show S01E02.srt", "Show S01E02.en.ass"
	for i := range out {
		if out[i].Kind == "video" {
			out[i].Subs = MatchNamedSubs(out[i].Name, out[i].Subs, subsAll)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		// season first ("S01E05" before "S02E01"), then the episode
		if out[i].Season != out[j].Season && out[i].Season > 0 && out[j].Season > 0 && filepath.Dir(out[i].Rel) == filepath.Dir(out[j].Rel) {
			return out[i].Season < out[j].Season
		}
		if out[i].Episode != out[j].Episode && out[i].Episode > 0 && out[j].Episode > 0 && filepath.Dir(out[i].Rel) == filepath.Dir(out[j].Rel) {
			return out[i].Episode < out[j].Episode
		}
		return naturalLess(out[i].Rel, out[j].Rel)
	})
	for i := range out {
		out[i].Index = i
	}
	return out, nil
}

func (s *Server) entryFiles(w http.ResponseWriter, r *http.Request) (*core.User, *core.Entry, []MediaFile, bool) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return nil, nil, nil, false
	}
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		http.Error(w, "no local files linked (or the folder is not in an allowed media folder)", http.StatusForbidden)
		return nil, nil, nil, false
	}
	files, _, err := s.entryMediaFiles(e)
	if err != nil {
		http.Error(w, "cannot read "+e.LocalPath+": "+err.Error(), http.StatusNotFound)
		return nil, nil, nil, false
	}
	return u, e, files, true
}

func fileAt(files []MediaFile, r *http.Request) (MediaFile, bool) {
	i, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		i, err = strconv.Atoi(r.URL.Query().Get("f"))
	}
	if err != nil || i < 0 || i >= len(files) {
		return MediaFile{}, false
	}
	return files[i], true
}

// ---------- handlers ----------

// entryLocalSave links a file/folder to an entry.
func (s *Server) entryLocalSave(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	p := strings.Trim(strings.TrimSpace(r.FormValue("local_path")), `"`)
	if p != "" {
		abs, err := core.CleanAbs(p)
		if err != nil || strings.Contains(abs, "..") {
			redirectMsg(w, r, fmt.Sprintf("/entry/%d#files", e.ID), "", "Enter a full path to a file or folder.")
			return
		}
		p = abs
		if !s.pathAllowed(u, p) {
			redirectMsg(w, r, fmt.Sprintf("/entry/%d#files", e.ID), "", "That path is outside the media folders an admin allowed.")
			return
		}
		if _, err := os.Stat(p); err != nil {
			redirectMsg(w, r, fmt.Sprintf("/entry/%d#files", e.ID), "", "Path not found: "+p)
			return
		}
	}
	e.LocalPath = p
	if p == "" {
		_ = s.Store.ClearEntryLinks(u.ID, e.ID)
	}
	if err := s.Store.UpdateEntry(e); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d#files", e.ID), "", err.Error())
		return
	}
	msg := "Local files linked"
	if p != "" {
		go s.queueEntryIntros(u, e, false) // intros and credits are found before the first play
	}
	if p != "" && s.ensureDigitalCopy(u, e) {
		msg += " — they're the whole thing, so a Digital copy was added to Owned & inventory"
	}
	redirectMsg(w, r, fmt.Sprintf("/entry/%d#files", e.ID), msg, "")
}

// entryLocalFind searches the media folders for a folder/file named like the title.
func (s *Server) entryLocalFind(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	want := core.NormTitle(e.Media.Title)
	alts := []string{want, core.NormTitle(e.Media.OriginalTitle)}
	for _, a := range e.Media.AltTitles {
		alts = append(alts, core.NormTitle(a))
	}
	type hit struct{ Path, Name string }
	var hits []hit
	for _, root := range s.mediaRoots() {
		if !s.pathAllowed(u, root) {
			continue
		}
		depth0 := strings.Count(root, string(filepath.Separator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || len(hits) > 20 {
				return filepath.SkipDir
			}
			if d.IsDir() && strings.Count(p, string(filepath.Separator))-depth0 > 4 {
				return filepath.SkipDir
			}
			n := core.NormTitle(strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())))
			for _, a := range alts {
				if a != "" && len(a) > 2 && (n == a || strings.HasPrefix(n, a)) {
					hits = append(hits, hit{p, d.Name()})
					if d.IsDir() {
						return filepath.SkipDir
					}
					break
				}
			}
			return nil
		})
	}
	writeJSON(w, 200, hits)
}

func (s *Server) serveMediaFile(w http.ResponseWriter, r *http.Request) {
	u, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, ok := localFile(f.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	fh, err := os.Open(p) // #nosec G304 -- localFile: a clean full path rebuilt from its drive; entryFiles checked pathAllowed
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer fh.Close()
	st, _ := fh.Stat()
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(f.Path)))
	switch strings.ToLower(filepath.Ext(f.Path)) {
	case ".mkv":
		ct = "video/webm" // lets Chromium-based browsers try to play Matroska
	case ".epub":
		ct = "application/epub+zip"
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	// /media/{id}/{n} is the n-th file of the folder, so adding or removing a
	// file moves the numbers: the browser checks it's still the same file
	// (name, size, time) before using what it kept
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x-%x"`, fnvString(f.Path), st.Size(), st.ModTime().UnixNano()))
	var out http.ResponseWriter = w
	if f.Kind == "video" {
		ip := clientIP(r)
		if err := s.startStream(u, core.SessionID(s.sessionToken(r)), e, f.Name, f.EpLong(), ip); err != nil {
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		}
		if set := s.streaming(); set.Mbps > 0 && (!set.RemoteOnly || !localIP(ip)) {
			out = &capped{ResponseWriter: w, rate: float64(set.Mbps) * 1e6 / 8, start: time.Now()}
		}
	}
	http.ServeContent(out, r, f.Name, st.ModTime(), fh)
}

// serveSubtitle serves a sidecar subtitle as WebVTT (SRT is converted).
func (s *Server) serveSubtitle(w http.ResponseWriter, r *http.Request) {
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	k, _ := strconv.Atoi(r.PathValue("k"))
	if !ok || k < 0 || k >= len(f.Subs) {
		http.NotFound(w, r)
		return
	}
	sp, ok := localFile(f.Subs[k])
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(sp) // #nosec G304 -- localFile: a clean full path rebuilt from its drive; entryFiles checked pathAllowed
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	if strings.HasSuffix(strings.ToLower(f.Subs[k]), ".srt") {
		data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
		txt := strings.ReplaceAll(string(data), "\r", "")
		txt = regexp.MustCompile(`(\d\d:\d\d:\d\d),(\d\d\d)`).ReplaceAllString(txt, "$1.$2")
		data = []byte("WEBVTT\n\n" + SrtStyled(txt))
	}
	if ext := strings.ToLower(filepath.Ext(f.Subs[k])); ext == ".ass" || ext == ".ssa" {
		data = []byte(AssToVTT(string(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))))
	}
	_, _ = w.Write(data)
}

// playerPage is the built-in video/audio player and book/comic reader.
func (s *Server) playerPage(w http.ResponseWriter, r *http.Request) {
	u, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	data := s.playerData(u, e, files, r)
	p := s.pageNamed(r, e.Media.Title, string(e.Media.Type), data)
	p.Type = e.Media.Type
	s.render(w, "player", p)
}

// playerData picks the file to play (?f=, else the next unwatched episode)
// and what goes with it: previous / next, other versions, markers. The PC and
// the TV player both use it.
func (s *Server) playerData(u *core.User, e *core.Entry, files []MediaFile, r *http.Request) map[string]any {
	preferred := s.Store.FilePrefs(e.ID)[""].Label
	cur, ok := fileAt(files, r)
	if !ok && len(files) > 0 {
		// default: next unwatched episode, else first file (of the type you prefer)
		cur = files[0]
		for _, f := range files {
			if !f.Hidden {
				cur = f
				break
			}
		}
		for _, f := range files {
			if f.Episode == e.Progress+1 && !f.Hidden {
				cur = f
				break
			}
		}
		cur = preferVariant(files, cur, preferred)
	}
	// Settings → Video player: open the largest (highest-quality) version of an episode
	if !ok && u.Settings.PlayerBest && cur.Kind == "video" && cur.Episode > 0 {
		for _, f := range files {
			if f.Kind == "video" && f.Episode == cur.Episode && f.Size > cur.Size {
				cur = f
			}
		}
	}
	data := map[string]any{"E": e, "M": e.Media, "Files": files, "Cur": cur, "Local": isLocalRequest(r), "Prev": -1, "Next": -1, "Set": u.Settings, "Stream": s.streaming(), "Eps": episodesByAbs(s.Store.MediaEpisodes(e.MediaID))}
	if u.Settings.EpisodeRatings && cur.Kind == "video" && cur.Episode > 0 {
		data["EpRate"] = s.playerEpRate(u, e, cur.Episode)
	}
	// markers and screenshots of this file (jump to them; add more)
	if shots, err := s.Store.ListShots(core.ShotFilter{UserID: u.ID, EntryID: e.ID, Sort: "time", Limit: 500}); err == nil {
		rel := filepath.ToSlash(cur.Rel)
		var here []map[string]any
		for _, sh := range shots {
			if sh.File == rel && sh.At >= 0 {
				here = append(here, map[string]any{"id": sh.ID, "at": sh.At, "when": fmtClock(sh.At), "title": sh.Title, "description": sh.Description, "image": shotImg(sh), "marker": sh.Marker})
			}
		}
		data["Marks"] = here
		data["FileRel"] = rel
		data["Spot"], _ = s.Store.PlayPosFor(u.ID, e.ID, rel) // where it was left
	}
	if cur.Kind == "video" && !u.Settings.NoPreviouslyOn {
		data["PrevOn"] = s.previouslyOn(u, e, time.Now())
	}
	// previous / next skip hidden files and other types of the same episode,
	// staying in the group you're watching (Dubbed, Subbed…)
	groups := fileGroups(files)
	data["Prev"], data["Next"] = stepInGroup(files, groups, cur, -1, preferred), stepInGroup(files, groups, cur, 1, preferred)
	if data["Next"] == -1 && cur.Kind == "video" {
		data["NextOrder"] = s.nextInOrder(u, e) // the next title of its watch order
	}
	if pl := playlistGroups(files, groups, cur); len(pl) > 1 {
		data["Groups"] = pl
	}
	// other versions of the same episode (e.g. 1080p and 720p releases)
	if cur.Kind == "video" && cur.Episode > 0 {
		var versions []MediaFile
		for _, f := range files {
			if f.Kind == "video" && f.Episode == cur.Episode && !f.Hidden && filepath.Dir(f.Rel) == filepath.Dir(cur.Rel) || f.Index == cur.Index {
				versions = append(versions, f)
			}
		}
		// files of one episode are also its "episode types" (dub, sub…); the
		// Quality picker lists them too, labelled by resolution
		if len(versions) > 1 {
			data["Versions"] = versions
		}
	}
	if cur.Kind == "epub" {
		if book, err := openEpub(cur.Path); err == nil {
			b, _ := json.Marshal(book.Chapters)
			data["Chapters"] = string(b)
			b, _ = json.Marshal(book.Contents)
			data["Contents"] = string(b)
		} else {
			data["Error"] = "This book can't be opened here: " + err.Error()
		}
	}
	if cur.Kind == "comic" {
		if pages, err := zipImages(cur.Path); err == nil {
			data["Pages"] = pages
		} else {
			data["Error"] = "Could not open archive: " + err.Error()
		}
	}
	return data
}

// ---------- EPUB / comic archives ----------

func zipImages(file string) ([]string, error) {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var out []string
	for _, f := range zr.File {
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
			out = append(out, f.Name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return naturalLess(out[i], out[j]) })
	return out, nil
}

// serveArchiveFile serves one file from inside an EPUB/CBZ (for the reader).
func (s *Server) serveArchiveFile(w http.ResponseWriter, r *http.Request) {
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	if !ok || (f.Kind != "epub" && f.Kind != "comic") {
		http.NotFound(w, r)
		return
	}
	inner := path.Clean(strings.TrimPrefix(r.PathValue("path"), "/"))
	zr, err := zip.OpenReader(f.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer zr.Close()
	zf := zipFind(&zr.Reader, inner)
	if zf == nil {
		http.NotFound(w, r)
		return
	}
	rc, err := zf.Open()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer rc.Close()
	ct := bookTypes[strings.ToLower(path.Ext(inner))]
	if ct == "" {
		ct = mime.TypeByExtension(strings.ToLower(path.Ext(inner)))
	}
	// book HTML runs sandboxed: no scripts, same-origin styles/images only
	w.Header().Set("Content-Security-Policy", "default-src 'self' data:; style-src 'self' 'unsafe-inline' data:; img-src 'self' data:; script-src 'none'")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	var body io.Reader = io.LimitReader(rc, 64<<20)
	if ext := strings.ToLower(path.Ext(inner)); f.Kind == "epub" && (ext == "" || ext == ".xml" || strings.HasPrefix(ext, ".xht") || strings.HasPrefix(ext, ".htm")) {
		b, err := io.ReadAll(io.LimitReader(rc, epubPageLimit))
		if err != nil {
			http.Error(w, "this page of the book is damaged", 500)
			return
		}
		if isBookPage(inner, b) {
			page, charset := bookPage(b)
			b, ct = page, "text/html; charset="+charset
		}
		body = bytes.NewReader(b)
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	_, _ = io.Copy(w, body)
}

// ---------- open externally (only for the machine GoTracker runs on) ----------

func (s *Server) openExternally(w http.ResponseWriter, r *http.Request) {
	u, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	if !isLocalRequest(r) {
		writeJSON(w, 403, map[string]string{"error": "Open externally only works on the computer running GoTracker, at its http://localhost address — copy the path instead."})
		return
	}
	target := e.LocalPath
	if f, ok := fileAt(files, r); ok {
		target = f.Path
	}
	reveal := r.FormValue("reveal") == "1"
	app, args := "", ""
	st := u.Settings
	isGame := e.Media.Type == core.Game || e.Media.Type == core.VN || e.Media.Type == core.Mod
	// a folder: open the file to play (the next episode), not the folder
	if !reveal && !isGame {
		if fi, err := os.Stat(target); err == nil && fi.IsDir() {
			for _, f := range files {
				if f.Hidden {
					continue
				}
				if target == e.LocalPath || (f.Episode > 0 && f.Episode == e.Progress+1) {
					target = f.Path
				}
				if f.Episode == e.Progress+1 {
					break
				}
			}
		}
	}
	// a game: start its program (from its own folder), not open the folder.
	// Only the game's linked folder is used (never a path from the request),
	// and the program must be a file inside it that passes the path guard.
	if !reveal && isGame {
		if dir, ok := localFile(e.LocalPath); ok && runtime.GOOS == "windows" && s.pathAllowed(u, dir) {
			if x, ok := imports.ReadXboxGame(dir); ok { // Windows starts these by their app id
				cmd := exec.Command("explorer", `shell:AppsFolder\`+x.AppID) // #nosec G204 -- fixed system opener; AppID is letters, digits and "._-!" only; local requests only
				if err := cmd.Start(); err != nil {
					writeJSON(w, 500, map[string]string{"error": err.Error()})
					return
				}
				go cmd.Wait()
				writeJSON(w, 200, map[string]string{"ok": "Started " + e.Media.Title})
				return
			}
		}
		exe := ""
		if dir, ok := localFile(e.LocalPath); ok && s.pathAllowed(u, dir) {
			if found := gameExecutable(dir, e.Media.Title); found != "" {
				if clean, ok := localFile(found); ok && s.pathAllowed(u, clean) && isGameProgram(clean) {
					if fi, err := os.Stat(clean); err == nil && (fi.Mode().IsRegular() || (runtime.GOOS == "darwin" && fi.IsDir())) {
						exe = clean
					}
				}
			}
		}
		if exe == "" {
			writeJSON(w, 404, map[string]string{"error": "No program to start was found in the game's folder. Use Open folder location, or link the game to its launcher (Steam, Playnite, Epic…) to start it through its launcher."})
			return
		}
		var cmd *exec.Cmd
		if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(exe), ".app") {
			cmd = exec.Command("open", exe) // #nosec G204 -- fixed system opener; exe is inside the game's linked folder; local requests only
		} else {
			cmd = exec.Command(exe) // #nosec G204 -- the game's own program inside its linked folder (an allowed media folder), no shell; local requests only
			cmd.Dir = filepath.Dir(exe)
		}
		err := cmd.Start()
		if runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(740)) {
			// it asks for administrator rights: Windows' own opener shows that question
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", exe) // #nosec G204 -- fixed system opener; exe is inside the game's linked folder; local requests only
			cmd.Dir = filepath.Dir(exe)
			err = cmd.Start()
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		go cmd.Wait()
		writeJSON(w, 200, map[string]string{"ok": "Started " + filepath.Base(exe)})
		return
	}
	if reveal {
		if st.FileManagerApp != "" {
			app, target = st.FileManagerApp, filepath.Dir(target)
		}
	} else {
		switch e.Media.Type.Info().ConsumeWord {
		case "read":
			app, args = st.ReaderApp, st.ReaderArgs
			if (e.Media.Type == core.Comic || e.Media.Type == core.Manga) && st.ComicApp != "" {
				app = st.ComicApp
			}
		case "listen":
			app, args = st.PlayerApp, st.PlayerArgs
			if st.MusicApp != "" {
				app = st.MusicApp
			}
		case "watch":
			app, args = st.PlayerApp, st.PlayerArgs
		}
		// no player chosen in Settings: VLC when it's installed
		if app == "" && (e.Media.Type.Info().ConsumeWord == "watch" || e.Media.Type.Info().ConsumeWord == "listen") {
			app = findVLC()
		}
	}
	if app != "" {
		if abs, err := core.CleanAbs(app); err != nil {
			app = ""
		} else if fi, err := os.Stat(abs); err != nil || fi.IsDir() {
			writeJSON(w, 400, map[string]string{"error": "the player/reader app in Settings → External apps doesn't exist: " + app})
			return
		} else {
			app = abs
		}
	}
	// no shell is involved: the program and the file are passed as separate
	// arguments, and only to the computer GoTracker runs on (local requests only)
	var cmd *exec.Cmd
	switch {
	case app != "":
		cmd = exec.Command(app, append(splitArgs(args), target)...) // #nosec G204 -- user's own configured player and arguments, no shell; local requests only
	case reveal && runtime.GOOS == "windows":
		cmd = exec.Command("explorer", "/select,", target) // #nosec G204 -- fixed system opener; target is a linked media file in an allowed folder
	case reveal && runtime.GOOS == "darwin":
		cmd = exec.Command("open", "-R", target) // #nosec G204 -- fixed system opener; target is a linked media file in an allowed folder
	case reveal:
		cmd = exec.Command("xdg-open", filepath.Dir(target)) // #nosec G204 -- fixed system opener; target is a linked media file in an allowed folder
	case runtime.GOOS == "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target) // #nosec G204 -- fixed system opener; target is a linked media file in an allowed folder
	case runtime.GOOS == "darwin":
		cmd = exec.Command("open", target) // #nosec G204 -- fixed system opener; target is a linked media file in an allowed folder
	default:
		cmd = exec.Command("xdg-open", target) // #nosec G204 -- fixed system opener; target is a linked media file in an allowed folder
	}
	if err := cmd.Start(); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	go cmd.Wait()
	writeJSON(w, 200, map[string]string{"ok": "opened " + filepath.Base(target)})
}

// splitArgs splits extra program arguments on spaces, keeping "quoted parts"
// together. No shell is involved.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQ, have := false, false
	for _, r := range s {
		switch {
		case r == '"':
			inQ, have = !inQ, true
		case (r == ' ' || r == '\t') && !inQ:
			if have {
				out = append(out, cur.String())
				cur.Reset()
				have = false
			}
		default:
			cur.WriteRune(r)
			have = true
		}
	}
	if have {
		out = append(out, cur.String())
	}
	return out
}

func (s *Server) localPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	qv := r.URL.Query()
	moved := s.relocateMoved(u.ID) // files that moved to another media folder
	f := core.EntryFilter{UserID: u.ID, HasLocal: true, Sort: "title", NoAdult: !u.Settings.ShowAdult}
	if t := core.MediaType(qv.Get("type")); t.Valid() {
		f.Type = t
	}
	entries, _, _ := s.Store.ListEntries(f)
	type row struct {
		E      *core.Entry
		OK     bool
		Files  int
		Size   int64
		Kind   string
		Launch string
		Rel    string // the path inside its media folder (the full one is in E.LocalPath)
		Open   string // the Open button's words: "Play ep 19", "Read"…
		Empty  bool   // the folder is there, with nothing in it GoTracker can open
	}
	roots := s.mediaRoots()
	q := strings.ToLower(strings.TrimSpace(qv.Get("q")))
	show := qv.Get("show")
	var rows []row
	unreachable, emptyN, files, size := 0, 0, 0, int64(0) // of every linked entry, before "show"
	inRoot := map[string]int{}
	warmMediaLists(entries, func(e *core.Entry) bool { return s.pathAllowed(u, e.LocalPath) })
	for _, e := range entries {
		if q != "" && !strings.Contains(strings.ToLower(e.Media.Title+" "+e.LocalPath), q) {
			continue
		}
		rw := row{E: e, Rel: relToRoots(e.LocalPath, roots)}
		next := false
		if s.pathAllowed(u, e.LocalPath) {
			if files, _, err := s.entryMediaFiles(e); err == nil {
				rw.OK = true
				for _, f := range files {
					if !f.Hidden {
						rw.Files++
						rw.Size += f.Size
						if f.Episode == e.Progress+1 {
							next = true
						}
					}
				}
				if len(files) > 0 {
					rw.Kind = files[0].Kind
				}
				if t := e.Media.Type; t == core.Game || t == core.VN || t == core.Mod {
					rw.Kind = "game" // a soundtrack in the folder doesn't make it music
				}
			}
		}
		switch {
		case rw.Kind == "video" && next && rw.Files > 1:
			rw.Open = "Play ep " + strconv.Itoa(e.Progress+1)
		case rw.Kind == "video":
			rw.Open = "Play"
		case rw.Kind == "audio":
			rw.Open = "Listen"
		case rw.Kind == "game":
			rw.Open = "Play"
		case rw.Kind == "epub" || rw.Kind == "pdf" || rw.Kind == "comic":
			rw.Open = "Read"
		default:
			rw.Open = "Open"
		}
		rw.Launch = gameLaunchURL(e)
		empty := rw.OK && rw.Files == 0 && rw.Kind != "game"
		rw.Empty = empty
		switch {
		case !rw.OK:
			unreachable++
		case empty:
			emptyN++
		}
		if rw.Kind != "game" { // an installed game's files aren't media
			files += rw.Files
			size += rw.Size
		}
		inRoot[rootOf(e.LocalPath, roots)]++
		switch show {
		case "unreachable":
			if rw.OK {
				continue
			}
		case "empty":
			if !empty {
				continue
			}
		case "problems":
			if rw.OK && !empty {
				continue
			}
		default:
			show = ""
		}
		rows = append(rows, rw)
	}
	sortBy := qv.Get("sort")
	switch sortBy {
	case "recent":
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].E.UpdatedAt > rows[j].E.UpdatedAt })
	case "files":
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Files > rows[j].Files })
	case "size":
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Size > rows[j].Size })
	default:
		sortBy = "title"
	}
	// how many entries with local files each library has (for the tabs)
	counts := map[string]int{}
	total := 0
	if rs, err := s.Store.DB.Query(`SELECT m.type, count(*) FROM entries e JOIN media m ON m.id=e.media_id AND`+core.AgeOK+` WHERE e.user_id=? AND e.local_path<>'' GROUP BY m.type`, u.ID); err == nil {
		for rs.Next() {
			var t string
			var n int
			if rs.Scan(&t, &n) == nil {
				counts[t] = n
				total += n
			}
		}
		_ = rs.Close()
	}
	// the media folders, with the ones that aren't there (a drive that isn't
	// plugged in, a network share that's off)
	type folder struct {
		Path, Name string
		Gone       bool
		N          int
	}
	var folders []folder
	for _, root := range roots {
		_, err := os.Stat(root)
		folders = append(folders, folder{Path: root, Name: firstNonEmptyStr(strings.Trim(filepath.Base(root), `\/.`), root), Gone: err != nil, N: inRoot[root]})
	}
	s.render(w, "local", s.page(r, "Local files", "local", map[string]any{"Rows": rows, "Folders": folders, "Admin": u.IsAdmin, "Counts": counts, "Total": total, "Moved": moved,
		"Unreachable": unreachable, "Empty": emptyN, "Files": files, "Size": size,
		"Q": qv.Get("q"), "Sort": sortBy, "Show": show, "Type": string(f.Type)}))
}

// rootOf is the media folder that holds path, "" for none of them.
func rootOf(p string, roots []string) string {
	for _, root := range roots {
		if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			return root
		}
	}
	return ""
}

// relToRoots is path inside the media folder that holds it ("Anime/Frieren"),
// or the whole path when it's in none of them.
func relToRoots(p string, roots []string) string {
	for _, root := range roots {
		if rel, err := filepath.Rel(root, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return p
}

// probeCache keeps what ffmpeg said about a file, by path, size and time.
var probeCache sync.Map

// probeFile reads a video's streams and chapters, once for as long as the file
// stays the same.
func probeFile(ctx context.Context, p string, st os.FileInfo) (intro.Info, error) {
	ck := p + "|" + strconv.FormatInt(st.Size(), 10) + "|" + st.ModTime().String()
	if v, ok := probeCache.Load(ck); ok {
		return v.(intro.Info), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	in, err := intro.Probe(ctx, p)
	if err == nil {
		probeCache.Store(ck, in)
	}
	return in, err
}

// serveMediaInfo is a video file's streams, for the player's details label
// (GET /media/{id}/{n}/info). Needs ffmpeg; without it the label shows what
// the browser knows.
func (s *Server) serveMediaInfo(w http.ResponseWriter, r *http.Request) {
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, ok := localFile(f.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	st, err := os.Stat(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	out := map[string]any{"name": filepath.Base(p), "size": st.Size(), "container_ext": strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".")}
	if in, err := probeFile(r.Context(), p, st); err != nil {
		out["probe_error"] = err.Error()
	} else {
		out["probe"] = in
		out["qualities"] = s.convertChoices(in)
	}
	writeJSON(w, http.StatusOK, out)
}

// entryFileList lists an entry's files with each episode's absolute number:
// "S05E01" becomes the show's episode that is season 5's first, when the
// episode list knows the seasons, so it doesn't land on season 1 episode 1.
func (s *Server) entryFileList(e *core.Entry) ([]MediaFile, error) {
	files, err := listMediaFiles(e.LocalPath)
	if err != nil {
		return nil, err
	}
	files = s.linkedFiles(e, files)
	absolutize(files, s.Store.MediaEpisodes(e.MediaID))
	return files, nil
}

// absolutize turns season + number into the absolute episode number.
func absolutize(files []MediaFile, eps []core.Episode) {
	bySE := map[[2]int]int{}
	for _, ep := range eps {
		if ep.Season > 0 && ep.Number > 0 && ep.Abs > 0 {
			bySE[[2]int{ep.Season, ep.Number}] = ep.Abs
		}
	}
	if len(bySE) == 0 {
		return
	}
	for i := range files {
		if f := files[i]; f.Season > 0 && f.SeasonEp > 0 {
			if a, ok := bySE[[2]int{f.Season, f.SeasonEp}]; ok {
				files[i].Episode = a
			}
		}
	}
}

// EpShort is the file's episode for lists: "S5 E1", or "12".
func (f MediaFile) EpShort() string {
	if f.Season > 0 && f.SeasonEp > 0 {
		return fmt.Sprintf("S%d E%d", f.Season, f.SeasonEp)
	}
	if f.Episode > 0 {
		return strconv.Itoa(f.Episode)
	}
	return ""
}

// ListLabel is what a file list shows next to EpShort: "Episode 1" (with its
// type, "Episode 1 · Uncut", when the episode has more than one file), or the
// file name when no episode is known. The file name stays in the tooltip.
func (f MediaFile) ListLabel() string {
	n := f.SeasonEp
	if f.Season == 0 || n == 0 {
		n = f.Episode
	}
	if n <= 0 {
		return f.Name
	}
	if f.Variant != "" {
		return fmt.Sprintf("%s %d · %s", f.unitWord(), n, f.Variant)
	}
	return f.unitWord() + " " + strconv.Itoa(n)
}

// unitWord: "Chapter" for what the reader shows, else "Episode".
func (f MediaFile) unitWord() string {
	if readerKind(f.Kind) {
		return "Chapter"
	}
	return "Episode"
}

// EpLong is the file's episode for titles: "Season 5 · Episode 1", or "Episode 12".
func (f MediaFile) EpLong() string {
	if f.Season > 0 && f.SeasonEp > 0 {
		return fmt.Sprintf("Season %d · Episode %d", f.Season, f.SeasonEp)
	}
	if f.Episode > 0 {
		return f.unitWord() + " " + strconv.Itoa(f.Episode)
	}
	return ""
}

// fnvString: a short hash of s (for ETags).
func fnvString(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

// warmMediaLists reads the folders of many entries, eight at a time, so a
// page listing them (Local files) waits for the slowest drive, not for all of
// them one after another.
func warmMediaLists(entries []*core.Entry, ok func(*core.Entry) bool) {
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, e := range entries {
		if e.LocalPath == "" || !ok(e) {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func(root string) {
			defer func() { <-slots; wg.Done() }()
			_, _ = listMediaFiles(root)
		}(e.LocalPath)
	}
	wg.Wait()
}

// episodesByAbs is an episode list by absolute number (the player's lists).
func episodesByAbs(eps []core.Episode) map[int]core.Episode {
	out := make(map[int]core.Episode, len(eps))
	for _, ep := range eps {
		out[ep.Abs] = ep
	}
	return out
}

// epRate is the player's "Rate this episode": the score in the user's scale
// (0 = not rated) and a few quick ones to pick from.
type epRate struct {
	Ep        int
	Score     float64
	Max, Step float64
	Quick     []float64
}

func (s *Server) playerEpRate(u *core.User, e *core.Entry, ep int) epRate {
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	x := epRate{Ep: ep, Max: rs.Max, Step: rs.Step}
	if r, ok := s.Store.EpisodeRatings(u.ID, e.ID)[ep]; ok && r.Score != nil {
		x.Score = rs.ToUser(*r.Score)
	}
	if rs.Max <= 5 {
		for v := 1.0; v <= rs.Max; v++ {
			x.Quick = append(x.Quick, v)
		}
	} else {
		for _, p := range []float64{.4, .5, .6, .7, .8, .9, 1} {
			x.Quick = append(x.Quick, rs.Max*p)
		}
	}
	return x
}
