// Package web serves GoTracker's HTML interface and JSON API.
package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/intro"
	"gotracker/internal/meta"
	_ "gotracker/internal/providers" // data providers in their own folders
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// Version is shown in the UI.
var Version = "1.0.0"

// Server is the HTTP application.
type Server struct {
	peopleMu     sync.Mutex
	upMu         sync.Mutex
	logos        logoBook          // studio logos (see studio_logos.go)
	faces        faceBook          // pictures of people (see person_pictures.go)
	tinyPics     sync.Map          // cached file → its averaged colours (samePicture)
	upCache      map[int64]upCount // the sidebar's Upcoming number (see upcomingCount)
	voicesBusy   sync.Map          // titles whose people are being looked up
	peopleFailed sync.Map          // titles whose people couldn't be looked up, and when
	cmpMu        sync.Mutex
	cmpFiles     map[int64]*cmpFiles    // lists chosen on the Compare page, in memory only
	peopleCache  map[int64]*peopleIndex // each user's people list, kept for a minute
	sessions     sessionCache           // recently checked sessions, for image requests
	Store        *core.Store
	Reg          *meta.Registry
	Jobs         *core.Jobs
	pages        map[string]*template.Template
	secret       []byte
	mux          *http.ServeMux
	revs         sync.Map // user id → *atomic.Int64 (page_rev.go)
	loginMu      sync.Mutex
	loginFails   map[string][]time.Time
	scanMu       sync.Mutex
	// Restart, when set by main, restarts the whole process (used after moving the data folder).
	Restart func()
	// Shutdown, when set by main, stops GoTracker cleanly (Admin → Shut down).
	Shutdown func()
}

type ctxKey int

const userKey ctxKey = 1

// New builds the server.
func New(st *core.Store) (*Server, error) {
	s := &Server{Store: st, Jobs: core.NewJobs(), loginFails: map[string][]time.Time{}}
	st.OnUpdate = s.pushChange
	st.OnNew = s.autoTagNew
	s.loadLibraries()
	core.SetVerbose(s.Store.GetSetting("verbose_console") != "0")
	core.SetDebug(s.Store.GetSetting("debug_console") == "1" || os.Getenv("GOTRACKER_DEBUG") == "1")
	// background jobs (scans, imports, refreshes) use the user's own provider choices
	s.Jobs.Wrap = func(ctx context.Context, userID int64) context.Context {
		if u, err := st.GetUser(userID); err == nil {
			return meta.WithLocale(meta.WithUser(ctx, u.Settings.ProviderKeys, u.Settings.ProviderOff), u.Settings.MetaLanguage, u.Settings.Region)
		}
		return ctx
	}
	suggestStore = st
	if st.GetSetting("incognito_files") != "" {
		go s.forgetIncognito() // pictures from an incognito session GoTracker was stopped during
	}
	s.Jobs.OnDone = s.jobFinished
	core.OnError(s.errNotify)
	s.Reg = meta.NewRegistry(st.GetSetting)
	s.applyNetSettings()
	intro.SetHWAccel(st.GetSetting("ffmpeg_hwaccel"))
	_ = os.RemoveAll(filepath.Join(st.CacheDir(), "stream")) // pieces of converted videos a stopped GoTracker left (see convert.go)
	s.startDiscord()                                         // idle unless Admin → Discord activity is on
	LoadLocales(st.DataDir)
	sec := st.GetSetting("secret")
	if sec == "" {
		sec = core.RandomToken(32)
		_ = st.SetSetting("secret", sec)
	}
	s.secret = []byte(sec)
	// Terms-of-service defaults (v3): providers using unofficial endpoints start switched off.
	_ = st.SetSetting("provider_disabled_imdb", "")
	// accounts are made by admins only: the old sign-up switch is cleared
	if st.GetSetting("allow_registration") != "" {
		_ = st.SetSetting("allow_registration", "")
	}
	if st.GetSetting("tos_defaults_v3") == "" {
		_ = st.SetSetting("provider_disabled_imdb", "1")
		_ = st.SetSetting("tos_defaults_v3", "1")
	}
	s.moveLocalMetaToFolders()
	if err := s.loadTemplates(); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

// ServeHTTP implements http.Handler with security headers and panic recovery.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("panic %s %s: %v\n%s", core.LogSafe(r.Method), core.LogSafe(r.URL.Path), rec, debug.Stack())
			http.Error(w, "internal error", 500)
		}
	}()
	guardBody(w, r, bodyLimit(r.URL.Path))
	r, nonce := withNonce(r)
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	if incognito(r) && !strings.HasPrefix(r.URL.Path, "/static/") {
		h.Set("Cache-Control", "no-store") // incognito: the browser keeps no copy of pages
	}
	h.Set("Content-Security-Policy", "default-src 'self'; img-src * data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'nonce-"+nonce+"'; object-src 'none'; base-uri 'self'; frame-src 'self' https://www.youtube.com https://www.youtube-nocookie.com https://embed.nicovideo.jp; media-src 'self' blob:; connect-src 'self'")
	if gw, ok := gzipWriter(w, r); ok {
		defer gw.Close()
		w = gw
	}
	if !strings.HasPrefix(r.URL.Path, "/static/") {
		noteClient(r) // for "Hosting as server (n devices)"
	}
	sw := &statusWriter{ResponseWriter: w, code: 200}
	if core.Debug() {
		// debug mode: every request (the path only: the query can hold a search or a token)
		t := time.Now()
		defer func() {
			core.Debugf("%s %s %d %s (%s)", r.Method, r.URL.Path, sw.code, time.Since(t).Round(time.Millisecond), clientIP(r))
		}()
	}
	s.mux.ServeHTTP(sw, r)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if u := s.currentUser(r); u != nil {
			s.bumpRev(u.ID)
		}
	}
	if sw.code >= 500 { // server-side failures show up on the Errors page
		core.RecordError(fmt.Sprintf("%d %s %s failed", sw.code, core.LogSafe(r.Method), core.LogSafe(r.URL.Path)))
	}
}

// statusWriter remembers the status code a handler sent.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

