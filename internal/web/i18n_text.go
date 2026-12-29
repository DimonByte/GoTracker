package web

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// How text on a page gets its language.
//
//   - Templates: {{tr "Coming up"}}, {{tr "If you like %s, you might like…" .Title}}
//     and {{trn (eq .N 1) "%s title" "%s titles" .N}}. They work in every part of a
//     page without passing the page along: each language has its own copy of the
//     templates, whose functions know the language (made when first used).
//   - Scripts: T("Saved"), T("Added “%s”", name), TN(n === 1, "%s title", "%s titles", n),
//     and TH(…) for text put into HTML. The page loads /i18n.js for them.
//   - Messages made in Go stay English in the code and are looked up when they
//     are shown (TMessage), also with names and numbers filled in.
//
// go run ./tools/genlocales collects all of it into locales/en.json, which is
// the reference for translators and what is shown when a language has no
// translation. test/web/locale_test.go fails when text skips it.

// pseudoLang marks every text that was looked up ("⟦Save⟧"), so a test can find
// the ones that weren't.
const pseudoLang = "x-pseudo"

func pseudo(s string) string { return "⟦" + s + "⟧" }

// lookText finds a text in the language, then in English (US), else as written.
func lookText(lang, text string) (string, bool) {
	locMu.RLock()
	defer locMu.RUnlock()
	for _, code := range []string{strings.ToLower(lang), "en"} {
		if v := locales[code]["text:"+text]; v != "" {
			return v, true
		}
	}
	return text, false
}

// reVerb is a place for a value: %s, %d, %.1f, or %[2]s when a translation
// needs another order.
var reVerb = regexp.MustCompile(`%(?:\[(\d)\])?[-+# 0]*[\d.]*([a-zA-Z%])`)

// fillText puts values into a text. A value that is HTML already (a date) makes
// the result HTML, with everything else escaped.
func fillText(text string, args []any) any {
	if len(args) == 0 {
		return text
	}
	isHTML := false
	for _, a := range args {
		if _, ok := a.(template.HTML); ok {
			isHTML = true
		}
	}
	esc := func(s string) string { return s }
	if isHTML {
		esc = template.HTMLEscapeString
	}
	var b strings.Builder
	next, last := 0, 0
	for _, m := range reVerb.FindAllStringSubmatchIndex(text, -1) {
		b.WriteString(esc(text[last:m[0]]))
		last = m[1]
		if text[m[4]:m[5]] == "%" {
			b.WriteByte('%')
			continue
		}
		i := next
		if m[2] >= 0 {
			i, _ = strconv.Atoi(text[m[2]:m[3]])
			i--
		}
		next = i + 1
		if i < 0 || i >= len(args) {
			continue
		}
		if h, ok := args[i].(template.HTML); ok {
			b.WriteString(string(h))
		} else {
			b.WriteString(esc(argText(args[i])))
		}
	}
	b.WriteString(esc(text[last:]))
	if isHTML {
		return template.HTML(b.String()) // #nosec G203 -- all but values that were HTML already is escaped above
	}
	return b.String()
}

// openTags are the links of a sentence, written out in the template.
type openTags []string

// reMarkup is the markup a translation may have, after escaping: simple tags
// without attributes, and <1>…</1> for the sentence's first link.
var reMarkup = regexp.MustCompile(`&lt;(/?)(?:(b|strong|em|i|code|kbd|br)|(\d))&gt;`)

// fillHTML puts values into a sentence with markup. The sentence and the values
// are escaped; only the tags of reMarkup are put back, so a translation can't
// add markup of its own.
func fillHTML(text string, rest []any) template.HTML {
	var tags openTags
	if len(rest) > 0 {
		if t, ok := rest[0].(openTags); ok {
			tags, rest = t, rest[1:]
		}
	}
	html := reMarkup.ReplaceAllStringFunc(template.HTMLEscapeString(text), func(m string) string {
		p := reMarkup.FindStringSubmatch(m)
		if p[3] == "" {
			return "<" + p[1] + p[2] + ">"
		}
		if p[1] != "" {
			return "</a>"
		}
		if i, _ := strconv.Atoi(p[3]); i > 0 && i <= len(tags) {
			return tags[i-1]
		}
		return "<a>"
	})
	if len(rest) > 0 {
		args := make([]any, len(rest))
		for i, a := range rest {
			h, ok := a.(template.HTML)
			if !ok {
				h = template.HTML(template.HTMLEscapeString(argText(a))) // #nosec G203 -- escaped here
			}
			args[i] = string(h)
		}
		html, _ = fillText(html, args).(string)
	}
	return template.HTML(html) // #nosec G203 -- escaped above, but for the template's own tags
}

