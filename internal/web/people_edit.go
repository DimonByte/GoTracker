package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"gotracker/internal/core"
)

// Changes to a person's or character's page, kept in the settings table
// ("person:<kind>|<name>"): a picture of your choice (a link, or uploaded),
// their name in the original script and a description. They're shared by
// everyone on this GoTracker, like a title's metadata. Hiding someone from
// Characters & People is just for you ("people_hidden:<user id>").

type personEdit struct {
	Image     string `json:"image,omitempty"` // a picture link
	ImageFile string `json:"file,omitempty"`  // or an uploaded picture (in the images folder)
	Native    string `json:"native,omitempty"`
	About     string `json:"about,omitempty"`
}

func personEditKey(kind, name string) string {
	return "person:" + kind + "|" + strings.ToLower(strings.TrimSpace(name))
}

func (s *Server) personEdits() map[string]personEdit {
	out := map[string]personEdit{}
	rows, err := s.Store.DB.Query(`SELECT key, value FROM settings WHERE key LIKE 'person:%'`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		var pe personEdit
		if json.Unmarshal([]byte(v), &pe) == nil {
			out[strings.TrimPrefix(k, "person:")] = pe
		}
	}
	return out
}

// picture is the picture to show: the uploaded one, the chosen link, or none.
func (pe personEdit) picture() string {
	if pe.ImageFile != "" {
		return "/img/" + pe.ImageFile
	}
	return pe.Image
}

func (s *Server) peopleHidden(u *core.User) map[string]bool {
	var keys []string
	_ = json.Unmarshal([]byte(s.Store.GetSetting("people_hidden:"+itoa(u.ID))), &keys)
	out := map[string]bool{}
	for _, k := range keys {
		out[k] = true
	}
	return out
}

func personBack(kind, name string) string {
	return "/people/view?kind=" + url.QueryEscape(kind) + "&name=" + url.QueryEscape(name)
}

// personEditSave: POST /people/edit — kind, name, native, about, image (a
// link), file (an upload), action=clear_image.
func (s *Server) personEditSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	kind := r.FormValue("kind")
	if kind != "character" {
		kind = "person"
	}
	name := strings.TrimSpace(r.FormValue("name"))
	back := personBack(kind, name)
	if name == "" {
		redirectMsg(w, r, "/people", "", "Who?")
		return
	}
	key := personEditKey(kind, name)
	var pe personEdit
	_ = json.Unmarshal([]byte(s.Store.GetSetting(key)), &pe)
	switch r.FormValue("action") {
	case "clear_image":
		pe.Image, pe.ImageFile = "", ""
	case "image":
		if f, hdr, err := r.FormFile("file"); err == nil {
			defer f.Close()
			rel, err := saveUpload(s.Store.ImagesDir(), u.ID, f, hdr.Filename)
			if err != nil {
				redirectMsg(w, r, back, "", err.Error())
				return
			}
			pe.ImageFile, pe.Image = rel, ""
		} else if link := strings.TrimSpace(r.FormValue("image")); link != "" {
			if !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, "http://") {
				redirectMsg(w, r, back, "", "The picture link must start with https://")
				return
			}
			pe.Image, pe.ImageFile = link, ""
		} else {
			redirectMsg(w, r, back, "", "Choose a picture or paste a link")
			return
		}
	default:
		pe.Native = strings.TrimSpace(r.FormValue("native"))
		pe.About = strings.TrimSpace(r.FormValue("about"))
		if len(pe.About) > 8000 {
			pe.About = pe.About[:8000]
		}
	}
	b, _ := json.Marshal(pe)
	if string(b) == "{}" {
		_, _ = s.Store.DB.Exec(`DELETE FROM settings WHERE key=?`, key)
	} else if err := s.Store.SetSetting(key, string(b)); err != nil {
		redirectMsg(w, r, back, "", "Couldn't save: "+err.Error())
		return
	}
	peopleMu.Lock()
	peopleCache = map[int64]*peopleIndex{}
	peopleMu.Unlock()
	redirectMsg(w, r, back, "Saved", "")
}

// personHide: POST /people/hide — kind, name, action = hide / show. Hidden
// people and characters leave your Characters & People list (only yours).
func (s *Server) personHide(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	kind := r.FormValue("kind")
	if kind != "character" {
		kind = "person"
	}
	name := strings.TrimSpace(r.FormValue("name"))
	k := kind + "|" + strings.ToLower(name)
	hidden := s.peopleHidden(u)
	msg := ""
	if r.FormValue("action") == "show" {
		delete(hidden, k)
		msg = name + " is back in Characters & People"
	} else {
		hidden[k] = true
		msg = name + " is hidden from Characters & People (only for you)"
	}
	keys := make([]string, 0, len(hidden))
	for k := range hidden {
		keys = append(keys, k)
	}
	b, _ := json.Marshal(keys)
	_ = s.Store.SetSetting("people_hidden:"+itoa(u.ID), string(b))
	if r.FormValue("action") == "show" {
		redirectMsg(w, r, personBack(kind, name), msg, "")
		return
	}
	redirectMsg(w, r, "/people", msg, "")
}
