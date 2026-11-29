package web

import "gotracker/internal/core"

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
