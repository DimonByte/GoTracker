package web

import (
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"
)

// LicenseText is GoTracker's own licence (the LICENSE file), and
// ThirdPartyText is THIRD_PARTY_LICENSES.txt; main embeds both.
var LicenseText, ThirdPartyText string

// thirdParty is one module from THIRD_PARTY_LICENSES.txt.
type thirdParty struct {
	Name, Version, Licence, Source, Text string
}

// parseThirdParty splits THIRD_PARTY_LICENSES.txt into its modules.
func parseThirdParty(s string) []thirdParty {
	const bar = "================================================================================"
	const sub = "--------------------------------------------------------------------------------"
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []thirdParty
	for i, part := range strings.Split(s, bar+"\n") {
		if i == 0 {
			continue // the introduction
		}
		head, text, ok := strings.Cut(part, sub+"\n")
		if !ok {
			continue
		}
		var tp thirdParty
		for _, line := range strings.Split(head, "\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch k {
			case "Module":
				tp.Name = v
				if i := strings.LastIndex(v, " v"); i > 0 && !strings.Contains(v[i+2:], " ") {
					tp.Name, tp.Version = v[:i], v[i+1:]
				}
			case "Licence":
				tp.Licence = v
			case "Source":
				tp.Source = v
			}
		}
		tp.Text = strings.TrimSpace(text)
		if tp.Name != "" {
			out = append(out, tp)
		}
	}
	return out
}

// aboutPage shows the version, GoTracker's licence and every third-party
// module with its licence (GET /about).
func (s *Server) aboutPage(w http.ResponseWriter, r *http.Request) {
	mods := parseThirdParty(ThirdPartyText)
	// the exact versions compiled into this program
	versions := map[string]string{}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			v := d.Version
			if d.Replace != nil && d.Replace.Version != "" {
				v = d.Replace.Version
			}
			versions[d.Path] = v
		}
	}
	kinds := map[string]int{}
	for i, m := range mods {
		kinds[m.Licence]++
		if v := versions[m.Name]; v != "" && mods[i].Version == "" {
			mods[i].Version = v
		}
	}
	s.render(w, "about", s.page(r, "About", "about", map[string]any{
		"Version": Version, "Repo": UpdateRepo, "GoVersion": runtime.Version(), "Platform": runtime.GOOS + "/" + runtime.GOARCH,
		"License": strings.TrimSpace(LicenseText), "Modules": mods, "Kinds": kinds, "Services": dataServices,
	}))
}

// aboutLicenses serves the full THIRD_PARTY_LICENSES.txt (GET /about/licenses.txt).
func (s *Server) aboutLicenses(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if ThirdPartyText == "" {
		_, _ = w.Write([]byte("THIRD_PARTY_LICENSES.txt is not included in this build.\n"))
		return
	}
	_, _ = w.Write([]byte(ThirdPartyText))
}
