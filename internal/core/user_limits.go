package core

import (
	"strings"
)

// Limits on an account, set by an admin (Admin → Accounts): titles rated above
// an age are hidden, and single features can be turned off. Only the age limit
// itself is kept, never a date of birth. The account is told what is set
// (LimitsNew) and can read it any time under Settings → Account.
//
// A row in user_limits is an account with limits. Admins never have one.

// The features that can be turned off for an account.
const (
	FeatPlay    = "play"
	FeatGames   = "games"
	FeatParty   = "party"
	FeatComment = "comment"
	FeatOnline  = "online"
	FeatTrailer = "trailers"
	FeatAdd     = "add"
	FeatEdit    = "edit"
	FeatDelete  = "delete"
	FeatImport  = "import"
	FeatShare   = "share"
	FeatApps    = "apps"
)

// Feature describes one of them for the admin's form and the account's notice.
type Feature struct {
	Key, Name, Hint, Off string // Off: how the account is told ("play files…")
	Group                string
}

// Features lists them in the order they are shown.
// i18n: text
var Features = []Feature{
	{FeatPlay, "Play and read files", "Videos, music, books and comics from this server, the Play now page and the disc drive", "play or read files from this server", "Watching and playing"},
	{FeatGames, "Start games", "The Play button on games, and opening files in other programs", "start games or open files in other programs", "Watching and playing"},
	{FeatTrailer, "Online videos", "Trailers and other videos from YouTube, Niconico and AnimeThemes", "play trailers and other online videos", "Watching and playing"},
	{FeatParty, "Watch together", "Start a watch party or join one", "start or join Watch together", "With other people"},
	{FeatComment, "Comment", "Write comments and replies. Reading them stays possible", "write comments", "With other people"},
	{FeatShare, "Share and compare", "Share lists with other accounts, open shared lists and compare scores", "share lists or compare scores", "With other people"},
	{FeatOnline, "Search online", "Look for titles on the metadata sites, Seasonal and the release radar", "search for titles online", "The library"},
	{FeatAdd, "Add titles", "Add new titles, from a search or by hand", "add titles", "The library"},
	{FeatEdit, "Edit title details", "Titles, descriptions, covers and age ratings, which every account shares", "change the details of titles", "The library"},
	{FeatDelete, "Delete titles", "Remove titles from their own library", "delete titles", "The library"},
	{FeatImport, "Import and sync", "Import files and link accounts on other sites", "import files or link other accounts", "The library"},
	{FeatApps, "Apps and e-readers", "API tokens, webhooks, KOReader and the book catalogue", "connect apps and e-readers", "The library"},
}

// AgeSteps are the age limits offered.
var AgeSteps = []int{0, 6, 7, 10, 12, 13, 14, 15, 16, 17}

// Limits is what an admin has set for one account.
type Limits struct {
	MaxAge      int             // hide titles rated above this age (-1: no limit)
	HideUnrated bool            // with an age limit: also hide titles without a rating
	Off         map[string]bool // features turned off
	Note        string          // a message from the admin, shown with the notice
	SetAt       string
	SeenAt      string // when the account read the notice
}

// Any reports whether anything is limited.
func (l Limits) Any() bool { return l.MaxAge >= 0 || len(l.Off) > 0 }

// New reports limits the account hasn't been shown yet.
func (l Limits) New() bool { return l.Any() && l.SeenAt == "" }

// OffList lists what is turned off, in the order of Features.
func (l Limits) OffList() []Feature {
	var out []Feature
	for _, f := range Features {
		if l.Off[f.Key] {
			out = append(out, f)
		}
	}
	return out
}

// Hides reports whether a title is above the account's age limit.
func (l Limits) Hides(m *Media) bool {
	if l.MaxAge < 0 || m == nil {
		return false
	}
	return l.HidesAge(m.AgeMin, m.AgeRating, m.IsAdult)
}

// HidesAge is Hides for a title known only by its rating. A rating nobody
// could read as an age counts as none.
func (l Limits) HidesAge(min int, label string, adult bool) bool {
	if l.MaxAge < 0 {
		return false
	}
	if min == 0 && label == "" {
		min = -1 // a title that was never saved: 0 is only "not filled in"
	}
	return adult || min > l.MaxAge || (l.HideUnrated && min < 0)
}

