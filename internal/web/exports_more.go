package web

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// More downloads: JSON, Markdown, a printable page, an IMDb list, the
// inventory and a calendar file. exportMore returns false for other kinds.

func (s *Server) exportMore(w http.ResponseWriter, r *http.Request, u *core.User, kind, stamp string) bool {
	t := core.MediaType(r.URL.Query().Get("type"))
	if !t.Valid() {
		t = ""
	}
	suffix := ""
	if t != "" {
		suffix = "-" + string(t)
	}
	entries := func() []*core.Entry {
		es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Limit: 1000000, Sort: "title"})
		return es
	}
	attach := func(ct, ext string) {
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-%s%s-%s.%s"`, u.Username, suffix, stamp, ext))
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	score := func(e *core.Entry) string {
		if e.Score == nil {
			return ""
		}
		return rs.Format(*e.Score)
	}
	switch kind {
	case "json":
		attach("application/json; charset=utf-8", "json")
		type row struct {
			Title    string            `json:"title"`
			Type     core.MediaType    `json:"type"`
			Year     int               `json:"year,omitempty"`
			Status   core.Status       `json:"status"`
			Score    *float64          `json:"score_100,omitempty"`
			Progress int               `json:"progress,omitempty"`
			Total    int               `json:"total,omitempty"`
			Repeats  int               `json:"repeats,omitempty"`
			Start    string            `json:"start_date,omitempty"`
			End      string            `json:"end_date,omitempty"`
			Favorite bool              `json:"favorite,omitempty"`
			Owned    bool              `json:"owned,omitempty"`
			Tags     []string          `json:"tags,omitempty"`
			Notes    string            `json:"notes,omitempty"`
			Genres   []string          `json:"genres,omitempty"`
			IDs      []core.ExternalID `json:"ids,omitempty"`
			Cover    string            `json:"cover,omitempty"`
		}
		var out []row
		for _, e := range entries() {
			m := e.Media
			out = append(out, row{m.Title, m.Type, m.Year, e.Status, e.Score, e.Progress, m.TotalUnits, e.Repeats, e.StartDate, e.EndDate, e.Favorite, e.Owned,
				plainTags(e.Tags), plainText(e.Notes), m.Genres, m.IDs, m.CoverURL})
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"exported": time.Now().Format(time.RFC3339), "app": "GoTracker " + Version, "entries": out})
	case "markdown":
		attach("text/markdown; charset=utf-8", "md")
		groups := groupByType(entries())
		fmt.Fprintf(w, "# %s's library\n\n_Exported from GoTracker on %s_\n", u.Username, stamp)
		for _, g := range groups {
			fmt.Fprintf(w, "\n## %s (%d)\n", g.name, len(g.entries))
			byStatus := map[core.Status][]*core.Entry{}
			for _, e := range g.entries {
				byStatus[e.Status] = append(byStatus[e.Status], e)
			}
			for _, st := range core.Statuses {
				list := byStatus[st]
				if len(list) == 0 {
					continue
				}
				fmt.Fprintf(w, "\n### %s\n\n", u.Settings.StatusLabelFor(st, g.typ, ""))
				for _, e := range list {
					line := "- " + mdEscape(u.Settings.DisplayTitle(e.Media))
					if e.Media.Year > 0 {
						line += fmt.Sprintf(" (%d)", e.Media.Year)
					}
					if sc := score(e); sc != "" {
						line += " — " + sc
					}
					if e.Favorite {
						line += " ♥"
					}
					fmt.Fprintln(w, line)
				}
			}
		}
	case "print":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		groups := groupByType(entries())
		type pr struct {
			User, Date, Nonce string
			Groups            []typeGroup
			Score             func(*core.Entry) string
			Title             func(*core.Entry) string
			Status            func(*core.Entry) string
		}
		_ = printTmpl.Execute(w, pr{u.Username, stamp, nonceOf(r), groups, score,
			func(e *core.Entry) string { return u.Settings.DisplayTitle(e.Media) },
			func(e *core.Entry) string { return u.Settings.StatusLabelFor(e.Status, e.Media.Type, e.CustomStatus) }})
	case "imdb":
		attach("text/csv; charset=utf-8", "csv")
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"Const", "Your Rating", "Date Rated", "Title", "Year", "Title Type"})
		for _, e := range entries() {
			id := e.Media.ExtID("imdb")
			if !strings.HasPrefix(id, "tt") {
				continue
			}
			rating := ""
			if e.Score != nil && *e.Score > 0 {
				rating = strconv.Itoa(max(1, int(*e.Score/10+0.5)))
			}
			kind := "Movie"
			if e.Media.Type != core.Movie {
				kind = "TV Series"
			}
			_ = cw.Write([]string{id, rating, e.EndDate, e.Media.Title, yearText(e.Media.Year), kind})
		}
		cw.Flush()
	case "inventory":
		attach("text/csv; charset=utf-8", "csv")
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"Title", "Type", "Format", "Edition", "Location", "Price", "Currency", "Purchased", "Store", "Condition", "Quantity", "Notes", "Number", "Lent to", "Lent on", "Due back"})
		for _, it := range s.Store.AllInventory(u.ID) {
			if t != "" && it.Type != t {
				continue
			}
			price := ""
			if it.Price != nil {
				price = strconv.FormatFloat(*it.Price, 'f', 2, 64)
			}
			_ = cw.Write([]string{it.Title, string(it.Type), it.Format, it.Edition, it.Location, price, it.Currency, it.PurchasedAt, it.Store, it.Condition, strconv.Itoa(it.Quantity), it.Notes, strconv.FormatInt(it.ID, 10), it.LentTo, it.LentAt, it.DueAt})
		}
		cw.Flush()
	case "subscriptions":
		attach("text/csv; charset=utf-8", "csv")
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"Name", "Plan", "Price", "Currency", "Every", "Unit", "Renews", "Cancelled", "Remind days", "For", "Link", "Notes"})
		for _, x := range s.Store.Subscriptions(u.ID) {
			price, kinds := "", make([]string, len(x.For))
			if x.Price != nil {
				price = strconv.FormatFloat(*x.Price, 'f', 2, 64)
			}
			for i, k := range x.For {
				kinds[i] = string(k)
			}
			_ = cw.Write([]string{x.Name, x.Plan, price, x.Currency, strconv.Itoa(x.Every), x.Unit, x.Renews, strconv.FormatBool(x.Ends), strconv.Itoa(x.Remind), strings.Join(kinds, " "), x.URL, x.Notes})
		}
		cw.Flush()
	case "ics":
		attach("text/calendar; charset=utf-8", "ics")
		now := time.Now()
		evs := s.Store.CalendarEvents(u.ID, now.AddDate(0, 0, -7).Format("2006-01-02"), now.AddDate(0, 6, 0).Format("2006-01-02"))
		writeICS(w, evs, now)
	default:
		return false
	}
	return true
}

