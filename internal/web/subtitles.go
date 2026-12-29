package web

import (
	"gotracker/internal/core"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Subtitle discovery for local videos. A subtitle belongs to a video when:
//   - it sits next to the video and starts with the video's name
//     (Show S01E08.srt, Show S01E08.en.srt, Show S01E08.English.vtt), or
//   - it is in a "Subs"/"Subtitles" folder next to the video (or one level up) and
//     either starts with the video's name, has the same episode number, or sits in a
//     sub-folder named after the video (Subs/Show S01E08/2_English.srt), or
//   - the Subs folder only holds subtitles for a single video (a movie).

var subExts = map[string]bool{".srt": true, ".vtt": true, ".ass": true, ".ssa": true}

var subDirNames = map[string]bool{"subs": true, "subtitles": true, "subtitle": true, "sub": true}

// hasVideos says whether a folder holds video files itself.
func hasVideos(dir string) bool {
	list, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range list {
		if !e.IsDir() && mediaKinds[strings.ToLower(filepath.Ext(e.Name()))] == "video" {
			return true
		}
	}
	return false
}

// dirCache avoids re-reading the same folder for every episode.
type dirCache map[string][]os.DirEntry

func (c dirCache) read(dir string) []os.DirEntry {
	if v, ok := c[dir]; ok {
		return v
	}
	var ents []os.DirEntry
	if p, ok := localFile(dir); ok {
		ents, _ = os.ReadDir(p)
	}
	c[dir] = ents
	return ents
}

func isSub(name string) bool { return subExts[strings.ToLower(filepath.Ext(name))] }

// subsFor finds the subtitle files for a video.
func subsFor(video string, cache dirCache) []string {
	dir := filepath.Dir(video)
	base := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	lbase := strings.ToLower(base)
	ep := episodeOf(filepath.Base(video))
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	// 1. next to the video
	for _, d := range cache.read(dir) {
		if !d.IsDir() && isSub(d.Name()) && strings.HasPrefix(strings.ToLower(d.Name()), lbase) {
			add(filepath.Join(dir, d.Name()))
		}
	}
	// 2. Subs / Subtitles folders next to the video or one level up
	var subDirs []string
	for _, parent := range []string{dir, filepath.Dir(dir)} {
		for _, d := range cache.read(parent) {
			if d.IsDir() && subDirNames[strings.ToLower(d.Name())] {
				subDirs = append(subDirs, filepath.Join(parent, d.Name()))
			}
		}
	}
	for _, sd := range subDirs {
		ents := cache.read(sd)
		var loose []string
		for _, d := range ents {
			p := filepath.Join(sd, d.Name())
			ln := strings.ToLower(d.Name())
			if d.IsDir() {
				// Subs/<video name>/*.srt
				if ln == lbase || strings.HasPrefix(ln, lbase) {
					for _, f := range cache.read(p) {
						if !f.IsDir() && isSub(f.Name()) {
							add(filepath.Join(p, f.Name()))
						}
					}
				}
				continue
			}
			if !isSub(d.Name()) {
				continue
			}
			loose = append(loose, p)
			if strings.HasPrefix(ln, lbase) || (ep > 0 && episodeOf(d.Name()) == ep) {
				add(p)
			}
		}
		// a Subs folder with no per-episode naming next to a single video (a movie)
		if len(out) == 0 && len(loose) > 0 && countVideos(dir, cache) == 1 {
			for _, p := range loose {
				add(p)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return subRank(out[i]) < subRank(out[j]) })
	if len(out) > 30 {
		out = out[:30]
	}
	return out
}

func countVideos(dir string, cache dirCache) int {
	n := 0
	for _, d := range cache.read(dir) {
		if !d.IsDir() && mediaKinds[strings.ToLower(filepath.Ext(d.Name()))] == "video" {
			n++
		}
	}
	return n
}

// subRank puts English and "default" tracks first, forced/SDH tracks later.
func subRank(p string) int {
	n := strings.ToLower(filepath.Base(p))
	r := 5
	for _, k := range []string{"english", ".en.", ".eng.", "_en.", "en.srt", "eng.srt"} {
		if strings.Contains(n, k) {
			r = 1
			break
		}
	}
	if strings.Contains(n, "forced") || strings.Contains(n, "sdh") {
		r += 2
	}
	return r
}

// subLabel gives a subtitle track a readable name ("English", "2_English" → "English").
func subLabel(p, video string) string {
	n := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	vb := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	if l := strings.Trim(strings.TrimPrefix(n, vb), " ._-"); l != "" {
		n = l
	}
	// "2_English" → "English"
	if i := strings.IndexAny(n, "_ "); i > 0 && i <= 3 && strings.Trim(n[:i], "0123456789") == "" {
		n = n[i+1:]
	}
	langs := map[string]string{"en": "English", "eng": "English", "ja": "Japanese", "jpn": "Japanese", "es": "Spanish", "spa": "Spanish",
		"fr": "French", "fre": "French", "fra": "French", "de": "German", "ger": "German", "deu": "German", "it": "Italian", "ita": "Italian",
		"pt": "Portuguese", "por": "Portuguese", "ru": "Russian", "rus": "Russian", "zh": "Chinese", "chi": "Chinese", "ko": "Korean", "kor": "Korean"}
	if l, ok := langs[strings.ToLower(n)]; ok {
		return l
	}
	if n == "" {
		return "Subtitles"
	}
	return n
}

// pickSub chooses the subtitle track a hover preview or entry-page clip shows:
// none when subtitles are off (Settings → Video player), else the one in the
// preferred language, else the first.
func pickSub(st core.UserSettings, f MediaFile) *int {
	if st.PlayerSubs == "off" || len(f.Subs) == 0 {
		return nil
	}
	k := 0
	if lang := strings.ToLower(strings.TrimSpace(st.PlayerSubLang)); lang != "" {
		for i, sp := range f.Subs {
			if strings.Contains(strings.ToLower(subLabel(sp, f.Path)), lang) || strings.Contains(strings.ToLower(filepath.Base(sp)), "."+lang+".") {
				k = i
				break
			}
		}
	}
	return &k
}
