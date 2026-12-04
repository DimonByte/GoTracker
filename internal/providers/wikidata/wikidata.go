// Package wikidata is the Wikidata data provider: films and TV series from
// the free knowledge base behind Wikipedia, with the IMDb, TMDB, TVDB and
// Rotten Tomatoes ids it links to, plus the opening of the Wikipedia article
// as the description. No key needed: Wikidata's data is CC0, and the
// Wikimedia APIs only ask for an honest User-Agent (meta.UserAgent) and a
// gentle pace (meta's per-host limits).
//
// It's the keyless stand-in for IMDb, which doesn't allow access without
// its paid API.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Movies, TV.
package wikidata

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

const api = "https://www.wikidata.org/w/api.php"

// Wikidata provider.
type Wikidata struct{}

func (Wikidata) Key() string             { return "wikidata" }
func (Wikidata) Name() string            { return "Wikidata" }
func (Wikidata) Types() []core.MediaType { return []core.MediaType{core.Movie, core.TV} }
func (Wikidata) KeySetting() string      { return "" }
func (Wikidata) KeyRequired() bool       { return false }

// "instance of" values that make an item a film or a TV series.
var (
	filmKinds = map[string]bool{
		"Q11424": true, "Q24869": true, "Q202866": true, "Q93204": true, "Q24862": true, "Q506240": true,
		"Q20650540": true, "Q229390": true, "Q1054574": true, "Q130232": true, "Q17517379": true,
	}
	tvKinds = map[string]bool{
		"Q5398426": true, "Q63952888": true, "Q526877": true, "Q1259759": true, "Q117467246": true,
		"Q581714": true, "Q21191270": true, "Q15416": true, "Q7725310": true, "Q3464665": true, "Q98807719": true,
	}
)

func kindsFor(t core.MediaType) map[string]bool {
	if t == core.TV {
		return tvKinds
	}
	return filmKinds
}

// ---------- the parts of a Wikidata entity GoTracker reads ----------

type snak struct {
	Snaktype  string          `json:"snaktype"`
	Datavalue json.RawMessage `json:"datavalue"`
}

type claim struct {
	Mainsnak snak   `json:"mainsnak"`
	Rank     string `json:"rank"`
}

type entity struct {
	ID           string                              `json:"id"`
	Labels       map[string]struct{ Value string }   `json:"labels"`
	Descriptions map[string]struct{ Value string }   `json:"descriptions"`
	Aliases      map[string][]struct{ Value string } `json:"aliases"`
	Claims       map[string][]claim                  `json:"claims"`
	Sitelinks    map[string]struct{ Title string }   `json:"sitelinks"`
}

type entities struct {
	Entities map[string]entity `json:"entities"`
}

