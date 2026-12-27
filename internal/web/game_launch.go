package web

import (
	"net/http"
	"net/url"
	"strings"

	"gotracker/internal/core"
)

// How a game starts: through the launcher it came from, or by its own
// program in its folder.

// launcherLink is the address that makes a store's launcher start the game.
func launcherLink(store, id string) string {
	if id == "" {
		return ""
	}
	id = url.PathEscape(id)
	switch store {
	case "playnite":
		return "playnite://playnite/start/" + id
	case "steam":
		return "steam://rungameid/" + id
	case "epic":
		return "com.epicgames.launcher://apps/" + strings.ReplaceAll(id, ":", "%3A") + "?action=launch&silent=true"
	case "gog": // opens the game's page in Galaxy: it has no "start" link
		return "goggalaxy://openGameView/" + id
	case "ubisoft":
		return "uplay://launch/" + id + "/0"
	case "amazon":
		return "amazon-games://play/" + id
	case "itch":
		return "itch://caves/" + id + "/launch"
	}
	return ""
}

// gameLaunchURL starts a game through its launcher ("" when none is known).
// The copy you own decides: many games carry a Steam id from their details
// page although the copy is from Epic or GOG.
func gameLaunchURL(e *core.Entry) string {
	m := e.Media
	if m.Type != core.Game && m.Type != core.VN && m.Type != core.Mod {
		return ""
	}
	if l := launcherLink("playnite", m.ExtID("playnite")); l != "" {
		return l
	}
	if g := core.GameStoreByKey(core.StoreOf(e)); g != nil {
		return launcherLink(g.Key, m.ExtID(g.ID))
	}
	for _, g := range core.GameStores {
		if l := launcherLink(g.Key, m.ExtID(g.ID)); l != "" {
			return l
		}
	}
	return ""
}

// gamePlay is what "Play now" does: go to the launcher's link, or (true)
// start the program in the game's folder. GOG Galaxy can only show the
// game's page, so a GOG game with its folder linked starts its program.
func (s *Server) gamePlay(u *core.User, e *core.Entry) (link string, run bool) {
	link = gameLaunchURL(e)
	local := e.LocalPath != "" && s.pathAllowed(u, e.LocalPath)
	if local && (link == "" || strings.HasPrefix(link, "goggalaxy://")) {
		return "", true
	}
	return link, false
}

// entryLaunch: GET /entry/{id}/launch — what the Play button on a card does:
// {url} for a launcher, {run: true} for the game's own program (started with
// POST /entry/{id}/open).
func (s *Server) entryLaunch(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	link, run := s.gamePlay(u, e)
	switch {
	case run:
		writeJSON(w, 200, map[string]any{"run": true})
	case link != "":
		writeJSON(w, 200, map[string]any{"url": link})
	default:
		writeJSON(w, 404, map[string]string{"error": "GoTracker doesn't know how to start this game yet. Link its folder on the entry's page."})
	}
}
