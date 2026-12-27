package web

// Discord activity card ("Watching Bloom Into You"), off unless an admin turns
// it on (Admin → Streaming). It talks only to the Discord app running on the
// same computer as GoTracker, through Discord's local Rich Presence
// connection (a named pipe on Windows, a socket elsewhere), using the admin's
// own Discord application ID from the Discord Developer Portal. GoTracker
// itself sends nothing to the internet for this: the Discord app does.
//
// A Discord app shows one activity, so one server shows one person: the
// person chosen in the settings (or, with nobody chosen, whoever started
// playing first).

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/meta"
)

type discordSettings struct {
	On   bool
	App  string // the Discord application ID (digits)
	User int64  // whose playback shows (0: whoever plays first)
}

var discordAppID = regexp.MustCompile(`^\d{15,22}$`)

// DiscordAppDefault is GoTracker's own Discord application ID, so nobody has
// to make one: the card then just says "GoTracker". Set it here, or when
// building: go build -ldflags "-X gotracker/internal/web.DiscordAppDefault=<id>".
// An admin's own ID (Admin → Discord → Advanced) is used instead when given.
var DiscordAppDefault = ""

// discordBuiltIn says whether this build has its own application ID.
func discordBuiltIn() bool { return discordAppID.MatchString(DiscordAppDefault) }

func (s *Server) discord() discordSettings {
	d := discordSettings{On: s.Store.GetSetting("discord_rpc") == "1", App: s.Store.GetSetting("discord_app")}
	if d.App == "" {
		d.App = DiscordAppDefault
	}
	d.User, _ = strconv.ParseInt(s.Store.GetSetting("discord_user"), 10, 64)
	if InContainer.Load() || !discordAppID.MatchString(d.App) {
		d.On = false
	}
	return d
}

// adminDiscord: POST /admin/discord
func (s *Server) adminDiscord(w http.ResponseWriter, r *http.Request) {
	on := r.FormValue("discord_rpc") == "on"
	app := strings.TrimSpace(r.FormValue("discord_app"))
	if app != "" && !discordAppID.MatchString(app) {
		redirectMsg(w, r, "/admin#discord", "", "The application ID is the long number under General Information in the Discord Developer Portal.")
		return
	}
	if on && app == "" && !discordBuiltIn() {
		redirectMsg(w, r, "/admin#discord", "", "This copy of GoTracker has no Discord application ID built in, so add one under Advanced first.")
		return
	}
	_ = s.Store.SetSetting("discord_rpc", boolSetting(on))
	_ = s.Store.SetSetting("discord_app", app)
	uid, _ := strconv.ParseInt(r.FormValue("discord_user"), 10, 64)
	_ = s.Store.SetSetting("discord_user", strconv.FormatInt(uid, 10))
	discordKick()
	msg := "Discord activity turned off"
	if on {
		msg = "Discord activity on: it shows while a video plays, if Discord runs on this computer"
	}
	redirectMsg(w, r, "/admin#discord", msg, "")
}

// ---------- the loop ----------

var (
	discordOnce sync.Once
	discordWake = make(chan struct{}, 1)
	discordStat struct {
		mu  sync.Mutex
		msg string // what the last try found, for Admin
	}
)

func discordKick() {
	select {
	case discordWake <- struct{}{}:
	default:
	}
}

func discordSay(m string) {
	discordStat.mu.Lock()
	discordStat.msg = m
	discordStat.mu.Unlock()
}

// DiscordStatus is shown under the setting.
func discordStatus() string {
	discordStat.mu.Lock()
	defer discordStat.mu.Unlock()
	return discordStat.msg
}

// startDiscord runs for as long as GoTracker does; it does nothing while
// the setting is off.
func (s *Server) startDiscord() {
	discordOnce.Do(func() { go s.discordLoop() })
}

func (s *Server) discordLoop() {
	var c *discordConn
	var shown string // the activity last sent ("" none)
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		set := s.discord()
		if !set.On || meta.Offline() {
			if c != nil {
				c.close()
				c, shown = nil, ""
			}
			if !set.On {
				discordSay("")
			} else {
				discordSay("Paused while GoTracker is offline.")
			}
		} else {
			act := s.discordActivity(set)
			key := ""
			if act != nil {
				b, _ := json.Marshal(act)
				key = string(b)
			}
			if c == nil && act != nil {
				var err error
				if c, err = discordDial(set.App); err != nil {
					c = nil
					discordSay("Discord isn't running on this computer (or doesn't accept the application ID).")
				}
			}
			if c != nil && key != shown {
				if err := c.setActivity(act); err != nil {
					c.close()
					c, shown = nil, ""
					discordSay("Lost the connection to Discord; trying again.")
				} else {
					shown = key
					if act == nil {
						discordSay("Connected to Discord. Nothing playing.")
					} else {
						discordSay("Connected to Discord. Showing what's playing.")
					}
				}
			}
			if c != nil && act == nil && shown == "" {
				// nothing to show for a while: let go of Discord
				c.close()
				c = nil
			}
		}
		select {
		case <-tick.C:
		case <-discordWake:
		}
	}
}

