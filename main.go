// GoTracker — a self-hosted, single-binary media tracker (Docker is optional).
package main

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/web"
)

// version is set at build time by the release workflow (-ldflags "-X main.version=1.2.3");
// local builds fall back to version.txt.
var version string

//go:embed version.txt
var versionFile string

// GoTracker's licence and the licences of everything compiled into it,
// shown on the About page.
//
//go:embed LICENSE
var licenseText string

//go:embed THIRD_PARTY_LICENSES.txt
var thirdPartyText string

func pointerFile() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "GoTracker", "location.txt")
	}
	return ""
}

func defaultDataDir() string {
	if v := os.Getenv("GOTRACKER_DATA"); v != "" {
		web.DataDirFromFlag = true
		return v
	}
	// A data folder chosen in Admin → Database is remembered in location.txt.
	if pf := pointerFile(); pf != "" {
		if b, err := os.ReadFile(pf); err == nil { // #nosec G304 -- GoTracker's own location file in the user config folder
			if p := strings.TrimSpace(string(b)); p != "" {
				return p
			}
		}
	}
	// Portable mode: a "data" folder next to the executable wins if it exists.
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "data")
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "GoTracker")
	}
	return "data"
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url) // #nosec G204 -- opens GoTracker's own local address
	case "darwin":
		cmd = exec.Command("open", url) // #nosec G204 -- opens GoTracker's own local address
	default:
		cmd = exec.Command("xdg-open", url) // #nosec G204 -- opens GoTracker's own local address
	}
	_ = cmd.Start()
}

// passwordArg is the new password typed after -reset-password <user>, "" when
// there is none. Go's flag package stops at the first word that isn't a flag,
// so the flags after it (-data!) are read here.
func passwordArg(fs *flag.FlagSet) (string, error) {
	if fs.NArg() == 0 {
		return "", nil
	}
	pw := fs.Arg(0)
	if err := fs.Parse(fs.Args()[1:]); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		return "", errors.New("a password with spaces needs quotes around it: -reset-password username \"new password\"")
	}
	if pw == "" {
		return "", errors.New("the new password is empty")
	}
	return pw, nil
}

// readLine is one typed line, spaces included; "" when there is nothing to
// read from (a windowed build on Windows can't share the terminal's keyboard).
func readLine(r io.Reader) string {
	line, _ := bufio.NewReader(r).ReadString('\n')
	return strings.TrimRight(line, "\r\n")
}

