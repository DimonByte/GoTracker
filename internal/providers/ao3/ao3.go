// Package ao3 is the Archive of Our Own data provider for the Fanfiction
// library: title, author, fandoms, rating, tags, summary, chapters, words and
// kudos of a work.
//
// AO3 has no API, so this reads its public pages, only when you search, add
// or refresh a work, and never more than one page every 5 seconds (see
// meta/client.go). It reads the details shown above a work, never the story
// text, and makes no downloads. AO3's terms forbid scraping for commercial AI
// or to re-host works, and heavy automated load; this is neither.
//
// Capabilities: metadata, no key, unofficial. Libraries: Fanfiction.
package ao3

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

const site = "https://archiveofourown.org"

func init() { meta.Register(&Provider{}) }

// Provider implements meta.Provider.
type Provider struct{}

func (Provider) Key() string             { return "ao3" }
func (Provider) Name() string            { return "Archive of Our Own" }
func (Provider) Types() []core.MediaType { return []core.MediaType{core.Fanfic} }
func (Provider) KeySetting() string      { return "" }
func (Provider) KeyRequired() bool       { return false }
func (Provider) Caps() meta.Caps         { return meta.Caps{KeyFree: true, Scrape: true} }

// Notice is shown next to the provider: AO3 has no API.
// i18n: text
func (Provider) Notice() string {
	return "AO3 has no API: GoTracker reads a work's public page (never the story text), only when you search, add or refresh, at most one page every 5 seconds. AO3 often turns apps away when it's busy; GoTracker then waits 10 minutes."
}

var (
	reBlurb    = regexp.MustCompile(`(?s)<li id="work_(\d+)" class="work blurb.*?</dl>`)
	reWorkLink = regexp.MustCompile(`<a href="/works/\d+">([^<]+)</a>`)
	reAuthor   = regexp.MustCompile(`<a rel="author" href="[^"]*">([^<]+)</a>`)
	reTag      = regexp.MustCompile(`<a class="tag" href="[^"]*">([^<]+)</a>`)
	reTagLinks = regexp.MustCompile(`(?s)<h5 class="fandoms heading">(.*?)</h5>`)
	reRating   = regexp.MustCompile(`<span class="rating-[a-z]+ rating" title="([^"]+)">`)
	reDate     = regexp.MustCompile(`<p class="datetime">([^<]+)</p>`)
	reSummary  = regexp.MustCompile(`(?s)<blockquote class="userstuff summary">(.*?)</blockquote>`)
	reWorkSum  = regexp.MustCompile(`(?s)<div class="summary module".*?<blockquote class="userstuff">(.*?)</blockquote>`)
	reTitle    = regexp.MustCompile(`(?s)<h2 class="title heading">(.*?)</h2>`)
	reByline   = regexp.MustCompile(`(?s)<h3 class="byline heading">(.*?)</h3>`)
	reTagsIn   = func(class string) *regexp.Regexp {
		return regexp.MustCompile(`(?s)<dd class="` + class + ` tags">(.*?)</dd>`)
	}
	reFandomDD = reTagsIn("fandom")
	reRatingDD = reTagsIn("rating")
	reFreeDD   = reTagsIn("freeform")
	reCharDD   = reTagsIn("character")
	reHTML     = regexp.MustCompile(`<[^>]+>`)
)

// explain turns AO3 turning GoTracker away into a message that says why.
// AO3 sends apps that say who they are (as GoTracker does) to separate
// servers, which are often full; GoTracker doesn't pretend to be a browser to
// get round that, and leaves AO3 alone for 10 minutes instead.
func explain(err error) error {
	var busy *meta.ErrBusy
	if errors.As(err, &busy) {
		return fmt.Errorf("AO3 is turning away apps right now (its servers for automated requests are full); try again after %s, or add the work by hand", busy.Until.Format("15:04"))
	}
	return err
}

func stat(page, name string) string {
	m := regexp.MustCompile(`<dd class="` + name + `">(?:<a[^>]*>)?([^<]*)`).FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(m[1]))
}

func num(s string) int {
	n, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(s), ",", ""))
	return n
}

func text(s string) string {
	s = strings.NewReplacer("</p>", "\n\n", "<br>", "\n", "<br />", "\n").Replace(s)
	return strings.TrimSpace(html.UnescapeString(reHTML.ReplaceAllString(s, "")))
}

func tags(block string) []string {
	var out []string
	for _, m := range reTag.FindAllStringSubmatch(block, -1) {
		out = append(out, html.UnescapeString(m[1]))
	}
	return out
}

// chapters reads "5/12" or "5/?" into (5, 12) or (5, 0).
func chapters(s string) (int, int) {
	a, b, _ := strings.Cut(s, "/")
	return num(a), num(b)
}

