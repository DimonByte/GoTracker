package web_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// Finding a setting: names are short (no explanations in them), an explanation
// is searched all the same, and sites and accounts are found too.
func TestFindASetting(t *testing.T) {
	c, _, _ := newClient(t)
	find := func(q string) []struct{ Label, Where, URL string } {
		var out struct {
			Results []struct{ Label, Where, URL string }
		}
		if err := json.Unmarshal(c.do("GET", "/settings/find?q="+q, nil).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Results
	}
	for _, q := range []string{"trailer", "subtitle", "password", "komga", "bangumi", "e-reader", "contrast"} {
		r := find(q)
		if len(r) == 0 {
			t.Errorf("%q finds nothing", q)
		}
		for _, x := range r {
			if len(x.Label) > 90 || strings.Contains(x.Label, "{{") || strings.Contains(x.Where, "› ›") {
				t.Errorf("%q: %q in %q", q, x.Label, x.Where)
			}
		}
	}
	if r := find("komga"); len(r) > 0 && r[0].URL != "/data#acc-komga" {
		t.Error(r[0])
	}
}
