package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gotracker/internal/core"
)

// AniListGQL posts a GraphQL query (token optional).
func AniListGQL(ctx context.Context, query string, vars map[string]any, token string, out any) error {
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	data, err := Do(ctx, "POST", "https://graphql.anilist.co", MustJSON(map[string]any{"query": query, "variables": vars}), h)
	if err != nil && data == nil {
		return err
	}
	if jerr := json.Unmarshal(data, &resp); jerr != nil {
		if err != nil {
			return err
		}
		return jerr
	}
	if len(resp.Errors) > 0 {
		return fmt.Errorf("AniList: %s", resp.Errors[0].Message)
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(resp.Data, out)
}

func MustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// FirstPos returns the first positive number, or 0.
func FirstPos(v ...int) int {
	for _, x := range v {
		if x > 0 {
			return x
		}
	}
	return 0
}

// JikanKind is "manga" for manga and "anime" for everything else.
func JikanKind(t core.MediaType) string {
	if t == core.Manga {
		return "manga"
	}
	return "anime"
}

// flipName turns "Oda, Eiichiro" into "Eiichiro Oda".
func flipName(s string) string {
	if i := strings.Index(s, ", "); i > 0 && strings.Count(s, ",") == 1 {
		return s[i+2:] + " " + s[:i]
	}
	return s
}

func malStatus(s string) string {
	switch s {
	case "Currently Airing", "Publishing":
		return "Releasing"
	case "Finished Airing", "Finished":
		return "Finished"
	case "Not yet aired", "Not yet published":
		return "Not yet released"
	}
	return s
}
