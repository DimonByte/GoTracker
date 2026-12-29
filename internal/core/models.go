// Package core contains GoTracker's domain model, database access and
// business rules (progress, statuses, ratings, statistics, backups).
package core

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Season is one season of a TV show.
type Season struct {
	Number   int    `json:"number"`
	Episodes int    `json:"episodes"`
	Title    string `json:"title,omitempty"`
	AirDate  string `json:"air_date,omitempty"`
}

// Person is a cast / staff / creator credit.
type Person struct {
	Name      string `json:"name"`
	Native    string `json:"native,omitempty"` // name in the original script
	First     string `json:"first,omitempty"`
	Last      string `json:"last,omitempty"`
	Role      string `json:"role,omitempty"`
	Character string `json:"character,omitempty"`
	Image     string `json:"image,omitempty"`
	// ActorImage is the voice actor's photo when Image shows the character.
	ActorImage string `json:"actor_image,omitempty"`
	URL        string `json:"url,omitempty"`
}

// SourceRef says where a piece of metadata came from.
type SourceRef struct {
	Provider string `json:"provider"`
	URL      string `json:"url,omitempty"`
}

// Rating is a community score from one provider, normalised to 0-100.
type Rating struct {
	Score float64 `json:"score"`
	Count int     `json:"count,omitempty"`
	URL   string  `json:"url,omitempty"`
}

