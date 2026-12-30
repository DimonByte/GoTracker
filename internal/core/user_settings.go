package core

import (
	_ "embed"
	"encoding/json"
	"log"
	"strconv"
)

// default_settings.json holds what new accounts start with. It is built into
// the program, so changing it (and rebuilding) changes the defaults.
//
//go:embed default_settings.json
var defaultSettingsJSON []byte

// DefaultUserSettings returns the settings a new account starts with.
func DefaultUserSettings() UserSettings {
	var st UserSettings
	if err := json.Unmarshal(defaultSettingsJSON, &st); err != nil {
		log.Printf("default_settings.json: %v", err)
		st = UserSettings{}
	}
	st.Normalize()
	// new accounts start in British English (the app's own wording: colour,
	// favourites); "" stays US English for accounts made before
	if st.Language == "" {
		st.Language = "en_gb"
	}
	// and with British dates ("18 Dec 2026"); the format stays a setting
	if st.DateFormat == "" && st.Language == "en_gb" {
		st.DateFormat = "dmy"
	}
	return st
}

// HomeSection is one configurable block on the home page.
type HomeSection struct {
	Key     string    `json:"key"`
	Enabled bool      `json:"enabled"`
	Type    MediaType `json:"type,omitempty"`  // only this media type ("" = all)
	Limit   int       `json:"limit,omitempty"` // items shown
	Title   string    `json:"title,omitempty"` // custom heading
	// Width on the home page: "" (full), "twothird", "half" or "third".
	// Narrower sections sit side by side.
	Width string `json:"width,omitempty"`
	// Featured only: what the banner picks (see FeaturedModes) and whether
	// 18+ titles are left out.
	Mode string `json:"mode,omitempty"`
	No18 bool   `json:"no18,omitempty"`
}

// HomeWidths are the widths a home section can take, in sixths of the page.
var HomeWidths = map[string]int{"": 6, "twothird": 4, "half": 3, "third": 2}

// FeaturedModes are what the featured banner can show; "" is random.
// i18n: text
var FeaturedModes = []struct{ Key, Name, Kicker string }{
	{"", "Random listings", ""},
	{"suggest", "You should watch… (planned, best rated first)", "You should watch…"},
	{"watching", "Watching now", "Watching now"},
	{"rewatch", "Rewatch? (finished titles you scored well)", "Rewatch?"},
	{"classic", "A random classic (20+ years old, well rated)", "A random classic"},
	{"favorites", "Your favourites", "One of your favourites"},
	{"mix", "A bit of everything", ""},
}

// HomeSectionNames maps keys to display names (short: they are the titles on
// the home page; HomeSectionHints says what each one shows).
// i18n: text
var HomeSectionNames = map[string]string{
	"featured":   "Featured",
	"nextup":     "Next up",
	"continue":   "Continue",
	"upcoming":   "Upcoming episodes",
	"heatmap":    "Activity heatmap",
	"summary":    "Statistics",
	"recent":     "Recently updated",
	"added":      "Recently added",
	"planned":    "Planned",
	"favorites":  "Favourites",
	"owned":      "Owned, not started",
	"activity":   "Activity",
	"typecounts": "Library by type",
	"statusbars": "Status bars",
	"onthisday":  "On this day",
	"theatre":    "Theatre",
	"watchorder": "Watch orders",
}

// HomeSectionHints explains each home section (hover text and Customize home).
// i18n: text
var HomeSectionHints = map[string]string{
	"featured":   "A rotating banner",
	"nextup":     "The next episode or chapter of what you're watching or reading (only what has files on this computer, when some do)",
	"continue":   "Everything in progress that isn't already in Next up (only what has files on this computer, when some do)",
	"upcoming":   "New episodes of what you follow, by air date",
	"heatmap":    "How much you watched, read and played each day",
	"summary":    "Totals, mean score and time spent",
	"recent":     "Entries you changed most recently",
	"added":      "Entries you added most recently",
	"planned":    "What you plan to start, newest first",
	"favorites":  "Your favourites, best scored first",
	"owned":      "Things you own but haven't started",
	"activity":   "What you did lately",
	"typecounts": "How many entries each library has",
	"statusbars": "Each library's statuses as one bar, with days spent, mean score, rewatches and episodes",
	"onthisday":  "What you watched, read or played on this date in earlier years",
	"watchorder": "Your watch orders under way: how far along you are and what's up next",
	"theatre":    "Your titles in rows, the way the libraries' Theatre view shows them: continue, because you watched…, your biggest genres",
}

