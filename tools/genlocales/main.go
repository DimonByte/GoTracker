// Command genlocales collects every text GoTracker shows into
// internal/web/locales/en.json: the English (US) reference that translators
// copy from, and what is shown when a language has no translation. Run it after
// adding or changing text:
//
//	go run ./tools/genlocales
//
// With -check it only compares, and fails when the file is out of date.
// With -stdout it prints the file, for when Windows' controlled folder access
// stops a freshly built program from writing here.
// With -missing=de it lists what a language has no translation for, as JSON to
// fill in.
//
// Where texts come from:
//   - templates: {{tr "…"}}, {{trn cond "…" "…"}}, {{trh "…"}}
//   - scripts: T("…"), TN(cond, "…", "…"), TH("…")
//   - Go: messages (redirectMsg, "error" and "msg" in JSON, errors.New,
//     fmt.Errorf), page titles, TText and uiText calls, and every string in a
//     declaration with the comment "i18n: text" above it
//   - the names in core (libraries, statuses, …)
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/web"
)

const dir = "internal/web/locales"

func main() {
	check := flag.Bool("check", false, "fail if en.json is out of date instead of writing it")
	stdout := flag.Bool("stdout", false, "print the file instead of writing it")
	missing := flag.String("missing", "", "list what this language has no translation for")
	flag.Parse()
	if err := run(*check, *stdout, *missing); err != nil {
		fmt.Fprintln(os.Stderr, "genlocales:", err)
		os.Exit(1)
	}
}

func run(check, stdout bool, missing string) error {
	en, err := read("en")
	if err != nil {
		return err
	}
	texts, err := collect()
	if err != nil {
		return err
	}
	next := map[string]string{}
	for k, v := range en {
		if !strings.HasPrefix(k, "text:") {
			next[k] = v
		}
	}
	for t := range texts {
		// a wording changed in en.json by hand is kept
		if v := en["text:"+t]; v != "" {
			next["text:"+t] = v
		} else {
			next["text:"+t] = t
		}
	}
	if missing != "" {
		have, err := read(missing)
		if err != nil {
			return err
		}
		for k := range have {
			delete(next, k)
		}
		_, err = os.Stdout.Write(write(next))
		return err
	}
	out := write(next)
	if stdout {
		_, err := os.Stdout.Write(out)
		return err
	}
	file := filepath.Join(dir, "en.json")
	old, _ := os.ReadFile(file) // #nosec G304 -- the language file in this repository
	if check {
		if !bytes.Equal(bytes.ReplaceAll(old, []byte("\r\n"), []byte("\n")), out) {
			return fmt.Errorf("%s is out of date: run go run ./tools/genlocales", file)
		}
		return nil
	}
	fmt.Println(len(texts), "texts")
	return os.WriteFile(file, out, 0o644) // #nosec G306 -- a public text file in the repository
}

func read(code string) (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.Base(code)+".json")) // #nosec G304 -- GoTracker's own source files
	if err != nil {
		return nil, err
	}
	var m map[string]string
	return m, json.Unmarshal(b, &m)
}

// write puts the named keys first and the texts after them, one per line.
func write(m map[string]string) []byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	rank := func(k string) int {
		switch {
		case k == "_name":
			return 0
		case !strings.HasPrefix(k, "text:"):
			return 1
		}
		return 2
	}
	slices.SortFunc(keys, func(a, b string) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	b.WriteString("{\n")
	for i, k := range keys {
		b.WriteString("  ")
		_ = enc.Encode(k)
		b.Truncate(b.Len() - 1)
		b.WriteString(": ")
		_ = enc.Encode(m[k])
		b.Truncate(b.Len() - 1)
		if i < len(keys)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("}\n")
	return b.Bytes()
}

var (
	reTr   = regexp.MustCompile(`\b(trh?|trhn|trn) `)
	reLit  = regexp.MustCompile("^\\s*(\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`)")
	reWord = regexp.MustCompile(`\pL{2}`)
)

func collect() (map[string]bool, error) {
	texts := map[string]bool{}
	add := func(s string) {
		if s = strings.TrimSpace(s); reWord.MatchString(regexp.MustCompile(`%[+#.\d]*[a-z]`).ReplaceAllString(s, "")) {
			texts[s] = true
		}
	}
	pages, _ := filepath.Glob("internal/web/templates/*.html")
	for _, f := range pages {
		b, err := os.ReadFile(f) // #nosec G304 -- GoTracker's own source files
		if err != nil {
			return nil, err
		}
		src := string(b)
		for _, m := range reTr.FindAllStringSubmatchIndex(src, -1) {
			rest, n := src[m[1]:], 1
			if strings.HasSuffix(src[m[2]:m[3]], "n") {
				n = 2
				rest = pastCondition(rest)
			}
			for ; n > 0; n-- {
				l := reLit.FindStringSubmatch(rest)
				if l == nil {
					break
				}
				if s, err := strconv.Unquote(l[1]); err == nil {
					add(s)
				}
				rest = rest[len(l[0]):]
			}
		}
	}
	scripts, _ := filepath.Glob("internal/web/static/*.js")
	for _, f := range scripts {
		b, err := os.ReadFile(f) // #nosec G304 -- GoTracker's own source files
		if err != nil {
			return nil, err
		}
		for _, t := range web.ScriptTexts(b) {
			add(t)
		}
	}
	err := filepath.WalkDir("internal", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		return goTexts(p, add)
	})
	if err != nil {
		return nil, err
	}
	for _, s := range web.BadgeTexts() {
		add(s)
	}
	for _, t := range core.AllTypes() {
		for _, s := range []string{t.Name, t.Singular, t.Verb, t.PlanLabel, t.DoneLabel, t.Unit, t.UnitShort, t.ConsumeWord, t.Key.RepeatedWord(), strings.ToLower(t.Unit), strings.TrimSuffix(strings.ToLower(t.Unit), "s")} {
			add(s)
		}
		for _, st := range core.Statuses {
			add(st.Label(t.Key))
		}
	}
	return texts, nil
}