// Can reports whether the account may use a feature.
func (u *User) Can(feature string) bool { return u != nil && (u.IsAdmin || !u.Limits.Off[feature]) }

// LimitClass is what the page's body carries, so buttons for what is turned
// off aren't shown. The server refuses them either way.
func (u *User) LimitClass() string {
	if u == nil || u.IsAdmin {
		return ""
	}
	var b strings.Builder
	for _, f := range Features {
		if u.Limits.Off[f.Key] {
			b.WriteString(" lim-" + f.Key)
		}
	}
	return b.String()
}

// overAge is the condition "title m is above the age limit of row l".
const overAge = `l.max_age>=0 AND (m.is_adult=1 OR m.age_min>l.max_age OR (l.hide_unrated=1 AND m.age_min<0))`

// AgeOK keeps titles above an account's age limit out of a query over entries e
// and media m. Every query that shows an account its titles needs it.
const AgeOK = ` NOT EXISTS (SELECT 1 FROM user_limits l WHERE l.user_id=e.user_id AND ` + overAge + `) `

// ageOKActivity and the others are the same for tables that carry user_id themselves.
const (
	ageOKActivity = ` NOT EXISTS (SELECT 1 FROM user_limits l WHERE l.user_id=a.user_id AND ` + overAge + `) `
	ageOKReminder = ` NOT EXISTS (SELECT 1 FROM user_limits l WHERE l.user_id=r.user_id AND ` + overAge + `) `
	ageOKShot     = ` NOT EXISTS (SELECT 1 FROM user_limits l WHERE l.user_id=s.user_id AND ` + overAge + `) `
	ageOKHistory  = ` NOT EXISTS (SELECT 1 FROM user_limits l JOIN media m ON m.id=history.media_id WHERE l.user_id=history.user_id AND ` + overAge + `) `
	ageOKViewer   = ` NOT EXISTS (SELECT 1 FROM user_limits l WHERE l.user_id=? AND ` + overAge + `) ` // someone else's titles, shown to this account
)

// AgeOKActivity is ageOKActivity for the web package.
const AgeOKActivity = ageOKActivity

func (s *Store) limitsOf(userID int64) Limits {
	l := Limits{MaxAge: -1}
	var off string
	if s.DB.QueryRow(`SELECT max_age,hide_unrated,off,note,set_at,seen_at FROM user_limits WHERE user_id=?`, userID).
		Scan(&l.MaxAge, &l.HideUnrated, &off, &l.Note, &l.SetAt, &l.SeenAt) != nil {
		return Limits{MaxAge: -1}
	}
	for _, k := range strings.Split(off, ",") {
		if k != "" {
			if l.Off == nil {
				l.Off = map[string]bool{}
			}
			l.Off[k] = true
		}
	}
	return l
}

// SetLimits saves an account's limits; the account is told about them on its
// next page. Limits that limit nothing are removed.
func (s *Store) SetLimits(userID int64, l Limits) error {
	if !l.Any() {
		_, err := s.DB.Exec(`DELETE FROM user_limits WHERE user_id=?`, userID)
		return err
	}
	var off []string
	for _, f := range l.OffList() {
		off = append(off, f.Key)
	}
	_, err := s.DB.Exec(`INSERT INTO user_limits(user_id,max_age,hide_unrated,off,note,set_at,seen_at) VALUES(?,?,?,?,?,?,'')
		ON CONFLICT(user_id) DO UPDATE SET max_age=excluded.max_age,hide_unrated=excluded.hide_unrated,off=excluded.off,note=excluded.note,set_at=excluded.set_at,seen_at=''`,
		userID, l.MaxAge, l.HideUnrated && l.MaxAge >= 0, strings.Join(off, ","), strings.TrimSpace(l.Note), Now())
	return err
}

// SeenLimits records that the account has read what is limited.
func (s *Store) SeenLimits(userID int64) error {
	_, err := s.DB.Exec(`UPDATE user_limits SET seen_at=? WHERE user_id=?`, Now(), userID)
	return err
}

// HiddenByAge counts how many of an account's own titles its age limit hides.
func (s *Store) HiddenByAge(userID int64) int {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND NOT `+AgeOK, userID).Scan(&n)
	return n
}