func pick[T any](ctx context.Context, m map[string]T) (T, bool) {
	l := meta.Lang(ctx)
	for _, k := range []string{l, strings.SplitN(l, "-", 2)[0], "en", "mul"} {
		if v, ok := m[k]; ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func (e entity) label(ctx context.Context) string {
	if v, ok := pick(ctx, e.Labels); ok {
		return v.Value
	}
	for _, v := range e.Labels {
		return v.Value
	}
	return ""
}

func (e entity) desc(ctx context.Context) string {
	v, _ := pick(ctx, e.Descriptions)
	return v.Value
}

// values: the usable claims of one property, preferred ones first and
// deprecated ones left out.
func (e entity) values(prop string) []json.RawMessage {
	var pref, normal []json.RawMessage
	for _, c := range e.Claims[prop] {
		if c.Mainsnak.Snaktype != "value" || c.Rank == "deprecated" {
			continue
		}
		var dv struct {
			Value json.RawMessage `json:"value"`
		}
		if json.Unmarshal(c.Mainsnak.Datavalue, &dv) != nil {
			continue
		}
		if c.Rank == "preferred" {
			pref = append(pref, dv.Value)
		} else {
			normal = append(normal, dv.Value)
		}
	}
	return append(pref, normal...)
}

func (e entity) str(prop string) string {
	for _, v := range e.values(prop) {
		var s string
		if json.Unmarshal(v, &s) == nil && s != "" {
			return s
		}
	}
	return ""
}

func (e entity) items(prop string) []string {
	var out []string
	for _, v := range e.values(prop) {
		var it struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(v, &it) == nil && it.ID != "" {
			out = append(out, it.ID)
		}
	}
	return out
}

// date: the earliest "YYYY-MM-DD" (or shorter, by precision) of a time property.
func (e entity) date(prop string) string {
	best := ""
	for _, v := range e.values(prop) {
		var tm struct {
			Time      string `json:"time"`
			Precision int    `json:"precision"`
		}
		if json.Unmarshal(v, &tm) != nil || len(tm.Time) < 11 || tm.Time[0] != '+' {
			continue
		}
		d := tm.Time[1:11] // +2010-07-16T00:00:00Z
		switch {
		case tm.Precision <= 9:
			d = d[:4]
		case tm.Precision == 10:
			d = d[:7]
		}
		d = strings.TrimSuffix(strings.TrimSuffix(d, "-00"), "-00")
		if best == "" || d < best {
			best = d
		}
	}
	return best
}

func (e entity) amount(prop string) float64 {
	for _, v := range e.values(prop) {
		var q struct {
			Amount string `json:"amount"`
			Unit   string `json:"unit"`
		}
		if json.Unmarshal(v, &q) == nil {
			n, err := strconv.ParseFloat(strings.TrimPrefix(q.Amount, "+"), 64)
			if err != nil {
				continue
			}
			if strings.HasSuffix(q.Unit, "/Q11574") { // seconds
				n /= 60
			} else if strings.HasSuffix(q.Unit, "/Q25235") { // hours
				n *= 60
			}
			return n
		}
	}
	return 0
}

func (e entity) isKind(kinds map[string]bool) bool {
	for _, k := range e.items("P31") {
		if kinds[k] {
			return true
		}
	}
	return false
}

// posterFile: the film poster, else the title's logo. The item's general
// "image" (P18) is left out: for films it's usually a premiere photo.
func (e entity) posterFile() string {
	return meta.FirstNonEmpty(e.str("P3383"), e.str("P154"))
}

// commonsPicture is a Commons file at a standard thumbnail width, with the
// credit its license asks for (author and license, linking the file's page).
// Pictures whose license Commons doesn't state aren't used.
type commonsPicture struct{ URL, Credit, Page string }

func commonsImage(ctx context.Context, file string) (commonsPicture, bool) {
	if file == "" {
		return commonsPicture{}, false
	}
	var r struct {
		Query struct {
			Pages map[string]struct {
				ImageInfo []struct {
					ThumbURL       string `json:"thumburl"`
					DescriptionURL string `json:"descriptionurl"`
					ExtMetadata    map[string]struct {
						Value string `json:"value"`
					} `json:"extmetadata"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	u := "https://commons.wikimedia.org/w/api.php?action=query&format=json&prop=imageinfo&iiprop=url|extmetadata&iiurlwidth=500" +
		"&iiextmetadatafilter=Artist|LicenseShortName|Credit&titles=" + url.QueryEscape("File:"+file)
	if meta.GetJSON(ctx, u, &r, nil) != nil {
		return commonsPicture{}, false
	}
	for _, pg := range r.Query.Pages {
		for _, ii := range pg.ImageInfo {
			lic := meta.CleanText(ii.ExtMetadata["LicenseShortName"].Value)
			if ii.ThumbURL == "" || lic == "" {
				continue
			}
			who := meta.CleanText(meta.FirstNonEmpty(ii.ExtMetadata["Artist"].Value, ii.ExtMetadata["Credit"].Value))
			if len(who) > 80 {
				who = who[:80] + "…"
			}
			credit := "Wikimedia Commons · " + lic
			if who != "" {
				credit = who + " · " + lic + " · Wikimedia Commons"
			}
			return commonsPicture{strings.SplitN(ii.ThumbURL, "?", 2)[0], credit, ii.DescriptionURL}, true
		}
	}
	return commonsPicture{}, false
}

var reQID = regexp.MustCompile(`^Q[0-9]{1,12}$`)

// get fetches up to 50 entities at once.
func get(ctx context.Context, ids []string, props string) (map[string]entity, error) {
	out := map[string]entity{}
	for len(ids) > 0 {
		n := min(len(ids), 50)
		var res entities
		u := api + "?action=wbgetentities&format=json&props=" + props + "&ids=" + url.QueryEscape(strings.Join(ids[:n], "|"))
		if strings.Contains(props, "labels") {
			u += "&languages=" + url.QueryEscape(langs(ctx))
		}
		if err := meta.GetJSON(ctx, u, &res, nil); err != nil {
			return out, err
		}
		for k, v := range res.Entities {
			out[k] = v
		}
		ids = ids[n:]
	}
	return out, nil
}

func langs(ctx context.Context) string {
	l := meta.Lang(ctx)
	set := []string{l}
	if b := strings.SplitN(l, "-", 2)[0]; b != l {
		set = append(set, b)
	}
	if l != "en" {
		set = append(set, "en")
	}
	return strings.Join(append(set, "mul"), "|")
}

func (Wikidata) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	var ids []string
	if reQID.MatchString(strings.ToUpper(q)) { // a pasted Q-id
		ids = []string{strings.ToUpper(q)}
	} else {
		var sr struct {
			Search []struct {
				ID string `json:"id"`
			} `json:"search"`
		}
		u := api + "?action=wbsearchentities&format=json&type=item&limit=30&search=" + meta.Q(q) + "&language=" + meta.Q(strings.SplitN(meta.Lang(ctx), "-", 2)[0]) + "&uselang=" + meta.Q(meta.Lang(ctx))
		if err := meta.GetJSON(ctx, u, &sr, nil); err != nil {
			return nil, err
		}
		for _, s := range sr.Search {
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ents, err := get(ctx, ids, "labels|descriptions|claims")
	if err != nil && len(ents) == 0 {
		return nil, err
	}
	kinds := kindsFor(t)
	var res []meta.Result
	for _, id := range ids {
		e, ok := ents[id]
		if !ok || !e.isKind(kinds) {
			continue
		}
		year := core.YearOf(meta.FirstNonEmpty(e.date("P577"), e.date("P580")))
		// no cover in the results: a Commons picture is shown only with its
		// credit, which the title page has room for
		res = append(res, meta.Result{ID: e.ID, Title: e.label(ctx), Year: year, Description: e.desc(ctx),
			URL: "https://www.wikidata.org/wiki/" + e.ID})
	}
	return res, nil
}

// wikiSummary is the opening of the item's Wikipedia article.
func wikiSummary(ctx context.Context, e entity) (text, link string) {
	l := strings.SplitN(meta.Lang(ctx), "-", 2)[0]
	for _, lang := range []string{l, "en"} {
		sl, ok := e.Sitelinks[lang+"wiki"]
		if !ok || sl.Title == "" {
			continue
		}
		var s struct {
			Extract     string `json:"extract"`
			ContentURLs struct {
				Desktop struct {
					Page string `json:"page"`
				} `json:"desktop"`
			} `json:"content_urls"`
		}
		page := url.PathEscape(strings.ReplaceAll(sl.Title, " ", "_"))
		if meta.GetJSON(ctx, "https://"+lang+".wikipedia.org/api/rest_v1/page/summary/"+page, &s, nil) == nil && s.Extract != "" {
			return s.Extract, meta.FirstNonEmpty(s.ContentURLs.Desktop.Page, "https://"+lang+".wikipedia.org/wiki/"+page)
		}
	}
	return "", ""
}

func (Wikidata) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	id = strings.ToUpper(strings.TrimSpace(id))
	if !reQID.MatchString(id) {
		return nil, errors.New("not a Wikidata id: " + id)
	}
	ents, err := get(ctx, []string{id}, "labels|descriptions|aliases|claims|sitelinks")
	if err != nil {
		return nil, err
	}
	e, ok := ents[id]
	if !ok {
		return nil, errors.New("not found on Wikidata")
	}
	if t != core.TV && t != core.Movie {
		t = core.Movie
		if e.isKind(tvKinds) {
			t = core.TV
		}
	}
	page := "https://www.wikidata.org/wiki/" + id
	md := &core.Media{Type: t, Title: e.label(ctx), Extra: map[string]string{}}
	if a, ok := pick(ctx, e.Aliases); ok {
		for i, x := range a {
			if i >= 5 {
				break
			}
			md.AltTitles = append(md.AltTitles, x.Value)
		}
	}
	if orig := e.str("P1476"); orig != "" && orig != md.Title {
		md.AltTitles = append([]string{orig}, md.AltTitles...)
	}
	// "monolingualtext" titles are objects, not strings
	for _, v := range e.values("P1476") {
		var mt struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(v, &mt) == nil && mt.Text != "" && mt.Text != md.Title {
			md.AltTitles = append([]string{mt.Text}, md.AltTitles...)
			break
		}
	}
	md.ReleaseDate = core.NormDate(meta.FirstNonEmpty(e.date("P577"), e.date("P580")))
	md.EndDate = core.NormDate(e.date("P582"))
	if pic, ok := commonsImage(ctx, e.posterFile()); ok {
		md.CoverURL = pic.URL
		md.SetSource("cover", pic.Credit, pic.Page)
		md.Extra["cover_credit"] = pic.Credit
	}
	if rt := int(e.amount("P2047") + 0.5); rt > 0 {
		md.Runtime = rt
	}
	if t == core.TV {
		md.TotalUnits = int(e.amount("P1113"))
		md.TotalSeasons = int(e.amount("P2437"))
	}
	if site := e.str("P856"); strings.HasPrefix(site, "http") {
		md.Extra["homepage"] = site
	}

	// everything referred to by id needs its name: one more request
	genres, countries, langsIDs := e.items("P136"), e.items("P495"), e.items("P364")
	directors, writers, composers, creators := e.items("P57"), e.items("P58"), e.items("P86"), e.items("P170")
	producers, cast, companies, networks := e.items("P162"), e.items("P161"), e.items("P272"), e.items("P449")
	if len(cast) > 18 {
		cast = cast[:18]
	}
	var want []string
	seen := map[string]bool{}
	for _, l := range [][]string{genres, countries, langsIDs, directors, writers, composers, creators, producers, cast, companies, networks} {
		for _, q := range l {
			if !seen[q] {
				seen[q] = true
				want = append(want, q)
			}
		}
	}
	names, _ := get(ctx, want, "labels|claims")

	name := func(q string) string { return names[q].label(ctx) }
	for _, g := range genres {
		if n := strings.TrimSuffix(strings.TrimSuffix(name(g), " film"), " television series"); n != "" && len(md.Genres) < 8 {
			md.Genres = append(md.Genres, strings.ToUpper(n[:1])+n[1:])
		}
	}
	for _, c := range countries {
		if code := names[c].str("P297"); code != "" { // ISO 3166-1 alpha-2
			md.Country = code
			break
		}
	}
	for _, l := range langsIDs {
		if code := names[l].str("P218"); code != "" { // ISO 639-1
			md.Language = code
			break
		}
	}
	person := func(q, role string) core.Person {
		// no portraits: each Commons photo needs its own credit, and the cast
		// list has nowhere to show one (other sites fill the faces in)
		return core.Person{Name: name(q), Role: role, URL: "https://www.wikidata.org/wiki/" + q}
	}
	for _, q := range cast {
		if p := person(q, ""); p.Name != "" {
			md.Cast = append(md.Cast, p)
		}
	}
	for _, q := range creators {
		if p := person(q, "Creator"); p.Name != "" {
			md.Creators = append(md.Creators, p)
		}
	}
	for _, grp := range []struct {
		ids  []string
		role string
	}{{directors, "Director"}, {writers, "Screenplay"}, {producers, "Producer"}, {composers, "Music"}} {
		for _, q := range grp.ids {
			if p := person(q, grp.role); p.Name != "" && len(md.Staff) < 16 {
				md.Staff = append(md.Staff, p)
			}
		}
	}
	if t == core.Movie && len(md.Creators) == 0 {
		for _, q := range directors {
			if p := person(q, "Director"); p.Name != "" {
				md.Creators = append(md.Creators, p)
			}
		}
	}
	for _, q := range append(companies, networks...) {
		if n := name(q); n != "" && len(md.Studios) < 6 {
			md.Studios = append(md.Studios, n)
		}
	}

	if text, link := wikiSummary(ctx, e); text != "" {
		md.Description = text
		// Wikipedia's text is CC BY-SA 4.0: credited with a link to the article
		md.SetSource("description", "Wikipedia (CC BY-SA 4.0)", link)
		md.Extra["description_license"] = "CC BY-SA 4.0 — https://creativecommons.org/licenses/by-sa/4.0/"
		md.Extra["wikipedia"] = link
	} else {
		md.Description = e.desc(ctx)
		md.SetSource("description", "Wikidata", page)
	}

	md.AddID("wikidata", id, page)
	if imdb := e.str("P345"); strings.HasPrefix(imdb, "tt") {
		md.AddID("imdb", imdb, "https://www.imdb.com/title/"+imdb+"/")
	}
	if t == core.Movie {
		if v := e.str("P4947"); v != "" {
			md.AddID("tmdb", v, "https://www.themoviedb.org/movie/"+v)
		}
	} else if v := e.str("P4983"); v != "" {
		md.AddID("tmdb", v, "https://www.themoviedb.org/tv/"+v)
	}
	if v := e.str("P4835"); v != "" {
		md.AddID("tvdb", v, "https://thetvdb.com/?tab=series&id="+v)
	}
	if v := e.str("P1258"); v != "" {
		md.Extra["rottentomatoes"] = "https://www.rottentomatoes.com/" + v
	}
	if v := e.str("P1712"); v != "" {
		md.Extra["metacritic"] = "https://www.metacritic.com/" + v
	}
	for _, f := range []string{"title", "cast", "staff", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "Wikidata", page)
	}
	return md, nil
}

func init() { meta.Register(&Wikidata{}) }
