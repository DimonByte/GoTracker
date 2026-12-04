package web

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// MatchNamedSubs adds the subtitle files from anywhere under the entry's
// folder whose name is the video's name, optionally followed by a language
// ("Show S01E02.srt", "Show S01E02.en.srt", "Show S01E02 [English].ass"),
// even when they aren't next to the video or in a Subs folder.
func MatchNamedSubs(video string, have, all []string) []string {
	base := strings.ToLower(strings.TrimSuffix(video, filepath.Ext(video)))
	seen := map[string]bool{}
	for _, p := range have {
		seen[p] = true
	}
	out := have
	for _, p := range all {
		if seen[p] || len(out) >= 30 {
			continue
		}
		n := strings.ToLower(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
		if n == base || (strings.HasPrefix(n, base) && strings.ContainsRune(". _-[(", rune(n[len(base)]))) {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return subRank(out[i]) < subRank(out[j]) })
	return out
}

// AssToVTT turns an ASS / SSA subtitle file into WebVTT, which browsers can
// show: the dialogue lines with their times, keeping colours, bold, italic
// and underline (see subtitles_style.go); positions and effects are dropped.
func AssToVTT(txt string) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	format := []string{"layer", "start", "end", "style", "name", "marginl", "marginr", "marginv", "effect", "text"}
	inEvents, inStyles := false, false
	styleFormat := []string{"name", "fontname", "fontsize", "primarycolour", "secondarycolour", "outlinecolour", "backcolour", "bold", "italic", "underline"}
	styles := map[string]assStyle{}
	for _, line := range strings.Split(strings.ReplaceAll(txt, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEvents = strings.EqualFold(line, "[Events]")
			inStyles = strings.Contains(strings.ToLower(line), "styles]")
			continue
		}
		if inStyles {
			if strings.HasPrefix(line, "Format:") {
				styleFormat = nil
				for _, f := range strings.Split(strings.TrimPrefix(line, "Format:"), ",") {
					styleFormat = append(styleFormat, strings.ToLower(strings.TrimSpace(f)))
				}
			} else if strings.HasPrefix(line, "Style:") {
				if name, st := parseAssStyle(line, styleFormat); name != "" {
					styles[name] = st
				}
			}
			continue
		}
		if !inEvents {
			continue
		}
		if strings.HasPrefix(line, "Format:") {
			format = nil
			for _, f := range strings.Split(strings.TrimPrefix(line, "Format:"), ",") {
				format = append(format, strings.ToLower(strings.TrimSpace(f)))
			}
			continue
		}
		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(line, "Dialogue:")), ",", len(format))
		if len(parts) < len(format) {
			continue
		}
		var start, end, text, style string
		for i, f := range format {
			switch f {
			case "start":
				start = parts[i]
			case "end":
				end = parts[i]
			case "text":
				text = parts[i]
			case "style":
				style = strings.TrimPrefix(strings.TrimSpace(parts[i]), "*")
			}
		}
		base, ok := styles[style]
		if !ok {
			base = styles["Default"]
		}
		text = assText(text, base, styles)
		if text == "" {
			continue
		}
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n", assTime(start), assTime(end), text)
	}
	return b.String()
}

// assTime turns "0:01:02.34" into "00:01:02.340".
func assTime(t string) string {
	var h, m int
	var sec float64
	if _, err := fmt.Sscanf(strings.TrimSpace(t), "%d:%d:%f", &h, &m, &sec); err != nil {
		return "00:00:00.000"
	}
	return fmt.Sprintf("%02d:%02d:%06.3f", h, m, sec)
}