// ExternalID links a media item to an ID on another service.
type ExternalID struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`
	URL      string `json:"url,omitempty"`
}

// Media is shared metadata about a title (shared between users).
type Media struct {
	ID            int64                `json:"id"`
	Type          MediaType            `json:"type"`
	Title         string               `json:"title"`
	OriginalTitle string               `json:"original_title,omitempty"`
	AltTitles     []string             `json:"alt_titles,omitempty"`
	Year          int                  `json:"year,omitempty"`
	ReleaseDate   string               `json:"release_date,omitempty"`
	EndDate       string               `json:"end_date,omitempty"`
	Description   string               `json:"description,omitempty"`
	CoverURL      string               `json:"cover_url,omitempty"`
	CoverLocal    string               `json:"cover_local,omitempty"`
	BackdropURL   string               `json:"backdrop_url,omitempty"`
	BackdropLocal string               `json:"backdrop_local,omitempty"`
	AvgRating     float64              `json:"avg_rating,omitempty"` // 0-100
	RatingCount   int                  `json:"rating_count,omitempty"`
	Ratings       map[string]Rating    `json:"ratings,omitempty"`
	Runtime       int                  `json:"runtime,omitempty"`     // minutes per unit (or whole movie)
	TotalUnits    int                  `json:"total_units,omitempty"` // episodes, chapters, pages ...
	TotalSeasons  int                  `json:"total_seasons,omitempty"`
	Volumes       int                  `json:"volumes,omitempty"`
	Format        string               `json:"format,omitempty"` // TV, OVA, Hardcover, LP, PC ...
	AirStatus     string               `json:"air_status,omitempty"`
	Genres        []string             `json:"genres,omitempty"`
	Tags          []string             `json:"tags,omitempty"`
	Studios       []string             `json:"studios,omitempty"` // studios, networks, publishers, developers
	Creators      []Person             `json:"creators,omitempty"`
	Cast          []Person             `json:"cast,omitempty"`
	Staff         []Person             `json:"staff,omitempty"`
	AllCast       []Person             `json:"-"` // everyone a site lists, when it says; Cast and Staff are the first few. Read them with Store.MediaPeople
	AllStaff      []Person             `json:"-"`
	Voices        []Voice              `json:"-"` // filled by a site; nil = it wasn't asked. Read them with Store.MediaVoices
	Platforms     []string             `json:"platforms,omitempty"`
	Country       string               `json:"country,omitempty"`
	Language      string               `json:"language,omitempty"`
	IsAdult       bool                 `json:"is_adult,omitempty"`
	AgeRating     string               `json:"age_rating,omitempty"`  // short label: "All", "13+", "M", "18+"
	AgeMin        int                  `json:"age_min"`               // minimum age, -1 = unknown
	Seasons       []Season             `json:"seasons,omitempty"`     // episode counts per season (TV)
	NextAirAt     string               `json:"next_air_at,omitempty"` // RFC3339
	NextEpisode   int                  `json:"next_episode,omitempty"`
	Sources       map[string]SourceRef `json:"sources,omitempty"` // field -> where it came from
	Extra         map[string]string    `json:"extra,omitempty"`
	Manual        bool                 `json:"manual,omitempty"`
	MetaUpdatedAt string               `json:"meta_updated_at,omitempty"`
	CreatedAt     string               `json:"created_at,omitempty"`
	UpdatedAt     string               `json:"updated_at,omitempty"`
	IDs           []ExternalID         `json:"ids,omitempty"`
}

// ID returns the external id for provider, or "".
func (m *Media) ExtID(provider string) string {
	for _, e := range m.IDs {
		if e.Provider == provider {
			return e.ID
		}
	}
	return ""
}

// ProviderID writes an outside id the one way it is stored. TMDB numbers its
// films and shows separately, so its ids carry which it is ("movie:603",
// "tv:1396"); some sources give only the number.
func ProviderID(provider, id string, t MediaType) string {
	if provider != "tmdb" || id == "" || strings.Trim(id, "0123456789") != "" {
		return id
	}
	switch t {
	case Movie:
		return "movie:" + id
	case TV:
		return "tv:" + id
	}
	return id
}

// AddID adds/replaces an external id.
func (m *Media) AddID(provider, id, url string) {
	id = ProviderID(provider, id, m.Type)
	if id == "" || provider == "" {
		return
	}
	for i, e := range m.IDs {
		if e.Provider == provider {
			m.IDs[i].ID = id
			if url != "" {
				m.IDs[i].URL = url
			}
			return
		}
	}
	m.IDs = append(m.IDs, ExternalID{provider, id, url})
}

// SetSource records the provider for a field.
func (m *Media) SetSource(field, provider, url string) {
	if m.Sources == nil {
		m.Sources = map[string]SourceRef{}
	}
	m.Sources[field] = SourceRef{provider, url}
}

// SetRating stores a provider rating and promotes it to the main rating when none exists.
func (m *Media) SetRating(provider string, score float64, count int, url string) {
	if score <= 0 {
		return
	}
	if m.Ratings == nil {
		m.Ratings = map[string]Rating{}
	}
	m.Ratings[provider] = Rating{Score: math.Round(score*10) / 10, Count: count, URL: url}
	if m.AvgRating == 0 {
		m.AvgRating = math.Round(score*10) / 10
		m.RatingCount = count
		m.SetSource("rating", provider, url)
	}
}

// SiteAverage is the plain average of the scores the metadata sites give
// (0-100) and how many there are; the title's own average rating when no
// site's score was kept.
func (m *Media) SiteAverage() (avg float64, n int) {
	sum := 0.0
	for _, r := range m.Ratings {
		if r.Score > 0 {
			sum, n = sum+r.Score, n+1
		}
	}
	if n == 0 {
		return m.AvgRating, 0
	}
	return math.Round(sum/float64(n)*10) / 10, n
}

// Cover returns the URL the UI should use for the cover.
func (m *Media) Cover() string {
	if m.CoverLocal != "" {
		return "/img/" + m.CoverLocal
	}
	return m.CoverURL
}

// Backdrop returns the URL the UI should use for the backdrop.
func (m *Media) Backdrop() string {
	if m.BackdropLocal != "" {
		return "/img/" + m.BackdropLocal
	}
	return m.BackdropURL
}

// TotalMinutes is the runtime of the whole title when known.
func (m *Media) TotalMinutes() int {
	if m.Type == Movie {
		return m.Runtime
	}
	return m.Runtime * m.TotalUnits
}

// metaCheck is one metadata field a title of its type should have.
type metaCheck struct {
	Name string
	OK   bool
}

// metaChecks lists the metadata fields a title of this type should have, and
// whether each is there.
func (m *Media) metaChecks() []metaCheck {
	// titles that aren't out yet naturally have no rating, runtime or count
	upcoming := m.Unreleased()
	out := []metaCheck{
		{"cover", m.CoverURL != "" || m.CoverLocal != ""},
		{"description", strings.TrimSpace(m.Description) != ""},
	}
	if !upcoming {
		out = append(out, metaCheck{"rating", m.AvgRating != 0})
	}
	out = append(out, metaCheck{"year", m.Year != 0 || m.ReleaseDate != ""}, metaCheck{"genres", len(m.Genres) > 0})
	ti := m.Type.Info()
	if (m.Type == Movie || m.Type == TV || m.Type == Anime || m.Type == Podcast) && !upcoming {
		out = append(out, metaCheck{"runtime", m.Runtime != 0})
	}
	if ti.Unit != "" && m.Type != BoardGame && m.AirStatus != "Releasing" && !upcoming {
		out = append(out, metaCheck{"total", m.TotalUnits != 0})
	}
	if m.Type == Movie || m.Type == TV || m.Type == Anime {
		out = append(out, metaCheck{"backdrop", m.BackdropURL != "" || m.BackdropLocal != ""})
	}
	if HasAgeRatings(m.Type) {
		out = append(out, metaCheck{"age", strings.TrimSpace(m.AgeRating) != ""})
	}
	return out
}

// MissingFields lists metadata fields that are empty (used by the scanner).
func (m *Media) MissingFields() []string {
	var out []string
	for _, c := range m.metaChecks() {
		if !c.OK {
			out = append(out, c.Name)
		}
	}
	return out
}

// MetaCounts says how many of the fields a title of its type should have are
// filled in, out of how many (the entry page's "Sources (10/12 downloaded)").
func (m *Media) MetaCounts() (have, total int) {
	for _, c := range m.metaChecks() {
		total++
		if c.OK {
			have++
		}
	}
	return
}

// HasAgeRatings says whether titles of a type normally carry an age rating.
func HasAgeRatings(t MediaType) bool {
	return t == Movie || t == TV || t == Anime || t == Game || t == VN || t == Manga
}

// AgeOptions are the age ratings offered when editing (label → minimum age).
// i18n: text
var AgeOptions = []struct {
	Label string
	Min   int
}{{"All", 0}, {"PG", 7}, {"10+", 10}, {"12+", 12}, {"13+", 13}, {"T", 13}, {"14+", 14}, {"16+", 16}, {"M", 17}, {"17+", 17}, {"18+", 18}, {"Explicit", 16}}

// AgeClass groups an age rating into a colour band for badges.
func AgeClass(min int, label string) string {
	switch {
	case label == "":
		return ""
	case min >= 18:
		return "age-adult"
	case min >= 16:
		return "age-mature"
	case min >= 12:
		return "age-teen"
	case min >= 0:
		return "age-all"
	}
	return ""
}

// Entry is one user's tracking record for a media item.
type Entry struct {
	ID          int64              `json:"id"`
	UserID      int64              `json:"user_id"`
	MediaID     int64              `json:"media_id"`
	Status      Status             `json:"status"`
	Score       *float64           `json:"score"` // 0-100, nil = unrated
	Progress    int                `json:"progress"`
	Repeats     int                `json:"repeats"`
	Owned       bool               `json:"owned"`
	OwnedFormat string             `json:"owned_format,omitempty"`
	Favorite    bool               `json:"favorite"`
	Private     bool               `json:"private"`
	StartDate   string             `json:"start_date,omitempty"`
	EndDate     string             `json:"end_date,omitempty"`
	PlaytimeMin int                `json:"playtime_minutes,omitempty"`
	Notes       string             `json:"notes,omitempty"`
	Review      string             `json:"review,omitempty"`     // the reasoning behind the score
	SubScores   map[string]float64 `json:"sub_scores,omitempty"` // advanced scoring: category → 0-100
	Visibility  string             `json:"visibility,omitempty"` // "" shown, "hidden" (only on the Hidden page), "blur" (pictures blurred)
	subRaw      string
	Tags        []string `json:"tags,omitempty"`
	LocalPath   string   `json:"local_path,omitempty"` // file or folder on the server with the media
	Priority    int      `json:"priority"`             // 0 none, 1 low, 2 medium, 3 high
	// CustomStatus is a user-defined sub-status ("might-continue") inside Status.
	CustomStatus   string `json:"custom_status,omitempty"`
	CustomCover    string `json:"custom_cover,omitempty"`    // uploaded image (overrides the shared cover for this user)
	CustomBackdrop string `json:"custom_backdrop,omitempty"` // uploaded background
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	Media          *Media `json:"media,omitempty"`
	// Source says who made the change being saved ("web", "api", "sync:anilist", "import", "webhook").
	// It is written to the history log, not stored on the entry.
	Source string `json:"-"`
}

// ProgressPct returns progress as a 0-100 percentage (0 if unknown total).
func (e *Entry) ProgressPct() int {
	if e.Media == nil || e.Media.TotalUnits <= 0 {
		if e.Status == Completed {
			return 100
		}
		return 0
	}
	p := e.Progress * 100 / e.Media.TotalUnits
	if p > 100 {
		p = 100
	}
	return p
}

// WatchedMinutes estimates time spent on this entry.
func (e *Entry) WatchedMinutes() int {
	if e.Media == nil {
		return e.PlaytimeMin
	}
	m := e.Media
	if e.PlaytimeMin > 0 {
		return e.PlaytimeMin
	}
	switch {
	case m.Type.Info().Unit == "": // movies, games, VNs, mods: whole-title runtime
		n := 0
		if e.Status == Completed || e.Progress > 0 {
			n = 1
		}
		n += e.Repeats
		return n * m.Runtime
	default:
		units := e.Progress
		if e.Repeats > 0 && m.TotalUnits > 0 {
			units += e.Repeats * m.TotalUnits
		}
		if m.Type == Music && m.Runtime == 0 {
			return 0
		}
		return units * m.Runtime
	}
}

// User is an account.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	IsAdmin      bool
	CreatedAt    string
	Settings     UserSettings
	Profile      Profile
	Limits       Limits // set by an admin (user_limits.go)
}

// DisplayName is the profile name or the username.
func (u *User) DisplayName() string {
	if u.Profile.DisplayName != "" {
		return u.Profile.DisplayName
	}
	return u.Username
}

// NormalizeAge turns a provider's age/content rating into a short label and a minimum age.
func NormalizeAge(raw string) (string, int) {
	r := strings.TrimSpace(raw)
	if r == "" {
		return "", -1
	}
	u := strings.ToUpper(r)
	if i := strings.Index(u, " ("); i > 0 {
		u = strings.TrimSpace(u[:i]) // "R (MPA)" -> "R"
	}
	switch {
	case strings.HasPrefix(u, "RX"), u == "R18", u == "R18+", u == "AO", u == "NC-17", u == "X", u == "PORNOGRAPHIC", u == "MATURE",
		strings.Contains(u, "HENTAI"), u == "18", u == "18+", u == "Z", u == "ADULTS ONLY", u == "ADULTS ONLY 18+":
		return "18+", 18
	case strings.HasPrefix(u, "R+"), strings.HasPrefix(u, "R -"), strings.HasPrefix(u, "R-"), u == "R", u == "TV-MA", u == "17", u == "17+":
		return "17+", 17
	case u == "M", strings.HasPrefix(u, "MATURE 17"):
		return "M", 17
	case u == "EROTICA", u == "16", u == "16+", u == "R16":
		return "16+", 16
	case strings.HasPrefix(u, "PG-13"), u == "PG13", u == "13", u == "13+", u == "SUGGESTIVE":
		return "13+", 13
	case u == "T", u == "TEEN":
		return "T", 13
	case u == "TV-14", u == "14", u == "14+", u == "15", u == "15+":
		return "14+", 14
	case u == "12", u == "12+", u == "12A":
		return "12+", 12
	case u == "E10+", u == "E10", u == "10+", u == "10":
		return "10+", 10
	case strings.HasPrefix(u, "PG"), u == "TV-PG", u == "TV-Y7", u == "7", u == "7+":
		return "PG", 7
	case strings.HasPrefix(u, "G"), u == "E", u == "EVERYONE", u == "TV-Y", u == "TV-G", u == "U", u == "0", u == "SAFE", u == "ALL",
		u == "ALL AGES", u == "NOT_MATURE", u == "NOT-MATURE":
		return "All", 0
	case u == "EXPLICIT":
		return "Explicit", 16
	}
	n := 0
	for _, c := range u {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		} else {
			break
		}
	}
	if n > 0 && n <= 21 {
		return fmt.Sprintf("%d+", n), n
	}
	return "", -1
}

// SetAge records an age rating when none is known yet, or when the new one is stricter.
func (m *Media) SetAge(raw, provider, url string) {
	label, min := NormalizeAge(raw)
	if label == "" {
		return
	}
	if m.AgeRating == "" || min > m.AgeMin {
		m.AgeRating, m.AgeMin = label, min
		m.SetSource("age", provider, url)
	}
	if min >= 18 {
		m.IsAdult = true
	}
}

// Profile is a user's public-ish profile.
type Profile struct {
	DisplayName string `json:"display_name,omitempty"`
	Bio         string `json:"bio,omitempty"`
	Avatar      string `json:"avatar,omitempty"`     // file under images/
	Banner      string `json:"banner,omitempty"`     // your own background picture, under images/ ("" = from your titles)
	BannerOff   bool   `json:"banner_off,omitempty"` // no background at all
	BannerY     int    `json:"banner_y,omitempty"`   // the part shown: 1 (top) to 100 (bottom), 0 = the usual 25
	Location    string `json:"location,omitempty"`
	Website     string `json:"website,omitempty"`
}

// SeasonOf converts an absolute episode number to (season, episode in season).
// Without season data it returns (0, ep).
func (m *Media) SeasonOf(ep int) (int, int) {
	if len(m.Seasons) == 0 || ep <= 0 {
		return 0, ep
	}
	left := ep
	for _, s := range m.Seasons {
		if s.Episodes <= 0 {
			continue
		}
		if left <= s.Episodes {
			return s.Number, left
		}
		left -= s.Episodes
	}
	last := m.Seasons[len(m.Seasons)-1]
	return last.Number, left + last.Episodes
}

// AbsoluteEpisode converts (season, episode) to an absolute number.
func (m *Media) AbsoluteEpisode(season, ep int) int {
	if len(m.Seasons) == 0 || season <= 0 {
		return ep
	}
	n := 0
	for _, s := range m.Seasons {
		if s.Number < season {
			n += s.Episodes
		}
	}
	return n + ep
}

// SeasonProgress describes how far a user is in each season.
type SeasonProgress struct {
	Season
	Watched int
	Done    bool
	Current bool
}

// SeasonsProgress splits absolute progress over the seasons.
func (m *Media) SeasonsProgress(progress int) []SeasonProgress {
	var out []SeasonProgress
	left := progress
	for _, s := range m.Seasons {
		sp := SeasonProgress{Season: s}
		switch {
		case left >= s.Episodes && s.Episodes > 0:
			sp.Watched, sp.Done = s.Episodes, true
		case left > 0:
			sp.Watched, sp.Current = left, true
		}
		left -= s.Episodes
		if left < 0 {
			left = 0
		}
		out = append(out, sp)
	}
	if len(out) > 0 && progress > 0 {
		cur := false
		for _, x := range out {
			cur = cur || x.Current
		}
		if !cur {
			for i := range out {
				if !out[i].Done {
					out[i].Current = true
					break
				}
			}
		}
	}
	return out
}

// TotalFromSeasons sums episode counts.
func TotalFromSeasons(ss []Season) int {
	n := 0
	for _, s := range ss {
		n += s.Episodes
	}
	return n
}

// Cover returns the user's custom cover or the shared one.
func (e *Entry) Cover() string {
	if e.CustomCover != "" {
		return "/img/" + e.CustomCover
	}
	if e.Media != nil {
		return e.Media.Cover()
	}
	return ""
}

// Backdrop returns the user's custom background or the shared one.
func (e *Entry) Backdrop() string {
	if e.CustomBackdrop != "" {
		return "/img/" + e.CustomBackdrop
	}
	if e.Media != nil {
		return e.Media.Backdrop()
	}
	return ""
}

// Unreleased reports whether a title isn't out yet (announced, in production,
// or with a release date in the future).
func (m *Media) Unreleased() bool {
	switch strings.ToLower(strings.TrimSpace(strings.ReplaceAll(m.AirStatus, "_", " "))) {
	case "not yet released", "not yet aired", "upcoming", "planned", "in production", "post production", "rumored",
		"announced", "in development", "to be determined", "tba", "unreleased", "coming soon":
		return true
	}
	now := time.Now()
	if d := NormDate(m.ReleaseDate); len(d) == 10 && d > now.Format("2006-01-02") {
		return true
	}
	return m.ReleaseDate == "" && m.Year > now.Year()
}

// FillActorImages copies voice actor / actor photos from another source's
// cast into cast entries that only have the character's picture, matching by
// character name (or, failing that, the actor's name).
func FillActorImages(cast, from []Person) {
	byChar, byName := map[string]Person{}, map[string]Person{}
	for _, p := range from {
		if p.ActorImage == "" {
			continue
		}
		if p.Character != "" {
			byChar[NormTitle(p.Character)] = p
		}
		if p.Name != "" {
			byName[NormTitle(p.Name)] = p
		}
	}
	for i := range cast {
		c := &cast[i]
		if c.ActorImage != "" || c.Character == "" {
			continue
		}
		if p, ok := byChar[NormTitle(c.Character)]; ok {
			c.ActorImage = p.ActorImage
		} else if p, ok := byName[NormTitle(c.Name)]; ok {
			c.ActorImage = p.ActorImage
		}
	}
}
