package web

import (
	"regexp"
	"strings"
)

// Video quality and dynamic range, read from file names ("Show S01E02
// 2160p HDR10 x265.mkv", "Movie.1080p.DV.mkv"), for the badges on hover cards.

var (
	reRes = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(4320p|8k|2160p|4k|uhd|1440p|1080[pi]|720p|576[pi]|480[pi]|360p)(?:[^a-z0-9]|$)`)
	reDV  = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(dv|dovi|dolby[ ._-]?vision)(?:[^a-z0-9]|$)`)
	reHDR = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(hdr10\+|hdr10plus|hdr10|hdr|hlg)(?:[^a-z0-9]|$)`)
)

var resRank = map[string]int{"360p": 1, "480p": 2, "480i": 2, "576p": 3, "576i": 3, "720p": 4, "1080i": 5, "1080p": 5, "1440p": 6, "2160p": 7, "4k": 7, "uhd": 7, "4320p": 8, "8k": 8}

// resLabel: what the badge says
func resLabel(r string) string {
	switch r {
	case "4320p", "8k":
		return "8K"
	case "2160p", "4k", "uhd":
		return "4K"
	case "1440p":
		return "1440p"
	case "1080p", "1080i":
		return "HD 1080p"
	case "720p":
		return "HD 720p"
	}
	return "SD " + r
}

// videoQuality returns the best resolution among the names ("4K", "HD
// 1080p"…) and their dynamic range ("Dolby Vision", "HDR10+", "HDR10",
// "HDR", "HLG", or "SDR" when a resolution is known and nothing says HDR).
func videoQuality(names []string) (quality, dynamic string) {
	best, rank := "", 0
	dvN, hdr := false, ""
	for _, n := range names {
		if m := reRes.FindStringSubmatch(n); m != nil {
			k := strings.ToLower(m[1])
			if resRank[k] > rank {
				best, rank = k, resRank[k]
			}
		}
		if reDV.MatchString(n) {
			dvN = true
		}
		if m := reHDR.FindStringSubmatch(n); m != nil && hdr == "" {
			switch v := strings.ToLower(m[1]); v {
			case "hdr10+", "hdr10plus":
				hdr = "HDR10+"
			case "hdr10":
				hdr = "HDR10"
			case "hlg":
				hdr = "HLG"
			default:
				hdr = "HDR"
			}
		}
	}
	if best != "" {
		quality = resLabel(best)
	}
	switch {
	case dvN:
		dynamic = "Dolby Vision"
	case hdr != "":
		dynamic = hdr
	case quality != "":
		dynamic = "SDR"
	}
	return quality, dynamic
}
