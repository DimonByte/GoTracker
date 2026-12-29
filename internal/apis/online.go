// Package apis talks to online services to pull (and push) a user's lists: sync.
package apis

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/imports"
)

// Online fetches a user's list from a service. token is optional per provider.
func Online(ctx context.Context, provider, username, token string, setting func(string) string, job *core.Job) ([]imports.Item, error) {
	switch provider {
	case "anilist":
		return AniListPull(ctx, username, token, job)
	case "malonline", "mal":
		return MALPull(ctx, username, setting("mal_client_id"), job)
	case "vndb":
		return VNDBPull(ctx, username, token, job)
	case "steam":
		return SteamPull(ctx, username, firstNonEmpty(token, setting("steam_api_key")), job)
	case "psn":
		return PSNPull(ctx, firstNonEmpty(token, username), job)
	case "xbox":
		return XboxPull(ctx, firstNonEmpty(token, username), job)
	case "kitsu":
		return KitsuPull(ctx, username, job)
	case "shikimori":
		return ShikimoriPull(ctx, username, job)
	case "openlibrary":
		return OpenLibraryPull(ctx, username, job)
	case "traktonline", "trakt":
		if username == "" && token != "" {
			username = "me" // signed in: your own profile, private or not
		}
		return traktPullAuth(ctx, username, setting("trakt_client_id"), token, job)
	case "simkl":
		return SimklPull(ctx, setting("simkl_client_id"), token, job)
	case "mdblist":
		return MDBListPull(ctx, firstNonEmpty(token, username), job)
	case "plexwatchlist":
		return PlexWatchlistPull(ctx, firstNonEmpty(token, username), setting, job)
	case "webhook":
		return nil, errors.New("a webhook only receives your changes; there is nothing to pull")
	case "plex2", "jellyfin2":
		return Online(ctx, strings.TrimSuffix(provider, "2"), username, token, setting, job)
	case "plex":
		return PlexPull(ctx, username, token, job)
	case "jellyfin", "emby":
		return JellyfinPull(ctx, username, token, job)
	case "kodi":
		return KodiPull(ctx, username, token, job)
	case "audiobookshelf":
		return AudiobookshelfPull(ctx, username, token, job)
	case "komga":
		return KomgaPull(ctx, username, token, job)
	case "kavita":
		return KavitaPull(ctx, username, token, job)
	case "lastfm":
		return LastFMPull(ctx, username, firstNonEmpty(token, setting("lastfm_api_key")), job)
	case "listenbrainz":
		return ListenBrainzPull(ctx, username, token, job)
	}
	return nil, fmt.Errorf("unknown online source %q", provider)
}

func logf(job *core.Job, f string, a ...any) {
	if job != nil {
		job.Logf(f, a...)
	}
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