func main() {
	addr := flag.String("addr", envOr("GOTRACKER_ADDR", "127.0.0.1:8085"), "listen address (use 0.0.0.0:8085 to allow other devices on your network)")
	dataDir := flag.String("data", defaultDataDir(), "data directory (database, images, backups)")
	noBrowser := flag.Bool("no-browser", os.Getenv("GOTRACKER_NO_BROWSER") != "", "don't open the browser on start")
	backupOnly := flag.Bool("backup", false, "write a database backup and exit")
	repair := flag.Bool("repair", false, "back up, migrate, check and repair the database, then exit")
	resetPw := flag.String("reset-password", "", "reset a user's password: -reset-password username newpassword (asks for it when left out)")
	reset2FA := flag.String("reset-2fa", "", "turn off two-factor login for a user who lost their phone: -reset-2fa username")
	showVersion := flag.Bool("version", false, "print version and exit")
	serverMode := flag.Bool("server", os.Getenv("GOTRACKER_SERVER") != "", "server mode: no tray icon and no browser, and other devices on the network can connect (0.0.0.0:8085 unless -addr says otherwise); stop it with Ctrl+C or your service manager")
	tlsCert := flag.String("tls-cert", os.Getenv("GOTRACKER_TLS_CERT"), "serve HTTPS with this certificate file (PEM, with its chain); needs -tls-key")
	tlsKey := flag.String("tls-key", os.Getenv("GOTRACKER_TLS_KEY"), "the private key file for -tls-cert (PEM)")
	useHTTPS := flag.Bool("https", os.Getenv("GOTRACKER_HTTPS") != "", "serve HTTPS with a certificate GoTracker makes (GOTRACKER_HTTPS_NAMES adds names and addresses it is for)")
	flag.Parse()
	newPw := ""
	if *resetPw != "" {
		var err error
		if newPw, err = passwordArg(flag.CommandLine); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}

	if version == "" {
		version = strings.TrimSpace(versionFile)
	}
	if *showVersion {
		fmt.Println("GoTracker", version)
		return
	}
	web.Version = version
	web.LicenseText, web.ThirdPartyText = licenseText, thirdPartyText
	web.PointerFile = pointerFile()
	addrFromFlag := os.Getenv("GOTRACKER_ADDR") != ""
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "data" {
			web.DataDirFromFlag = true
		}
		if f.Name == "addr" {
			addrFromFlag = true
		}
	})
	// Admin → Phones & other devices can let other devices on the network
	// connect; the choice is kept in the data folder (-addr still wins)
	web.AddrFromFlag = addrFromFlag
	if !addrFromFlag {
		if a := web.SavedListenAddr(*dataDir); a != "" {
			*addr = a
		}
	}
	if *serverMode {
		*noBrowser = true
		if !addrFromFlag && (strings.HasPrefix(*addr, "127.") || strings.HasPrefix(*addr, "localhost")) {
			_, p, err := net.SplitHostPort(*addr)
			if err != nil || p == "" {
				p = "8085"
			}
			*addr = net.JoinHostPort("0.0.0.0", p)
			web.AddrFromFlag = true // the network choice in Admin doesn't apply: -server decided
		}
	}
	web.ListenAddr = *addr
	web.CleanupOldDataDir(*dataDir)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("gotracker: ")
	// errors and crashes are also written to <data folder>/err.log
	web.ErrLogPath, _ = core.SetupErrLog(*dataDir) // stays open while GoTracker runs
	// and the last few thousand lines are kept for Admin → Console
	log.SetOutput(io.MultiWriter(log.Writer(), core.Console))

	encrypted := core.IsEncryptedDB(*dataDir)
	// the passphrase can come from the environment (services, or a restart of
	// GoTracker itself); it is removed from the environment straight away
	envPass := os.Getenv("GOTRACKER_DB_PASSPHRASE")
	os.Unsetenv("GOTRACKER_DB_PASSPHRASE")

	// command-line maintenance modes
	if *backupOnly || *repair || *resetPw != "" || *reset2FA != "" {
		var st *core.Store
		var err error
		if encrypted {
			pass := envPass
			if pass == "" {
				fmt.Print("Database passphrase: ")
				if pass = readLine(os.Stdin); pass == "" {
					log.Fatal("no passphrase was read: this terminal can't be typed into. Set it in GOTRACKER_DB_PASSPHRASE and run the command again")
				}
			}
			st, err = core.OpenEncrypted(*dataDir, strings.TrimSpace(pass))
		} else {
			st, err = core.Open(*dataDir)
		}
		if err != nil {
			log.Fatalf("opening database in %s: %v", *dataDir, err)
		}
		defer st.Close()
		switch {
		case *backupOnly:
			p, err := st.Backup("cli")
			if err != nil {
				log.Fatal(err)
			}
			fmt.Println("Backup written to", p)
		case *repair:
			res := st.Repair()
			for _, m := range res.Messages {
				fmt.Println(" -", m)
			}
			if !res.OK {
				_ = st.Close()
				os.Exit(1)
			}
		case *reset2FA != "":
			u, err := st.GetUserByName(*reset2FA)
			if err != nil {
				log.Fatalf("no user %q", *reset2FA)
			}
			if err := st.DisableTOTP(u.ID); err != nil {
				log.Fatal(err)
			}
			fmt.Println("Two-factor login turned off for", u.Username)
		case *resetPw != "":
			u, err := st.GetUserByName(*resetPw)
			if err != nil {
				log.Fatalf("no user %q in %s (another data folder? add -data <folder>)", *resetPw, *dataDir)
			}
			if newPw == "" {
				fmt.Print("New password (8+ characters): ")
				if newPw = readLine(os.Stdin); newPw == "" {
					fmt.Println()
					log.Fatal("no password was read. Put it in the command instead: -reset-password username \"new password\"")
				}
			}
			if err := st.SetPassword(u.ID, newPw); err != nil {
				log.Fatal(err)
			}
			fmt.Printf("Password updated for %s, and they are signed out everywhere.\n", u.Username)
		}
		return
	}

	if err := web.SetupHTTPS(*dataDir, *tlsCert, *tlsKey, *useHTTPS, strings.FieldsFunc(os.Getenv("GOTRACKER_HTTPS_NAMES"), func(r rune) bool { return r == ',' || r == ' ' })); err != nil {
		if *tlsCert != "" || *tlsKey != "" || *useHTTPS {
			log.Fatalf("https: %v", err) // asked for on the command line: never fall back to plain HTTP quietly
		}
		log.Printf("https is off: %v", err)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s: %v (is GoTracker already running? use -addr to pick another port)", *addr, err)
	}
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "localhost"
	}
	url := "http://" + net.JoinHostPort(host, port)
	ln = web.HTTPSListener(ln) // HTTP and HTTPS on the same port
	handler := &web.SwapHandler{}
	httpSrv := &http.Server{Handler: web.ToHTTPS(handler), ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 120 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		stMu sync.Mutex
		st   *core.Store
	)
	// quit stops GoTracker cleanly: from the tray, or Admin → Shut down
	quit := make(chan struct{})
	var quitOnce sync.Once
	quitApp := func() { quitOnce.Do(func() { close(quit) }) }

	// startApp switches from the unlock page (if any) to the full application.
	startApp := func(s *core.Store) error {
		srv, err := web.New(s)
		if err != nil {
			return err
		}
		stMu.Lock()
		st = s
		stMu.Unlock()
		srv.Restart = func() { restartSelf(httpSrv, s) }
		srv.Shutdown = quitApp
		go srv.RunScheduler(ctx)
		handler.Set(srv)
		return nil
	}

	switch {
	case !encrypted:
		s, err := core.Open(*dataDir)
		if err != nil {
			log.Fatalf("opening database in %s: %v", *dataDir, err)
		}
		if err := startApp(s); err != nil {
			log.Fatal(err)
		}
	default:
		unlocked := false
		if envPass != "" {
			if s, err := core.OpenEncrypted(*dataDir, envPass); err == nil {
				if err := startApp(s); err != nil {
					log.Fatal(err)
				}
				unlocked = true
			} else {
				log.Printf("encrypted database: %v", err)
			}
		}
		if !unlocked {
			var once sync.Mutex
			handler.Set(web.UnlockServer(*dataDir, func(pass string) error {
				once.Lock()
				defer once.Unlock()
				stMu.Lock()
				already := st != nil
				stMu.Unlock()
				if already {
					return nil
				}
				s, err := core.OpenEncrypted(*dataDir, pass)
				if err != nil {
					return err
				}
				log.Printf("encrypted database unlocked")
				return startApp(s)
			}))
			log.Printf("the database is encrypted: open %s and enter the passphrase to unlock it", url)
		}
	}

	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	log.Printf("GoTracker %s running at %s", version, url)
	if ip := net.ParseIP(strings.Trim(host, "[]")); host == "localhost" && *addr != "" && !strings.HasPrefix(*addr, "127.") && !strings.HasPrefix(*addr, "localhost") && (ip == nil || !ip.IsLoopback()) {
		for _, a := range web.LANAddresses() {
			log.Printf("other devices on your network can open %s://%s", web.Scheme(), net.JoinHostPort(a, port))
		}
	}
	log.Printf("data directory: %s", *dataDir)
	if !*noBrowser {
		openBrowser(url)
	}
	if *serverMode {
		log.Printf("server mode: no tray icon; stop with Ctrl+C")
	} else {
		startTray(url, *dataDir, quitApp)
	}
	select {
	case <-ctx.Done():
	case <-quit:
	}
	log.Println("shutting down…")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	web.StopConverting()
	_ = httpSrv.Shutdown(sctx)
	stMu.Lock()
	if st != nil {
		if err := st.Close(); err != nil { // writes the encrypted database one last time
			log.Printf("closing the database: %v", err)
		}
	}
	stMu.Unlock()
	if !*serverMode {
		stopTray()
	}
}

