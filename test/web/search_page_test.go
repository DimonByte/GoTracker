package web_test

import (
	"strings"
	"testing"
)

// The search page: every library can be searched with the same words, a site
// chosen for another library is dropped, and what was typed is only ever text.
func TestSearchPage(t *testing.T) {
	c, _, _ := newClient(t)
	b := c.do("GET", "/search?type=book&provider=tvmaze&q=%3Cimg+src%3Dx%3E", nil).Body.String()
	for _, want := range []string{`name="type" value="movie"`, `name="type" value="book" aria-current="true"`, `“&lt;img src=x&gt;”`} {
		if !strings.Contains(b, want) {
			t.Errorf("no %s", want)
		}
	}
	if strings.Contains(b, "<img src=x>") {
		t.Error("the search words are in the page as HTML")
	}
	if strings.Contains(b, "/search/results?type=book&amp;q=%3cimg%20src%3dx%3e&amp;provider=tvmaze") {
		t.Error("a site of another library is asked")
	}
}