// ReadFrom lets files go from the disk to the network without passing through
// GoTracker's own memory (http.ServeContent asks for it).
func (w *statusWriter) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(w.ResponseWriter, r)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) routes() {
	m := http.NewServeMux()
	s.mux = m
	static, _ := fs.Sub(staticFS, "static")
	m.Handle("GET /static/", http.StripPrefix("/static/", staticFiles(http.FileServer(http.FS(static)))))
	m.HandleFunc("GET /gotracker-ca.crt", s.caDownload)
	m.Handle("GET /sounds/{name}", s.requireUser(s.soundFile)) // your own sound files too: only once signed in
	m.Handle("GET /rev", s.requireUser(s.revJSON))
	m.HandleFunc("GET /manifest.webmanifest", s.manifest)
	m.HandleFunc("GET /sw.js", s.serviceWorker)
	m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/icon.svg", http.StatusMovedPermanently)
	})

	// public
	m.HandleFunc("GET /setup", s.setupPage)
	m.HandleFunc("POST /setup", s.setupPost)
	m.HandleFunc("GET /i18n.js", s.i18nJS)
	m.HandleFunc("GET /login", s.loginPage)
	m.HandleFunc("POST /login", s.loginPost)
	m.HandleFunc("GET /login/2fa", s.login2FAPage)
	m.HandleFunc("POST /login/2fa", s.login2FAPost)
	m.HandleFunc("GET /register", s.registerPage) // gone: points to the sign-in page
	m.HandleFunc("POST /register", s.registerPage)
	m.HandleFunc("POST /logout", s.logout)

	// e-readers: KOReader's sync, the book catalogue and one-file codes, each
	// with its own sign-in (see koreader.go and opds.go)
	m.HandleFunc("GET /koreader/healthcheck", s.koHealth)
	m.HandleFunc("POST /koreader/users/create", s.koRegister)
	m.HandleFunc("GET /koreader/users/auth", s.koreader(s.koAuth))
	m.HandleFunc("PUT /koreader/syncs/progress", s.koreader(s.koPut))
	m.HandleFunc("GET /koreader/syncs/progress/{document}", s.koreader(s.koGet))
	m.HandleFunc("GET /opds", s.opds(s.opdsHome))
	m.HandleFunc("GET /opds/books", s.opds(s.opdsBooks))
	m.HandleFunc("GET /opds/search.xml", s.opds(s.opdsSearch))
	m.HandleFunc("GET /opds/file/{id}/{n}/{name}", s.opds(s.opdsFile))
	m.HandleFunc("GET /opds/cover/{id}", s.opds(s.opdsCover))
	m.HandleFunc("GET /cast/file/{token}/{name}", s.castFile) // for the TV: its own code instead of a sign-in (see cast.go)
	m.HandleFunc("GET /get", s.bookGet)
	m.HandleFunc("GET /get/{code}", s.bookGet)

	// app (session auth)
	a := func(pattern string, h http.HandlerFunc) { m.Handle(pattern, s.requireUser(s.limited(pattern, h))) }
	ad := func(pattern string, h http.HandlerFunc) { m.Handle(pattern, s.requireUser(s.requireAdmin(h))) }

	a("GET /{$}", s.homePage)
	a("GET /limits", s.limitsPage)
	a("POST /limits", s.limitsSeen)
	a("GET /img/{name...}", s.serveImage)
	a("GET /cache", s.serveCache)
	a("GET /library/{type}", s.libraryPage)
	a("GET /owned", s.ownedPage)
	a("POST /owned/gone-copies", s.ownedGoneCopies)
	a("GET /favorites", s.favoritesPage)
	a("GET /upcoming", s.upcomingPage)
	a("GET /calendar", s.calendarPage)
	a("GET /tags", s.tagsPage)
	a("GET /tags/peek", s.tagPeek)
	a("GET /net/status", s.netStatus)
	a("POST /tags/manage", s.tagsManage)
	a("GET /about", s.aboutPage)
	a("GET /styleguide", s.styleguidePage)
	a("GET /tv", s.tvHome)
	a("GET /tv/library/{type}", s.tvLibrary)
	a("GET /tv/search", s.tvSearch)
	a("GET /tv/entry/{id}", s.tvEntry)
	a("GET /tv/play/{id}", s.tvPlayer)
	a("GET /tv/playnow", s.tvPlayNow)
	a("GET /tv/recommendations", s.tvRecommendations)
	a("GET /about/licenses.txt", s.aboutLicenses)
	a("GET /music", s.musicPage)
	a("GET /music/album/{id}", s.musicAlbumJSON)
	a("GET /music/songs", s.musicSongsJSON)
	a("GET /settings/find", s.settingsFind)
	a("GET /find", s.findAll)
	a("GET /reminders", s.remindersPage)
	a("GET /subscriptions", s.subsPage)
	a("POST /subscriptions", s.subsPost)
	a("GET /studios", s.studiosPage)
	a("GET /studios/logos", s.studioLogosJSON)
	a("GET /people", s.peoplePage)
	a("GET /find/titles", s.findTitles)
	a("POST /watch-orders", s.watchOrderSave)
	a("POST /entries/bulk/undo", s.entriesBulkUndo)
	a("GET /favorites/tiers", s.favTiersPage)
	a("GET /rank", s.rankPage)
	a("POST /rank/suggest", s.rankSuggest)
	a("POST /rank/apply", s.rankApply)
	a("GET /grid", s.gridPage)
	a("POST /favorites/tiers", s.favTiersSave)
	a("GET /library/health", s.libraryHealthPage)
	a("POST /library/health", s.libraryHealthAct)
	a("POST /activity/{id}/edit", s.activityEdit)
	a("GET /watch-orders", s.watchOrdersPage)
	a("GET /watch-orders/{id}/export", s.watchOrderExport)
	a("POST /watch-orders/import", s.watchOrderImport)
	a("POST /watch-orders/settings", s.watchOrdersSettings)
	a("POST /watch-orders/accept-sure", s.watchOrdersAcceptSure)
	a("POST /watch-orders/dismiss", s.watchOrdersDismiss)
	a("GET /tiers", s.tiersPage)
	a("POST /tiers", s.tiersSave)
	a("GET /backlog", s.backlogPage)
	a("POST /backlog", s.backlogAct)
	a("GET /compare", s.comparePage)
	a("POST /compare/allow", s.compareAllow)
	a("POST /compare/file", s.compareUpload)
	a("GET /find/people", s.findPeople)
	a("GET /welcome", s.welcomePage)
	a("POST /welcome", s.welcomePost)
	a("GET /activity.json", s.activityJSON)
	a("GET /people/view", s.personPage)
	a("GET /people/peek", s.peoplePeek)
	a("GET /people/pictures", s.peoplePicturesJSON)
	a("GET /people/titles", s.peopleTitles)
	a("POST /people/edit", s.personEditSave)
	a("POST /people/hide", s.personHide)
	a("GET /screenshots", s.screenshotsPage)
	a("POST /shots", s.shotsPost)
	a("POST /shots/{id}", s.shotEdit)
	a("GET /shots/{id}/image", s.shotImage)
	a("GET /fs/browse", s.fsBrowse)
	a("POST /fs/native", s.fsNative)
	a("GET /localcover/{prov}/{id}", s.localCover)
	a("POST /entry/{id}/variants", s.entryVariantsPost)
	a("POST /entry/{id}/variants/reset", s.entryVariantsReset)
	a("POST /reminders", s.remindersPost)
	a("GET /search", s.searchPage)
	a("POST /search", s.searchPage) // private searching: the words aren't in the address bar
	a("POST /incognito", s.incognitoToggle)
	a("GET /search/results", s.searchResults)
	a("POST /add", s.addPost)
	a("GET /preview", s.previewPage)
	a("GET /manual", s.manualPage)
	a("POST /manual", s.manualPost)
	a("GET /manual/lookup", s.manualLookup)
	a("GET /manual/fetch", s.manualFetch)
	a("GET /entry/{id}", s.entryPage)
	a("POST /entry/{id}/plays", s.playAdd)
	a("POST /entry/{id}/plays/{pid}/delete", s.playDelete)
	a("GET /entry/{id}/history", s.playsPage)
	a("POST /entry/{id}/rewatches", s.rewatchSave)
	a("POST /entry/{id}/rewatches/{rid}/delete", s.rewatchDelete)
	a("POST /entry/{id}/season-score", s.seasonScore)
	a("POST /entry/{id}/comments", s.commentAdd)
	a("POST /comments/{cid}/delete", s.commentDelete)
	a("POST /comments/{cid}/reply", s.commentReply)
	a("GET /comments", s.commentsPage)
	a("GET /plays", s.playsPage)
	a("GET /lists/{id}/history", s.playsPage)
	a("POST /lists/{id}/public", s.listPublic)
	a("GET /shared/lists/{id}", s.sharedListPage)
	a("POST /shared/lists/{id}/add", s.sharedListAdd)
	a("POST /entry/{id}", s.entryPost)
	a("POST /entry/{id}/quick", s.entryQuick)
	a("POST /entry/{id}/delete", s.entryDelete)
	a("POST /entry/{id}/duplicate", s.entryDuplicate)
	a("POST /entry/{id}/refresh", s.entryRefresh)
	a("POST /entry/{id}/watch-link", s.entryWatchLink)
	a("POST /entry/{id}/franchise", s.entryFranchise)
	a("GET /entry/{id}/edit", s.metaEditPage)
	a("POST /entry/{id}/edit", s.metaEditPost)
	a("GET /entry/{id}/enrich", s.enrichPage)
	a("GET /entry/{id}/disk", s.entryDisk)
	a("POST /entry/{id}/beat", s.entryBeat)
	a("POST /entry/{id}/enrich", s.enrichPost)
	a("POST /entry/{id}/lists", s.entryLists)
	a("GET /entry/{id}/lists.json", s.entryListsJSON)
	a("POST /entry/{id}/lists.json", s.entryListsJSON)
	a("POST /activity/{id}/delete", s.activityDelete)
	a("POST /entry/{id}/local", s.entryLocalSave)
	a("GET /entry/{id}/local/find", s.entryLocalFind)
	a("GET /play/{id}", s.playerPage)
	a("GET /seasons", s.seasonsPage)
	a("GET /party", s.partyPage)
	a("GET /party/{code}", s.partyPage)
	a("POST /party", s.partyStart)
	a("POST /party/{code}/state", s.partyState)
	a("POST /party/{code}/wait", s.partyWait)
	a("GET /party/clock", s.partyClock)
	a("POST /party/{code}/file", s.partyFile)
	a("POST /party/{code}/end", s.partyEnd)
	a("GET /party/{code}/events", s.partyEvents)
	a("GET /party/{code}/media", s.partyMedia)
	a("POST /play/pos", s.playPosSave)
	a("POST /play/damaged", s.playDamaged)
	a("GET /play/pos", s.playPosGet)
	a("GET /play/{id}/intro", s.introGet)
	a("POST /play/{id}/intro", s.introSet)
	a("GET /playnow", s.playNowPage)
	a("GET /disc", s.discPage)
	a("GET /disc/status", s.discStatus)
	a("POST /disc/play", s.discPlay)
	a("POST /disc/link", s.discLink)
	a("POST /disc/new", s.discNew)
	a("GET /playnow/{id}", s.playNowFiles)
	a("GET /media/{id}/{n}", s.serveMediaFile)
	a("GET /media/{id}/{n}/sub/{k}", s.serveSubtitle)
	a("GET /media/{id}/{n}/info", s.serveMediaInfo)
	a("GET /cast/devices", s.castDevices)
	a("POST /cast/play", s.castStart)
	a("POST /cast/do", s.castControl)
	a("GET /cast/state", s.castState)
	a("GET /media/{id}/{n}/hls/{q}/{file}", s.serveConverted)
	a("GET /media/{id}/{n}/audio", s.serveAudioTracks)
	a("GET /media/{id}/{n}/audio/{k}", s.serveAudioTrack)
	a("GET /media/{id}/{n}/thumb", s.serveFileThumb)
	a("GET /media/{id}/{n}/strips", s.serveStrips)
	a("GET /media/{id}/{n}/strips/{i}", s.serveStripSheet)
	a("POST /entry/{id}/files/rename", s.renameLocalFile)
	a("GET /media/{id}/{n}/zip/{path...}", s.serveArchiveFile)
	a("GET /media/{id}/{n}/book", s.bookState)
	a("POST /media/{id}/{n}/book", s.bookPosSave)
	a("POST /media/{id}/{n}/book/marks", s.bookMarkAdd)
	a("POST /book/marks/{mid}", s.bookMarkEdit)
	a("GET /media/{id}/{n}/search", s.bookSearch)
	a("POST /book/send", s.bookSend)
	a("POST /settings/reader-key", s.readerKeyPost)
	a("POST /entry/{id}/open", s.openExternally)
	a("GET /entry/{id}/launch", s.entryLaunch)
	a("GET /lists", s.listsPage)
	a("POST /lists", s.listsPost)
	a("GET /seasonal", s.seasonalPage)
	a("GET /entry/{id}/sources/{what}", s.entryExtraSources)
	a("GET /scan", s.scanPage)
	a("POST /scan", s.scanAdd)
	a("GET /radar", s.radarPage)
	a("POST /follow", s.followPost)
	a("GET /goals", s.goalsPage)
	a("POST /goals", s.goalsPost)
	a("POST /goals/{id}/delete", s.goalDelete)
	a("POST /smart", s.smartSave)
	a("POST /smart/{id}/delete", s.smartDelete)
	a("GET /lists/{id}", s.listPage)
	a("POST /lists/{id}", s.listUpdate)
	a("POST /lists/{id}/delete", s.listDelete)
	a("POST /lists/manage", s.listsManage)
	a("GET /stats", s.statsPage)
	a("GET /history", s.historyPage)
	a("POST /history/clear", s.historyClear)
	a("GET /wrapped", s.wrappedPage)
	a("GET /entry/{id}/quickedit", s.quickEditPage)
	a("POST /settings/appearance", s.settingsAppearance)
	a("POST /settings/guide", s.settingsGuide)
	a("POST /settings/invtemplate/delete", s.invTemplateDelete)
	a("POST /settings/2fa/start", s.settings2FAStart)
	a("POST /settings/2fa/confirm", s.settings2FAConfirm)
	a("POST /settings/2fa/disable", s.settings2FADisable)
	a("POST /people/favorite", s.favPerson)
	a("GET /entry/{id}/episodes", s.entryEpisodes)
	a("GET /entry/{id}/seasons", s.entrySeasons)
	a("GET /entry/{id}/preview", s.entryPreview)
	a("GET /entry/{id}/peek", s.entryPeek)
	a("GET /entry/{id}/video.json", s.entryVideo)
	a("GET /entry/{id}/trailer.json", s.entryTrailer)
	a("POST /entry/{id}/visibility", s.entryVisibility)
	a("POST /entry/{id}/trailer", s.entryTrailerSet)
	a("GET /library/{type}/random", s.libraryRandom)
	a("GET /library/{type}/share", s.librarySharePage)
	a("GET /library/{type}/art.json", s.libraryArt)
	a("GET /library/{type}/storage", s.libraryStorageJSON)
	a("GET /storage/{type}", s.libraryStoragePage)
	a("POST /library/{type}/clear-stray-ends", s.clearStrayEndDates)
	a("POST /local/scan", s.localScan)
	a("GET /local/scan/{id}", s.localScanResult)
	a("POST /local/link", s.localLink)
	a("POST /local/add", s.localAdd)
	a("POST /local/clear", s.localClear)
	a("GET /local/added", s.scanAddedPage)
	a("POST /local/added", s.scanAddedDo)
	a("POST /local/ignore", s.scanIgnore)
	a("POST /local/allow", s.scanAllow)
	a("POST /local/link-to", s.scanLink)
	a("POST /entry/{id}/links/remove", s.scanUnlink)
	a("POST /settings/apps", s.settingsApps)
	a("GET /duplicates", s.duplicatesPage)
	a("POST /duplicates", s.duplicatesPost)
	a("GET /scanner", s.metadataManager)
	a("GET /metadata", s.metadataManager)
	a("POST /metadata/ignore", s.issueIgnore)
	a("GET /entry/{id}/inventory/form", s.inventoryForm)
	a("GET /entry/{id}/cast", s.entryCast)
	a("GET /entry/{id}/staff", s.entryStaff)
	a("POST /entry/{id}/inventory", s.inventorySave)
	a("POST /inventory/{id}/delete", s.inventoryDelete)
	a("POST /inventory/bulk", s.inventoryBulk)
	a("POST /entry/{id}/upload", s.entryUpload)
	a("POST /entry/{id}/image/clear", s.entryImageClear)
	a("POST /attachment/{id}/delete", s.attachmentDelete)
	a("POST /entry/{id}/move", s.entryMove)
	a("POST /entry/{id}/purge", s.entryPurge)
	a("POST /library/default-tab", s.libraryDefaultTab)
	a("POST /library/clear-metadata", s.libraryClearMeta)
	a("POST /entries/bulk", s.entriesBulk)
	a("POST /entry/{id}/episode", s.episodeRate)
	a("GET /entry/{id}/field", s.fieldValue)
	a("GET /entry/{id}/enrich/results", s.enrichResults)
	a("GET /local", s.localPage)
	a("GET /profile", s.profilePage)
	a("GET /profile/edit", s.profileEditPage)
	a("POST /profile", s.profileSave)
	a("POST /settings/statuses", s.settingsStatuses)
	a("POST /settings/providers", s.settingsProviders)
	a("POST /settings/lookups", s.settingsLookups)
	a("POST /settings/delete-library", s.settingsDeleteLibrary)
	a("POST /settings/playback", s.settingsPlayback)
	a("POST /settings/date-mode", s.settingsDateMode)
	a("POST /settings/taste-gap", s.settingsTasteGap)
	a("POST /settings/trailers", s.settingsTrailers)
	a("GET /notifications.json", s.notificationsJSON)
	a("POST /notifications", s.notificationsPost)
	a("POST /settings/providers/test", s.providerTest)
	a("POST /settings/language", s.settingsLanguage)
	a("GET /import/games", s.gameScanPage)
	a("POST /import/games", s.gameScanSave)
	a("POST /import/games/add", s.gameScanAdd)
	a("GET /oauth/anilist/start", s.anilistStart)
	a("GET /oauth/anilist/callback", s.anilistCallback)
	a("POST /scanner", s.scannerStart)
	a("GET /scanner/{job}", s.scannerReview)
	a("POST /scanner/{job}", s.scannerApply)
	a("GET /data", s.dataPage)
	a("POST /data/autosync", s.dataAutoSync)
	a("POST /data/autoscan", s.autoScanSave)
	a("GET /schedule", s.schedulePage)
	a("POST /schedule/run", s.scheduleRun)
	a("POST /schedule/save", s.scheduleSave)
	a("POST /data/plex/pin", s.plexPinStart)
	a("GET /data/plex/pin/{id}", s.plexPinCheck)
	a("GET /import", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/data#import", http.StatusSeeOther) })
	a("POST /import/file", s.importFile)
	a("POST /import/online", s.importOnline)
	a("GET /export/{kind}", s.exportData)
	a("GET /jobs/{id}", s.jobPage)
	a("GET /jobs/{id}/status", s.jobJSON)
	a("POST /jobs/{id}/cancel", s.jobCancel)
	a("POST /sync", s.syncSave)
	a("POST /sync/{provider}/run", s.syncRun)
	a("GET /sync/{provider}/connect", s.syncConnect)
	a("POST /sync/{provider}/connect/poll", s.syncConnectPoll)
	a("POST /sync/{provider}/delete", s.syncDelete)
	a("GET /settings", s.settingsPage)
	a("POST /settings", s.settingsPost)
	a("POST /settings/home", s.settingsHome)
	a("POST /settings/homebg", s.settingsHomeBg)
	a("POST /settings/player-fullscreen", s.settingsPlayerFullscreen)
	a("POST /settings/previously-on", s.settingsPreviouslyOn)
	a("POST /settings/player-auto-next", s.settingsPlayerAutoNext)
	a("POST /settings/player-auto-skip", s.settingsPlayerAutoSkip)
	a("POST /settings/player-prefs", s.settingsPlayerPrefs)
	a("POST /settings/find-intros", s.findIntrosNow)
	a("GET /settings/intros.json", s.introState)
	a("POST /settings/password", s.settingsPassword)
	a("POST /settings/sessions/end", s.endSession)
	a("POST /settings/vault", s.settingsVault)
	a("POST /settings/tokens", s.tokenCreate)
	a("POST /settings/tokens/{id}/delete", s.tokenDelete)
	a("GET /api-docs", s.apiDocsPage)

	ad("GET /admin", s.adminPage)
	ad("POST /admin/users", s.adminUserCreate)
	ad("POST /admin/users/{id}", s.adminUserUpdate)
	ad("POST /admin/settings", s.adminSettings)
	ad("POST /admin/providers", s.adminProviders)
	ad("POST /admin/db/backup", s.dbBackup)
	ad("GET /admin/db/download", s.dbDownload)
	ad("GET /admin/errlog", s.adminErrLog)
	ad("POST /admin/providers/test", s.adminProviderTest)
	ad("GET /errors", s.errorsPage)
	ad("POST /errors/clear", s.errorsClear)
	ad("GET /admin/db/backups/{name}", s.dbBackupDownload)
	ad("POST /admin/db/backups/{name}/delete", s.dbBackupDelete)
	ad("POST /admin/db/backups/{name}/restore", s.dbBackupRestore)
	ad("POST /admin/db/restore", s.dbRestoreUpload)
	ad("POST /admin/db/encrypt", s.dbEncrypt)
	ad("POST /admin/images", s.adminImages)
	ad("POST /admin/images/compress", s.adminCompressImages)
	ad("POST /admin/cache", s.adminCacheSettings)
	ad("POST /admin/cache/refresh", s.adminCacheRefresh)
	ad("POST /admin/cache/life", s.adminCacheLife)
	ad("POST /admin/images/cache-all", s.adminCacheAll)
	ad("POST /net/online", s.netOnline)
	ad("POST /net/mode", s.netMode)
	ad("POST /admin/db/decrypt", s.dbDecrypt)
	ad("POST /admin/db/passphrase", s.dbPassphrase)
	ad("POST /admin/db/check", s.dbCheck)
	ad("POST /admin/data-check", s.adminDataCheck)
	ad("POST /admin/db/repair", s.dbRepair)
	ad("POST /admin/db/cleanimages", s.dbCleanImages)
	ad("POST /admin/db/clearcache", s.clearCache)
	ad("GET /admin/storage.json", s.storageJSON)
	ad("POST /admin/storage/clear", s.storageClear)
	ad("GET /admin/storage/detail", s.storageDetail)
	ad("POST /admin/storage/clear-item", s.storageClearItem)
	ad("POST /admin/cleanup", s.adminCleanup)
	ad("POST /admin/duplicates", s.adminDuplicates)
	ad("POST /admin/libraries", s.adminLibraries)
	ad("POST /admin/libraries/delete", s.adminLibraryDelete)
	ad("POST /admin/datadir", s.moveDataDir)
	ad("POST /admin/backup2", s.adminBackup2)
	ad("POST /admin/db/migrate", s.dbMigrate)
	ad("POST /admin/restart", s.restartNow)
	ad("POST /admin/factory-reset", s.factoryReset)
	ad("POST /admin/shutdown", s.shutdownNow)
	ad("POST /admin/network", s.adminNetwork)
	ad("POST /admin/https", s.adminHTTPS)
	ad("GET /admin/console", s.adminConsole)
	ad("POST /admin/console", s.adminConsoleSave)
	ad("POST /admin/features", s.adminFeatures)
	ad("POST /admin/update-check", s.updateCheck)
	ad("POST /admin/media", s.adminMedia)
	ad("POST /admin/media-roots", s.adminMediaRoots)
	ad("POST /admin/folders", s.adminFolders)
	ad("POST /admin/streaming", s.adminStreaming)
	ad("POST /admin/discord", s.adminDiscord)
	m.HandleFunc("GET /ping", s.ping)

	// JSON API (bearer token)
	api := func(pattern string, h http.HandlerFunc) { m.Handle(pattern, s.requireAPI(s.limited(pattern, h))) }
	api("GET /api/v1/me", s.apiMe)
	api("GET /api/v1/entries", s.apiEntries)
	api("POST /api/v1/entries", s.apiCreate)
	api("GET /api/v1/entries/{id}", s.apiEntry)
	api("PATCH /api/v1/entries/{id}", s.apiPatch)
	api("DELETE /api/v1/entries/{id}", s.apiDelete)
	api("GET /api/v1/search", s.apiSearch)
	api("GET /api/v1/stats", s.apiStats)
	api("POST /api/v1/scrobble", s.apiScrobble)
	m.HandleFunc("POST /api/v1/webhooks/{kind}", s.webhook)
}

