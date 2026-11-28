// GoTracker — a self-hosted, single-binary media tracker (no Docker needed).
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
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
		if b, err := os.ReadFile(pf); err == nil {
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
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func main() {
	addr := flag.String("addr", envOr("GOTRACKER_ADDR", "127.0.0.1:8085"), "listen address (use 0.0.0.0:8085 to allow other devices on your network)")
	dataDir := flag.String("data", defaultDataDir(), "data directory (database, images, backups)")
	noBrowser := flag.Bool("no-browser", os.Getenv("GOTRACKER_NO_BROWSER") != "", "don't open the browser on start")
	backupOnly := flag.Bool("backup", false, "write a database backup and exit")
	repair := flag.Bool("repair", false, "back up, migrate, check and repair the database, then exit")
	resetPw := flag.String("reset-password", "", "reset a user's password: -reset-password username (prompts on stdin)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if version == "" {
		version = strings.TrimSpace(versionFile)
	}
	if *showVersion {
		fmt.Println("GoTracker", version)
		return
	}
	web.Version = version
	web.PointerFile = pointerFile()
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "data" {
			web.DataDirFromFlag = true
		}
	})
	web.CleanupOldDataDir(*dataDir)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("gotracker: ")

	st, err := core.Open(*dataDir)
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
		return
	case *repair:
		res := st.Repair()
		for _, m := range res.Messages {
			fmt.Println(" -", m)
		}
		if !res.OK {
			os.Exit(1)
		}
		return
	case *resetPw != "":
		u, err := st.GetUserByName(*resetPw)
		if err != nil {
			log.Fatalf("no user %q", *resetPw)
		}
		fmt.Print("New password (8+ characters): ")
		var pw string
		fmt.Scanln(&pw)
		if err := st.SetPassword(u.ID, strings.TrimSpace(pw)); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Password updated.")
		return
	}

	srv, err := web.New(st)
	if err != nil {
		log.Fatal(err)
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
	httpSrv := &http.Server{Handler: srv, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 120 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv.Restart = func() {
		go func() {
			time.Sleep(700 * time.Millisecond)
			sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			httpSrv.Shutdown(sctx)
			cancel()
			st.Close()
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
			cmd := exec.Command(exe, args...)
			cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
			if err := cmd.Start(); err != nil {
				log.Fatalf("restart failed: %v", err)
			}
			log.Printf("restarted as pid %d", cmd.Process.Pid)
			os.Exit(0)
		}()
	}
	go srv.RunScheduler(ctx)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	log.Printf("GoTracker %s running at %s", version, url)
	log.Printf("data directory: %s", *dataDir)
	if !*noBrowser {
		openBrowser(url)
	}
	<-ctx.Done()
	log.Println("shutting down…")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	httpSrv.Shutdown(sctx)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
