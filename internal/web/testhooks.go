package web

import (
	"gotracker/internal/cast"
	"gotracker/internal/core"
)

// Exported for the tests in test/web (Go keeps a package's private names
// private to its own folder). Nothing in GoTracker itself uses these.

// CookieName is the session cookie's name.
const CookieName = cookieName

// TwoFACookie is the "second step of login pending" cookie's name.
const TwoFACookie = twoFACookie

// LocalPath keeps a redirect target on this site.
func LocalPath(to string) string { return localPath(to) }

// DirCache caches folder listings while looking for subtitles.
type DirCache = dirCache

// SubsFor finds the subtitle files next to a video.
func SubsFor(video string, cache DirCache) []string { return subsFor(video, cache) }

// SubLabel names a subtitle file ("English", "Signs & Songs"…).
func SubLabel(p, video string) string { return subLabel(p, video) }

// GuessTitle turns a folder or file name into a title and year.
func GuessTitle(name string, isFile bool) (string, int) { return guessTitle(name, isFile) }

// ScanCandidate is a folder or file found in the media folders.
type ScanCandidate = scanCandidate

// MatchCandidates pairs scanned folders with library entries.
func MatchCandidates(c []ScanCandidate, e []*core.Entry) ([]scanMatch, []ScanCandidate) {
	return matchCandidates(c, e)
}

// ListMediaFiles lists the playable/readable files under a folder.
func ListMediaFiles(root string) ([]MediaFile, error) { return listMediaFiles(root) }

// TookText says how long a title took ("Took 3 weeks to watch").
func TookText(start, end, word string) string { return tookText(start, end, word) }

// FindMoved looks for a moved folder under the media folders.
func FindMoved(old string, roots []string) string { return findMoved(old, roots) }

// AnnotateVariants names the types of episodes with more than one file and
// returns how many such episodes there are.
func AnnotateVariants(files []MediaFile, prefs map[string]core.FilePref) int {
	return len(annotateVariants(files, prefs))
}

// StepInGroup finds the previous (-1) or next (1) file from file cur,
// staying in its group (Dubbed, Subbed…).
func StepInGroup(files []MediaFile, cur, dir int, preferred string) int {
	return stepInGroup(files, fileGroups(files), files[cur], dir, preferred)
}

// PlaylistGroupLabels lists the player's file-list groups.
func PlaylistGroupLabels(files []MediaFile) []string {
	var out []string
	for _, g := range playlistGroups(files, fileGroups(files), files[0]) {
		out = append(out, g.Label)
	}
	return out
}

// RememberTTL is how long "Keep me signed in" lasts.
var RememberTTL = rememberTTL

// SplitArgs splits extra program arguments.
func SplitArgs(s string) []string { return splitArgs(s) }

// SuggestLibraries picks the library for each new item from the media folders.
func SuggestLibraries(c []ScanCandidate, e []*core.Entry, want core.MediaType) {
	suggestLibraries(c, e, want)
}
func LocalFile(p string) (string, bool) { return localFile(p) }

// CastFound adds a TV as if the search had found it.
func CastFound(d cast.Device) {
	casting.mu.Lock()
	casting.found = map[string]cast.Device{d.ID: d}
	casting.mu.Unlock()
}