// staticFiles serves the CSS, scripts and icons. A link with ?v= names one
// exact version (asset_version.go), so the browser keeps it and never asks
// again; each file is compressed once, not for every page.
func staticFiles(h http.Handler) http.Handler {
	var mu sync.Mutex
	packed := map[string][]byte{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") == assetVersion() {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		ct := map[string]string{".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml"}[path.Ext(r.URL.Path)]
		if ct == "" || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" {
			h.ServeHTTP(w, r)
			return
		}
		mu.Lock()
		b, ok := packed[r.URL.Path]
		if !ok {
			raw, err := staticFS.ReadFile("static/" + path.Clean("/" + r.URL.Path)[1:])
			if err != nil {
				mu.Unlock()
				h.ServeHTTP(w, r)
				return
			}
			var buf bytes.Buffer
			gz, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			_, _ = gz.Write(raw)
			_ = gz.Close()
			b = buf.Bytes()
			packed[r.URL.Path] = b
		}
		mu.Unlock()
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Vary", "Accept-Encoding")
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		_, _ = w.Write(b)
	})
}

// ---------- auth middleware ----------

const cookieName = "gotracker_session"

func (s *Server) currentUser(r *http.Request) *core.User {
	if u, ok := r.Context().Value(userKey).(*core.User); ok {
		return u
	}
	return nil
}

