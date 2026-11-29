package web_test

import (
	. "gotracker/internal/web"
	"testing"
)

func TestLocalPath(t *testing.T) {
	cases := map[string]string{
		"/library/anime?status=current": "/library/anime?status=current",
		"/settings#appearance":          "/settings#appearance",
		"https://evil.example/phish":    "/phish",
		"//evil.example":                "/",
		"/\\evil.example":               "/",
		"javascript:alert(1)":           "/",
		"":                              "/",
		"http://localhost:8085/entry/2": "/entry/2",
		"/entry/2?ok=Saved&err=":        "/entry/2?ok=Saved&err=",
	}
	for in, want := range cases {
		if got := LocalPath(in); got != want {
			t.Errorf("LocalPath(%q) = %q, want %q", in, got, want)
		}
	}
}