// argText prints a value the way a template does.
func argText(a any) string {
	if a == nil {
		return ""
	}
	if v := reflect.ValueOf(a); v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}
		if _, ok := a.(fmt.Stringer); !ok {
			return fmt.Sprint(v.Elem().Interface())
		}
	}
	return fmt.Sprint(a)
}

// msgPattern is a catalog text with places for values, to recognise a message
// that has them filled in.
type msgPattern struct {
	text string
	head string // what it starts with, to rule most of them out quickly
	re   *regexp.Regexp
}

var msgPatterns []msgPattern // from English, set by LoadLocales

func buildPatterns(en catalog) []msgPattern {
	var out []msgPattern
	for k := range en {
		text, ok := strings.CutPrefix(k, "text:")
		if !ok || !reVerb.MatchString(text) {
			continue
		}
		var b strings.Builder
		last, letters := 0, 0
		for _, m := range reVerb.FindAllStringSubmatchIndex(text, -1) {
			b.WriteString(regexp.QuoteMeta(text[last:m[0]]))
			letters += len(strings.TrimSpace(text[last:m[0]]))
			switch text[m[4]:m[5]] {
			case "%":
				b.WriteByte('%')
			case "d":
				b.WriteString(`(-?\d+)`)
			default:
				b.WriteString(`(.+?)`)
			}
			last = m[1]
		}
		b.WriteString(regexp.QuoteMeta(text[last:]))
		if letters += len(strings.TrimSpace(text[last:])); letters < 4 {
			continue // "%s: %s" would match anything
		}
		out = append(out, msgPattern{text, text[:reVerb.FindStringIndex(text)[0]], regexp.MustCompile(`(?s)^` + b.String() + `$`)})
	}
	// the most specific first
	fixed := func(s string) int { return len(reVerb.ReplaceAllString(s, "")) }
	slices.SortFunc(out, func(a, b msgPattern) int {
		if d := fixed(b.text) - fixed(a.text); d != 0 {
			return d
		}
		return strings.Compare(a.text, b.text)
	})
	return out
}

// TMessage translates a finished message ("Added 3 titles to “Best”"): as it
// is, or by the catalog text it was made from. What was filled in is looked up
// too, since that is often another message ("Couldn't save: the disk is full").
func TMessage(lang, msg string) string { return tMessage(lang, msg, 3) }

func tMessage(lang, msg string, deep int) string {
	if msg == "" || lang == "" {
		return msg
	}
	if strings.HasPrefix(msg, "⟦") {
		return msg
	}
	if _, ok := lookText(lang, msg); ok {
		return TText(lang, msg)
	}
	if reDateText.MatchString(msg) {
		return reDateWord.ReplaceAllStringFunc(msg, func(w string) string { return TText(lang, w) })
	}
	if deep == 0 || len(msg) > 2000 {
		return msg
	}
	locMu.RLock()
	pats := msgPatterns
	locMu.RUnlock()
	for _, p := range pats {
		if !strings.HasPrefix(msg, p.head) {
			continue
		}
		m := p.re.FindStringSubmatch(msg)
		if m == nil {
			continue
		}
		args := make([]any, len(m)-1)
		for i, a := range m[1:] {
			args[i] = tMessage(lang, a, deep-1)
		}
		s, _ := fillText(TText(lang, p.text), args).(string)
		return s
	}
	return msg
}

// trValue is TMessage, and also takes labels put together: "Books, Comics",
// "Anime: Completed", "Mon 2 Jan 2026: Added · Finished". When it isn't a text
// as a whole, each part is looked up on its own.
func trValue(lang, s string) string {
	if lang == "" {
		return s
	}
	if t := TMessage(lang, s); t != s {
		return t
	}
	if _, ok := lookText(lang, s); ok {
		return s
	}
	for _, sep := range []string{" · ", ", ", ": "} {
		if parts := strings.Split(s, sep); len(parts) > 1 {
			for i, p := range parts {
				parts[i] = trValue(lang, p)
			}
			return strings.Join(parts, sep)
		}
	}
	return s
}

// jobIn is a job as its page shows it, in a language: the name, the step and
// the log lines, which start with their time.
func jobIn(lang string, j core.JobSnapshot) core.JobSnapshot {
	if lang == "" {
		return j
	}
	j.Name, j.Current = trValue(lang, j.Name), TMessage(lang, j.Current)
	j.Log = slices.Clone(j.Log)
	for i, l := range j.Log {
		if at, msg, ok := strings.Cut(l, "  "); ok {
			j.Log[i] = at + "  " + TMessage(lang, msg)
		}
	}
	return j
}