func (s *Server) sessionToken(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) csrfFor(r *http.Request) string {
	tok := s.sessionToken(r)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("csrf:" + tok))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

func (s *Server) checkCSRF(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" && o != "null" {
		if u, err := url.Parse(o); err != nil || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	got := r.Header.Get("X-CSRF-Token")
	if got == "" {
		got = r.FormValue("csrf")
	}
	return hmac.Equal([]byte(got), []byte(s.csrfFor(r)))
}

func (s *Server) requireUser(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Store.UserCount() == 0 {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		tok := s.sessionToken(r)
		// covers and cached images: a session checked in the last minute is
		// trusted without another database round-trip (a library page asks
		// for 50–100 of them at once)
		imgReq := r.Method == "GET" && (strings.HasPrefix(r.URL.Path, "/img/") || r.URL.Path == "/cache")
		if imgReq && tok != "" && s.sessions.ok(tok) {
			next(w, r)
			return
		}
		u, err := s.Store.SessionUser(tok)
		if tok == "" || err != nil {
			if r.Method == "GET" {
				http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			} else {
				http.Error(w, "not logged in", http.StatusUnauthorized)
			}
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if !s.checkCSRF(r) {
				if bodyTooBig(r) {
					http.Error(w, "that upload is too big", http.StatusRequestEntityTooLarge)
					return
				}
				http.Error(w, "invalid or missing CSRF token — reload the page and try again", http.StatusForbidden)
				return
			}
		}
		if imgReq {
			s.sessions.remember(tok)
		}
		s.sessionUsed(tok, r)
		answerIn(w, u)
		next(w, r.WithContext(userCtx(r.Context(), u)))
	})
}