// discordActivity is what the chosen person is watching, or nil.
func (s *Server) discordActivity(set discordSettings) map[string]any {
	var pick *streamInfo
	for _, st := range playingNow() {
		st := st
		if set.User != 0 && st.User != set.User {
			continue
		}
		if pick == nil || st.Start.Before(pick.Start) {
			pick = &st
		}
	}
	if pick == nil {
		return nil
	}
	title, state := "a video", "on GoTracker"
	if got, err := s.Store.GetEntry(pick.User, pick.Entry); err == nil && got.Media != nil {
		title = got.Media.Title
	}
	if pick.Ep != "" {
		state = pick.Ep
	}
	return map[string]any{
		"type":       3, // Watching
		"details":    clip(title, 120),
		"state":      state,
		"timestamps": map[string]int64{"start": pick.Start.Unix()},
	}
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	if len(s) < 2 {
		return s + "  " // Discord wants at least 2 characters
	}
	return s
}

// ---------- Discord's local connection ----------

type discordConn struct {
	rw    io.ReadWriteCloser
	nonce int
}

func discordDial(app string) (*discordConn, error) {
	var last error
	for i := 0; i < 10; i++ {
		rw, err := discordOpen(i)
		if err != nil {
			last = err
			continue
		}
		c := &discordConn{rw: rw}
		if err := c.send(0, map[string]any{"v": 1, "client_id": app}); err != nil {
			_ = rw.Close()
			last = err
			continue
		}
		op, body, err := c.read()
		if err != nil || op != 1 || !strings.Contains(string(body), `"READY"`) {
			_ = rw.Close()
			if err == nil {
				err = errors.New("discord refused the handshake")
			}
			last = err
			continue
		}
		return c, nil
	}
	if last == nil {
		last = errors.New("discord not found")
	}
	return nil, last
}

func discordOpen(i int) (io.ReadWriteCloser, error) {
	if i < 0 || i > 9 {
		return nil, errors.New("no such Discord pipe")
	}
	name := "discord-ipc-" + strconv.Itoa(i)
	if runtime.GOOS == "windows" {
		return os.OpenFile(`\\.\pipe\`+name, os.O_RDWR, 0) // #nosec G304 -- Discord's fixed pipe names, discord-ipc-0 to 9
	}
	var dirs []string
	for _, k := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		if d := os.Getenv(k); d != "" {
			dirs = append(dirs, d)
		}
	}
	dirs = append(dirs, "/tmp")
	var last error
	for _, d := range dirs {
		// Discord from Flatpak or Snap puts its socket a level down
		for _, p := range []string{filepath.Join(d, name), filepath.Join(d, "app", "com.discordapp.Discord", name), filepath.Join(d, "snap.discord", name)} {
			conn, err := net.DialTimeout("unix", p, 2*time.Second) // #nosec G704 -- a local socket file named discord-ipc-N, never a network address
			if err == nil {
				return conn, nil
			}
			last = err
		}
	}
	return nil, last
}

func (c *discordConn) send(op uint32, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(body) > 1<<20 {
		return errors.New("discord message too long")
	}
	size := uint32(len(body)) // #nosec G115 -- at most 1 MiB, checked above
	buf := make([]byte, 8+len(body))
	binary.LittleEndian.PutUint32(buf[0:], op)
	binary.LittleEndian.PutUint32(buf[4:], size)
	copy(buf[8:], body)
	_, err = c.rw.Write(buf)
	return err
}

func (c *discordConn) read() (uint32, []byte, error) {
	var h [8]byte
	if _, err := io.ReadFull(c.rw, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.LittleEndian.Uint32(h[4:])
	if n > 1<<20 {
		return 0, nil, errors.New("discord sent too much")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(c.rw, body); err != nil {
		return 0, nil, err
	}
	return binary.LittleEndian.Uint32(h[:4]), body, nil
}

// setActivity shows act (nil clears it).
func (c *discordConn) setActivity(act map[string]any) error {
	c.nonce++
	args := map[string]any{"pid": os.Getpid()}
	if act != nil {
		args["activity"] = act
	}
	if err := c.send(1, map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": strconv.Itoa(c.nonce)}); err != nil {
		return err
	}
	op, body, err := c.read()
	if err != nil {
		return err
	}
	if op == 2 {
		return errors.New("discord closed the connection")
	}
	var resp struct {
		Evt  string `json:"evt"`
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &resp) == nil && resp.Evt == "ERROR" {
		return errors.New("discord: " + resp.Data.Message)
	}
	return nil
}

func (c *discordConn) close() {
	if c == nil || c.rw == nil {
		return
	}
	_ = c.send(1, map[string]any{"cmd": "SET_ACTIVITY", "args": map[string]any{"pid": os.Getpid()}, "nonce": "bye"})
	_ = c.rw.Close()
}
