// Package cast plays videos on TVs and media players of the home network
// through UPnP AV / DLNA, which most smart TVs, Kodi, VLC and set-top boxes
// understand. The TV fetches the file from GoTracker itself.
//
// This is the one place besides media servers that talks to private addresses
// (see internal/meta/netguard.go). An address is only ever used when it
// answered the search from that very address, so nothing a person or a website
// sends can point it somewhere else.
package cast

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/meta"
)

// Device is a TV or player found on the network.
type Device struct {
	ID    string // its UPnP name (UDN)
	Name  string
	Model string
	IP    string

	control string // where AVTransport commands go
}

const (
	ssdpAddr   = "239.255.255.250:1900"
	avService  = "urn:schemas-upnp-org:service:AVTransport:1"
	maxDevices = 40
)

// private says whether an address is one of this computer or its network.
func private(ip net.IP) bool {
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

// Discover asks the network for players and waits wait for their answers.
func Discover(ctx context.Context, wait time.Duration) ([]Device, error) {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		where = map[string]string{} // description address → who sent it
		open  int
	)
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	to, err := net.ResolveUDPAddr("udp4", ssdpAddr)
	if err != nil {
		return nil, err
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: n.IP})
			if err != nil {
				continue
			}
			open++
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				for range 2 { // UDP: one may get lost
					_, _ = c.WriteToUDP([]byte("M-SEARCH * HTTP/1.1\r\nHOST: "+ssdpAddr+"\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: "+avService+"\r\n\r\n"), to)
				}
				_ = c.SetReadDeadline(time.Now().Add(wait))
				buf := make([]byte, 4096)
				for ctx.Err() == nil {
					k, from, err := c.ReadFromUDP(buf)
					if err != nil {
						return
					}
					if loc := location(buf[:k]); loc != "" && private(from.IP) {
						mu.Lock()
						if len(where) < maxDevices {
							where[loc] = from.IP.String()
						}
						mu.Unlock()
					}
				}
			}()
		}
	}
	if open == 0 {
		return nil, errors.New("this computer isn't on a home network")
	}
	wg.Wait()
	var out []Device
	seen := map[string]bool{}
	for loc, ip := range where {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			d, err := Describe(c, loc, ip)
			if err != nil {
				return
			}
			mu.Lock()
			if !seen[d.ID] {
				seen[d.ID] = true
				out = append(out, d)
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// location is the LOCATION line of an answer.
func location(b []byte) string {
	for _, l := range strings.Split(string(b), "\r\n") {
		if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "location") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type xmlDevice struct {
	Name     string `xml:"friendlyName"`
	Model    string `xml:"modelName"`
	UDN      string `xml:"UDN"`
	Services []struct {
		Type    string `xml:"serviceType"`
		Control string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []xmlDevice `xml:"deviceList>device"`
}

// Describe reads a device's description. loc must be on ip, the address the
// device answered from, and so must the address its commands go to.
func Describe(ctx context.Context, loc, ip string) (Device, error) {
	base, err := onDevice(loc, ip)
	if err != nil {
		return Device{}, err
	}
	b, err := send(ctx, http.MethodGet, base.String(), "", nil)
	if err != nil {
		return Device{}, err
	}
	var doc struct {
		Base   string    `xml:"URLBase"`
		Device xmlDevice `xml:"device"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil {
		return Device{}, err
	}
	if u, err := onDevice(doc.Base, ip); err == nil {
		base = u
	}
	var find func(d xmlDevice, depth int) (Device, bool)
	find = func(d xmlDevice, depth int) (Device, bool) {
		for _, s := range d.Services {
			if !strings.HasPrefix(s.Type, "urn:schemas-upnp-org:service:AVTransport:") {
				continue
			}
			ref, err := url.Parse(strings.TrimSpace(s.Control))
			if err != nil {
				continue
			}
			ctl, err := onDevice(base.ResolveReference(ref).String(), ip)
			if err != nil {
				continue
			}
			return Device{ID: short(d.UDN), Name: short(d.Name), Model: short(d.Model), IP: ip, control: ctl.String()}, true
		}
		if depth < 4 {
			for _, c := range d.Devices {
				if out, ok := find(c, depth+1); ok {
					return out, true
				}
			}
		}
		return Device{}, false
	}
	d, ok := find(doc.Device, 0)
	if !ok || d.ID == "" {
		return Device{}, errors.New("this device doesn't play videos")
	}
	if d.Name == "" {
		d.Name = d.IP
	}
	return d, nil
}

// send makes one request to a device through GoTracker's guarded client.
// (meta.Do is for websites: it waits between requests and repeats failed ones.)
func send(ctx context.Context, method, addr, body string, h http.Header) ([]byte, error) {
	req, err := http.NewRequestWithContext(meta.AllowLocal(ctx), method, addr, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range h {
		req.Header[k] = v // as written: some TVs want "SOAPAction" in these letters
	}
	req.Header.Set("User-Agent", meta.UserAgent)
	res, err := meta.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if err == nil && res.StatusCode != http.StatusOK {
		err = fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return b, err
}

// onDevice checks that an address is plain HTTP on the device itself.
func onDevice(raw, ip string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "http" || u.User != nil || u.Hostname() != ip || !private(net.ParseIP(ip)) {
		return nil, errors.New("not an address of this device")
	}
	return u, nil
}

func short(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return s
}

// do sends one AVTransport command and returns the answer's fields.
func (d Device) do(ctx context.Context, action string, args ...[2]string) (map[string]string, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + avService + `"><InstanceID>0</InstanceID>`)
	for _, a := range args {
		b.WriteString("<" + a[0] + ">" + html.EscapeString(a[1]) + "</" + a[0] + ">")
	}
	b.WriteString("</u:" + action + "></s:Body></s:Envelope>")
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := send(ctx, http.MethodPost, d.control, b.String(), http.Header{"Content-Type": {`text/xml; charset="utf-8"`}, "SOAPAction": {`"` + avService + "#" + action + `"`}})
	if err != nil {
		if errors.Is(err, meta.ErrOffline) {
			return nil, err
		}
		return nil, fmt.Errorf("%s didn't accept that. It may be off, or it can't play this kind of file", d.Name)
	}
	return fields(res), nil
}

// fields reads the simple elements of an answer.
func fields(b []byte) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(b))
	name := ""
	for {
		t, err := dec.Token()
		if err != nil {
			return out
		}
		switch t := t.(type) {
		case xml.StartElement:
			name = t.Name.Local
		case xml.CharData:
			if name != "" {
				out[name] += string(t)
			}
		case xml.EndElement:
			name = ""
		}
	}
}

// Play hands the device an address to play, from sec seconds on.
func (d Device) Play(ctx context.Context, addr, mime, title string, sec float64) error {
	info := `<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/"><item id="0" parentID="-1" restricted="1"><dc:title>` +
		html.EscapeString(title) + `</dc:title><upnp:class>object.item.videoItem.movie</upnp:class><res protocolInfo="http-get:*:` + html.EscapeString(mime) + ":" + ContentFeatures + `">` + html.EscapeString(addr) + `</res></item></DIDL-Lite>`
	_, _ = d.do(ctx, "Stop") // some TVs refuse a new video while one plays
	if _, err := d.do(ctx, "SetAVTransportURI", [2]string{"CurrentURI", addr}, [2]string{"CurrentURIMetaData", info}); err != nil {
		return err
	}
	if err := d.Resume(ctx); err != nil {
		return err
	}
	if sec < 5 {
		return nil
	}
	// a TV can only jump once it has started
	for range 10 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(700 * time.Millisecond):
		}
		if st, err := d.State(ctx); err == nil && st.Playing {
			break
		}
	}
	_ = d.Seek(ctx, sec) // one that can't starts at the beginning
	return nil
}

// ContentFeatures says that the file can be read from any byte.
const ContentFeatures = "DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000"

func (d Device) Resume(ctx context.Context) error {
	_, err := d.do(ctx, "Play", [2]string{"Speed", "1"})
	return err
}

func (d Device) Pause(ctx context.Context) error { _, err := d.do(ctx, "Pause"); return err }
func (d Device) Stop(ctx context.Context) error  { _, err := d.do(ctx, "Stop"); return err }

func (d Device) Seek(ctx context.Context, sec float64) error {
	_, err := d.do(ctx, "Seek", [2]string{"Unit", "REL_TIME"}, [2]string{"Target", clock(sec)})
	return err
}

// State is what a device is doing.
type State struct {
	Playing bool    `json:"playing"`
	Stopped bool    `json:"stopped"`
	Pos     float64 `json:"pos"`
	Length  float64 `json:"length"`
}

func (d Device) State(ctx context.Context) (State, error) {
	t, err := d.do(ctx, "GetTransportInfo")
	if err != nil {
		return State{}, err
	}
	p, err := d.do(ctx, "GetPositionInfo")
	if err != nil {
		return State{}, err
	}
	s := t["CurrentTransportState"]
	return State{Playing: s == "PLAYING", Stopped: s == "STOPPED" || s == "NO_MEDIA_PRESENT", Pos: seconds(p["RelTime"]), Length: seconds(p["TrackDuration"])}, nil
}

func clock(sec float64) string {
	t := int(max(0, sec))
	return fmt.Sprintf("%02d:%02d:%02d", t/3600, t/60%60, t%60)
}

func seconds(s string) float64 {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return 0
	}
	h, e1 := strconv.Atoi(parts[0])
	m, e2 := strconv.Atoi(parts[1])
	x, e3 := strconv.ParseFloat(parts[2], 64)
	if e1 != nil || e2 != nil || e3 != nil || h < 0 || m < 0 || x < 0 {
		return 0
	}
	return float64(h*3600+m*60) + x
}
