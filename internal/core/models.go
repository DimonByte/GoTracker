// Package core contains GoTracker's domain model, database access and
// business rules (progress, statuses, ratings, statistics, backups).
package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// MediaType identifies one of the tracked kinds of media.
type MediaType string

const (
	Movie     MediaType = "movie"
	TV        MediaType = "tv"
	Anime     MediaType = "anime"
	Book      MediaType = "book"
	Comic     MediaType = "comic"
	Manga     MediaType = "manga"
	Game      MediaType = "game"
	VN        MediaType = "vn"
	Mod       MediaType = "mod"
	BoardGame MediaType = "boardgame"
	Music     MediaType = "music"
	Podcast   MediaType = "podcast"
	Fanfic    MediaType = "fanfic"
	Theatre   MediaType = "theatre"
	Course    MediaType = "course"
)

// TypeInfo describes how a media type is presented and tracked.
type TypeInfo struct {
	Key         MediaType
	Name        string // plural, for navigation
	Singular    string
	Icon        string // icon name in the UI icon set
	Verb        string // "Watching", "Reading", ...
	PlanLabel   string // "Plan to Watch"
	DoneLabel   string // "Watched"
	Unit        string // "Episodes" ("" when the type has no progress counter)
	UnitShort   string // "ep"
	Playtime    bool   // track hours played instead of / in addition to units
	ConsumeWord string // "watch", "read", "play", "listen"
	// Like is the built-in type whose metadata sources a custom library uses
	// ("" = its own); Custom marks a library an admin added.
	Like   MediaType
	Custom bool
}

// The media types (libraries) in navigation order: the built-in ones, then
// any an admin added (Admin → Libraries). Built-in ones can be renamed there.
var builtinTypes = []TypeInfo{
	{Movie, "Movies", "Movie", "film", "Watching", "Plan to Watch", "Watched", "", "", false, "watch", "", false},
	{TV, "TV Shows", "TV Show", "tv", "Watching", "Plan to Watch", "Watched", "Episodes", "ep", false, "watch", "", false},
	{Anime, "Anime", "Anime", "anime", "Watching", "Plan to Watch", "Watched", "Episodes", "ep", false, "watch", "", false},
	{Book, "Books", "Book", "book", "Reading", "Plan to Read", "Read", "Pages", "p", false, "read", "", false},
	{Comic, "Comics", "Comic", "comic", "Reading", "Plan to Read", "Read", "Issues", "#", false, "read", "", false},
	{Manga, "Manga", "Manga", "manga", "Reading", "Plan to Read", "Read", "Chapters", "ch", false, "read", "", false},
	{Game, "Games", "Game", "game", "Playing", "Plan to Play", "Played", "", "", true, "play", "", false},
	{VN, "Visual Novels", "Visual Novel", "vn", "Reading", "Plan to Read", "Read", "", "", true, "read", "", false},
	{Mod, "Game Mods", "Game Mod", "mod", "Playing", "Plan to Play", "Played", "", "", true, "play", "", false},
	{BoardGame, "Board Games", "Board Game", "dice", "Playing", "Plan to Play", "Played", "Plays", "plays", false, "play", "", false},
	{Music, "Music", "Album", "music", "Listening", "Plan to Listen", "Listened", "Tracks", "tr", false, "listen", "", false},
	{Podcast, "Podcasts", "Podcast", "mic", "Listening", "Plan to Listen", "Listened", "Episodes", "ep", false, "listen", "", false},
	{Fanfic, "Fanfiction", "Fanfic", "feather", "Reading", "Plan to Read", "Read", "Chapters", "ch", false, "read", "", false},
	{Theatre, "Theatre Plays", "Play", "mask", "Watching", "Plan to See", "Seen", "", "", false, "watch", "", false},
	{Course, "Courses & Lectures", "Course", "school", "Studying", "Plan to Study", "Finished", "Lessons", "les", false, "watch", "", false},
}

// CustomLibrary is an admin-defined library, or new names for a built-in one.
type CustomLibrary struct {
	Key       MediaType `json:"key"`
	Name      string    `json:"name"` // plural, for navigation
	Singular  string    `json:"singular"`
	Icon      string    `json:"icon,omitempty"`
	Unit      string    `json:"unit,omitempty"` // "Episodes", "" for none
	UnitShort string    `json:"unit_short,omitempty"`
	Consume   string    `json:"consume,omitempty"` // watch, read, play, listen
	Like      MediaType `json:"like,omitempty"`    // whose metadata sources to use
	Sources   []string  `json:"sources,omitempty"` // or exactly these metadata sites (provider keys)
	Hidden    bool      `json:"hidden,omitempty"`  // a built-in library switched off for everyone
}

