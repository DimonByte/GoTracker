package web

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// HTTPS (Admin → Server hosting).
//
// Off by default: on one computer there is nothing between the browser and
// GoTracker to listen in. When other devices connect, an admin can turn it on
// with a certificate GoTracker makes, or with their own. The choice is kept in
// <data folder>/tls/https.json, not in the database, because the unlock page
// of an encrypted database has to be served over HTTPS too.
//
// One port does both: the first byte of a connection says whether it is TLS.
// Plain HTTP keeps working on this computer (localhost), so nothing changes
// for whoever runs GoTracker; other devices are sent on to https://.

const (
	tlsDir  = "tls"
	tlsConf = "https.json"
	// what phones accept from a certificate someone installed by hand (Apple
	// refuses longer ones)
	madeCertDays = 820
)

type httpsChoice struct {
	Mode  string   `json:"mode"`            // "" off, "made", "own"
	Cert  string   `json:"cert,omitempty"`  // own: the files
	Key   string   `json:"key,omitempty"`   //
	Names []string `json:"names,omitempty"` // made: more names and addresses it is for
}

type httpsState struct {
	mu       sync.Mutex
	dir      string
	c        httpsChoice
	FromFlag bool // -tls-cert, -https or the environment decided
	cert     *tls.Certificate
	stamp    time.Time // the certificate file's time when it was read
	checked  time.Time
}

var httpsNow httpsState

// SetupHTTPS loads the choice. cert+key (own files) or made come from the
// command line or the environment, and win over the saved choice.
func SetupHTTPS(dataDir, cert, key string, made bool, names []string) error {
	h := &httpsNow
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dir = filepath.Join(filepath.Clean(dataDir), tlsDir)
	h.c, h.cert, h.FromFlag = httpsChoice{}, nil, false
	switch {
	case cert != "" || key != "":
		h.c, h.FromFlag = httpsChoice{Mode: "own", Cert: cert, Key: key}, true
	case made:
		h.c, h.FromFlag = httpsChoice{Mode: "made", Names: names}, true
	default:
		b, err := os.ReadFile(filepath.Join(h.dir, tlsConf)) // #nosec G304 -- GoTracker's own data folder
		if err != nil {
			return nil // never turned on
		}
		if err := json.Unmarshal(b, &h.c); err != nil {
			return err
		}
	}
	return h.load(false)
}

// HTTPSOn reports whether HTTPS is on.
func HTTPSOn() bool {
	httpsNow.mu.Lock()
	defer httpsNow.mu.Unlock()
	return httpsNow.cert != nil
}

func (h *httpsState) files() (cert, key string) {
	if h.c.Mode == "own" {
		return h.c.Cert, h.c.Key
	}
	return madeCertFiles(h.dir)
}

// madeCertFiles are where GoTracker's own certificate and its key are kept.
func madeCertFiles(dir string) (cert, key string) {
	return filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
}

// load reads the certificate, making GoTracker's own first when there is none,
// it runs out within a month, or fresh asks for a new one. h.mu is held.
func (h *httpsState) load(fresh bool) error {
	if h.c.Mode == "" {
		h.cert = nil
		return nil
	}
	cp, kp := h.files()
	if h.c.Mode == "made" {
		if old, err := readCert(cp, kp); fresh || err != nil || time.Until(old.Leaf.NotAfter) < 30*24*time.Hour {
			if err := makeCert(h.dir, h.c.Names); err != nil {
				h.cert = nil
				return err
			}
		}
	}
	c, err := readCert(cp, kp)
	if err != nil {
		h.cert = nil
		return err
	}
	h.cert, h.checked = c, time.Now()
	if fi, err := os.Stat(cp); err == nil {
		h.stamp = fi.ModTime()
	}
	return nil
}

func readCert(cert, key string) (*tls.Certificate, error) {
	c, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return nil, err
	}
	if c.Leaf == nil {
		if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err != nil {
			return nil, err
		}
	}
	return &c, nil
}

// current is the certificate to show, read again when its file changed (a
// certificate tool that renews it) or GoTracker's own is running out.
func (h *httpsState) current(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cert == nil {
		return nil, errors.New("HTTPS is off")
	}
	if time.Since(h.checked) > time.Minute {
		h.checked = time.Now()
		cp, _ := h.files()
		fi, err := os.Stat(cp)
		if (err == nil && !fi.ModTime().Equal(h.stamp)) || (h.c.Mode == "made" && time.Until(h.cert.Leaf.NotAfter) < 30*24*time.Hour) {
			old := h.cert
			if err := h.load(false); err != nil {
				log.Printf("https: keeping the certificate already loaded: %v", err)
				h.cert = old // half-written files: tried again in a minute
			}
		}
	}
	return h.cert, nil
}

