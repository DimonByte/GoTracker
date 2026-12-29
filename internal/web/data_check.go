package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// The data check looks for damage in GoTracker's own data: the database,
// covers and backgrounds, the cache of other pictures, and text that was
// garbled on the way in. What can be fixed on its own is fixed (a picture is
// downloaded again from where it came from, garbled text is decoded again);
// the rest is listed for the person. Media files in the library folders are
// never read or touched here. It runs every week (Admin → Database) and with
// "Check my data now".

type dataCheckResult struct {
	Fixed    []string // what was repaired
	NeedsYou []string // what couldn't be fixed on its own
	Checked  string   // what was looked at, for the log
}

func (r *dataCheckResult) fixed(f string, a ...any) { r.Fixed = append(r.Fixed, fmt.Sprintf(f, a...)) }
func (r *dataCheckResult) needs(f string, a ...any) {
	r.NeedsYou = append(r.NeedsYou, fmt.Sprintf(f, a...))
}

// summary: one line for a notification or the Admin page.
func (r *dataCheckResult) summary() string {
	switch {
	case len(r.Fixed) == 0 && len(r.NeedsYou) == 0:
		return "No problems found."
	case len(r.NeedsYou) == 0:
		return fmt.Sprintf("%d problem(s) found and fixed.", len(r.Fixed))
	case len(r.Fixed) == 0:
		return fmt.Sprintf("%d problem(s) need you.", len(r.NeedsYou))
	}
	return fmt.Sprintf("%d problem(s) fixed, %d need you.", len(r.Fixed), len(r.NeedsYou))
}

// checkImageFile says what's wrong with a picture file, or "" when it's whole.
// It reads the header and checks that the file ends the way its format ends,
// which finds empty, cut-off and overwritten files without decoding every pixel.
func checkImageFile(p string) string {
	f, err := os.Open(p) // #nosec G304 G703 -- a file inside the data folder, from the database or a walk of it
	if err != nil {
		if os.IsNotExist(err) {
			return "the file is missing"
		}
		return "the file can't be opened"
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "the file can't be read"
	}
	if st.Size() < 100 {
		return "the file is empty or cut off"
	}
	head := make([]byte, 32)
	if _, err := io.ReadFull(f, head); err != nil {
		return "the file can't be read"
	}
	tailN := int64(2048)
	if st.Size() < tailN {
		tailN = st.Size()
	}
	tail := make([]byte, tailN)
	if _, err := f.ReadAt(tail, st.Size()-tailN); err != nil && err != io.EOF {
		return "the file can't be read"
	}
	switch {
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}): // JPEG ends with FF D9 (some add a little after it)
		if !bytes.Contains(tail, []byte{0xFF, 0xD9}) {
			return "the picture is cut off"
		}
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		if !bytes.Contains(tail, []byte("IEND")) {
			return "the picture is cut off"
		}
	case bytes.HasPrefix(head, []byte("GIF8")):
		if tail[len(tail)-1] != 0x3B {
			return "the picture is cut off"
		}
	case bytes.HasPrefix(head, []byte("RIFF")) && string(head[8:12]) == "WEBP":
		size := int64(head[4]) | int64(head[5])<<8 | int64(head[6])<<16 | int64(head[7])<<24
		if size+8 > st.Size() {
			return "the picture is cut off"
		}
		return ""
	case string(head[4:8]) == "ftyp": // AVIF: no decoder here, the header is all we check
		return ""
	default:
		return "the file isn't a picture (overwritten or damaged)"
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "the file can't be read"
	}
	if _, _, err := image.DecodeConfig(f); err != nil {
		return "the picture's header is damaged"
	}
	return ""
}

