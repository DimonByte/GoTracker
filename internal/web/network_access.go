package web

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Server hosting (Admin → Server hosting).
//
// GoTracker normally only answers on this computer (127.0.0.1). An admin can
// let other devices on the same network (a phone on the home Wi-Fi) open it
// too: the address to listen on is kept in <data folder>/listen.txt and used
// from the next start (a -addr flag or GOTRACKER_ADDR still wins).

const listenFile = "listen.txt"

var (
	// ListenAddr is the address GoTracker is listening on (set by main).
	ListenAddr string
	// AddrFromFlag is true when -addr or GOTRACKER_ADDR chose the address, so
	// the page can't change it.
	AddrFromFlag bool
)

// SavedListenAddr returns the address saved in the data folder, if any.
func SavedListenAddr(dataDir string) string {
	b, err := os.ReadFile(filepath.Join(filepath.Clean(dataDir), listenFile)) // #nosec G304 -- GoTracker's own data folder
	if err != nil {
		return ""
	}
	a := strings.TrimSpace(string(b))
	if _, _, err := net.SplitHostPort(a); err != nil {
		return ""
	}
	return a
}

// listensOnNetwork reports whether other devices can reach this address.
func listensOnNetwork(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "" {
		return true
	}
	if host == "localhost" {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && !ip.IsLoopback()
}

func listenPort(addr string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
		return p
	}
	return "8085"
}

// LANAddresses lists this computer's private network addresses (192.168.x.x,
// 10.x.x.x …), the ones a phone on the same Wi-Fi can use.
func LANAddresses() []string {
	var out []string
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, it := range ifs {
		if it.Flags&net.FlagUp == 0 || it.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := it.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || !ipn.IP.IsPrivate() {
				continue
			}
			out = append(out, ipn.IP.String())
		}
	}
	return out
}

type networkInfo struct {
	Addr, Port   string
	OnNetwork    bool
	FromFlag     bool
	Saved        string
	SavedNetwork bool
	Pending      bool // the saved choice differs from what is running: restart needed
	URLs         []string
	OS           string
}

func (s *Server) networkInfo() networkInfo {
	n := networkInfo{Addr: ListenAddr, Port: listenPort(ListenAddr), OnNetwork: listensOnNetwork(ListenAddr), FromFlag: AddrFromFlag,
		Saved: SavedListenAddr(s.Store.DataDir), OS: runtimeOS()}
	n.SavedNetwork = n.Saved != "" && listensOnNetwork(n.Saved)
	n.Pending = !n.FromFlag && n.Saved != "" && n.Saved != ListenAddr
	for _, ip := range LANAddresses() {
		n.URLs = append(n.URLs, "http://"+net.JoinHostPort(ip, n.Port))
	}
	return n
}

// adminNetwork saves the choice and restarts GoTracker so it takes effect.
func (s *Server) adminNetwork(w http.ResponseWriter, r *http.Request) {
	if AddrFromFlag {
		redirectMsg(w, r, "/admin#devices", "", "The address was chosen with -addr or GOTRACKER_ADDR when GoTracker was started, so change it there.")
		return
	}
	port := listenPort(ListenAddr)
	if p, err := strconv.Atoi(strings.TrimSpace(r.FormValue("port"))); err == nil && p >= 1024 && p <= 65535 {
		port = strconv.Itoa(p)
	}
	addr := "127.0.0.1:" + port
	if r.FormValue("mode") == "network" {
		if r.FormValue("understood") != "on" {
			redirectMsg(w, r, "/admin#devices", "", "Tick the box to confirm you've read the risks first.")
			return
		}
		addr = "0.0.0.0:" + port
	}
	if err := os.WriteFile(filepath.Join(s.Store.DataDir, listenFile), []byte(addr+"\n"), 0o600); err != nil {
		redirectMsg(w, r, "/admin#devices", "", err.Error())
		return
	}
	u := s.currentUser(r)
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "web", Detail: "listen address set to " + addr})
	if s.Restart == nil {
		redirectMsg(w, r, "/admin#devices", "Saved — restart GoTracker for it to take effect.", "")
		return
	}
	msg := "Restarting GoTracker so only this computer can open it."
	if r.FormValue("mode") == "network" {
		msg = "Restarting GoTracker as a server, so other devices on your network can open it."
	}
	s.restartPage(w, r, msg)
}