func age(rating string) string {
	switch rating {
	case "General Audiences":
		return "All"
	case "Teen And Up Audiences":
		return "13+"
	case "Mature":
		return "17+"
	case "Explicit":
		return "18+"
	}
	return ""
}

func (Provider) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	b, err := meta.Do(ctx, "GET", site+"/works/search?work_search%5Bquery%5D="+meta.Q(q), nil, map[string]string{"Accept": "text/html"})
	if err != nil {
		return nil, explain(err)
	}
	return ParseSearch(string(b), adult), nil
}

// ParseSearch reads the works on an AO3 search page.
func ParseSearch(page string, adult bool) []meta.Result {
	var out []meta.Result
	for _, m := range reBlurb.FindAllStringSubmatch(page, 20) {
		block := m[0]
		r := meta.Result{ID: m[1], URL: site + "/works/" + m[1], Format: "Fanfiction"}
		if tm := reWorkLink.FindStringSubmatch(block); tm != nil {
			r.Title = html.UnescapeString(tm[1])
		}
		if am := reAuthor.FindStringSubmatch(block); am != nil {
			r.Creator = html.UnescapeString(am[1])
		}
		if fm := reTagLinks.FindStringSubmatch(block); fm != nil {
			r.AltTitle = strings.Join(tags(fm[1]), ", ")
		}
		if rm := reRating.FindStringSubmatch(block); rm != nil {
			r.IsAdult = rm[1] == "Explicit"
		}
		if sm := reSummary.FindStringSubmatch(block); sm != nil {
			r.Description = text(sm[1])
		}
		if dm := reDate.FindStringSubmatch(block); dm != nil {
			if f := strings.Fields(dm[1]); len(f) == 3 {
				r.Year = num(f[2])
			}
		}
		_, r.Units = chapters(stat(block, "chapters"))
		if r.Title == "" || (r.IsAdult && !adult) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (Provider) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	if num(id) <= 0 {
		return nil, errors.New("an AO3 work id is a number")
	}
	u := site + "/works/" + id
	b, err := meta.Do(ctx, "GET", u+"?view_adult=true", nil, map[string]string{"Accept": "text/html"})
	if err != nil {
		return nil, explain(err)
	}
	return ParseWork(id, string(b))
}

// ParseWork reads the details of an AO3 work page.
func ParseWork(id, page string) (*core.Media, error) {
	u := site + "/works/" + id
	tm := reTitle.FindStringSubmatch(page)
	if tm == nil {
		return nil, errors.New("AO3 didn't show that work (it may be restricted to logged-in users)")
	}
	m := &core.Media{Type: core.Fanfic, Title: text(tm[1]), Format: "Fanfiction"}
	if bm := reByline.FindStringSubmatch(page); bm != nil {
		for _, a := range reAuthor.FindAllStringSubmatch(bm[1], -1) {
			m.Creators = append(m.Creators, core.Person{Name: html.UnescapeString(a[1]), Role: "Author"})
		}
	}
	if sm := reWorkSum.FindStringSubmatch(page); sm != nil {
		m.Description = text(sm[1])
	}
	if fm := reFandomDD.FindStringSubmatch(page); fm != nil {
		m.Genres = tags(fm[1]) // the fandoms, shown where genres go
	}
	if fm := reFreeDD.FindStringSubmatch(page); fm != nil {
		m.Tags = tags(fm[1])
	}
	if cm := reCharDD.FindStringSubmatch(page); cm != nil {
		for _, c := range tags(cm[1]) {
			m.Cast = append(m.Cast, core.Person{Name: c, Character: c})
		}
	}
	if rm := reRatingDD.FindStringSubmatch(page); rm != nil {
		if r := tags(rm[1]); len(r) > 0 {
			if a := age(r[0]); a != "" {
				m.SetAge(a, "AO3", u)
			}
			m.IsAdult = r[0] == "Explicit"
		}
	}
	m.ReleaseDate = stat(page, "published")
	m.Year = core.YearOf(m.ReleaseDate)
	done, total := chapters(stat(page, "chapters"))
	m.TotalUnits = total
	switch {
	case total > 0 && done >= total:
		m.AirStatus = "Finished"
	default:
		m.AirStatus = "Releasing"
		if d := stat(page, "status"); d != "" {
			m.EndDate = d // last updated
		}
	}
	if w := num(stat(page, "words")); w > 0 {
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		m.Extra["words"] = strconv.Itoa(w)
		m.Extra["length"] = strconv.Itoa(w) + " words"
	}
	if k := num(stat(page, "kudos")); k > 0 {
		m.RatingCount = k
	}
	m.AddID("ao3", id, u)
	for _, f := range []string{"title", "description", "genres", "year", "total"} {
		m.SetSource(f, "AO3", u)
	}
	return m, nil
}
