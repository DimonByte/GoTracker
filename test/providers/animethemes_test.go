package providers_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gotracker/internal/meta"
	"gotracker/internal/providers/animethemes"
)

func TestAnimeThemes(t *testing.T) {
	body := `{"data":{"findAnimeByExternalSite":[{"slug":"violet_evergarden","animethemes":[{"type":"OP","sequence":1,"song":{"title":{"romaji":"Sincerely"},"performances":[{"artist":{"name":{"main":"TRUE"}}}]},"animethemeentries":[{"episodes":"3-4","videos":{"nodes":[{"link":"https://v.animethemes.moe/x.webm","resolution":1080}]}}]}]}]}}`
	asked := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked = string(b)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	was := animethemes.Endpoint
	animethemes.Endpoint = srv.URL
	defer func() { animethemes.Endpoint = was }()
	ctx := meta.AllowLocal(context.Background())
	list, page, err := animethemes.ForAnime(ctx, "myanimelist", "33352")
	if err != nil || len(list) != 1 || !strings.Contains(page, "violet_evergarden") || !strings.Contains(asked, "33352") {
		t.Fatalf("%+v %q %v (asked %s)", list, page, err, asked)
	}
	// an answer with an error isn't "no songs"
	body = `{"errors":[{"message":"down for maintenance"}]}`
	if _, _, err := animethemes.ForAnime(ctx, "myanimelist", "33352"); err == nil {
		t.Error("an error answer counted as no songs")
	}
}