// sessionCache remembers recently checked session cookies for a minute (only
// used for image requests). Logging out forgets the session at once.
type sessionCache struct {
	mu sync.Mutex
	m  map[string]time.Time
}

func (c *sessionCache) ok(tok string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, found := c.m[tok]
	return found && time.Now().Before(t)
}

func (c *sessionCache) remember(tok string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) > 1000 {
		c.m = map[string]time.Time{}
	}
	c.m[tok] = time.Now().Add(time.Minute)
}

// clear forgets every session (another device was signed out by its ID).
func (c *sessionCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = nil
}

func (c *sessionCache) forget(tok string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, tok)
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := s.currentUser(r); u == nil || !u.IsAdmin {
			http.Error(w, "admins only", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAPI(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" {
			tok = r.Header.Get("X-API-Key")
		}
		u, err := s.Store.APITokenUser(strings.TrimSpace(tok))
		if tok == "" || err != nil {
			// allow session cookie use from the web UI as well (with CSRF for writes)
			if st := s.sessionToken(r); st != "" {
				if su, err := s.Store.SessionUser(st); err == nil && (r.Method == "GET" || s.checkCSRF(r)) {
					next(w, r.WithContext(userCtx(r.Context(), su)))
					return
				}
			}
			writeJSON(w, 401, map[string]string{"error": "missing or invalid API token (Authorization: Bearer gt_...)"})
			return
		}
		if !u.Can(core.FeatApps) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": offText(core.FeatApps)})
			return
		}
		next(w, r.WithContext(userCtx(r.Context(), u)))
	})
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request, u *core.User) error {
	return s.setSessionFor(w, r, u, r.FormValue("remember"))
}