// certNames are the names and addresses GoTracker's own certificate is for:
// this computer and its addresses on the network, plus what the admin added.
func certNames(more []string) (names []string, ips []net.IP) {
	add := func(v string) {
		v = strings.ToLower(strings.Trim(strings.TrimSpace(v), "[]."))
		if v == "" || len(v) > 253 {
			return
		}
		if ip := net.ParseIP(v); ip != nil {
			if !ip.IsUnspecified() && !slices.ContainsFunc(ips, ip.Equal) {
				ips = append(ips, ip)
			}
			return
		}
		for _, r := range v {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '.' {
				return
			}
		}
		if !slices.Contains(names, v) {
			names = append(names, v)
		}
	}
	add("localhost")
	add("127.0.0.1")
	add("::1")
	if n, err := os.Hostname(); err == nil {
		add(n)
		if !strings.Contains(n, ".") {
			add(n + ".local")
		}
	}
	for _, ip := range LANAddresses() {
		add(ip)
	}
	for _, m := range more {
		add(m)
	}
	return names, ips
}

// makeCert makes a certificate for this server. It is signed by an authority
// made for it alone, whose key is thrown away straight after: a device can
// trust that authority without anyone, GoTracker included, being able to make
// certificates for other websites with it. It is only ever written to
// GoTracker's own folder, never to a path someone typed.
func makeCert(dir string, more []string) error {
	certPath, keyPath := madeCertFiles(dir)
	names, ips := certNames(more)
	serial := func() *big.Int {
		n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
		return n.Add(n, big.NewInt(1))
	}
	from, to := time.Now().Add(-time.Hour), time.Now().AddDate(0, 0, madeCertDays)
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	ca := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: "GoTracker on " + host, Organization: []string{"GoTracker"}},
		NotBefore: from, NotAfter: to, IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leaf := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: names[0], Organization: []string{"GoTracker"}}, NotBefore: from, NotAfter: to,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, DNSNames: names, IPAddresses: ips}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	chain := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})...)
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return err
	}
	return os.WriteFile(certPath, chain, 0o600)
}

// ---------- one port for both ----------

// httpsListener hands http.Server a TLS connection when the visitor starts one.
type httpsListener struct {
	net.Listener
	conf  *tls.Config
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
	err   error
}

// firstByteWait is how long a new connection may stay silent.
const firstByteWait = 15 * time.Second

// HTTPSListener wraps the listener GoTracker serves on.
func HTTPSListener(ln net.Listener) net.Listener {
	l := &httpsListener{Listener: ln, conns: make(chan net.Conn), done: make(chan struct{}),
		conf: &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: httpsNow.current, NextProtos: []string{"h2", "http/1.1"}}}
	go l.run()
	return l
}

func (l *httpsListener) stop(err error) {
	l.once.Do(func() { l.err = err; close(l.done) })
}

func (l *httpsListener) run() {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			l.stop(err)
			return
		}
		go l.sort(c)
	}
}

// sort looks at the first byte of a connection: 22 starts a TLS handshake, and
// no HTTP request does.
func (l *httpsListener) sort(c net.Conn) {
	var b [1]byte
	_ = c.SetReadDeadline(time.Now().Add(firstByteWait))
	if _, err := io.ReadFull(c, b[:]); err != nil {
		_ = c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	var out net.Conn = &peekedConn{Conn: c, first: b[:]}
	if b[0] == 0x16 {
		if !HTTPSOn() {
			_ = c.Close()
			return
		}
		out = tls.Server(out, l.conf)
	}
	select {
	case l.conns <- out:
	case <-l.done:
		_ = c.Close()
	}
}

func (l *httpsListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, l.err
	}
}

func (l *httpsListener) Close() error {
	l.stop(net.ErrClosed)
	return l.Listener.Close()
}

// peekedConn gives back the byte sort read.
type peekedConn struct {
	net.Conn
	first []byte
}

func (c *peekedConn) Read(p []byte) (int, error) {
	if len(c.first) > 0 && len(p) > 0 {
		n := copy(p, c.first)
		c.first = c.first[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// ReadFrom keeps the system's own file-to-network copy for pictures and videos.
func (c *peekedConn) ReadFrom(r io.Reader) (int64, error) {
	if rf, ok := c.Conn.(io.ReaderFrom); ok {
		return rf.ReadFrom(r)
	}
	return io.Copy(struct{ io.Writer }{c.Conn}, r)
}

// ToHTTPS sends other devices on from http:// to https:// while HTTPS is on.
// The authority's certificate stays reachable: a phone needs it before it can
// trust the https:// address.
func ToHTTPS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil || !HTTPSOn() || isHTTPS(r) || r.URL.Path == "/gotracker-ca.crt" || castPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
				next.ServeHTTP(w, r)
				return
			}
		}
		secHeaders(w)
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusTemporaryRedirect) // #nosec G710 -- the same address the visitor asked for, over HTTPS
	})
}

