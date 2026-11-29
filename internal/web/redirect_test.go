package web

import "testing"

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
		if got := localPath(in); got != want {
			t.Errorf("localPath(%q) = %q, want %q", in, got, want)
		}
	}
}