// trFunc is {{tr}} for one language.
func trFunc(lang string) func(string, ...any) any {
	return func(text string, args ...any) any { return fillText(TText(lang, text), args) }
}

// langFuncs are the template functions that write words, in one language.
func langFuncs(lang string) template.FuncMap {
	tx := func(s string) string { return TText(lang, s) }
	tf := func(s string, a ...any) string { return fmt.Sprint(fillText(tx(s), a)) }
	typeInfo := func(i core.TypeInfo) core.TypeInfo {
		for _, f := range []*string{&i.Name, &i.Singular, &i.Verb, &i.PlanLabel, &i.DoneLabel, &i.Unit, &i.UnitShort} {
			*f = tx(*f)
		}
		return i
	}
	date := func(t time.Time, layout string) string { return dateWords(lang, t, layout) }
	each := func(in []string) []string {
		out := make([]string, len(in))
		for i, s := range in {
			out[i] = tx(s)
		}
		return out
	}
	unitWord := func(s string) string {
		if strings.HasPrefix(lang, "de") {
			return s
		}
		return strings.ToLower(s)
	}
	return template.FuncMap{
		"scriptURL": func() string { return scriptURL(lang) },
		"tr":        trFunc(lang),
		"trn": func(one bool, single, many string, args ...any) any {
			if one {
				many = single
			}
			return fillText(tx(many), args)
		},
		// trv is for a value that is one of GoTracker's own labels or messages
		// (a badge's name, a site's description), never for a title or a tag
		"trv": func(v any) string { return trValue(lang, argText(v)) },
		// trh is for sentences with a bold word or a link inside them:
		// {{trh "Open <1>Settings</1> and press <b>Save</b>" (tags `<a href="/settings">`)}}
		"trh": func(text string, rest ...any) template.HTML { return fillHTML(tx(text), rest) },
		"trhn": func(one bool, single, many string, rest ...any) template.HTML {
			if one {
				many = single
			}
			return fillHTML(tx(many), rest)
		},
		"tags":     func(t ...string) openTags { return t },
		"typeInfo": func(t core.MediaType) core.TypeInfo { return typeInfo(t.Info()) },
		"types": func() []core.TypeInfo {
			var out []core.TypeInfo
			for _, i := range core.AllTypes() {
				out = append(out, typeInfo(i))
			}
			return out
		},
		"statusLabel": func(s core.Status, t core.MediaType) string { return tx(s.Label(t)) },
		"homeName":    func(k string) string { return tx(core.HomeSectionNames[k]) },
		"issueLabel":  func(k string) string { return tx(core.IssueLabels[k]) },
		"list4":       func() []string { return each(core.PriorityLabels) },
		"priority": func(p int) string {
			if p < 0 || p >= len(core.PriorityLabels) {
				return ""
			}
			return tx(core.PriorityLabels[p])
		},
		"features": func() []core.Feature {
			out := slices.Clone(core.Features)
			for i := range out {
				f := &out[i]
				f.Name, f.Hint, f.Off, f.Group = tx(f.Name), tx(f.Hint), tx(f.Off), tx(f.Group)
			}
			return out
		},
		"fieldLabel": func(f string) string {
			if l, ok := fieldLabels[f]; ok {
				return tx(l)
			}
			return f
		},
		// unitWord is a unit inside a sentence ("24 episodes"): small letters,
		// except in German, where nouns keep their capital
		"unitWord": unitWord,
		"copyKind": func(s string) string { return tx(core.CopyKind(s)) },
		"weekday": func(i int) string {
			return tx([...]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}[i%7])
		},
		"monthShort": func(k string) string {
			t, err := time.Parse("2006-01", k)
			if err != nil {
				return k
			}
			return date(t, "Jan")
		},
		"monthLabels": func(weeks [][]core.HeatDay) []string { return each(monthLabels(weeks)) },
		"units": func(n int, unit string) string {
			u := unitWord(unit)
			if n == 1 {
				u = strings.TrimSuffix(u, "s")
			}
			return strconv.Itoa(n) + " " + tx(u)
		},
		"heatTitle": func(h core.HeatDay) string {
			t, _ := time.Parse("2006-01-02", h.Day)
			s := date(t, "Mon, Jan 2 2006")
			if h.Count == 0 {
				return tx("No activity") + " · " + s
			}
			x := tf("%d updates", h.Count)
			if h.Count == 1 {
				x = tx("1 update")
			}
			if h.Minutes > 0 {
				x += " · " + core.FormatMinutes(h.Minutes)
			}
			return x + " · " + s
		},
		"date": func(s string) template.HTML {
			d := core.NormDate(s)
			if d == "" {
				return template.HTML(template.HTMLEscapeString(s)) // #nosec G203 -- escaped above
			}
			t, _ := time.Parse("2006-01-02", d)
			return template.HTML(`<time data-d="` + d + `">` + template.HTMLEscapeString(date(t, "Jan 2, 2006")) + `</time>`) // #nosec G203 -- a parsed date, escaped
		},
		// dateText is date for attribute values (plain text, default format)
		"dateText": func(s string) string { return TMessage(lang, fmtDate(s)) },
		"localTime": func(s string) string {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return s
			}
			return date(t.Local(), "Mon Jan 2, 15:04")
		},
		"ago": func(s string) string {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				if t, err = time.Parse("2006-01-02", s); err != nil {
					return s
				}
			}
			switch d := time.Since(t); {
			case d < time.Minute:
				return tx("just now")
			case d < time.Hour:
				return tf("%dm ago", int(d.Minutes()))
			case d < 24*time.Hour:
				return tf("%dh ago", int(d.Hours()))
			case d < 30*24*time.Hour:
				return tf("%dd ago", int(d.Hours()/24))
			}
			return date(t, "Jan 2, 2006")
		},
		"until": func(s string) string {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return ""
			}
			d := time.Until(t)
			if d < 0 {
				return tx("aired")
			}
			h := int(d.Hours()) % 24
			if days := int(d.Hours() / 24); days > 0 {
				return tf("in %dd %dh", days, h)
			}
			return tf("in %dh %dm", h, int(d.Minutes())%60)
		},
	}
}