type typeGroup struct {
	typ     core.MediaType
	name    string
	entries []*core.Entry
}

func (g typeGroup) Name() string           { return g.name }
func (g typeGroup) Entries() []*core.Entry { return g.entries }

func groupByType(es []*core.Entry) []typeGroup {
	idx := map[core.MediaType]int{}
	var out []typeGroup
	for _, e := range es {
		i, ok := idx[e.Media.Type]
		if !ok {
			i = len(out)
			idx[e.Media.Type] = i
			out = append(out, typeGroup{typ: e.Media.Type, name: e.Media.Type.Info().Name})
		}
		out[i].entries = append(out[i].entries, e)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].name < out[b].name })
	return out
}

func plainTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		if !core.IsEncrypted(t) {
			out = append(out, t)
		}
	}
	return out
}

func plainText(s string) string {
	if core.IsEncrypted(s) {
		return ""
	}
	return s
}

func yearText(y int) string {
	if y <= 0 {
		return ""
	}
	return strconv.Itoa(y)
}

func mdEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "#", `\#`).Replace(s)
}

func icsText(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`).Replace(s)
}

func writeICS(w io.Writer, evs []core.CalendarEvent, now time.Time) {
	fmt.Fprint(w, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//GoTracker//Calendar//EN\r\nCALSCALE:GREGORIAN\r\nX-WR-CALNAME:GoTracker\r\n")
	stamp := now.UTC().Format("20060102T150405Z")
	for i, ev := range evs {
		d, err := time.Parse("2006-01-02", ev.Day)
		if err != nil {
			continue
		}
		sum := ev.Title
		if ev.Label != "" {
			sum += " — " + ev.Label
		}
		fmt.Fprintf(w, "BEGIN:VEVENT\r\nUID:gotracker-%d-%s-%d@gotracker\r\nDTSTAMP:%s\r\n", ev.EntryID, ev.Day, i, stamp)
		if t, err := time.Parse(time.RFC3339, ev.Time); err == nil {
			fmt.Fprintf(w, "DTSTART:%s\r\nDURATION:PT30M\r\n", t.UTC().Format("20060102T150405Z"))
		} else {
			fmt.Fprintf(w, "DTSTART;VALUE=DATE:%s\r\nDTEND;VALUE=DATE:%s\r\n", d.Format("20060102"), d.AddDate(0, 0, 1).Format("20060102"))
		}
		fmt.Fprintf(w, "SUMMARY:%s\r\nCATEGORIES:%s\r\nEND:VEVENT\r\n", icsText(sum), icsText(ev.Type.Info().Name))
	}
	fmt.Fprint(w, "END:VCALENDAR\r\n")
}

var printTmpl = template.Must(template.New("print").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>{{.User}}'s library</title>
<style>body{font:13px/1.45 system-ui,sans-serif;margin:24px;color:#111}h1{font-size:20px}h2{font-size:16px;margin-top:22px;border-bottom:1px solid #ccc}
table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:3px 6px;border-bottom:1px solid #eee}th{font-size:11px;text-transform:uppercase;color:#555}
@media print{button{display:none}h2{break-after:avoid}tr{break-inside:avoid}}</style></head><body>
<button id="print">Print or save as PDF</button><script nonce="{{.Nonce}}">document.getElementById("print").onclick=function(){print()}</script>
<h1>{{.User}}'s library <small style="color:#666;font-weight:400">· {{.Date}}</small></h1>
{{range .Groups}}<h2>{{.Name}} ({{len .Entries}})</h2><table><thead><tr><th>Title</th><th>Year</th><th>Status</th><th>Score</th></tr></thead><tbody>
{{range .Entries}}<tr><td>{{call $.Title .}}</td><td>{{if .Media.Year}}{{.Media.Year}}{{end}}</td><td>{{call $.Status .}}</td><td>{{call $.Score .}}</td></tr>{{end}}</tbody></table>{{end}}
</body></html>`))