// DefaultHomeSections is the default home layout.
func DefaultHomeSections() []HomeSection {
	keys := []string{"featured", "nextup", "continue", "watchorder", "onthisday", "theatre", "upcoming", "typecounts", "statusbars", "summary", "heatmap", "added", "planned", "favorites", "owned", "activity", "recent"}
	out := make([]HomeSection, len(keys))
	for i, k := range keys {
		out[i] = HomeSection{Key: k, Enabled: k != "recent"}
	}
	return out
}

// oldDefaultHome is the layout GoTracker used before 1.2; a home page that was
// never customised is moved to the new default automatically.
var oldDefaultHome = []string{"continue", "upcoming", "heatmap", "summary", "recent", "planned", "favorites", "owned", "added", "activity", "typecounts"}

// homeDefault15 is the 1.2–1.5 default (statistics first); 1.6 puts what
// you're in the middle of first. A home page left as it was moves along.
var homeDefault15 = []string{"typecounts", "summary", "heatmap", "continue", "upcoming", "added", "planned", "favorites", "owned", "activity", "recent"}

func isOldDefaultHome(h []HomeSection) bool {
	same := func(keys []string, on func(string) bool) bool {
		if len(h) != len(keys) {
			return false
		}
		for i, s := range h {
			if s.Key != keys[i] || s.Title != "" || s.Type != "" || s.Limit != 0 || s.Enabled != on(s.Key) {
				return false
			}
		}
		return true
	}
	return same(oldDefaultHome, func(k string) bool { return k != "added" && k != "typecounts" }) ||
		same(homeDefault15, func(k string) bool { return k != "recent" })
}

