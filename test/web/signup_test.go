package web_test

import (
	"net/url"
	"strings"
	"testing"
)

// Accounts are made by admins only: the sign-in page has no sign-up, and the
// old /register address makes nothing, even with the old switch still set.
func TestNoSignUpFromLoginPage(t *testing.T) {
	c, st, _ := newClient(t)
	_ = st.SetSetting("allow_registration", "1")
	if b := c.do("GET", "/login", nil).Body.String(); strings.Contains(b, `href="/register"`) {
		t.Error("the sign-in page still links to sign-up")
	}
	if rec := c.do("GET", "/register", nil); rec.Code != 303 || !strings.HasPrefix(rec.Header().Get("Location"), "/login") {
		t.Errorf("GET /register: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	c.do("POST", "/register", url.Values{"username": {"newcomer"}, "password": {"password123"}, "password2": {"password123"}})
	if u, _ := st.GetUserByName("newcomer"); u != nil {
		t.Fatal("an account was made from /register")
	}
}