// pastCondition skips the first argument of trn: "(eq .N 1) " or "$one ".
func pastCondition(s string) string {
	if !strings.HasPrefix(s, "(") {
		_, rest, _ := strings.Cut(s, " ")
		return rest
	}
	depth := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return s[i+1:]
			}
		}
	}
	return ""
}

// goTexts finds the messages in a Go file.
func goTexts(path string, add func(string)) error {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return err
	}
	marked := func(g *ast.CommentGroup) bool { return g != nil && strings.Contains(g.Text(), "i18n: text") }
	for _, d := range f.Decls {
		var body ast.Node = d
		var doc *ast.CommentGroup
		switch d := d.(type) {
		case *ast.GenDecl:
			doc = d.Doc
		case *ast.FuncDecl:
			doc = d.Doc
		}
		if marked(doc) {
			ast.Inspect(body, func(n ast.Node) bool {
				if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
					if s, _ := strconv.Unquote(l.Value); looksLikeText(s) {
						add(s)
					}
				}
				return true
			})
		}
		// what each variable of the function is given, for redirectMsg(w, r, to, msg, "")
		given := map[string][]ast.Expr{}
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for i, l := range n.Lhs {
						if id, ok := l.(*ast.Ident); ok {
							given[id.Name] = append(given[id.Name], n.Rhs[i])
						}
					}
				}
			case *ast.ValueSpec:
				for i, id := range n.Names {
					if i < len(n.Values) {
						given[id.Name] = append(given[id.Name], n.Values[i])
					}
				}
			}
			return true
		})
		message := func(e ast.Expr) {
			exprs := []ast.Expr{e}
			if id, ok := e.(*ast.Ident); ok {
				exprs = given[id.Name]
			}
			for _, e := range exprs {
				if s := pattern(e); s != "" {
					add(s)
				}
			}
		}
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				name := ""
				switch fn := n.Fun.(type) {
				case *ast.Ident:
					name = fn.Name
				case *ast.SelectorExpr:
					name = fn.Sel.Name
				}
				arg := map[string][]int{"redirectMsg": {3, 4}, "New": {0}, "Errorf": {0}, "page": {1}, "slowFirst": {2, 4}, "TText": {1}, "TMessage": {1}, "uiText": {0}, "tx": {0}, "tf": {0}, "say": {0}, "Logf": {0}, "SetCurrent": {0}, "Start": {1}}[name]
				if name == "New" && fmt.Sprint(exprName(n.Fun)) != "errors.New" {
					return true
				}
				for _, i := range arg {
					if i < len(n.Args) {
						message(n.Args[i])
					}
				}
			case *ast.KeyValueExpr:
				if l, ok := n.Key.(*ast.BasicLit); ok {
					switch l.Value {
					case `"error"`, `"msg"`, `"message"`, `"note"`:
						message(n.Value)
					}
				}
			}
			return true
		})
	}
	return nil
}

func exprName(e ast.Expr) string {
	if s, ok := e.(*ast.SelectorExpr); ok {
		if x, ok := s.X.(*ast.Ident); ok {
			return x.Name + "." + s.Sel.Name
		}
	}
	return ""
}

// pattern is the text an expression makes, with %s where a value goes.
func pattern(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			s, _ := strconv.Unquote(e.Value)
			return s
		}
	case *ast.ParenExpr:
		return pattern(e.X)
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return orValue(pattern(e.X)) + orValue(pattern(e.Y))
		}
	case *ast.CallExpr:
		switch exprName(e.Fun) {
		case "fmt.Sprintf", "fmt.Errorf":
			return pattern(e.Args[0])
		}
	}
	return ""
}

func orValue(s string) string {
	if s == "" {
		return "%s"
	}
	return s
}

var reCode = regexp.MustCompile(`^[\w./:#\-]*$|^[a-z]+(_[a-z]+)+|[<{]`)

// looksLikeText tells words from keys, paths and markup.
func looksLikeText(s string) bool {
	if len(s) < 2 || strings.ContainsAny(s, "<{\\") {
		return false
	}
	if c := s[0]; c >= 'A' && c <= 'Z' {
		return true
	}
	return !reCode.MatchString(s) && strings.Contains(s, " ")
}