type typeSet struct {
	list    []TypeInfo
	idx     map[MediaType]TypeInfo
	sources map[MediaType][]string
}

// Sources are the metadata sites a custom library was set to use (provider
// keys, in order of preference); none = those of the library it's like.
func (t MediaType) Sources() []string { return types.Load().sources[t] }

var types atomic.Pointer[typeSet]

func init() { SetCustomLibraries(nil) }

// AllTypes lists every library in navigation order.
func AllTypes() []TypeInfo { return types.Load().list }

// SetCustomLibraries applies the admin's libraries: renamed built-ins and new
// ones. Safe to call while GoTracker runs.
func SetCustomLibraries(cs []CustomLibrary) {
	over := map[MediaType]CustomLibrary{}
	for _, c := range cs {
		over[c.Key] = c
	}
	verbs := map[string][3]string{"watch": {"Watching", "Plan to Watch", "Watched"}, "read": {"Reading", "Plan to Read", "Read"},
		"play": {"Playing", "Plan to Play", "Played"}, "listen": {"Listening", "Plan to Listen", "Listened"}}
	set := &typeSet{idx: map[MediaType]TypeInfo{}, sources: map[MediaType][]string{}}
	add := func(t TypeInfo) {
		set.list = append(set.list, t)
		set.idx[t.Key] = t
	}
	for _, b := range builtinTypes {
		if c, ok := over[b.Key]; ok {
			if c.Hidden {
				set.idx[b.Key] = b // still valid (existing entries), just not listed
				continue
			}
			if c.Name != "" {
				b.Name = c.Name
			}
			if c.Singular != "" {
				b.Singular = c.Singular
			}
			if c.Icon != "" {
				b.Icon = c.Icon
			}
		}
		add(b)
	}
	for _, c := range cs {
		if _, builtin := set.idx[c.Key]; builtin || !validCustomKey(c.Key) || c.Name == "" {
			continue
		}
		v, ok := verbs[c.Consume]
		if !ok {
			c.Consume, v = "watch", verbs["watch"]
		}
		t := TypeInfo{Key: c.Key, Name: c.Name, Singular: firstNonEmpty(c.Singular, c.Name), Icon: firstNonEmpty(c.Icon, "box"),
			Verb: v[0], PlanLabel: v[1], DoneLabel: v[2], Unit: c.Unit, UnitShort: firstNonEmpty(c.UnitShort, strings.ToLower(c.Unit)),
			ConsumeWord: c.Consume, Custom: true}
		if c.Like != "" && isBuiltin(c.Like) {
			t.Like = c.Like
		}
		if len(c.Sources) > 0 {
			set.sources[c.Key] = c.Sources
		}
		add(t)
	}
	types.Store(set)
}

func isBuiltin(t MediaType) bool {
	for _, b := range builtinTypes {
		if b.Key == t {
			return true
		}
	}
	return false
}

