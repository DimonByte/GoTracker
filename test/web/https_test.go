package web_test

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	. "gotracker/internal/web"
)

// One port answers both; the made certificate holds once its authority is trusted.
func TestHTTPSSamePort(t *testing.T) {
	c, st, _ := newClient(t)
	if err := SetupHTTPS(st.DataDir, "", "", false, nil); err != nil || HTTPSOn() {
		t.Fatalf("HTTPS should start off: %v", err)
	}
	t.Cleanup(func() { _ = SetupHTTPS(t.TempDir(), "", "", false, nil) })
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: ToHTTPS(c.srv), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(HTTPSListener(raw)) }()
	defer srv.Close()
	addr := raw.Addr().String()
	get := func(cl *http.Client, u string) (string, error) {
		r, err := cl.Get(u)
		if err != nil {
			return "", err
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b), nil
	}
	plain := &http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}
	if b, err := get(plain, "http://"+addr+"/ping"); err != nil || b != "ok" {
		t.Fatalf("plain HTTP: %q %v", b, err)
	}
	if _, err := get(plain, "https://"+addr+"/ping"); err == nil {
		t.Fatal("HTTPS answered while it is off")
	}

	if w := c.do("POST", "/admin/https", url.Values{"https": {"made"}, "names": {"tracker.home, 10.1.2.3, bad/name"}}); w.Code >= 400 || !HTTPSOn() {
		t.Fatalf("turning it on: %d %s", w.Code, w.Body)
	}
	der, err := get(plain, "http://"+addr+"/gotracker-ca.crt")
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate([]byte(der))
	if err != nil || !ca.IsCA {
		t.Fatalf("not an authority: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	safe := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}, Timeout: 10 * time.Second}
	if b, err := get(safe, "https://"+addr+"/ping"); err != nil || b != "ok" {
		t.Fatalf("HTTPS with the authority trusted: %q %v", b, err)
	}
	if b, err := get(plain, "http://"+addr+"/ping"); err != nil || b != "ok" {
		t.Fatalf("plain HTTP on this computer stopped: %q %v", b, err)
	}
	for _, name := range []string{"tracker.home", "10.1.2.3"} {
		cn, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: pool, ServerName: name})
		if err != nil {
			t.Errorf("not for %s: %v", name, err)
			continue
		}
		_ = cn.Close()
	}
	page := c.do("GET", "/admin", nil).Body.String()
	if !strings.Contains(page, "tracker.home") || strings.Contains(page, "PRIVATE KEY") {
		t.Error("the page should say what the certificate is for, and never show the key")
	}

	// a restart keeps the choice and the certificate
	if err := SetupHTTPS(st.DataDir, "", "", false, nil); err != nil || !HTTPSOn() {
		t.Fatalf("after a restart: %v", err)
	}
	if b, err := get(safe, "https://"+addr+"/ping"); err != nil || b != "ok" {
		t.Fatalf("the certificate changed on restart: %v", err)
	}
	c.do("POST", "/admin/https", url.Values{"https": {""}})
	if HTTPSOn() {
		t.Error("still on")
	}
}

// Other devices are sent to https://, with the path kept; a proxy's HTTPS and
// this computer aren't.
func TestToHTTPSRedirect(t *testing.T) {
	if err := SetupHTTPS(t.TempDir(), "", "", true, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = SetupHTTPS(t.TempDir(), "", "", false, nil) })
	h := ToHTTPS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("in")) }))
	try := func(from, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr, r.Host = from, "192.168.1.20:8085"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := try("192.168.1.9:5000", "/library/anime?q=a"); w.Code != 307 || w.Header().Get("Location") != "https://192.168.1.20:8085/library/anime?q=a" {
		t.Errorf("%d %s", w.Code, w.Header().Get("Location"))
	}
	if w := try("127.0.0.1:5000", "/"); w.Code != 200 {
		t.Errorf("this computer: %d", w.Code)
	}
}

// A wrong certificate path changes nothing.
func TestHTTPSOwnFilesMissing(t *testing.T) {
	c, st, _ := newClient(t)
	_ = SetupHTTPS(st.DataDir, "", "", false, nil)
	w := c.do("POST", "/admin/https", url.Values{"https": {"own"}, "cert": {st.DataDir + "/no.pem"}, "key": {st.DataDir + "/no.key"}})
	if HTTPSOn() || !strings.Contains(w.Header().Get("Location")+w.Body.String(), "err") {
		t.Errorf("accepted files that aren't there: %d %s", w.Code, w.Header().Get("Location"))
	}
}