// cp1252 holds the characters Windows-1252 puts at 0x80–0x9F, so text that
// was UTF-8 read as Windows-1252 ("CafÃ©", "donâ€™t") can be turned back.
var cp1252 = map[rune]byte{'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89,
	'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97,
	'˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F}

var mojibakeRe = regexp.MustCompile(`Ã[\x{80}-\x{BF}©¨¡¢£¤¥¦§ª«¬®¯°±²³´µ¶·¸¹º»¼½¾¿]|â€[™œ\x{9D}˜“”–—¦¢]|Â[ ·°©®«»¿¡]`)

// fixMojibake decodes text that was UTF-8 read as Windows-1252 back to what it
// said. It changes nothing unless every character fits and the result is valid
// UTF-8 with no garbling left.
func fixMojibake(s string) (string, bool) {
	if !mojibakeRe.MatchString(s) {
		return s, false
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x100:
			b = append(b, latin1[r])
		case cp1252[r] != 0:
			b = append(b, cp1252[r])
		default:
			return s, false // a character Windows-1252 doesn't have: not this kind of garbling
		}
	}
	if !utf8.Valid(b) || mojibakeRe.Match(b) {
		return s, false
	}
	return string(b), true
}

// dataCheck runs every check; with fix set it repairs what it can.
func (s *Server) dataCheck(ctx context.Context, j *core.Job, fix bool) *dataCheckResult {
	res := &dataCheckResult{}
	logf := func(f string, a ...any) {
		if j != nil {
			j.Logf(f, a...)
		}
	}
	online := !meta.Offline()

	// 1. the database file itself (SQLite's own check plus GoTracker's)
	logf("Checking the database…")
	if c := s.Store.Check(); !c.OK {
		for _, m := range c.Messages {
			if strings.HasPrefix(m, "integrity") || strings.Contains(m, "foreign key") {
				res.needs("Database: %s. Open Admin → Database and press Update & repair, or restore a backup.", m)
			} else if !strings.Contains(m, "harmless") && !strings.Contains(m, "expired") && !strings.HasPrefix(m, "No problems") {
				res.needs("Database: %s (Update & repair in Admin → Database fixes it).", m)
			}
		}
	}

	// 2. titles: pictures, stored lists, text
	type row struct {
		id                                      int64
		title, desc, cover, coverL, back, backL string
		manual                                  bool
		js                                      map[string]string
	}
	cols := dataCheckCols
	rows, err := s.Store.DB.QueryContext(ctx, dataCheckQuery)
	if err != nil {
		res.needs("Database: the titles couldn't be read (%v). Open Admin → Database and press Update & repair.", err)
		return res
	}
	var list []row
	for rows.Next() {
		var r row
		vals := make([]string, len(cols))
		dest := []any{&r.id, &r.title, &r.desc, &r.cover, &r.coverL, &r.back, &r.backL, &r.manual}
		for i := range vals {
			dest = append(dest, &vals[i])
		}
		if err := rows.Scan(dest...); err != nil {
			continue
		}
		r.js = map[string]string{}
		for i, c := range cols {
			r.js[c] = vals[i]
		}
		list = append(list, r)
	}
	_ = rows.Close()
	logf("Checking %d titles (pictures, stored details, text)…", len(list))
	imgDir := s.Store.ImagesDir()
	pics := 0
	for i, r := range list {
		if ctx.Err() != nil {
			return res
		}
		if j != nil {
			j.SetProgress(i, len(list))
		}
		name := r.title
		if strings.TrimSpace(name) == "" {
			name = fmt.Sprintf("title #%d", r.id)
			res.needs("A title in your library has no name (media #%d): refresh it or give it a name.", r.id)
		}
		var m *core.Media // loaded when something needs saving
		load := func() *core.Media {
			if m == nil {
				m, _ = s.Store.GetMedia(r.id)
			}
			return m
		}
		// stored lists (genres, cast…) that can no longer be read
		var bad []string
		for _, c := range cols {
			if v := strings.TrimSpace(r.js[c]); v != "" && v != "null" && !json.Valid([]byte(v)) {
				bad = append(bad, strings.TrimSuffix(c, "_json"))
			}
		}
		if len(bad) > 0 {
			what := strings.Join(bad, ", ")
			if fix && online && load() != nil && len(m.IDs) > 0 {
				c, cancel := context.WithTimeout(ctx, 60*time.Second)
				err := s.refreshMedia(c, m)
				cancel()
				if err == nil {
					res.fixed("%s: damaged details (%s) fetched again from %s", name, what, m.IDs[0].Provider)
				} else {
					res.needs("%s: damaged details (%s); fetching them again failed (%v). Refresh the title later, or restore a backup.", name, what, err)
				}
			} else {
				res.needs("%s: damaged details (%s). Refresh the title from its page (online), or restore a backup.", name, what)
			}
		}
		// covers and backgrounds kept in the images folder
		for _, pic := range []struct{ kind, local, url string }{{"cover", r.coverL, r.cover}, {"background", r.backL, r.back}} {
			if pic.local == "" {
				continue
			}
			pics++
			p, err := core.SafeJoin(imgDir, pic.local)
			if err != nil {
				continue
			}
			why := checkImageFile(p)
			if why == "" {
				continue
			}
			remote := strings.HasPrefix(pic.url, "http://") || strings.HasPrefix(pic.url, "https://")
			if !fix {
				res.needs("%s: the %s is damaged (%s).", name, pic.kind, why)
				continue
			}
			if !remote {
				res.needs("%s: your own %s picture is damaged (%s). Choose it again on the title's page.", name, pic.kind, why)
				continue
			}
			if online && !meta.PictureOn(ctx, pic.url) {
				res.needs("%s: the %s is damaged (%s). The site it came from is off, so it wasn't downloaded again: choose another picture, or turn the site on in Data Providers.", name, pic.kind, why)
				continue
			}
			if load() == nil {
				continue
			}
			if why != "the file is missing" {
				_ = os.Remove(p) // a new copy goes in its place
			}
			if pic.kind == "cover" {
				m.CoverLocal = ""
			} else {
				m.BackdropLocal = ""
			}
			got := false
			if online {
				meta.CacheImages(ctx, m, imgDir)
				got = (pic.kind == "cover" && m.CoverLocal != "") || (pic.kind == "background" && m.BackdropLocal != "")
			}
			if s.Store.SaveMedia(m) != nil {
				continue
			}
			switch {
			case got:
				res.fixed("%s: the %s was damaged (%s) and was downloaded again", name, pic.kind, why)
			case online:
				res.needs("%s: the %s was damaged (%s); downloading it again failed, so the online copy is shown for now.", name, pic.kind, why)
			default:
				res.needs("%s: the %s was damaged (%s). GoTracker is offline: the next check downloads it again once you're online.", name, pic.kind, why)
			}
		}
		// text garbled on the way in ("CafÃ©") is decoded again
		badT, badD := mojibakeRe.MatchString(r.title), mojibakeRe.MatchString(r.desc)
		if badT || badD {
			t, okT := fixMojibake(r.title)
			d, okD := fixMojibake(r.desc)
			if fix && (okT || okD) && load() != nil {
				what := []string{}
				if okT {
					m.Title = t
					what = append(what, "title")
				}
				if okD {
					m.Description = d
					what = append(what, "description")
				}
				if s.Store.SaveMedia(m) == nil {
					res.fixed("%s: garbled characters in the %s were put right", m.Title, strings.Join(what, " and "))
				}
			} else if !fix && (okT || okD) {
				res.needs("%s: garbled characters in the text (the check can put them right).", name)
			}
			if (badT && !okT) || (badD && !okD) {
				res.needs("%s: garbled characters in the text that couldn't be put right on their own. Edit or refresh the title.", name)
			}
		}
	}
	if j != nil {
		j.SetProgress(len(list), len(list))
	}

	// 3. the cache of other pictures (cast, episodes…): a damaged copy is
	// removed and downloaded again the next time it's shown
	logf("Checking the picture cache…")
	cached, removed := 0, 0
	if root, err := os.OpenRoot(s.cacheDir()); err == nil {
		_ = filepath.WalkDir(s.cacheDir(), func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || d.IsDir() || !strings.HasPrefix(d.Name(), "x-") {
				return nil
			}
			cached++
			if checkImageFile(p) == "" || !fix {
				return nil
			}
			if rel, err := filepath.Rel(s.cacheDir(), p); err == nil && root.Remove(rel) == nil {
				removed++
			}
			return nil
		})
		_ = root.Close()
	}
	if removed > 0 {
		res.fixed("%d damaged cached picture(s) (cast, episodes…) were removed; they're downloaded again when shown", removed)
	}
	res.Checked = fmt.Sprintf("the database, %d titles, %d covers and backgrounds, %d cached pictures", len(list), pics, cached)
	return res
}