// validCustomKey: custom library keys are "c-" plus lowercase letters, digits and dashes.
func validCustomKey(k MediaType) bool {
	s := string(k)
	if !strings.HasPrefix(s, "c-") || len(s) < 3 || len(s) > 40 {
		return false
	}
	for _, r := range s[2:] {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// IsBuiltin reports whether t is one of GoTracker's own libraries.
func (t MediaType) IsBuiltin() bool { return isBuiltin(t) }

// Info returns presentation info for a type (zero value + Key when unknown).
func (t MediaType) Info() TypeInfo {
	if i, ok := types.Load().idx[t]; ok {
		return i
	}
	return TypeInfo{Key: t, Name: string(t), Singular: string(t), Icon: "box", Verb: "In Progress", PlanLabel: "Planned", DoneLabel: "Completed"}
}

// Valid reports whether t is a known media type.
func (t MediaType) Valid() bool { _, ok := types.Load().idx[t]; return ok }

// ParseType normalises user/import input into a MediaType.
func ParseType(s string) MediaType {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "movie", "movies", "film", "feature", "short", "tvmovie", "tv movie", "video", "tv special":
		return Movie
	case "tv", "show", "shows", "series", "tv series", "tvseries", "tv mini series", "tvminiseries", "tv_show", "season", "episode", "tv episode":
		return TV
	case "anime":
		return Anime
	case "book", "books", "novel", "ebook", "audiobook":
		return Book
	case "comic", "comics", "graphic novel":
		return Comic
	case "manga", "manhwa", "manhua", "light novel", "one_shot", "one-shot":
		return Manga
	case "game", "games", "video game", "videogame":
		return Game
	case "vn", "visual novel", "visual_novel", "visualnovel":
		return VN
	case "mod", "mods", "game mod", "gamemod":
		return Mod
	case "boardgame", "board game", "board games", "boardgames", "tabletop":
		return BoardGame
	case "music", "album", "albums", "single", "ep":
		return Music
	case "podcast", "podcasts":
		return Podcast
	}
	return MediaType(s)
}

// Status is the user's consumption state of an entry.
type Status string

const (
	Planned   Status = "planned"
	Current   Status = "current"
	Completed Status = "completed"
	Paused    Status = "paused"
	Dropped   Status = "dropped"
	Repeating Status = "repeating"
)

// Statuses in display order.
var Statuses = []Status{Current, Planned, Completed, Paused, Dropped, Repeating}

// Label returns the type-aware label ("Watching", "Plan to Read", ...).
func (s Status) Label(t MediaType) string {
	i := t.Info()
	switch s {
	case Planned:
		return i.PlanLabel
	case Current:
		return i.Verb
	case Completed:
		return "Completed"
	case Paused:
		return "Paused"
	case Dropped:
		return "Dropped"
	case Repeating:
		switch i.ConsumeWord {
		case "watch":
			return "Rewatching"
		case "read":
			return "Rereading"
		case "listen":
			return "Relistening"
		}
		return "Replaying"
	}
	return string(s)
}

// ParseStatus normalises the many spellings used by other trackers.
func ParseStatus(s string) Status {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	switch s {
	case "planned", "planning", "plan to watch", "plan to read", "plan to play", "plan to listen", "plantowatch", "plantoread",
		"ptw", "to read", "want to read", "wishlist", "watchlist", "want to watch", "want", "backlog", "6", "5":
		return Planned
	case "current", "watching", "reading", "playing", "listening", "in progress", "currently reading", "currently watching", "1":
		return Current
	case "completed", "complete", "finished", "watched", "read", "played", "beaten", "done", "2":
		return Completed
	case "paused", "on hold", "onhold", "hold", "stalled", "3":
		return Paused
	case "dropped", "did not finish", "dnf", "abandoned", "4":
		return Dropped
	case "repeating", "rewatching", "rereading", "replaying":
		return Repeating
	}
	return ""
}

// ---------- rating systems ----------

// RatingSystem describes how a 0-100 internal score is shown and entered.
type RatingSystem struct {
	Key   string
	Name  string
	Max   float64
	Step  float64
	Stars bool
}

// RatingSystems available per user.
var RatingSystems = []RatingSystem{
	{"stars5", "5 stars (half stars)", 5, 0.5, true},
	{"stars5whole", "5 stars (whole)", 5, 1, true},
	{"point5dec", "5 point decimal (e.g. 4.3)", 5, 0.1, false},
	{"point10", "10 point (whole numbers)", 10, 1, false},
	{"point10dec", "10 point decimal (e.g. 8.5)", 10, 0.1, false},
	{"point100", "100 point", 100, 1, false},
	{"point3", "3 point smiley", 3, 1, false},
}

// GuideKeys lists the scores a rating guide describes, best first:
// 10..1 for 10-point systems, 5..0.5 for half stars, 100..10 for 100-point, etc.
func (r RatingSystem) GuideKeys() []string {
	step := r.Step
	switch {
	case r.Max >= 100:
		step = 10
	case step < 1 && !r.Stars:
		step = 1
	}
	var out []string
	for v := r.Max; v >= step-1e-9; v -= step {
		out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
	}
	return out
}

// GetRatingSystem returns the system by key, defaulting to 10 point decimal.
func GetRatingSystem(key string) RatingSystem {
	for _, r := range RatingSystems {
		if r.Key == key {
			return r
		}
	}
	return RatingSystems[4]
}

// ToUser converts an internal 0-100 score into the system's scale.
func (r RatingSystem) ToUser(score float64) float64 {
	if r.Key == "point3" {
		switch {
		case score <= 0:
			return 0
		case score < 45:
			return 1
		case score < 75:
			return 2
		default:
			return 3
		}
	}
	v := score / 100 * r.Max
	return math.Round(v/r.Step) * r.Step
}

// FromUser converts a value in the system's scale into 0-100.
func (r RatingSystem) FromUser(v float64) float64 {
	if r.Key == "point3" {
		switch {
		case v <= 0:
			return 0
		case v < 1.5:
			return 30
		case v < 2.5:
			return 60
		default:
			return 90
		}
	}
	if v < 0 {
		v = 0
	}
	if v > r.Max {
		v = r.Max
	}
	return math.Round(v/r.Max*1000) / 10
}

// Format renders a 0-100 score for display.
func (r RatingSystem) Format(score float64) string {
	v := r.ToUser(score)
	switch r.Key {
	case "point3":
		return [...]string{"–", "☹", "😐", "🙂"}[int(v)]
	case "stars5", "stars5whole":
		full := int(v)
		half := v-float64(full) >= 0.5
		s := strings.Repeat("★", full)
		if half {
			s += "½"
		}
		return s
	case "point100", "point10", "stars":
		return strconv.Itoa(int(math.Round(v)))
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// FormatShort renders a score as a compact number (used on cards).
func (r RatingSystem) FormatShort(score float64) string {
	v := r.ToUser(score)
	switch r.Key {
	case "point3":
		return r.Format(score)
	case "point100", "point10", "stars5whole":
		return strconv.Itoa(int(math.Round(v)))
	}
	s := strconv.FormatFloat(v, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0")
}

// ---------- media & entries ----------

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

// AddID adds/replaces an external id.
func (m *Media) AddID(provider, id, url string) {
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
}

// DisplayName is the profile name or the username.
func (u *User) DisplayName() string {
	if u.Profile.DisplayName != "" {
		return u.Profile.DisplayName
	}
	return u.Username
}

// HomeSection is one configurable block on the home page.
type HomeSection struct {
	Key     string    `json:"key"`
	Enabled bool      `json:"enabled"`
	Type    MediaType `json:"type,omitempty"`  // only this media type ("" = all)
	Limit   int       `json:"limit,omitempty"` // items shown
	Title   string    `json:"title,omitempty"` // custom heading
}

// HomeSectionNames maps keys to display names.
var HomeSectionNames = map[string]string{
	"continue":   "Continue (in progress)",
	"upcoming":   "Upcoming episodes",
	"heatmap":    "Activity heatmap",
	"summary":    "Statistics summary",
	"recent":     "Recently updated",
	"added":      "Recently added",
	"planned":    "Up next (planned)",
	"favorites":  "Favorites",
	"owned":      "Owned but not started",
	"activity":   "Activity feed",
	"typecounts": "Library by type",
}

// DefaultHomeSections is the default home layout.
func DefaultHomeSections() []HomeSection {
	keys := []string{"typecounts", "summary", "heatmap", "continue", "upcoming", "added", "planned", "favorites", "owned", "activity", "recent"}
	out := make([]HomeSection, len(keys))
	for i, k := range keys {
		out[i] = HomeSection{Key: k, Enabled: k != "recent"}
	}
	return out
}

// oldDefaultHome is the layout GoTracker used before 1.2; a home page that was
// never customised is moved to the new default automatically.
var oldDefaultHome = []string{"continue", "upcoming", "heatmap", "summary", "recent", "planned", "favorites", "owned", "added", "activity", "typecounts"}

func isOldDefaultHome(h []HomeSection) bool {
	if len(h) != len(oldDefaultHome) {
		return false
	}
	for i, s := range h {
		if s.Key != oldDefaultHome[i] || s.Title != "" || s.Type != "" || s.Limit != 0 || s.Enabled != (s.Key != "added" && s.Key != "typecounts") {
			return false
		}
	}
	return true
}

// UserSettings are per-user preferences stored as JSON.
type UserSettings struct {
	RatingSystem      string            `json:"rating_system"`
	ShowAdult         bool              `json:"show_adult"`
	BlurAdult         bool              `json:"blur_adult"`
	TitleLanguage     string            `json:"title_language"`           // english | romaji | native
	DefaultView       string            `json:"default_view"`             // grid | list
	ViewByType        map[string]string `json:"view_by_type,omitempty"`   // last view chosen per library
	ScoreGuide        map[string]string `json:"score_guide,omitempty"`    // what each score means to you, keyed by the score in your rating system
	CardSize          string            `json:"card_size"`                // s | m | l
	ProgressStyle     string            `json:"progress_style,omitempty"` // "" (gradient bar) | stepped | circle
	Accent            string            `json:"accent"`
	HiddenTypes       []string          `json:"hidden_types"`
	Home              []HomeSection     `json:"home"`
	AutoSyncHours     int               `json:"auto_sync_hours"`
	WeekStart         int               `json:"week_start"`                   // 0 sunday, 1 monday
	Theme             string            `json:"theme"`                        // midnight, oled, slate, light, sepia, frost, forest, rose, auto
	FontSize          string            `json:"font_size"`                    // s, m, l
	Corners           string            `json:"corners"`                      // sharp, rounded, round
	Compact           bool              `json:"compact"`                      // tighter spacing
	ReduceMotion      bool              `json:"reduce_motion,omitempty"`      // turn off every animation
	ForceMotion       bool              `json:"force_motion,omitempty"`       // animate even when the system asks for reduced motion
	PerPage           string            `json:"per_page,omitempty"`           // library entries per page: 25, 50, 100 or all ("" = 50)
	ProviderKeys      map[string]string `json:"provider_keys,omitempty"`      // the user's own API keys (override the server's)
	ProviderOff       map[string]bool   `json:"provider_off,omitempty"`       // metadata providers this user switched off
	NoRatingCompare   bool              `json:"no_rating_compare,omitempty"`  // hide "you vs. everyone" on entries
	NoMeanGrade       bool              `json:"no_mean_grade,omitempty"`      // hide the scorer label next to the mean score
	NoBadges          bool              `json:"no_badges,omitempty"`          // hide achievement badges
	TabOrder          []string          `json:"tab_order,omitempty"`          // order of the library status tabs
	SidebarPos        string            `json:"sidebar_pos,omitempty"`        // left (default), right or top
	AnimTilt          bool              `json:"anim_tilt,omitempty"`          // covers tilt toward the mouse
	NoAnimHoverProg   bool              `json:"no_anim_hover_prog,omitempty"` // progress bar doesn't replay when hovering a cover
	NoAnimShine       bool              `json:"no_anim_shine,omitempty"`      // no light sweep across covers on hover
	SyncLocalMeta     bool              `json:"sync_local_meta,omitempty"`    // imports and syncs fill new entries from this computer's sources only (faster)
	NoAnimNavSlide    bool              `json:"no_anim_nav_slide,omitempty"`  // the sidebar's selection jumps instead of sliding
	NavArt            bool              `json:"nav_art,omitempty"`            // the open library's sidebar button shows slowly moving, blurred art of its titles
	HoverTrailer      bool              `json:"hover_trailer,omitempty"`      // play the trailer in hover previews
	TrailerVolume     int               `json:"trailer_volume,omitempty"`     // 0 (muted) - 100
	Sounds            bool              `json:"sounds,omitempty"`             // little sound effects
	SoundVolume       int               `json:"sound_volume,omitempty"`       // 1 - 100 (0 = 40)
	ErrorsSeen        int64             `json:"errors_seen,omitempty"`        // when this admin last opened the Errors page (unix)
	SteamDir          string            `json:"steam_dir,omitempty"`          // Steam folder for the installed-games scan
	EpicDir           string            `json:"epic_dir,omitempty"`           // Epic Games Launcher manifests folder
	GOGDir            string            `json:"gog_dir,omitempty"`            // GOG Galaxy games folder for the installed-games scan
	AutoScanStartup   bool              `json:"auto_scan_startup,omitempty"`  // run the automatic scans when GoTracker starts
	AutoScanHours     int               `json:"auto_scan_hours,omitempty"`    // and every N hours (0 = only at startup)
	AutoScanGames     bool              `json:"auto_scan_games,omitempty"`    // add newly installed Steam / Epic / GOG games
	AutoScanTypes     []string          `json:"auto_scan_types,omitempty"`    // add new folders of these types from the media folders
	AutoSyncStartup   bool              `json:"auto_sync_startup,omitempty"`  // sync linked accounts (Calibre, Plex…) when GoTracker starts
	LastAutoScan      string            `json:"last_auto_scan,omitempty"`
	NoAnimHover       bool              `json:"no_anim_hover,omitempty"`     // no card hover / lift animations
	NoAnimProgress    bool              `json:"no_anim_progress,omitempty"`  // progress bars don't animate
	NoAnimPage        bool              `json:"no_anim_page,omitempty"`      // pages and cards don't fade in
	HighContrast      bool              `json:"high_contrast,omitempty"`     // stronger text, borders and focus rings
	HoverPreviewOff   bool              `json:"hover_preview_off,omitempty"` // no preview when hovering a card
	HideAgeBadge      bool              `json:"hide_age"`                    // hide age rating on covers
	HideScoreBadge    bool              `json:"hide_score"`                  // hide my score on covers
	HideStatusChip    bool              `json:"hide_status"`                 // hide status on covers
	ShowBackdrops     bool              `json:"backdrops"`                   // blurred backdrop behind library pages
	Language          string            `json:"ui_language,omitempty"`       // interface language (locale code, "" = English)
	NameLanguage      string            `json:"name_language"`               // western (first last), romaji (family first), native
	IconSet           string            `json:"icon_set"`                    // mono, colour, retro, corporate
	StatusLabels      map[string]string `json:"status_labels,omitempty"`     // override labels per status
	StatusColors      map[string]string `json:"status_colors,omitempty"`
	CustomStatuses    []CustomStatus    `json:"custom_statuses,omitempty"`
	Banner            bool              `json:"banner"`                  // faint random backdrop behind library headers
	BannerOpacity     int               `json:"banner_opacity"`          // 0-100
	BannerBlur        int               `json:"banner_blur"`             // px
	BannerRotate      int               `json:"banner_rotate,omitempty"` // seconds between fading to another background (0 = never)
	AlwaysShowTracker bool              `json:"always_tracker"`          // show the status/score editor on entry pages without clicking
	EpisodeRatings    bool              `json:"episode_ratings"`
	Currency          string            `json:"currency"`
	InvLast           map[string]string `json:"inv_last,omitempty"`           // last values used when adding a copy
	AdvancedScoring   bool              `json:"advanced_scoring,omitempty"`   // score separate categories (Story, Visuals…)
	ScoreCategories   []string          `json:"score_categories,omitempty"`   // the categories
	AutoOverall       bool              `json:"auto_overall,omitempty"`       // overall score = average of the categories
	InvTemplates      []InvTemplate     `json:"inv_templates,omitempty"`      // saved presets for adding copies
	PlayerApp         string            `json:"player_app"`                   // external video/audio player (e.g. path to vlc)
	ReaderApp         string            `json:"reader_app"`                   // external book reader (e.g. calibre's ebook-viewer)
	MusicApp          string            `json:"music_app,omitempty"`          // external music player (empty = the video/audio player)
	ComicApp          string            `json:"comic_app,omitempty"`          // external comic / manga viewer (empty = the book reader)
	PlayerArgs        string            `json:"player_args,omitempty"`        // extra arguments for the player, before the file
	ReaderArgs        string            `json:"reader_args,omitempty"`        // extra arguments for the reader, before the file
	FileManagerApp    string            `json:"file_manager_app,omitempty"`   // opens folders for "Show in folder"
	DateFormat        string            `json:"date_format,omitempty"`        // mdy (May 24, 2026), dmy (24 May 2026), iso (2026-05-24), dmy-num (24/05/2026), mdy-num (05/24/2026)
	Clock24           bool              `json:"clock24,omitempty"`            // 24-hour times
	MetaLanguage      string            `json:"meta_language,omitempty"`      // language asked of metadata sites (en, de, ja…)
	Region            string            `json:"region,omitempty"`             // country for age ratings, stores and streaming (US, GB…)
	UpcomingDays      int               `json:"upcoming_days,omitempty"`      // how far ahead Upcoming looks (0 = 30 days)
	AutoDigitalCopy   bool              `json:"auto_digital_copy,omitempty"`  // add a Digital copy when the local files are the whole entry
	HoverStart        string            `json:"hover_start,omitempty"`        // hover previews of your files: "" (a fifth of the way in), random, resume
	DefaultTabs       map[string]string `json:"default_tabs,omitempty"`       // the status tab each library opens on (by page path)
	DateOnStatus      string            `json:"date_on_status,omitempty"`     // moving to watching/completed when a date is set: "" ask, keep, today
	FavGroup          bool              `json:"fav_group,omitempty"`          // favourites page grouped by library and by kind of person
	ReadableHover     bool              `json:"readable_hover,omitempty"`     // entry pages: hovering the text blurs and dims the background more
	TrailerSearch     string            `json:"trailer_search,omitempty"`     // no trailer or files: look one up on "youtube" or "niconico"
	TrailerSuffix     map[string]string `json:"trailer_suffix,omitempty"`     // words added to the title, per library ("Trailer", "Gameplay")
	PlayerFullscreen  bool              `json:"player_fullscreen,omitempty"`  // video player: go fullscreen when you start playing
	PlayerSubs        string            `json:"player_subs,omitempty"`        // "" first track, on, off
	PlayerSubLang     string            `json:"player_sub_lang,omitempty"`    // preferred subtitle language ("en", "English")
	PlayerFit         string            `json:"player_fit,omitempty"`         // contain (default), cover, fill
	PlayerAmbient     bool              `json:"player_ambient,omitempty"`     // a soft glow of the picture around the video
	PlayerSkip        int               `json:"player_skip,omitempty"`        // seconds the "Skip intro" button jumps (0 = no button)
	PlayerBest        bool              `json:"player_best,omitempty"`        // open the largest (highest-quality) version of a file
	PlayerResume      bool              `json:"player_resume,omitempty"`      // pick up where you stopped (otherwise start at the beginning)
	SavedTags         []string          `json:"saved_tags,omitempty"`         // tags made in the tag manager (kept even before any entry has them)
	AutoPruneTags     bool              `json:"auto_prune_tags,omitempty"`    // drop saved tags no entry uses
	EntryVideoClick   bool              `json:"entry_video_click,omitempty"`  // older form of EntryVideoStarts = "click"
	EntryVideoStarts  string            `json:"entry_video_starts,omitempty"` // entry pages: "" everything starts by itself, "local" own files do and YouTube / Niconico wait for play, "click" a Load video button
	EntryVideo        string            `json:"entry_video,omitempty"`        // entry pages: "" off, "side" next to the background, "replace" instead of it (own files only)
	EntryVideoStart   int               `json:"entry_video_start,omitempty"`  // your own file on entry pages starts this many seconds in (0 = 5 minutes, -1 = the beginning)
	SearchLibrary     bool              `json:"search_library,omitempty"`     // the search box looks in your library first, whatever library you are in
	PrivateSearch     bool              `json:"private_search,omitempty"`     // send top-bar searches as a form, so they stay out of the browser's history
	NotifyOff         bool              `json:"notify_off,omitempty"`         // no notifications at all
	NotifyMute        map[string]bool   `json:"notify_mute,omitempty"`        // kinds turned off: error, sync, import, release
	NotifyDays        int               `json:"notify_days,omitempty"`        // how many days ahead to warn about releases (default 3)
}

// Normalize fills defaults.
func (s *UserSettings) Normalize() {
	if s.RatingSystem == "" {
		s.RatingSystem = "point10dec"
	}
	if s.TitleLanguage == "" {
		s.TitleLanguage = "english"
	}
	if s.DefaultView == "" {
		s.DefaultView = "grid"
	}
	if s.CardSize == "" {
		s.CardSize = "m"
	}
	if s.Accent == "" {
		s.Accent = "#7c5cff"
	}
	if s.Theme == "" {
		s.Theme = "midnight"
	}
	if s.NameLanguage == "" {
		s.NameLanguage = "western"
	}
	if s.IconSet == "" {
		s.IconSet = "colour"
	}
	if s.BannerOpacity == 0 && s.BannerBlur == 0 {
		s.Banner, s.BannerOpacity, s.BannerBlur = true, 22, 6
	}
	if s.Currency == "" {
		s.Currency = "USD"
	}
	if s.FontSize == "" {
		s.FontSize = "m"
	}
	if s.Corners == "" {
		s.Corners = "rounded"
	}
	if len(s.Home) == 0 || isOldDefaultHome(s.Home) {
		s.Home = DefaultHomeSections()
	} else {
		have := map[string]bool{}
		for _, h := range s.Home {
			have[h.Key] = true
		}
		for _, d := range DefaultHomeSections() {
			if !have[d.Key] {
				s.Home = append(s.Home, HomeSection{Key: d.Key})
			}
		}
	}
}

// TypeHidden reports whether the user hid a type from navigation.
func (s UserSettings) TypeHidden(t MediaType) bool {
	for _, h := range s.HiddenTypes {
		if h == string(t) {
			return true
		}
	}
	return false
}

// ---------- helpers ----------

// Now returns the current UTC time as RFC3339.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }

// Today returns the local date as YYYY-MM-DD.
func Today() string { return time.Now().Format("2006-01-02") }

// NormDate accepts many date spellings and returns YYYY-MM-DD or "".
func NormDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "0000") {
		return ""
	}
	layouts := []string{
		"2006-01-02", time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04:05 -0700",
		"2006-01-02T15:04:05.000Z", "2006/01/02", "2006/1/2", "01/02/2006", "1/2/2006", "02.01.2006", "Jan 2, 2006", "2 Jan, 2006", "2 Jan 2006",
		"January 2, 2006", "Jan 2006", "2006-01", "2006", "Mon, 02 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", time.RFC1123Z, time.RFC1123,
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			if t.Year() < 1800 {
				return ""
			}
			return t.Format("2006-01-02")
		}
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// YearOf extracts a year from a date string.
func YearOf(s string) int {
	if len(s) >= 4 {
		if y, err := strconv.Atoi(s[:4]); err == nil && y > 1000 {
			return y
		}
	}
	return 0
}

// FormatMinutes renders minutes as "3d 4h", "5h 12m" etc.
func FormatMinutes(m int) string {
	if m <= 0 {
		return "0h"
	}
	d := m / 1440
	h := (m % 1440) / 60
	mm := m % 60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, mm)
	}
	return fmt.Sprintf("%dm", mm)
}

// NormTitle lower-cases and strips punctuation for duplicate detection.
func NormTitle(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r > 127:
			b.WriteRune(r)
		case r == '&':
			b.WriteString("and")
		}
	}
	out := b.String()
	out = strings.TrimPrefix(out, "the")
	return out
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