// dateNames are the names in dates.
// i18n: text
var dateNames = []string{
	"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December",
	"Jan", "Feb", "Mar", "Apr", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday",
	"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun",
}

// reDateText is a date written in Go: "Mon 2 Jan 2026", "January 2026".
var reDateText = regexp.MustCompile(`^(?:(?:` + strings.Join(dateNames, "|") + `),? ?|\d{1,4}(?::\d\d)?,? ?)+$`)

// reDateWord finds the names in a written date.
var reDateWord = regexp.MustCompile(`[A-Z][a-z]{2,8}`)

// dateWords writes a date with the names of its month and day translated.
func dateWords(lang string, t time.Time, layout string) string {
	return reDateWord.ReplaceAllStringFunc(t.Format(layout), func(w string) string { return TText(lang, w) })
}

// ---------- pages in a language ----------

var (
	langMu    sync.Mutex
	langPages = map[string]*template.Template{} // "de/entry": pages in other languages
)

// tmpl is a page's template in a language. English is ready from the start;
// another language's copy is made the first time somebody opens the page in it.
func (s *Server) tmpl(lang, name string) *template.Template {
	lang = strings.ToLower(lang)
	locMu.RLock()
	known := locales[lang] != nil || lang == pseudoLang
	locMu.RUnlock()
	if s.pages[name] == nil || lang == "en" || !known {
		return s.pages[name]
	}
	langMu.Lock()
	defer langMu.Unlock()
	key := lang + "/" + name
	if t := langPages[key]; t != nil {
		return t
	}
	t, err := parsePage(lang, name)
	if err != nil {
		return s.pages[name]
	}
	langPages[key] = t
	return t
}

// sharedParts are in every page.
var sharedParts = []string{"templates/base.html", "templates/partials.html", "templates/tvbase.html"}

func parsePage(lang, name string) (*template.Template, error) {
	t := template.New(name + ".html").Funcs(funcs).Funcs(langFuncs(lang))
	return t.ParseFS(templateFS, append(slices.Clone(sharedParts), "templates/"+name+".html")...)
}

// ---------- scripts ----------

// scriptTexts lists the texts the scripts look up: the T("…") calls in them.
var scriptTexts = sync.OnceValue(func() []string {
	seen := map[string]bool{}
	files, _ := fs.Glob(staticFS, "static/*.js")
	for _, f := range files {
		b, _ := staticFS.ReadFile(f)
		for _, t := range ScriptTexts(b) {
			seen[t] = true
		}
	}
	var out []string
	for t := range seen {
		out = append(out, t)
	}
	slices.Sort(out)
	return out
})