// netMode: POST /net/mode — the network menu at the top. "local": online,
// for this computer only; "offline": nothing goes to or comes from the
// internet; "server": phones and other devices on the network can connect
// (after the risks are confirmed, with a restart).
func (s *Server) netMode(w http.ResponseWriter, r *http.Request) {
	back, mode := r.FormValue("back"), r.FormValue("mode")
	u := s.currentUser(r)
	setOffline := func(on bool) error {
		v := map[bool]string{true: "1", false: "0"}[on]
		if s.Store.GetSetting("offline_mode") == v {
			return nil
		}
		if err := s.Store.SetSetting("offline_mode", v); err != nil {
			return err
		}
		s.applyNetSettings()
		s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "web", Detail: map[bool]string{true: "offline mode on", false: "offline mode off"}[on]})
		return nil
	}
	switch mode {
	case "offline":
		if err := setOffline(true); err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		redirectMsg(w, r, back, "Offline: nothing goes to or comes from the internet.", "")
		return
	case "local", "server":
	default:
		redirectMsg(w, r, back, "", "Pick Local PC only, Offline or Server.")
		return
	}
	server := mode == "server"
	if server && r.FormValue("understood") != "on" {
		redirectMsg(w, r, back, "", "Tick the box to confirm you've read the risks first.")
		return
	}
	if err := setOffline(false); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if server == hosting() {
		msg := "Local PC only: online, and only this computer can open GoTracker."
		if server {
			msg = "Server: online, and other devices on your network can open GoTracker."
		}
		redirectMsg(w, r, back, msg, "")
		return
	}
	if AddrFromFlag {
		redirectMsg(w, r, back, "", "The address was chosen with -addr or GOTRACKER_ADDR when GoTracker was started, so change it there.")
		return
	}
	addr := "127.0.0.1:" + listenPort(ListenAddr)
	if server {
		addr = "0.0.0.0:" + listenPort(ListenAddr)
	}
	if err := os.WriteFile(filepath.Join(s.Store.DataDir, listenFile), []byte(addr+"\n"), 0o600); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "web", Detail: "listen address set to " + addr})
	if s.Restart == nil {
		redirectMsg(w, r, back, "Saved: restart GoTracker for it to take effect.", "")
		return
	}
	msg := "Restarting GoTracker so only this computer can open it."
	if server {
		msg = "Restarting GoTracker as a server, so other devices on your network can open it."
	}
	s.restartPage(w, r, msg)
}

func runtimeOS() string { return runtime.GOOS }

// ---------- console ----------

func (s *Server) adminConsole(w http.ResponseWriter, r *http.Request) {
	lines := core.Console.Lines()
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-console-%s.txt"`, time.Now().Format("2006-01-02-1504")))
		_, _ = w.Write([]byte(fmt.Sprintf("GoTracker %s console, saved %s\n\n", Version, time.Now().Format(time.RFC1123))))
		_, _ = w.Write([]byte(strings.Join(lines, "\n") + "\n"))
		return
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("after")); err == nil && n >= 0 && n <= len(lines) {
		writeJSON(w, 200, map[string]any{"lines": lines[n:], "total": len(lines)})
		return
	}
	writeJSON(w, 200, map[string]any{"lines": lines, "total": len(lines)})
}

func (s *Server) adminConsoleSave(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("clear") == "1" {
		core.Console.Clear()
		redirectMsg(w, r, "/admin#console", "Console cleared", "")
		return
	}
	on := r.FormValue("verbose") == "on"
	_ = s.Store.SetSetting("verbose_console", map[bool]string{true: "1", false: "0"}[on])
	core.SetVerbose(on)
	dbg := r.FormValue("debug") == "on"
	_ = s.Store.SetSetting("debug_console", map[bool]string{true: "1", false: "0"}[dbg])
	if dbg != core.Debug() {
		core.SetDebug(dbg)
		log.Printf("debug mode %s", map[bool]string{true: "on: everything is logged", false: "off"}[dbg])
	}
	redirectMsg(w, r, "/admin#console", "Console settings saved", "")
}