// CustomStatus is a user-defined status label that lives inside one of the
// built-in statuses (so automatic rules keep working), e.g. "Might Continue"
// inside Paused.
type CustomStatus struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Base  Status `json:"base"`
	Color string `json:"color,omitempty"`
}

// Profile is a user's public-ish profile.
type Profile struct {
	DisplayName string `json:"display_name,omitempty"`
	Bio         string `json:"bio,omitempty"`
	Avatar      string `json:"avatar,omitempty"` // file under images/
	Location    string `json:"location,omitempty"`
	Website     string `json:"website,omitempty"`
}

// DefaultStatusColors are used when the user has not picked their own.
var DefaultStatusColors = map[string]string{
	"current": "#3ecf8e", "repeating": "#3ecf8e", "completed": "#8b9cff", "planned": "#c9cfdb", "paused": "#f4cd6b", "dropped": "#f06a6a",
}

// StatusLabelFor returns the user's label for a status (custom override or the type-aware default).
func (s UserSettings) StatusLabelFor(st Status, t MediaType, custom string) string {
	if custom != "" {
		for _, c := range s.CustomStatuses {
			if c.Key == custom {
				return c.Label
			}
		}
	}
	if l := s.StatusLabels[string(st)]; l != "" {
		return l
	}
	return st.Label(t)
}