// restartSelf starts a fresh copy of GoTracker and exits (used after moving the
// data folder, restoring, or turning database encryption on/off).
func restartSelf(httpSrv *http.Server, st *core.Store) {
	go func() {
		time.Sleep(700 * time.Millisecond)
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		web.StopConverting()
		_ = httpSrv.Shutdown(sctx)
		cancel()
		pass := st.Passphrase()
		if pass == "" {
			pass = web.PendingPassphrase() // just turned encryption on
		}
		if err := st.Close(); err != nil {
			log.Printf("closing the database: %v", err)
		}
		exe, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		var args []string
		skip := false
		for _, a := range os.Args[1:] {
			if skip {
				skip = false
				continue
			}
			if a == "-data" || a == "--data" {
				skip = !web.DataDirFromFlag
				if skip {
					continue
				}
			}
			if strings.HasPrefix(a, "-data=") && !web.DataDirFromFlag {
				continue
			}
			if a != "-no-browser" {
				args = append(args, a)
			}
		}
		args = append(args, "-no-browser")
		cmd := exec.Command(exe, args...) // #nosec G204 G702 -- restarts this same executable with its own arguments
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		cmd.Env = os.Environ()
		if pass != "" {
			// hand the passphrase to the new process so it doesn't ask again
			cmd.Env = append(cmd.Env, "GOTRACKER_DB_PASSPHRASE="+pass)
		}
		prepareChild(cmd)
		execInPlace(cmd)
		if err := cmd.Start(); err != nil {
			log.Fatalf("restart failed: %v", err)
		}
		log.Printf("restarted as pid %d", cmd.Process.Pid) // #nosec G706 -- an integer
		stopTray()
		os.Exit(0)
	}()
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
