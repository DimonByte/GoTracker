package web_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// hugePNG is a small file whose header claims a w x h picture: decoding it
// for real would need gigabytes.
func hugePNG(w, h uint32) []byte {
	var b bytes.Buffer
	b.Write([]byte("\x89PNG\r\n\x1a\n"))
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6 // 8-bit RGBA
	_ = binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	b.Write(bytes.Repeat([]byte{0}, 64))
	return b.Bytes()
}

func TestHugeImageUploadRefused(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Movie, Title: "Bomb Test"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
	_ = st.UpdateEntry(e)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("csrf", c.csrf)
	_ = mw.WriteField("kind", "cover")
	fw, _ := mw.CreateFormFile("file", "big.png")
	_, _ = fw.Write(hugePNG(60000, 60000))
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/entry/"+itoa(e.ID)+"/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
	w := httptest.NewRecorder()
	c.srv.ServeHTTP(w, req)
	if loc, _ := url.QueryUnescape(w.Header().Get("Location")); !strings.Contains(loc, "too large") {
		t.Fatalf("a 60000x60000 picture should be refused: %d %q", w.Code, loc)
	}
	got, _ := st.GetEntry(u.ID, e.ID)
	if got.CustomCover != "" {
		t.Fatal("the picture was kept")
	}
}

// One address guessing passwords for many different names is stopped too.
func TestLoginLimitAcrossNames(t *testing.T) {
	_, st, _ := newClient(t)
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	try := func(name string) string {
		form := url.Values{"username": {name}, "password": {"wrong-password-1"}}
		req := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "203.0.113.9:5000"
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		loc, _ := url.QueryUnescape(w.Header().Get("Location"))
		return loc
	}
	for i := 0; i < 30; i++ {
		try("someone" + itoa(int64(i)))
	}
	if loc := try("rounder"); !strings.Contains(loc, "Too many") {
		t.Fatalf("after 30 failures from one address, the next try should be refused: %q", loc)
	}
}