// StatusColorFor returns the colour for a status / custom status.
func (s UserSettings) StatusColorFor(st Status, custom string) string {
	if custom != "" {
		for _, c := range s.CustomStatuses {
			if c.Key == custom && c.Color != "" {
				return c.Color
			}
		}
	}
	if c := s.StatusColors[string(st)]; c != "" {
		return c
	}
	return DefaultStatusColors[string(st)]
}

// PersonName renders a credit in the user's preferred order/script.
func (s UserSettings) PersonName(p Person) string {
	switch s.NameLanguage {
	case "native":
		if p.Native != "" {
			return p.Native
		}
	case "romaji":
		if p.Last != "" && p.First != "" {
			return p.Last + " " + p.First
		}
	}
	if p.First != "" && p.Last != "" {
		return p.First + " " + p.Last
	}
	return p.Name
}

// DisplayTitle picks the title in the user's preferred language when known.
func (s UserSettings) DisplayTitle(m *Media) string {
	if m == nil {
		return ""
	}
	switch s.TitleLanguage {
	case "romaji":
		if v := m.Extra["title_romaji"]; v != "" {
			return v
		}
	case "native":
		if v := m.Extra["title_native"]; v != "" {
			return v
		}
	case "english":
		if v := m.Extra["title_english"]; v != "" {
			return v
		}
	}
	return m.Title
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

// PriorityLabels for display.
var PriorityLabels = []string{"None", "Low", "Medium", "High"}

// DefaultScoreCategories are AniList's advanced-scoring categories.
var DefaultScoreCategories = []string{"Story", "Characters", "Visuals", "Audio", "Enjoyment"}

// Categories returns the user's score categories (or the defaults).
func (s UserSettings) Categories() []string {
	if len(s.ScoreCategories) > 0 {
		return s.ScoreCategories
	}
	return DefaultScoreCategories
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

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// FirstNonEmptyString returns the first non-blank string.
func FirstNonEmptyString(v ...string) string { return firstNonEmpty(v...) }

// EntryVideoStartSecs is where your own file starts on entry pages, in seconds.
func (s UserSettings) EntryVideoStartSecs() int {
	switch {
	case s.EntryVideoStart < 0:
		return 0
	case s.EntryVideoStart == 0:
		return 300
	}
	return s.EntryVideoStart
}

// EntryVideoStartMin is the same in minutes, for the settings form.
func (s UserSettings) EntryVideoStartMin() string {
	return strconv.FormatFloat(float64(s.EntryVideoStartSecs())/60, 'f', -1, 64)
}

// EntryVideoStartMode is how the entry page video starts ("", "local" or "click").
func (s UserSettings) EntryVideoStartMode() string {
	switch s.EntryVideoStarts {
	case "local", "click":
		return s.EntryVideoStarts
	case "auto":
		return ""
	}
	if s.EntryVideoClick {
		return "click"
	}
	return ""
}