var (
	reScriptCall = regexp.MustCompile(`\b(?:T|TH|TN|THN)\(`)
	reScriptText = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`)
)

// ScriptTexts finds the texts a script looks up: the first string of T and TH,
// the first two of TN and THN.
func ScriptTexts(src []byte) []string {
	var out []string
	for _, m := range reScriptCall.FindAllIndex(src, -1) {
		rest, want := src[m[1]:], 1
		if src[m[1]-2] == 'N' {
			want = 2
			// past the condition, which has no strings in it
			i := bytes.IndexByte(rest, '"')
			if i < 0 {
				continue
			}
			rest = rest[i:]
		}
		for ; want > 0; want-- {
			rest = bytes.TrimLeft(rest, ", \n\t")
			l := reScriptText.FindIndex(rest)
			if l == nil || l[0] != 0 {
				break
			}
			var s string
			if json.Unmarshal(rest[:l[1]], &s) == nil && s != "" {
				out = append(out, s)
			}
			rest = rest[l[1]:]
		}
	}
	return out
}

var (
	scriptMu    sync.Mutex
	scriptCache = map[string][]byte{} // per language; emptied by LoadLocales
)

// scriptIn is /i18n.js in a language.
func scriptIn(lang string) []byte {
	lang = strings.ToLower(lang)
	locMu.RLock()
	if locales[lang] == nil && lang != pseudoLang {
		lang = "en"
	}
	locMu.RUnlock()
	scriptMu.Lock()
	defer scriptMu.Unlock()
	if b := scriptCache[lang]; b != nil {
		return b
	}
	texts := map[string]string{}
	for _, t := range scriptTexts() {
		if v := TText(lang, t); v != t {
			texts[t] = v
		}
	}
	b, err := json.Marshal(texts) // escapes < > & too
	if err != nil {
		b = []byte("{}")
	}
	scriptCache[lang] = fmt.Appendf(nil, i18nScript, b)
	return scriptCache[lang]
}

// scriptURL is where a page finds it; the address changes with the contents.
func scriptURL(lang string) string {
	sum := sha256.Sum256(scriptIn(lang))
	return "/i18n.js?" + url.Values{"l": {strings.ToLower(lang)}, "v": {fmt.Sprintf("%x", sum[:6])}}.Encode()
}

// i18nJS: GET /i18n.js?l=de — the scripts' texts in a language, and the
// functions that look them up. The same for everybody, so no sign-in.
func (s *Server) i18nJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(scriptIn(r.URL.Query().Get("l"))) // #nosec G705 -- made here from the language files; nothing from the request is in it
}

const i18nScript = `"use strict";
// made by GoTracker: the texts of its scripts in your language
(() => {
  const texts = %s;
  const fill = (s, a) => { let n = 0; return a.length ? s.replace(/%%(?:\[(\d)\])?([sd%%])/g, (_, i, c) => c === "%%" ? "%%" : String(a[i ? (n = +i) - 1 : n++] ?? "")) : s; };
  const look = (s) => Object.hasOwn(texts, s) ? texts[s] : s;
  const esc = (s) => s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
  window.T = (s, ...a) => fill(look(s), a);
  window.TN = (one, s, m, ...a) => fill(look(one ? s : m), a);
  // for text put into HTML: the words are escaped, the values are the caller's to escape
  window.TH = (s, ...a) => fill(esc(look(s)), a);
  window.THN = (one, s, m, ...a) => fill(esc(look(one ? s : m)), a);
})();
`

// ---------- answers to scripts ----------

// answerIn marks the language of an answer, for writeJSON.
func answerIn(w http.ResponseWriter, u *core.User) {
	if u != nil {
		w.Header().Set("Content-Language", strings.ReplaceAll(cmp.Or(u.Settings.Language, "en"), "_", "-"))
	}
}

// tAnswer translates the message of a JSON answer.
func tAnswer(w http.ResponseWriter, v any) any {
	lang := strings.ReplaceAll(w.Header().Get("Content-Language"), "-", "_")
	if strings.HasPrefix(lang, "x_") {
		lang = pseudoLang
	}
	if lang == "" {
		return v
	}
	switch m := v.(type) {
	case core.JobSnapshot:
		return jobIn(lang, m)
	case map[string]any:
		if l, ok := m["jobs"].([]core.JobSnapshot); ok {
			out := make([]core.JobSnapshot, len(l))
			for i, j := range l {
				out[i] = jobIn(lang, j)
			}
			m["jobs"] = out
		}
	}
	for _, k := range []string{"error", "msg", "message", "note", "text"} {
		switch m := v.(type) {
		case map[string]string:
			if m[k] != "" {
				m[k] = TMessage(lang, m[k])
			}
		case map[string]any:
			if t, ok := m[k].(string); ok {
				m[k] = TMessage(lang, t)
			}
		}
	}
	return v
}

// uiText marks a string as text for genlocales, where it is shown some other
// way than the ones it knows. The text itself is translated when it is shown.
func uiText(s string) string { return s }
