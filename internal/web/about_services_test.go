package web

import "testing"

func TestServicesOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range dataServices {
		if seen[d.Name] {
			t.Error(d.Name, "is listed twice")
		}
		seen[d.Name] = true
	}
}