// rememberTTL is how long "Keep me signed in" lasts. "browser" ends the
// sign-in when the browser closes (and after 12 hours at most).
func rememberTTL(v string) (time.Duration, bool) {
	switch v {
	case "browser":
		return 12 * time.Hour, false
	case "1d":
		return 24 * time.Hour, true
	case "7d":
		return 7 * 24 * time.Hour, true
	case "90d":
		return 90 * 24 * time.Hour, true
	case "365d":
		return 365 * 24 * time.Hour, true
	}
	return core.SessionTTL, true // 30 days
}

// setSessionFor signs a user in for as long as the "Keep me signed in" choice.
func (s *Server) setSessionFor(w http.ResponseWriter, r *http.Request, u *core.User, remember string) error {
	ttl, persist := rememberTTL(remember)
	tok, err := s.Store.CreateSessionTTL(u.ID, r.UserAgent(), ttl)
	if err != nil {
		return err
	}
	s.Store.RecordSignIn(u.ID, true, clientIP(r), r.UserAgent())
	s.Store.SessionSeen(tok, clientIP(r))
	c := &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)} // #nosec G124 -- Secure is set whenever the site is served over HTTPS; a local http:// install would never get a Secure cookie back
	if persist {
		c.Expires = time.Now().Add(ttl)
	}
	http.SetCookie(w, c)
	// the login form starts on the same choice next time
	if remember == "" {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: "gt_remember", Value: remember, Path: "/login", MaxAge: 400 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)}) // #nosec G124 -- only a preference (no secret); Secure whenever served over HTTPS
	return nil
}