// runDataCheck starts the check as a job and tells the admins how it went.
func (s *Server) runDataCheck(userID int64, why string) *core.Job {
	return s.Jobs.Start(userID, "Check my data", func(ctx context.Context, j *core.Job) error {
		_ = s.Store.SetSetting("last_data_check", time.Now().UTC().Format(time.RFC3339))
		res := s.dataCheck(ctx, j, true)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		for _, f := range res.Fixed {
			j.Logf("Fixed: %s", f)
		}
		for _, n := range res.NeedsYou {
			j.Logf("Needs you: %s", n)
		}
		j.Logf("Checked %s. %s", res.Checked, res.summary())
		_ = s.Store.SetSetting("last_data_check_result", res.summary())
		if len(res.Fixed)+len(res.NeedsYou) == 0 {
			return nil
		}
		body := res.summary()
		if len(res.NeedsYou) > 0 {
			body += " " + res.NeedsYou[0]
			if len(res.NeedsYou) > 1 {
				body += fmt.Sprintf(" (and %d more)", len(res.NeedsYou)-1)
			}
		} else if len(res.Fixed) > 0 {
			body += " " + res.Fixed[0]
		}
		kind := "job"
		if len(res.NeedsYou) > 0 {
			kind = "error"
		}
		if !strings.HasSuffix(body, ".") {
			body += "."
		}
		n := core.Notification{Kind: kind, Title: "Data check (" + why + "): " + res.summary(), Body: body + " The full list is in the job's log.", Link: "/jobs/" + j.ID}
		users, _ := s.Store.ListUsers()
		for _, u := range users {
			if u.IsAdmin {
				s.notify(u.ID, n, "")
			}
		}
		return nil
	})
}

