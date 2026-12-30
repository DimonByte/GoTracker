package web

// Data Providers → Other lookups: everything GoTracker asks a site for besides
// searching and a title's own details. Each has a switch for the person and,
// for admins, one for the whole server. A lookup never asks a site that is
// off; a few rows are a site of their own (AnimeThemes, ARM, Shikimori).

import (
	"net/http"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

type lookup struct {
	Key, Name  string
	Does, When string
	Sites      []string // the sites it asks, by provider key
	Site       bool     // Key is that site itself
}

// lookups, in the order the page lists them. Adding a request that GoTracker
// makes by itself means adding it here (and to docs/data-map.md).
// i18n: text
var lookups = []lookup{
	{Key: "ratings", Name: "Ratings from other sites", Does: "Scores and age ratings side by side, recommendations and theme song names",
		When: "When a title is added, refreshed or scanned", Sites: []string{"anilist", "mal", "kitsu", "anidb", "tvmaze", "tmdb", "omdb", "wikidata", "openlibrary", "googlebooks"}},
	{Key: "shikimori", Name: "Shikimori ratings", Does: "Its scores and age ratings, with the ratings above", When: "With ratings from other sites", Site: true},
	{Key: "arm", Name: "ID matching (ARM)", Does: "Matches an anime's MyAnimeList id to its AniDB, TMDB, Kitsu and IMDb ids, so those can add their ratings", When: "With ratings from other sites", Site: true},
	{Key: "animethemes", Name: "Theme songs (AnimeThemes)", Does: "Opening and ending songs, with links to their videos", When: "When you open an anime", Site: true},
	{Key: "voices", Name: "Voice actors by language", Does: "The cast in every language it was dubbed in", When: "The first time you open an anime or manga", Sites: []string{"anilist"}},
	{Key: "people", Name: "Full cast and staff", Does: "Everyone in a title, not only the first few", When: "The first time you open a title", Sites: []string{"anilist", "tmdb", "tvmaze", "vndb"}},
	{Key: "episode_pictures", Name: "Extra episode pictures", Does: "Fills in pictures, titles and descriptions the episode list is missing", When: "When an anime's episode list is fetched", Sites: []string{"anilist", "tvmaze"}},
	{Key: "watch", Name: "Where to watch", Does: "Which services stream, rent or sell it in your country", When: "When you open a movie or show", Sites: []string{"tmdb"}},
	{Key: "collection", Name: "Movie series", Does: "The other movies in the same series", When: "When you open a movie", Sites: []string{"tmdb"}},
	{Key: "logos", Name: "Studio logos", Does: "A studio's logo beside its name", When: "The first time you see a studio", Sites: []string{"jikan", "tmdb", "igdb"}},
	{Key: "faces", Name: "Pictures of people", Does: "A picture of a character, voice actor, actor or crew member who has none", When: "When they are shown under Characters & people", Sites: []string{"anilist", "tmdb"}},
	{Key: "tmdb_fresh", Name: "Keeping TMDB details up to date", Does: "Fetches a title's details again (TMDB allows keeping them for six months)", When: "When a title's details from TMDB are five months old", Sites: []string{"tmdb"}},
	{Key: "radar", Name: "Release radar", Does: "New titles from the studios and people you follow", When: "Every 12 hours, for what you follow", Sites: []string{"anilist", "openlibrary"}},
}

type lookupSite struct {
	Name string
	On   bool
}

// lookupRow is one lookup with the choices made for it.
type lookupRow struct {
	lookup
	Asks       []lookupSite
	On         bool         // this person's choice
	AdminOff   bool         // off for the whole server
	Terms      *dataService // a site's terms, agreed to before it is turned on
	Agreed     bool         // by this person
	AgreedHere bool         // for the server
}

func (l lookup) offKey() string {
	if l.Site {
		return l.Key
	}
	return meta.LookupOffKey(l.Key)
}

func (s *Server) lookupServerOn(l lookup) bool {
	if l.Site {
		return s.Reg.SiteOn(l.Key)
	}
	return s.Reg.LookupOn(l.Key)
}

func (s *Server) setLookupServer(l lookup, on bool) {
	switch {
	case l.Key == "ratings":
		_ = s.Store.SetSetting("enrich_ratings", boolSetting(on))
	case l.Site:
		_ = s.Store.SetSetting("provider_disabled_"+l.Key, boolSetting(!on))
	default:
		_ = s.Store.SetSetting("provider_disabled_"+meta.LookupOffKey(l.Key), boolSetting(!on))
	}
}

func (s *Server) lookupRows(r *http.Request, u *core.User) []lookupRow {
	var out []lookupRow
	for _, l := range lookups {
		x := lookupRow{lookup: l, On: !u.Settings.ProviderOff[l.offKey()], AdminOff: !s.lookupServerOn(l)}
		for _, k := range l.Sites {
			if p := s.Reg.Get(k); p != nil {
				x.Asks = append(x.Asks, lookupSite{p.Name(), s.Reg.Enabled(r.Context(), p)})
			}
		}
		if l.Site {
			if x.Terms = s.termsFor(l.Key); x.Terms != nil {
				x.Agreed = s.Store.GetSetting(termsAgreedKey(u.ID, l.Key)) != ""
				x.AgreedHere = s.Store.GetSetting(termsAgreedKey(0, l.Key)) != ""
			}
		}
		out = append(out, x)
	}
	return out
}

// settingsLookups: POST /settings/lookups — on_<key> for this person and, from
// an admin, enabled_<key> for the server.
func (s *Server) settingsLookups(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	st := u.Settings
	off := map[string]bool{}
	for k, v := range st.ProviderOff {
		off[k] = v
	}
	var refused []string
	for _, l := range lookups {
		agreed := r.FormValue("agree_"+l.Key) == "1"
		wasOff := !s.lookupServerOn(l)
		if u.IsAdmin && r.Form.Has("server") {
			on := r.FormValue("enabled_"+l.Key) == "on"
			if on && wasOff && l.Site && !s.mayTurnOn(0, l.Key, agreed) {
				on = false
				refused = append(refused, l.Name)
			}
			if on == wasOff { // changed: an untouched box writes nothing
				s.setLookupServer(l, on)
			}
		} else if wasOff {
			continue // the box can't be used: keep the choice for when it's back
		}
		switch k := l.offKey(); {
		case r.FormValue("on_"+l.Key) != "on":
			off[k] = true
		case off[k] && l.Site && !s.mayTurnOn(u.ID, l.Key, agreed):
			refused = append(refused, l.Name)
		default:
			delete(off, k)
		}
	}
	st.ProviderOff = off
	_ = s.Store.SaveUserSettings(u.ID, st)
	s.loadSitesOff()
	if len(refused) > 0 {
		redirectMsg(w, r, "/data#lookups", "Lookups saved", "Left off until the terms are agreed to: "+strings.Join(refused, ", "))
		return
	}
	redirectMsg(w, r, "/data#lookups", "Lookups saved", "")
}