// UserSettings are per-user preferences stored as JSON.
type UserSettings struct {
	RatingSystem    string            `json:"rating_system"`
	ShowAdult       bool              `json:"show_adult"`
	BlurAdult       bool              `json:"blur_adult"`
	TitleLanguage   string            `json:"title_language"`           // english | romaji | native
	DefaultView     string            `json:"default_view"`             // grid | list
	ViewByType      map[string]string `json:"view_by_type,omitempty"`   // last view chosen per library
	SortByType      map[string]string `json:"sort_by_type,omitempty"`   // last sort chosen per library: "sort|dir"
	ScoreGuide      map[string]string `json:"score_guide,omitempty"`    // what each score means to you, keyed by the score in your rating system
	CardSize        string            `json:"card_size"`                // s | m | l
	ProgressStyle   string            `json:"progress_style,omitempty"` // "" (gradient bar) | stepped | circle
	Accent          string            `json:"accent"`
	HiddenTypes     []string          `json:"hidden_types"`
	Home            []HomeSection     `json:"home"`
	AutoSyncHours   int               `json:"auto_sync_hours"`
	WeekStart       int               `json:"week_start"`                   // 0 sunday, 1 monday
	Theme           string            `json:"theme"`                        // midnight, oled, slate, light, sepia, frost, forest, rose, auto
	FontSize        string            `json:"font_size"`                    // s, m, l
	OneClickWatched bool              `json:"one_click_watched,omitempty"`  // a ✓ on covers: watched / next episode in one click
	SpoilerGuard    bool              `json:"spoiler_guard,omitempty"`      // blur what you haven't watched yet
	HideHiddenNav   bool              `json:"hide_hidden_nav,omitempty"`    // no "Hidden" button in the sidebar
	FontFamily      string            `json:"font_family,omitempty"`        // a font group (see fontGroups), or "custom"
	FontCustom      string            `json:"font_custom,omitempty"`        // fonts for "custom", comma separated
	Corners         string            `json:"corners"`                      // sharp, rounded, round
	Compact         bool              `json:"compact"`                      // tighter spacing
	ReduceMotion    bool              `json:"reduce_motion,omitempty"`      // turn off every animation
	ShowEmptyTypes  bool              `json:"show_empty_types,omitempty"`   // sidebar: list libraries with no entries too
	SeasonsLibOff   bool              `json:"seasons_lib_off,omitempty"`    // sidebar: no Seasons library
	AnimeSplit      bool              `json:"anime_split,omitempty"`        // sidebar: Shows and Movies under Anime
	SeasonsView     string            `json:"seasons_view,omitempty"`       // Seasons library: tree, cards or table
	TVShowAll       bool              `json:"tv_show_all,omitempty"`        // TV view: also titles without files on this computer (after the playable ones)
	StartView       string            `json:"start_view,omitempty"`         // view a new browser session opens in: "" last used, "pc", "tv"
	ForceMotion     bool              `json:"force_motion,omitempty"`       // animate even when the system asks for reduced motion
	NoBlur          bool              `json:"no_blur,omitempty"`            // solid panels instead of see-through ones with a blur (easier on the graphics card)
	NoPageArt       bool              `json:"no_page_art,omitempty"`        // no pictures behind pages, rows and hover cards
	PlayFirst       map[string]bool   `json:"play_first,omitempty"`         // library pages with "Playable first" on, by their path
	PerPage         string            `json:"per_page,omitempty"`           // library entries per page: 25, 50, 100 or all ("" = 50)
	ProviderKeys    map[string]string `json:"provider_keys,omitempty"`      // the user's own API keys (override the server's)
	ProviderOff     map[string]bool   `json:"provider_off,omitempty"`       // metadata providers this user switched off
	NoRatingCompare bool              `json:"no_rating_compare,omitempty"`  // hide the average of every site's score on entries
	TasteGap        float64           `json:"taste_gap,omitempty"`          // statistics: how far (out of 10) your score must be from the average to be listed (0 = 2)
	DiscsOff        bool              `json:"discs_off,omitempty"`          // no Disc page, and no word when a disc is put in
	NoMeanGrade     bool              `json:"no_mean_grade,omitempty"`      // hide the scorer label next to the mean score
	NoBadges        bool              `json:"no_badges,omitempty"`          // hide achievement badges
	TabOrder        []string          `json:"tab_order,omitempty"`          // order of the library status tabs
	StatusBarOrder  []string          `json:"sbar_order,omitempty"`         // order of the statuses in Home → Status bars ("base:key" for custom ones)
	TagColors       map[string]string `json:"tag_colors,omitempty"`         // your tags' colours, keyed by the lower-case name
	AutoTags        []AutoTagRule     `json:"auto_tags,omitempty"`          // tags given to titles that match, when they're added
	WOMix           []string          `json:"wo_mix,omitempty"`             // libraries a found watch order may mix ("anime+movie"); see WOMixSet
	WOMixSet        bool              `json:"wo_mix_set,omitempty"`         // WOMix was chosen (else anime+film and TV+film)
	WODismissed     []string          `json:"wo_dismissed,omitempty"`       // found watch orders dismissed on the Watch order page
	SidebarPos      string            `json:"sidebar_pos,omitempty"`        // left, right, top or pill ("" = pill, the default)
	AnimTilt        bool              `json:"anim_tilt,omitempty"`          // covers tilt toward the mouse
	NoAnimHoverProg bool              `json:"no_anim_hover_prog,omitempty"` // progress bar doesn't replay when hovering a cover
	NoAnimShine     bool              `json:"no_anim_shine,omitempty"`      // no light sweep across covers on hover
	SyncLocalMeta   bool              `json:"sync_local_meta,omitempty"`    // imports and syncs fill new entries from this computer's sources only (faster)
	NoAnimNavSlide  bool              `json:"no_anim_nav_slide,omitempty"`  // the sidebar's selection jumps instead of sliding
	NavArt          bool              `json:"nav_art,omitempty"`            // the open library's sidebar button shows slowly moving, blurred art of its titles
	HoverTrailer    bool              `json:"hover_trailer,omitempty"`      // play the trailer in hover previews
	TrailerVolume   int               `json:"trailer_volume,omitempty"`     // 0 (muted) - 100
	Sounds          bool              `json:"sounds,omitempty"`             // little sound effects
	SoundsTVOnly    bool              `json:"sounds_tv_only,omitempty"`     // sound effects in the TV view only (quiet PC view)
	SoundVolume     int               `json:"sound_volume,omitempty"`       // 1 - 100 (0 = 40)
	ErrorsSeen      int64             `json:"errors_seen,omitempty"`        // when this admin last opened the Errors page (unix)
	SteamDir        string            `json:"steam_dir,omitempty"`          // Steam folder for the installed-games scan
	EpicDir         string            `json:"epic_dir,omitempty"`           // Epic Games Launcher manifests folder
	GOGDir          string            `json:"gog_dir,omitempty"`            // GOG Galaxy games folder for the installed-games scan
	AutoScanStartup bool              `json:"auto_scan_startup,omitempty"`  // run the automatic scans when GoTracker starts
	AutoScanHours   int               `json:"auto_scan_hours,omitempty"`    // on a schedule: every N hours (0 or less = not on a schedule; -N keeps the choice while off)
	AutoScanCatchUp bool              `json:"auto_scan_catch_up,omitempty"` // run a scheduled scan that was missed (GoTracker wasn't running) at startup
	AutoScanRoots   []string          `json:"auto_scan_roots,omitempty"`    // the media folders to scan for new items
	AutoScanGames   bool              `json:"auto_scan_games,omitempty"`    // add newly installed Steam / Epic / GOG games
	AutoScanTypes   []string          `json:"auto_scan_types,omitempty"`    // (before AutoScanRoots) add new folders of these types from every media folder
	AutoSyncStartup bool              `json:"auto_sync_startup,omitempty"`  // sync linked accounts (Calibre, Plex…) when GoTracker starts
	LastAutoScan    string            `json:"last_auto_scan,omitempty"`
	NoAnimHover     bool              `json:"no_anim_hover,omitempty"`     // no card hover / lift animations
	NoAnimProgress  bool              `json:"no_anim_progress,omitempty"`  // progress bars don't animate
	NoAnimPage      bool              `json:"no_anim_page,omitempty"`      // pages and cards don't fade in
	BarStatic       bool              `json:"bar_static,omitempty"`        // the top bar scrolls away with the page instead of following it
	NoAnimBack      bool              `json:"no_anim_back,omitempty"`      // the browser's Back and Forward switch at once instead of sliding
	HighContrast    bool              `json:"high_contrast,omitempty"`     // stronger text, borders and focus rings
	LargeText       bool              `json:"large_text,omitempty"`        // accessibility: everything a size bigger
	BigTargets      bool              `json:"big_targets,omitempty"`       // accessibility: taller buttons, rows and steppers
	AlwaysFocus     bool              `json:"always_focus,omitempty"`      // accessibility: focus outlines with the mouse too
	HoverPreviewOff bool              `json:"hover_preview_off,omitempty"` // no preview when hovering a card
	CastShown       int               `json:"cast_shown,omitempty"`        // people in the cast on an entry page before "Load more" (0 = 18)
	StaffShown      int               `json:"staff_shown,omitempty"`       // the same for the staff (0 = 16)
	EntryTabsFlat   bool              `json:"entry_tabs_flat,omitempty"`   // entry page tabs as plain tabs instead of pills
	// Home page background: "" none, "image" (HomeBgImage), "library" (a random
	// background picture from HomeBgLib, "" = every library) or "shots" (a random
	// screenshot of yours); with blur (px), opacity (%), how it fills the page,
	// a tint colour and how strongly (%), and a fade over it.
	HomeBg            string            `json:"home_bg,omitempty"`
	HomeBgImage       string            `json:"home_bg_image,omitempty"`
	HomeBgLib         MediaType         `json:"home_bg_lib,omitempty"`
	HomeBgBlur        int               `json:"home_bg_blur,omitempty"`
	HomeBgOpacity     int               `json:"home_bg_opacity,omitempty"`
	HomeBgSize        string            `json:"home_bg_size,omitempty"` // cover (default), contain, fill, tile
	HomeBgTint        string            `json:"home_bg_tint,omitempty"`
	HomeBgTintAmt     int               `json:"home_bg_tint_amt,omitempty"`
	HomeBgFade        string            `json:"home_bg_fade,omitempty"`    // bottom (default), top, both, left, none
	NowPlayingOff     bool              `json:"now_playing_off,omitempty"` // no "Now playing" bar for a video in another tab
	HideAgeBadge      bool              `json:"hide_age"`                  // hide age rating on covers
	HideScoreBadge    bool              `json:"hide_score"`                // hide my score on covers
	HideStatusChip    bool              `json:"hide_status"`               // hide status on covers
	Language          string            `json:"ui_language,omitempty"`     // interface language (locale code, "" = English)
	NameLanguage      string            `json:"name_language"`             // western (first last), romaji (family first), native
	IconSet           string            `json:"icon_set"`                  // mono, colour, retro, corporate
	StatusLabels      map[string]string `json:"status_labels,omitempty"`   // override labels per status
	StatusColors      map[string]string `json:"status_colors,omitempty"`
	QuickbarTint      bool              `json:"quickbar_tint,omitempty"` // the entry page's quick bar takes the status colour
	LibQuickOff       bool              `json:"lib_quick_off,omitempty"` // hide the library quick links over the library background
	CustomStatuses    []CustomStatus    `json:"custom_statuses,omitempty"`
	Banner            bool              `json:"banner"`                    // faint random backdrop behind library headers
	BannerOpacity     int               `json:"banner_opacity"`            // 0-100
	BannerBlur        int               `json:"banner_blur"`               // px
	BannerRotate      int               `json:"banner_rotate,omitempty"`   // seconds between fading to another background (0 = never)
	BannerFeatured    bool              `json:"banner_featured,omitempty"` // library pages: the Featured banner (titles, rotating) at the top instead of the faint background
	AlwaysShowTracker bool              `json:"always_tracker"`            // show the status/score editor on entry pages without clicking
	EpisodeRatings    bool              `json:"episode_ratings"`
	Currency          string            `json:"currency"`
	InvLast           map[string]string `json:"inv_last,omitempty"`          // last values used when adding a copy
	AdvancedScoring   bool              `json:"advanced_scoring,omitempty"`  // score separate categories (Story, Visuals…)
	ScoreCategories   []string          `json:"score_categories,omitempty"`  // the categories
	AutoOverall       bool              `json:"auto_overall,omitempty"`      // overall score = average of the categories
	InvTemplates      []InvTemplate     `json:"inv_templates,omitempty"`     // saved presets for adding copies
	PlayerApp         string            `json:"player_app"`                  // external video/audio player (e.g. path to vlc)
	ReaderApp         string            `json:"reader_app"`                  // external book reader (e.g. calibre's ebook-viewer)
	MusicApp          string            `json:"music_app,omitempty"`         // external music player (empty = the video/audio player)
	ComicApp          string            `json:"comic_app,omitempty"`         // external comic / manga viewer (empty = the book reader)
	PlayerArgs        string            `json:"player_args,omitempty"`       // extra arguments for the player, before the file
	ReaderArgs        string            `json:"reader_args,omitempty"`       // extra arguments for the reader, before the file
	FileManagerApp    string            `json:"file_manager_app,omitempty"`  // opens folders for "Show in folder"
	DateFormat        string            `json:"date_format,omitempty"`       // mdy (May 24, 2026), dmy (24 May 2026), iso (2026-05-24), dmy-num (24/05/2026), mdy-num (05/24/2026)
	Clock24           bool              `json:"clock24,omitempty"`           // 24-hour times
	MetaLanguage      string            `json:"meta_language,omitempty"`     // language asked of metadata sites (en, de, ja…)
	Region            string            `json:"region,omitempty"`            // country for age ratings, stores and streaming (US, GB…)
	SearchEngine      string            `json:"search_engine,omitempty"`     // web searches open on: "" Google, ddg, bing… (web/search_engines.go)
	UpcomingDays      int               `json:"upcoming_days,omitempty"`     // how far ahead Upcoming looks (0 = 30 days)
	AutoDigitalCopy   bool              `json:"auto_digital_copy,omitempty"` // add a Digital copy when the local files are the whole entry
	HoverStart        string            `json:"hover_start,omitempty"`       // hover previews of your files: "" (a fifth of the way in), random, resume
	DefaultTabs       map[string]string `json:"default_tabs,omitempty"`      // the status tab each library opens on (by page path)
	DateOnStatus      string            `json:"date_on_status,omitempty"`    // moving to watching/completed when a date is set: "" ask, keep, today
	FavGroup          bool              `json:"fav_group,omitempty"`         // favourites page grouped by library and by kind of person
	ReadableHover     bool              `json:"readable_hover,omitempty"`    // entry pages: hovering the text blurs and dims the background more
	TrailerSearch     string            `json:"trailer_search,omitempty"`    // no trailer or files: look one up on "youtube" or "niconico"
	TrailerSuffix     map[string]string `json:"trailer_suffix,omitempty"`    // words added to the title, per library ("Trailer", "Gameplay")
	PlayerFullscreen  bool              `json:"player_fullscreen,omitempty"` // video player: go fullscreen when you start playing
	NoPreviouslyOn    bool              `json:"no_previously_on,omitempty"`  // video player: don't show "Previously on" after a break
	PlayerSubs        string            `json:"player_subs,omitempty"`       // "" first track, on, off
	PlayerSubLang     string            `json:"player_sub_lang,omitempty"`   // preferred subtitle language ("en", "English")
	PlayerFit         string            `json:"player_fit,omitempty"`        // contain (default), cover, fill
	PlayerAmbient     bool              `json:"player_ambient,omitempty"`    // a soft glow of the picture around the video
	PlayerSkip        int               `json:"player_skip,omitempty"`       // seconds the "Skip intro" button jumps (0 = no button)
	IntroDetectOff    bool              `json:"intro_detect_off,omitempty"`  // don't look for intros and credits (FFmpeg)
	IntroAutoSkip     bool              `json:"intro_auto_skip,omitempty"`   // skip a found intro without asking
	CreditsAutoSkip   bool              `json:"credits_auto_skip,omitempty"` // skip found end credits (to the next episode) without asking
	SkipLead          int               `json:"skip_lead,omitempty"`         // seconds before a found intro / credits that the skip starts (see SkipLeadSecs)
	SkipLeadSet       bool              `json:"skip_lead_set,omitempty"`     // SkipLead was chosen (0 is then "right at the start")
	// PlayerPrefs keeps the players' own choices (subtitle size, position,
	// background…) with the account, so clearing the browser's cookies and site
	// data doesn't lose them. Keys: PlayerPrefKeys.
	PlayerPrefs      map[string]string `json:"player_prefs,omitempty"`
	PlayerNoAutoNext bool              `json:"player_no_auto_next,omitempty"` // don't go on to the next episode by itself
	PlayerBest       bool              `json:"player_best,omitempty"`         // open the largest (highest-quality) version of a file
	PlayerResume     bool              `json:"player_resume,omitempty"`       // pick up where you stopped (otherwise start at the beginning)
	NoResumeAsk      bool              `json:"no_resume_ask,omitempty"`       // no "Continue from…?" box when a title was left on another device
	NoReadProgress   bool              `json:"no_read_progress,omitempty"`    // reading a book here or on an e-reader doesn't move its progress
	MarkSkips        bool              `json:"mark_skips,omitempty"`          // mark the parts you skipped on the seek bar
	SavedTags        []string          `json:"saved_tags,omitempty"`          // tags made in the tag manager (kept even before any entry has them)
	AutoPruneTags    bool              `json:"auto_prune_tags,omitempty"`     // drop saved tags no entry uses
	// Page designs (Settings → Appearance): "" is the usual page. The tag and
	// studio pages start on Workbench, so there the usual one is "classic".
	EntryDesign   string `json:"entry_design,omitempty"`   // "a" Stage, "b" Workbench
	LibraryDesign string `json:"library_design,omitempty"` // "b" Workbench
	PeopleDesign  string `json:"people_design,omitempty"`  // Characters & people: "b" Workbench, "c" Casting board
	TagDesign     string `json:"tag_design,omitempty"`     // "" Workbench, "a" Stage, "classic"
	TagsView      string `json:"tags_view,omitempty"`      // Tags & genres page: "" (picture tiles) or "basic" (pills only)
	// AllowCompare is a public profile: other accounts here with one too see
	// your name, picture and scores on the Compare page. Off unless you turn it on.
	AllowCompare     bool            `json:"allow_compare,omitempty"`
	EntryVideoClick  bool            `json:"entry_video_click,omitempty"`  // older form of EntryVideoStarts = "click"
	EntryVideoStarts string          `json:"entry_video_starts,omitempty"` // entry pages: "" everything starts by itself, "local" own files do and YouTube / Niconico wait for play, "click" a Load video button
	EntryVideo       string          `json:"entry_video,omitempty"`        // entry pages, trailers (YouTube / Niconico): "" off, "side" next to the background ("replace" from before counts as "side")
	EntryVideoLocal  string          `json:"entry_video_local,omitempty"`  // entry pages, your own files: "" instead of the background, "side" next to it, "off"
	TrailersAgreed   string          `json:"trailers_agreed,omitempty"`    // when you agreed to YouTube / Niconico players loading (their terms, Google's Privacy Policy); "" = not yet: none load
	TrailerAskHidden bool            `json:"trailer_ask_hidden,omitempty"` // don't show the "turn trailers on?" box on entry pages
	EntryVideoStart  int             `json:"entry_video_start,omitempty"`  // your own file on entry pages starts this many seconds in (0 = 5 minutes, -1 = the beginning)
	SearchLibrary    bool            `json:"search_library,omitempty"`     // the search box looks in your library first, whatever library you are in
	PrivateSearch    bool            `json:"private_search,omitempty"`     // send top-bar searches as a form, so they stay out of the browser's history
	NotifyOff        bool            `json:"notify_off,omitempty"`         // no notifications at all
	NotifyMute       map[string]bool `json:"notify_mute,omitempty"`        // kinds turned off: error, sync, import, release
	NotifyDays       int             `json:"notify_days,omitempty"`        // how many days ahead to warn about releases (default 3)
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
		s.Accent = "#8b7cff"
	}
	if s.Theme == "" {
		s.Theme = "midnight"
	}
	if s.NameLanguage == "" {
		s.NameLanguage = "western"
	}
	if s.IconSet == "" {
		s.IconSet = "bold"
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
				// a section added in an update: off, except On this day (shown only on days it has something)
				hs := HomeSection{Key: d.Key, Enabled: d.Key == "onthisday" || d.Key == "theatre" || d.Key == "statusbars" || d.Key == "watchorder"}
				at := len(s.Home)
				if d.Key == "theatre" { // Theatre goes after On this day, where the default has it
					for i, h := range s.Home {
						if h.Key == "onthisday" {
							at = i + 1
						}
					}
				}
				s.Home = append(s.Home[:at], append([]HomeSection{hs}, s.Home[at:]...)...)
			}
		}
	}
}

