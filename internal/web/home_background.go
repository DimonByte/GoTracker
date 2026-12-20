package web

import (
	"math/rand/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// The home page's own background (Settings → Home page): a picture you upload,
// a random background picture from one of your libraries, or a random
// screenshot of yours, drawn behind the page with your blur, opacity, size,
// tint and fade.

type homeBg struct {
	URL     string
	Blur    int    // px
	Opacity string // 0–1
	Size    string // cover, contain, fill, tile
	Tint    string // #rrggbb, "" = none
	TintAmt string // 0–1
	Fade    string // bottom, top, both, left, none
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// homeBgSizes and homeBgFades are the choices the settings offer.
var (
	homeBgSizes = []string{"cover", "contain", "fill", "tile"}
	homeBgFades = []string{"bottom", "top", "both", "left", "none"}
)

func oneOf(v string, opts []string, def string) string {
	for _, o := range opts {
		if v == o {
			return v
		}
	}
	return def
}

// homeBackground picks the picture for this visit (nil = no background).
func (s *Server) homeBackground(u *core.User) *homeBg {
	st := u.Settings
	var url string
	switch st.HomeBg {
	case "image":
		if st.HomeBgImage != "" {
			url = "/img/" + st.HomeBgImage
		}
	case "library":
		es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: st.HomeBgLib, NoAdult: !st.ShowAdult || st.BlurAdult,
			NoHidden: true, Sort: "updated", Desc: true, Limit: 400})
		var with []*core.Entry
		for _, e := range es {
			if e.Media.Backdrop() != "" {
				with = append(with, e)
			}
		}
		if len(with) > 0 {
			url = cacheImageURL(with[rand.IntN(len(with))].Media.Backdrop()) // #nosec G404 -- picking a picture, not security
		}
	case "shots":
		shots, _ := s.Store.ListShots(core.ShotFilter{UserID: u.ID, Screenshots: true, Limit: 400})
		if len(shots) > 0 {
			url = "/shots/" + strconv.FormatInt(shots[rand.IntN(len(shots))].ID, 10) + "/image" // #nosec G404
		}
	}
	if url == "" {
		return nil
	}
	op := st.HomeBgOpacity
	if op <= 0 || op > 100 {
		op = 35
	}
	tint := ""
	if hexColour.MatchString(st.HomeBgTint) && st.HomeBgTintAmt > 0 {
		tint = st.HomeBgTint
	}
	return &homeBg{URL: url, Blur: clampInt(st.HomeBgBlur, 0, 40), Opacity: frac(op), Size: oneOf(st.HomeBgSize, homeBgSizes, "cover"),
		Tint: tint, TintAmt: frac(clampInt(st.HomeBgTintAmt, 0, 100)), Fade: oneOf(st.HomeBgFade, homeBgFades, "bottom")}
}

func frac(pct int) string { return strconv.FormatFloat(float64(pct)/100, 'f', 2, 64) }

func clampInt(v, lo, hi int) int { return max(lo, min(hi, v)) }

// settingsHomeBg saves the home background (POST /settings/homebg).
func (s *Server) settingsHomeBg(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	_ = r.ParseMultipartForm(30 << 20)
	st.HomeBg = oneOf(r.FormValue("home_bg"), []string{"image", "library", "shots"}, "")
	st.HomeBgLib = ""
	if t := core.MediaType(r.FormValue("home_bg_lib")); t != "" && t.Info().Name != "" {
		st.HomeBgLib = t
	}
	st.HomeBgBlur = clampInt(formInt(r, "home_bg_blur"), 0, 40)
	st.HomeBgOpacity = clampInt(formInt(r, "home_bg_opacity"), 1, 100)
	st.HomeBgSize = oneOf(r.FormValue("home_bg_size"), homeBgSizes, "cover")
	st.HomeBgFade = oneOf(r.FormValue("home_bg_fade"), homeBgFades, "bottom")
	st.HomeBgTint = ""
	if c := strings.TrimSpace(r.FormValue("home_bg_tint")); hexColour.MatchString(c) {
		st.HomeBgTint = c
	}
	st.HomeBgTintAmt = clampInt(formInt(r, "home_bg_tint_amt"), 0, 100)
	if f, hdr, err := r.FormFile("home_bg_file"); err == nil {
		defer f.Close()
		rel, err := saveUpload(s.Store.ImagesDir(), u.ID, f, hdr.Filename)
		if err != nil {
			redirectMsg(w, r, "/settings#homebg", "", err.Error())
			return
		}
		st.HomeBgImage, st.HomeBg = rel, "image"
	}
	if r.FormValue("remove_image") == "1" {
		st.HomeBgImage = ""
		if st.HomeBg == "image" {
			st.HomeBg = ""
		}
	}
	if st.HomeBg == "image" && st.HomeBgImage == "" {
		redirectMsg(w, r, "/settings#homebg", "", "Pick a picture to upload first")
		return
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#homebg", "Home background saved", "")
}
