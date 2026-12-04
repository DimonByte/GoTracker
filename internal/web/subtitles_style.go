package web

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Styled subtitles: the colours, bold, italic and underline of .ass/.ssa and
// .srt subtitles are kept as WebVTT markup. A colour becomes the class
// gt-RRGGBB (<c.gt-ff0000>…</c>); the player adds a ::cue rule for each class
// it finds. White is left out so the viewer's own text colour applies.

// assStyle is what GoTracker keeps of an ASS style.
type assStyle struct {
	color           string // rrggbb ("" = default)
	bold, ital, und bool
}

// assColor reads an ASS colour (&HAABBGGRR&, &HBBGGRR or a decimal number in
// old .ssa files) as rrggbb.
func assColor(v string) string {
	v = strings.TrimSpace(v)
	var n uint64
	var err error
	if strings.HasPrefix(strings.ToUpper(v), "&H") {
		n, err = strconv.ParseUint(strings.Trim(v[2:], "&H"), 16, 64)
	} else {
		n, err = strconv.ParseUint(v, 10, 64)
	}
	if err != nil {
		return ""
	}
	r, g, b := n&0xff, n>>8&0xff, n>>16&0xff
	return fmt.Sprintf("%02x%02x%02x", r, g, b)
}

func assFlag(v string) bool {
	v = strings.TrimSpace(v)
	return v != "" && v != "0"
}

// parseAssStyle reads one "Style:" line with the section's format.
func parseAssStyle(line string, format []string) (string, assStyle) {
	parts := strings.Split(strings.TrimSpace(strings.TrimPrefix(line, "Style:")), ",")
	var name string
	var st assStyle
	for i, f := range format {
		if i >= len(parts) {
			break
		}
		switch f {
		case "name":
			name = strings.TrimSpace(parts[i])
		case "primarycolour", "primarycolor":
			st.color = assColor(parts[i])
		case "bold":
			st.bold = assFlag(parts[i])
		case "italic":
			st.ital = assFlag(parts[i])
		case "underline":
			st.und = assFlag(parts[i])
		}
	}
	return name, st
}

var (
	assOverride = regexp.MustCompile(`\{([^}]*)\}`)
	assTagRe    = regexp.MustCompile(`\\(1c|c|b|i|u|r)([^\\]*)`)
)

// vttEscape makes plain text safe inside a WebVTT cue.
var vttEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// assText turns an ASS dialogue text into WebVTT cue text, keeping colour,
// bold, italic and underline from its style and override tags.
func assText(text string, base assStyle, styles map[string]assStyle) string {
	nl := strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ")
	cur := base
	var b strings.Builder
	emit := func(s string) {
		s = nl.Replace(s)
		if s == "" {
			return
		}
		s = vttEscape.Replace(s)
		open, closing := "", ""
		if cur.color != "" && cur.color != "ffffff" {
			open += "<c.gt-" + cur.color + ">"
			closing = "</c>" + closing
		}
		if cur.bold {
			open += "<b>"
			closing = "</b>" + closing
		}
		if cur.ital {
			open += "<i>"
			closing = "</i>" + closing
		}
		if cur.und {
			open += "<u>"
			closing = "</u>" + closing
		}
		b.WriteString(open + s + closing)
	}
	last := 0
	for _, m := range assOverride.FindAllStringSubmatchIndex(text, -1) {
		emit(text[last:m[0]])
		last = m[1]
		for _, t := range assTagRe.FindAllStringSubmatch(text[m[2]:m[3]], -1) {
			arg := strings.TrimSpace(t[2])
			switch t[1] {
			case "c", "1c":
				if arg == "" {
					cur.color = base.color
				} else {
					cur.color = assColor(arg)
				}
			case "b":
				if arg == "" {
					cur.bold = base.bold
				} else {
					n, _ := strconv.Atoi(arg)
					cur.bold = n == 1 || n >= 600
				}
			case "i":
				cur.ital = arg == "1" || (arg == "" && base.ital)
			case "u":
				cur.und = arg == "1" || (arg == "" && base.und)
			case "r":
				if st, ok := styles[arg]; ok && arg != "" {
					cur = st
				} else {
					cur = base
				}
			}
		}
	}
	emit(text[last:])
	out := strings.TrimSpace(b.String())
	for strings.Contains(out, "\n\n") { // a blank line would end the cue
		out = strings.ReplaceAll(out, "\n\n", "\n")
	}
	return out
}

var (
	srtFont     = regexp.MustCompile(`(?i)<font\s+[^>]*color\s*=\s*["']?\s*(#?[0-9a-z]+)["']?[^>]*>`)
	srtFontEnd  = regexp.MustCompile(`(?i)</font\s*>`)
	srtAssTag   = regexp.MustCompile(`\{\\[^}]*\}`)
	srtNamedCol = map[string]string{"white": "ffffff", "black": "000000", "red": "ff0000", "green": "008000", "lime": "00ff00", "blue": "0000ff",
		"yellow": "ffff00", "cyan": "00ffff", "aqua": "00ffff", "magenta": "ff00ff", "fuchsia": "ff00ff", "orange": "ffa500", "purple": "800080",
		"pink": "ffc0cb", "gray": "808080", "grey": "808080", "silver": "c0c0c0", "gold": "ffd700", "brown": "a52a2a", "navy": "000080", "teal": "008080"}
	hex6 = regexp.MustCompile(`^[0-9a-f]{6}$`)
)

// SrtStyled turns the <font color> tags of an .srt file into WebVTT classes
// (other font tags are dropped) and removes ASS-style {\an8} tags; <b>, <i>
// and <u> are already WebVTT.
func SrtStyled(txt string) string {
	txt = srtAssTag.ReplaceAllString(txt, "")
	// a </font> closes whatever the last <font> opened
	var b strings.Builder
	var stack []bool // true = opened a <c>
	i := 0
	for i < len(txt) {
		rest := txt[i:]
		if m := srtFont.FindStringSubmatchIndex(rest); m != nil && m[0] == 0 {
			col := strings.ToLower(strings.TrimPrefix(rest[m[2]:m[3]], "#"))
			if n, ok := srtNamedCol[col]; ok {
				col = n
			}
			if len(col) == 3 {
				col = string([]byte{col[0], col[0], col[1], col[1], col[2], col[2]})
			}
			if hex6.MatchString(col) && col != "ffffff" {
				b.WriteString("<c.gt-" + col + ">")
				stack = append(stack, true)
			} else {
				stack = append(stack, false)
			}
			i += m[1]
			continue
		}
		if m := srtFontEnd.FindStringIndex(rest); m != nil && m[0] == 0 {
			if n := len(stack); n > 0 {
				if stack[n-1] {
					b.WriteString("</c>")
				}
				stack = stack[:n-1]
			}
			i += m[1]
			continue
		}
		if strings.HasPrefix(rest, "<font") || strings.HasPrefix(rest, "<FONT") { // a font tag without a colour
			if j := strings.IndexByte(rest, '>'); j > 0 {
				stack = append(stack, false)
				i += j + 1
				continue
			}
		}
		if rest[0] == '\n' && len(stack) > 0 && strings.HasPrefix(rest, "\n\n") { // the cue ended: close what's open
			for n := len(stack) - 1; n >= 0; n-- {
				if stack[n] {
					b.WriteString("</c>")
				}
			}
			stack = nil
		}
		b.WriteByte(rest[0])
		i++
	}
	return b.String()
}
