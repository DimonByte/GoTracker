package core

import (
	"strings"
	"sync/atomic"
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
	PlanLabel   string // "Plan to watch"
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
	{Movie, "Movies", "Movie", "film", "Watching", "Plan to watch", "Watched", "", "", false, "watch", "", false},
	{TV, "TV Shows", "TV Show", "tv", "Watching", "Plan to watch", "Watched", "Episodes", "ep", false, "watch", "", false},
	{Anime, "Anime", "Anime", "anime", "Watching", "Plan to watch", "Watched", "Episodes", "ep", false, "watch", "", false},
	{Book, "Books", "Book", "book", "Reading", "Plan to read", "Read", "Pages", "p", false, "read", "", false},
	{Comic, "Comics", "Comic", "comic", "Reading", "Plan to read", "Read", "Issues", "#", false, "read", "", false},
	{Manga, "Manga", "Manga", "manga", "Reading", "Plan to read", "Read", "Chapters", "ch", false, "read", "", false},
	{Game, "Games", "Game", "game", "Playing", "Plan to play", "Played", "", "", true, "play", "", false},
	{VN, "Visual Novels", "Visual Novel", "vn", "Reading", "Plan to read", "Read", "", "", true, "read", "", false},
	{Mod, "Game Mods", "Game Mod", "mod", "Playing", "Plan to play", "Played", "", "", true, "play", "", false},
	{BoardGame, "Board Games", "Board Game", "dice", "Playing", "Plan to play", "Played", "Plays", "plays", false, "play", "", false},
	{Music, "Music", "Album", "music", "Listening", "Plan to listen", "Listened", "Tracks", "tr", false, "listen", "", false},
	{Podcast, "Podcasts", "Podcast", "mic", "Listening", "Plan to listen", "Listened", "Episodes", "ep", false, "listen", "", false},
	{Fanfic, "Fanfiction", "Fanfic", "feather", "Reading", "Plan to read", "Read", "Chapters", "ch", false, "read", "", false},
	{Theatre, "Theatre Plays", "Play", "mask", "Watching", "Plan to see", "Seen", "", "", false, "watch", "", false},
	{Course, "Courses & Lectures", "Course", "school", "Studying", "Plan to study", "Finished", "Lessons", "les", false, "watch", "", false},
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
	verbs := map[string][3]string{"watch": {"Watching", "Plan to watch", "Watched"}, "read": {"Reading", "Plan to read", "Read"},
		"play": {"Playing", "Plan to play", "Played"}, "listen": {"Listening", "Plan to listen", "Listened"}}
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
// i18n: text
func (t MediaType) Info() TypeInfo {
	if i, ok := types.Load().idx[t]; ok {
		return i
	}
	return TypeInfo{Key: t, Name: string(t), Singular: string(t), Icon: "box", Verb: "In progress", PlanLabel: "Planned", DoneLabel: "Completed"}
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
