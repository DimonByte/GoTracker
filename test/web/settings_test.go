package web_test

import (
	"gotracker/internal/core"
	. "gotracker/internal/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Each Settings form saves only its own part: saving Preferences no longer
// resets 18+ blurring, scoring or the Digital-copy switch.
func TestSettingsPartsKeepOthers(t *testing.T) {
	c, st, u := newClient(t)
	c.do("POST", "/settings", url.Values{"part": {"content"}, "blur_adult": {"on"}, "private_search": {"on"}})
	c.do("POST", "/settings", url.Values{"part": {"scoring"}, "rating_system": {"10"}, "advanced_scoring": {"on"}})
	c.do("POST", "/settings", url.Values{"part": {"prefs"}, "date_format": {"iso"}, "default_view": {"list"}, "week_start": {"1"}})
	got, _ := st.GetUser(u.ID)
	s := got.Settings
	if !s.BlurAdult || !s.PrivateSearch || !s.AdvancedScoring || s.DateFormat != "iso" || s.DefaultView != "list" {
		t.Fatalf("a part reset another: blur %v private %v advanced %v date %q view %q", s.BlurAdult, s.PrivateSearch, s.AdvancedScoring, s.DateFormat, s.DefaultView)
	}
	// the sidebar's libraries are saved with Appearance
	c.do("POST", "/settings/appearance", url.Values{"types_sent": {"1"}, "types": {"anime", "movie"}})
	if got, _ = st.GetUser(u.ID); !got.Settings.TypeHidden("book") || got.Settings.TypeHidden("anime") {
		t.Fatalf("sidebar types: hidden %v", got.Settings.HiddenTypes)
	}
	body := c.do("GET", "/settings", nil).Body.String()
	for _, want := range []string{`id="scoring"`, `id="privacyprefs"`, `id="invprefs"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("settings page has no %s", want)
		}
	}
	if strings.Contains(body, `id="deletelib"`) {
		t.Fatal("Delete a library is still in Settings (it's in each library's ⋯ menu)")
	}
}

// A library's banner can rotate; 0 keeps one picture.
func TestBannerRotateSetting(t *testing.T) {
	c, st, u := newClient(t)
	c.do("POST", "/settings/appearance", url.Values{"banner_rotate": {"2"}, "banner_rotate_unit": {"min"}})
	if got, _ := st.GetUser(u.ID); got.Settings.BannerRotate != 120 {
		t.Fatalf("2 minutes saved as %d s", got.Settings.BannerRotate)
	}
	c.do("POST", "/settings/appearance", url.Values{"banner_rotate": {"0"}})
	if got, _ := st.GetUser(u.ID); got.Settings.BannerRotate != 0 {
		t.Fatalf("0 saved as %d", got.Settings.BannerRotate)
	}
}

// New themes are saved and used.
func TestDarkClassicTheme(t *testing.T) {
	c, _, _ := newClient(t)
	c.do("POST", "/settings/appearance", url.Values{"theme": {"classic-dark"}})
	if body := c.do("GET", "/", nil).Body.String(); !strings.Contains(body, `data-theme="classic-dark"`) {
		t.Fatal("classic-dark theme not applied")
	}
	if body := c.do("GET", "/settings", nil).Body.String(); !strings.Contains(body, `value="y2k-dark"`) || !strings.Contains(body, `value="terminal"`) {
		t.Fatal("new themes missing from Settings")
	}
}

func TestRememberAndArgs(t *testing.T) {
	if d, persist := RememberTTL("browser"); persist || d > 24*time.Hour {
		t.Fatal("'ask every time' must be a browser-session cookie")
	}
	if d, persist := RememberTTL("7d"); !persist || d != 7*24*time.Hour {
		t.Fatal("a week")
	}
	if d, _ := RememberTTL("junk"); d != core.SessionTTL {
		t.Fatal("unknown choices fall back to 30 days")
	}
	got := SplitArgs(`--fullscreen --sub-file "C:\My Subs\a.srt"`)
	if len(got) != 3 || got[2] != `C:\My Subs\a.srt` {
		t.Fatalf("SplitArgs: %q", got)
	}
}

// New accounts start with the built-in defaults (week starts on Monday).
func TestDefaultSettingsFile(t *testing.T) {
	_, _, u := newClient(t)
	if u.Settings.WeekStart != 1 {
		t.Fatalf("week starts on %d, want Monday (1)", u.Settings.WeekStart)
	}
}

// Private search: a POSTed search works and incognito pages aren't stored.
func TestPrivateSearchAndIncognito(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Secret Show"}
	_ = st.SaveMedia(m)
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned})
	w := c.do("POST", "/search", url.Values{"type": {"local"}, "q": {"Secret"}})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Secret Show") {
		t.Fatalf("private library search: %d", w.Code)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
	req.AddCookie(&http.Cookie{Name: "gt_incognito", Value: "1"})
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), `method="post"`) {
		t.Fatalf("incognito page: cache %q", rec.Header().Get("Cache-Control"))
	}
}

// Library and status names, and messages, follow the interface language.
func TestTranslatedLabels(t *testing.T) {
	c, st, u := newClient(t)
	LoadLocales("")
	if got := TText("de", "Movies"); got != "Filme" {
		t.Fatalf("de Movies = %q", got)
	}
	if got := TText("de", "My own name"); got != "My own name" {
		t.Fatalf("untranslated text changed: %q", got)
	}
	u.Settings.Language = "fr"
	_ = st.SaveUserSettings(u.ID, u.Settings)
	if body := c.do("GET", "/?ok=Saved", nil).Body.String(); !strings.Contains(body, "Films") || !strings.Contains(body, "Enregistré") {
		t.Fatal("sidebar / message not in French")
	}
}