// ---------- the Admin page ----------

type httpsInfo struct {
	Mode, Cert, Key string
	On, FromFlag    bool
	Names           string   // what the admin added
	For             []string // what the certificate is for
	Missing         []string // this computer's addresses it isn't for
	Until           time.Time
	Print           string // SHA-256 of the authority, to compare on the phone
	Err             string
}

func httpsView() httpsInfo {
	h := &httpsNow
	h.mu.Lock()
	defer h.mu.Unlock()
	v := httpsInfo{Mode: h.c.Mode, Cert: h.c.Cert, Key: h.c.Key, On: h.cert != nil, FromFlag: h.FromFlag, Names: strings.Join(h.c.Names, ", ")}
	if h.c.Mode != "" && h.cert == nil {
		v.Err = "The certificate couldn't be loaded, so HTTPS is off."
	}
	if h.cert != nil {
		leaf := h.cert.Leaf
		v.Until = leaf.NotAfter
		v.For = append(v.For, leaf.DNSNames...)
		for _, ip := range leaf.IPAddresses {
			v.For = append(v.For, ip.String())
		}
		for _, a := range LANAddresses() {
			if leaf.VerifyHostname(a) != nil {
				v.Missing = append(v.Missing, a)
			}
		}
		if h.c.Mode == "made" && len(h.cert.Certificate) > 1 {
			sum := sha256.Sum256(h.cert.Certificate[1])
			v.Print = strings.ToUpper(hex.EncodeToString(sum[:]))
		}
	}
	return v
}

// adminHTTPS: POST /admin/https — turn HTTPS on or off, or make a new certificate.
func (s *Server) adminHTTPS(w http.ResponseWriter, r *http.Request) {
	const back = "/admin#devices"
	h := &httpsNow
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.FromFlag {
		redirectMsg(w, r, back, "", "HTTPS was set with a start option or an environment variable, so change it there.")
		return
	}
	old, oldCert := h.c, h.cert
	c := httpsChoice{Mode: r.FormValue("https")}
	fresh := false
	msg := "HTTPS is off"
	switch c.Mode {
	case "":
	case "made":
		for _, n := range strings.FieldsFunc(r.FormValue("names"), func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '\n' }) {
			if len(c.Names) < 20 {
				c.Names = append(c.Names, n)
			}
		}
		fresh = r.FormValue("renew") == "1" || !slices.Equal(c.Names, old.Names)
		msg = "HTTPS is on. Other devices are sent to https:// from now on"
	case "own":
		var okCert, okKey bool
		c.Cert, okCert = localFile(r.FormValue("cert"))
		c.Key, okKey = localFile(r.FormValue("key"))
		if !okCert || !okKey || strings.Contains(c.Cert, "..") || strings.Contains(c.Key, "..") {
			redirectMsg(w, r, back, "", "Give the full paths of the certificate and key files.")
			return
		}
		msg = "HTTPS is on with your certificate. Other devices are sent to https:// from now on"
	default:
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	h.c = c
	err := h.load(fresh)
	if err == nil {
		b, _ := json.Marshal(c)
		if err = os.MkdirAll(h.dir, 0o700); err == nil {
			err = os.WriteFile(filepath.Join(h.dir, tlsConf), b, 0o600)
		}
	}
	if err != nil {
		h.c, h.cert = old, oldCert
		redirectMsg(w, r, back, "", "HTTPS wasn't changed: "+err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: s.currentUser(r).ID, Action: "settings", Source: "admin", Detail: "HTTPS: " + map[string]string{"": "off", "made": "GoTracker's certificate", "own": "own certificate"}[c.Mode]})
	redirectMsg(w, r, back, msg, "")
}

// caDownload: GET /gotracker-ca.crt — the authority of GoTracker's own
// certificate, for a phone or computer to trust. It holds no secret (every
// visitor gets it with the connection), so no sign-in is asked.
func (s *Server) caDownload(w http.ResponseWriter, r *http.Request) {
	h := &httpsNow
	h.mu.Lock()
	var ca []byte
	if h.c.Mode == "made" && h.cert != nil && len(h.cert.Certificate) > 1 {
		ca = h.cert.Certificate[1]
	}
	h.mu.Unlock()
	if ca == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="gotracker-ca.crt"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(w, bytes.NewReader(ca))
}