// ---------- rendering ----------

// Page is the data passed to every template.
type Page struct {
	Rev         string // changes when anything of the user's does (page_rev.go)
	Title       string
	Desc        string // the page's meta description ("" = one made from the title)
	OG          bool   // also give Open Graph tags (pages meant to be shared: lists, profiles)
	ErrNew      int    // problems an admin hasn't seen yet (sidebar)
	User        *core.User
	Path        string // where this page is, for a form that comes back to it
	CSRF        string
	Nav         string
	Type        core.MediaType
	Kind        string // the part of the Anime library that is open: "shows", "movies" or ""
	Flash       string
	Error       string
	RS          core.RatingSystem
	Q           string
	Types       []core.TypeInfo
	Version     string
	AssetV      string // "?v=" for app.css / app.js: changes whenever they do
	Nonce       string // lets this page's inline scripts run (Content-Security-Policy)
	Bare        bool
	Counts      map[core.MediaType]int
	Data        any
	Req         *http.Request
	Update      *UpdateInfo    // set for admins when a newer release exists
	Offline     bool           // offline mode is on
	Side        map[string]int // sidebar counts for the collections
	VaultLocked bool
	Theme       string
	Purge       bool // purging entries is allowed on this server
	Incognito   bool // this browser is in incognito mode
	DiscDrive   bool // this person can use the computer's disc drive
	PrivSearch  bool // the top-bar search is sent as a form (not in the address bar)
}

func (s *Server) page(r *http.Request, title, nav string, data any) *Page {
	p := s.pageNamed(r, title, nav, data)
	p.Title = trValue(pageLang(p), title)
	return p
}

// pageNamed is page for a title that is a name (a film, a person, a list), which
// is never translated.
func (s *Server) pageNamed(r *http.Request, title, nav string, data any) *Page {
	p := &Page{Path: r.URL.RequestURI(), Title: title, Nav: nav, Data: data, Version: Version, AssetV: assetVersion(), Req: r, Nonce: nonceOf(r), CSRF: s.csrfFor(r), Offline: meta.Offline(), Purge: s.purgeAllowed()}
	p.User = s.currentUser(r)
	p.Rev = s.revOf(p.User)
	p.Incognito = incognito(r)
	p.PrivSearch = privateSearch(r, p.User)
	if p.User != nil {
		p.RS = core.GetRatingSystem(p.User.Settings.RatingSystem)
		for _, t := range core.AllTypes() {
			if !p.User.Settings.TypeHidden(t.Key) {
				p.Types = append(p.Types, t)
			}
		}
		p.Counts = s.Store.TypeCounts(p.User.ID)
		p.DiscDrive = s.discUser(p.User) && imports.HasDiscDrive()
		if p.User.IsAdmin {
			p.ErrNew = core.ErrorsSince(time.Unix(p.User.Settings.ErrorsSeen, 0))
		}
		p.Side = s.Store.SideCounts(p.User.ID)
		if p.Side == nil {
			p.Side = map[string]int{}
		}
		p.Side["upcoming"] = s.upcomingCount(p.User)
		if p.User.Settings.AnimeSplit {
			p.Side["anime-shows"], p.Side["anime-movies"] = s.Store.AnimeKindCounts(p.User.ID)
		}
		if n := s.Store.NewFollowHits(p.User.ID); n > 0 {
			p.Side["radar"] = n
		}
		if n := s.dupCount(p.User.ID); n > 0 {
			if p.Side == nil {
				p.Side = map[string]int{}
			}
			p.Side["duplicates"] = n
		}
		if en, unlocked := s.Store.VaultState(p.User.ID); en && !unlocked {
			p.VaultLocked = true
		}
		if p.User.IsAdmin && s.Store.GetSetting("update_check") != "0" {
			updMu.Lock()
			c := updCache
			updMu.Unlock()
			if c.Newer {
				p.Update = &c
			}
		}
	}
	p.Flash = TMessage(pageLang(p), r.URL.Query().Get("ok"))
	p.Error = TMessage(pageLang(p), r.URL.Query().Get("err"))
	if p.Error != "" && (p.User == nil || !p.User.IsAdmin) && looksInternal(p.Error) {
		// file paths, database or network details stay with the admins (error log)
		core.RecordError("shown to a user as a generic message: " + p.Error)
		p.Error = TText(pageLang(p), genericErr)
	}
	return p
}

// fillDesc gives a page without its own meta description one made from its
// title: every page has one (design kit §14).
func (p *Page) fillDesc() {
	if p.Desc != "" {
		return
	}
	if p.Title != "" {
		p.Desc = fmt.Sprint(trFunc(pageLang(p))(uiText("%s in GoTracker, a self-hosted tracker for what you watch, read and play."), p.Title))
	} else {
		p.Desc = TText(pageLang(p), "GoTracker, a self-hosted tracker for what you watch, read and play.")
	}
}