// TypeHidden reports whether the user hid a type from navigation.
// SidePos is where the navigation sits; the Pill is the default.
func (s UserSettings) SidePos() string {
	if s.SidebarPos == "" {
		return "pill"
	}
	return s.SidebarPos
}

// CastFirst is how many of a cast an entry page starts with.
func (s UserSettings) CastFirst() int {
	if s.CastShown > 0 {
		return s.CastShown
	}
	return 18
}

// StaffFirst is how many of the staff an entry page starts with.
func (s UserSettings) StaffFirst() int {
	if s.StaffShown > 0 {
		return s.StaffShown
	}
	return 16
}

// TabsPill says whether entry page tabs are drawn as pills (the default).
func (s UserSettings) TabsPill() bool { return !s.EntryTabsFlat }

func (s UserSettings) TypeHidden(t MediaType) bool {
	for _, h := range s.HiddenTypes {
		if h == string(t) {
			return true
		}
	}
	return false
}

// ---------- helpers ----------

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

// DefaultScoreCategories are AniList's advanced-scoring categories.
// i18n: text
var DefaultScoreCategories = []string{"Story", "Characters", "Visuals", "Audio", "Enjoyment"}

// Categories returns the user's score categories (or the defaults).
func (s UserSettings) Categories() []string {
	if len(s.ScoreCategories) > 0 {
		return s.ScoreCategories
	}
	return DefaultScoreCategories
}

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