// dataCheckPass: the weekly check, from the scheduler (Admin → Database can turn it off).
func (s *Server) dataCheckPass() {
	if s.Store.GetSetting("data_check_weekly") == "0" {
		return
	}
	last, _ := time.Parse(time.RFC3339, s.Store.GetSetting("last_data_check"))
	if time.Since(last) < 7*24*time.Hour {
		return
	}
	if last.IsZero() { // first start with this version: wait a week rather than check on the spot
		_ = s.Store.SetSetting("last_data_check", time.Now().UTC().Format(time.RFC3339))
		return
	}
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		if u.IsAdmin {
			s.runDataCheck(u.ID, "weekly")
			return
		}
	}
}

// adminDataCheck: POST /admin/data-check — run it now and watch the job.
func (s *Server) adminDataCheck(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if r.FormValue("save") == "1" {
		v := "0"
		if r.FormValue("weekly") == "on" {
			v = "1"
		}
		_ = s.Store.SetSetting("data_check_weekly", v)
		redirectMsg(w, r, "/admin#database", "Saved", "")
		return
	}
	job := s.runDataCheck(u.ID, "run by hand")
	redirect(w, r, "/jobs/"+job.ID)
}

// latin1 maps the runes U+0000–U+00FF to their single byte (a table, so no
// narrowing conversion is needed).
var latin1 = func() (t [0x100]byte) {
	for i := range t {
		t[i] = uint8(i) // #nosec G115 -- i < 0x100
	}
	return t
}()

// the JSON columns the data check reads, in the order dataCheckQuery selects them
var dataCheckCols = []string{"alt_titles", "ratings", "genres", "tags", "studios", "creators", "cast_json", "staff", "platforms", "sources", "extra", "seasons"}

const dataCheckQuery = `SELECT id,title,description,cover_url,cover_local,backdrop_url,backdrop_local,manual,` +
	`alt_titles,ratings,genres,tags,studios,creators,cast_json,staff,platforms,sources,extra,seasons FROM media WHERE id IN (SELECT media_id FROM entries)`