func (s *Server) render(w http.ResponseWriter, name string, p *Page) {
	t := s.tmpl(pageLang(p), name)
	if t == nil {
		http.Error(w, "template "+name+" missing", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// pages always come fresh from the server (going "Back" after saving used
	// to show the browser's old copy, e.g. without a new age rating)
	if p.Incognito {
		w.Header().Set("Cache-Control", "no-store") // incognito: the browser keeps no copy
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	p.fillDesc()
	if err := t.ExecuteTemplate(w, "base", p); err != nil && !goneAway(p.Req, err) {
		log.Printf("page %s failed to render: %v", name, err)
	}
}

// goneAway reports that a page couldn't be sent because whoever asked for it
// closed it first, which is no fault of the page.
func goneAway(r *http.Request, err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "write" || r != nil && r.Context().Err() != nil
}

// slowFirst shows a page whose content takes a while (an online lookup) at
// once, with a progress bar: the browser then asks for the page again with
// X-GT-Fill (which waits for the lookup and fills the cache) and reloads,
// so the full page comes from the cache. ready: the data is at hand already.
func (s *Server) slowFirst(w http.ResponseWriter, r *http.Request, title, nav, icon, what string, ready bool) bool {
	if ready || r.Method != http.MethodGet || r.Header.Get("X-GT-Fill") != "" {
		return false
	}
	s.render(w, "loading", s.page(r, title, nav, map[string]any{"What": what, "Icon": icon}))
	return true
}

func redirect(w http.ResponseWriter, r *http.Request, to string) {
	target := localPath(to)
	if target == "" {
		target = "/"
	}
	http.Redirect(w, r, target, http.StatusSeeOther) // #nosec G710 -- localPath enforces same-site path redirects only
}

// localPath turns any redirect target (a form's "next", the Referer…) into a
// path on this site, so GoTracker can never be used to bounce a visitor to
// another website. Absolute URLs keep only their path and query.
func localPath(to string) string {
	to = strings.TrimSpace(to)
	// Browsers may treat backslashes as slashes; normalize before parsing/checks.
	to = strings.ReplaceAll(to, "\\", "/")
	u, err := url.Parse(to)
	if err != nil {
		return "/"
	}
	// Only the path, query and fragment are kept: the scheme, host and userinfo
	// of an absolute URL (e.g. the Referer) are dropped, so the result is always
	// on this site.
	p := u.EscapedPath()
	// "//evil.com" is treated as another site by browsers.
	// A local path must start with exactly one "/".
	if !isLocalRedirect(p) {
		return "/"
	}
	out := p
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		out += "#" + u.EscapedFragment()
	}
	return out
}

func redirectMsg(w http.ResponseWriter, r *http.Request, to, ok, errMsg string) {
	u, err := url.Parse(localPath(to))
	if err != nil {
		u = &url.URL{Path: "/"}
	}
	q := u.Query()
	if ok != "" {
		q.Set("ok", ok)
	}
	if errMsg != "" {
		q.Set("err", errMsg)
	}
	u.RawQuery = q.Encode()
	redirect(w, r, u.String())
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	// a server-side failure's own words (paths, SQL, addresses) go to the error
	// log, which only admins can read; the reply says something went wrong
	if code >= 500 {
		if m, ok := v.(map[string]string); ok && m["error"] != "" {
			core.RecordError(m["error"])
			v = map[string]string{"error": genericErr}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	v = tAnswer(w, v)
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func pathID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id
}

func formInt(r *http.Request, k string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.FormValue(k)))
	return n
}

func (s *Server) loadTemplates() (err error) {
	s.pages, err = englishPages()
	return err
}

// englishPages parses every page, once: nothing in them belongs to one server,
// and they take some 27 MB (the tests start a server each).
var englishPages = sync.OnceValues(func() (map[string]*template.Template, error) {
	pages := map[string]*template.Template{}
	entries, err := templateFS.ReadDir("templates")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		n := e.Name()
		if n == "base.html" || n == "partials.html" || n == "tvbase.html" {
			continue
		}
		t, err := parsePage("en", strings.TrimSuffix(n, ".html"))
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", n, err)
		}
		pages[strings.TrimSuffix(n, ".html")] = t
	}
	return pages, nil
})

// serveImage serves a cached cover/backdrop.
func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	name := path.Clean("/" + r.PathValue("name"))[1:]
	if name == "" || strings.Contains(name, "..") || strings.HasPrefix(path.Base(name), ".") {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(s.Store.ImagesDir(), filepath.FromSlash(name))
	f, err := os.Open(p) // #nosec G304 G703 -- cleaned above, inside the images folder
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

// isHTTPS reports whether the browser reached GoTracker over HTTPS (directly or
// through a reverse proxy that says so). Cookies are marked Secure then; on plain
// HTTP (the default for a local install) a Secure cookie would never be sent back.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// isLocalRedirect reports whether p is a path on this site: it starts with
// exactly one "/" and the next character is neither "/" nor a backslash
// (browsers read "//host" and "/\host" as another website).
func isLocalRedirect(p string) bool {
	if len(p) == 0 || p[0] != '/' {
		return false
	}
	return len(p) == 1 || (p[1] != '/' && p[1] != '\\')
}

// userCtx attaches the signed-in user, and their own metadata provider choices
// (API keys, providers they switched off), to a request's context.
func userCtx(ctx context.Context, u *core.User) context.Context {
	ctx = context.WithValue(ctx, userKey, u)
	return meta.WithLocale(meta.WithUser(ctx, u.Settings.ProviderKeys, u.Settings.ProviderOff), u.Settings.MetaLanguage, u.Settings.Region)
}

// ErrLogPath is the error log in the data folder (set by main).
var ErrLogPath string

// adminErrLog shows the end of err.log (the last 256 KB) as plain text.
func (s *Server) adminErrLog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	f, err := os.Open(ErrLogPath) // #nosec G304 -- the path is set by GoTracker itself
	if ErrLogPath == "" || err != nil {
		_, _ = io.WriteString(w, "No errors have been logged.\n")
		return
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > 256<<10 {
		_, _ = f.Seek(-256<<10, io.SeekEnd)
	}
	_, _ = io.Copy(w, f)
}

// errorsPage lists recent problems (failed requests, provider errors, crashes).
func (s *Server) errorsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.ErrorsSeen = time.Now().Unix()
	_ = s.Store.SaveUserSettings(u.ID, st)
	u.Settings = st
	s.render(w, "errors", s.page(r, "Errors", "errors", map[string]any{"Errors": core.RecentErrors(), "LogPath": ErrLogPath}))
}

func (s *Server) errorsClear(w http.ResponseWriter, r *http.Request) {
	core.ClearErrors()
	redirectMsg(w, r, "/errors", "Cleared", "")
}

// genericErr is what people see instead of a server-side failure's details.
const genericErr = "Something went wrong on the server. An administrator can see the details in the error log."

// internalErrRe spots error text that tells more about the server than a person
// needs: file paths, database errors, network addresses, Go runtime wording.
var internalErrRe = regexp.MustCompile(`(?i)([a-z]:\\|[a-z]:/|/(home|usr|var|tmp|etc|users|mnt|opt)/|\\\\|sqlite|sql:|database is locked|no such (table|column|file)|constraint failed|syntax error|dial tcp|lookup [a-z0-9.-]+|connection refused|i/o timeout|permission denied|access is denied|the system cannot|nil pointer|runtime error|goroutine|panic|\.go:\d+)`)

func looksInternal(msg string) bool { return internalErrRe.MatchString(msg) }
