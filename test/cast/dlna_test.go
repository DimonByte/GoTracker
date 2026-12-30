package cast_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gotracker/internal/cast"
)

// tv is a pretend TV that notes what it is told.
type tv struct {
	mu   sync.Mutex
	said []string
	body []string
}

func (t *tv) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/desc.xml" {
		_, _ = io.WriteString(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><friendlyName>Living room</friendlyName><UDN>uuid:root</UDN>
<deviceList><device><friendlyName>Living room TV</friendlyName><modelName>Model 1</modelName><UDN>uuid:tv</UDN><serviceList>
<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><controlURL>/control</controlURL></service></serviceList></device></deviceList></device></root>`)
		return
	}
	b, _ := io.ReadAll(r.Body)
	_, act, _ := strings.Cut(strings.Trim(r.Header["Soapaction"][0], `"`), "#")
	t.mu.Lock()
	t.said, t.body = append(t.said, act), append(t.body, string(b))
	t.mu.Unlock()
	in := ""
	switch act {
	case "GetTransportInfo":
		in = "<CurrentTransportState>PLAYING</CurrentTransportState>"
	case "GetPositionInfo":
		in = "<TrackDuration>1:30:00</TrackDuration><RelTime>0:02:05.500</RelTime>"
	}
	_, _ = fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:%sResponse xmlns:u="x">%s</u:%sResponse></s:Body></s:Envelope>`, act, in, act)
}

func TestCastToTV(t *testing.T) {
	d := &tv{}
	srv := httptest.NewServer(d)
	defer srv.Close()
	ctx := context.Background()
	dev, err := cast.Describe(ctx, srv.URL+"/desc.xml", "127.0.0.1")
	if err != nil || dev.Name != "Living room TV" || dev.ID != "uuid:tv" {
		t.Fatal(dev, err)
	}
	if err := dev.Play(ctx, "http://127.0.0.1/a?b=1&c=2", "video/mp4", "Tom & <Jerry>", 65); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(d.said, " "); got != "Stop SetAVTransportURI Play GetTransportInfo GetPositionInfo Seek" {
		t.Error(got)
	}
	if !strings.Contains(d.body[1], "<CurrentURI>http://127.0.0.1/a?b=1&amp;c=2</CurrentURI>") || strings.Contains(d.body[1], "<Jerry>") {
		t.Error(d.body[1])
	}
	if !strings.Contains(d.body[5], "<Target>00:01:05</Target>") {
		t.Error(d.body[5])
	}
	st, err := dev.State(ctx)
	if err != nil || !st.Playing || st.Pos != 125.5 || st.Length != 5400 {
		t.Error(st, err)
	}
}

// A device only gets to name addresses on itself.
func TestCastStaysOnTheDevice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<root><device><UDN>u</UDN><serviceList><service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><controlURL>http://192.168.1.1/reboot</controlURL></service></serviceList></device></root>`)
	}))
	defer srv.Close()
	ctx := context.Background()
	if d, err := cast.Describe(ctx, srv.URL, "127.0.0.1"); err == nil {
		t.Error("control address on another machine accepted", d)
	}
	for _, c := range [][2]string{{"http://192.168.1.1/d.xml", "192.168.1.9"}, {"http://8.8.8.8/d.xml", "8.8.8.8"}, {"file:///etc/passwd", "192.168.1.9"}, {"https://192.168.1.9/", "192.168.1.9"}} {
		if _, err := cast.Describe(ctx, c[0], c[1]); err == nil {
			t.Error("accepted", c)
		}
	}
}
