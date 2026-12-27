package apis

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// Trakt (client id)

// TraktBase is Trakt's API address (a variable so tests can replace it).
var TraktBase = "https://api.trakt.tv"

// TraktPull reads a public Trakt profile using a Trakt API client id.
func TraktPull(ctx context.Context, username, clientID string, job *core.Job) ([]imports.Item, error) {
	return traktPullAuth(ctx, username, clientID, "", job)
}

// traktPullAuth: the same, signed in when there is a token (private profiles).
func traktPullAuth(ctx context.Context, username, clientID, token string, job *core.Job) ([]imports.Item, error) {
	if clientID == "" {
		return nil, errors.New("add a Trakt API client ID in Data Providers (free at trakt.tv/oauth/applications)")
	}
	if username == "" {
		return nil, errors.New("enter your Trakt username, or press Connect to sign in")
	}
	h := map[string]string{"trakt-api-key": clientID, "trakt-api-version": "2", "Content-Type": "application/json"}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	groups := map[string][]imports.TraktRow{}
	paths := map[string]string{
		"watched-movies": "/watched/movies", "watched-shows": "/watched/shows?extended=full",
		"ratings-movies": "/ratings/movies", "ratings-shows": "/ratings/shows",
		"watchlist-movies": "/watchlist/movies", "watchlist-shows": "/watchlist/shows",
	}
	for k, p := range paths {
		var rows []imports.TraktRow
		if err := meta.GetJSON(ctx, TraktBase+"/users/"+url.PathEscape(username)+p, &rows, h); err != nil {
			return nil, fmt.Errorf("trakt %s: %w", k, err)
		}
		groups[k] = rows
		logf(job, "Trakt %s: %d", k, len(rows))
	}
	return imports.ParseTraktRows(groups), nil
}