// TrailersOn: YouTube / Niconico players may load (you agreed to it).
func (s UserSettings) TrailersOn() bool { return s.TrailersAgreed != "" }

// LocalVideoMode is where your own file plays on entry pages: "replace"
// (instead of the background, the default), "side" or "" (off).
func (s UserSettings) LocalVideoMode() string {
	switch s.EntryVideoLocal {
	case "side":
		return "side"
	case "off":
		return ""
	}
	return "replace"
}

// PlayerPrefKeys are the browser-storage keys the players mirror into
// UserSettings.PlayerPrefs (subtitle style on PC, and the TV player's steps).
var PlayerPrefKeys = []string{"gt-subs", "gt-tv-subsize", "gt-tv-subpos", "gt-tv-subbg"}

// SkipLeadSecs is how many seconds before a found intro or end credits the
// Skip button shows (and an automatic skip starts counting): 3 unless chosen.
func (s UserSettings) SkipLeadSecs() int {
	if !s.SkipLeadSet {
		return 3
	}
	return max(0, min(30, s.SkipLead))
}

// AutoScansSomething: the automatic scan has something to do (games, or
// media folders: chosen ones, or libraries chosen before folders could be).
func (s UserSettings) AutoScansSomething() bool {
	return s.AutoScanGames || len(s.AutoScanRoots) > 0 || len(s.AutoScanTypes) > 0
}
