package web

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Every route a limit names exists, so a renamed route can't silently lose its
// check, and everything under a file's address belongs to "play" or is listed
// here as harmless.
func TestLimitRoutesExist(t *testing.T) {
	b, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, m := range regexp.MustCompile(`"((?:GET|POST|PUT|PATCH|DELETE) /[^"]*)"`).FindAllStringSubmatch(string(b), -1) {
		have[m[1]] = true
	}
	for p := range limitRoutes {
		if !have[p] {
			t.Errorf("%q is limited but isn't a route", p)
		}
	}
	harmless := map[string]bool{"GET /media/{id}/{n}/info": true, "GET /media/{id}/{n}/thumb": true} // facts about a file, and a small picture
	for p := range have {
		if _, path, _ := strings.Cut(p, " "); strings.HasPrefix(path, "/media/{id}/{n}") && limitRoutes[p] == "" && !harmless[p] {
			t.Errorf("%q serves a file but has no limit", p)
		}
	}
}
