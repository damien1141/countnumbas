// Command countnumbas is a local-only accounting tool for a small web agency:
// clients, projects billed in halves, monthly retainers, expenses, invoices and
// exportable PDF statements.
//
// It runs as one binary with an embedded UI, keeps its books in a single JSON
// file on disk, and guards everything behind one password.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"countnumbas/internal/auth"
	"countnumbas/internal/fx"
	"countnumbas/internal/server"
	"countnumbas/internal/store"
)

// version is stamped at build time with -ldflags.
var version = "dev"

func main() {
	var (
		addr      = flag.String("addr", "127.0.0.1:9002", "address to listen on (loopback by default)")
		dataDir   = flag.String("data", "", "data directory (default: ~/.countnumbas)")
		noAuth    = flag.Bool("no-auth", false, "disable the password gate (development only)")
		openPage  = flag.Bool("open", false, "open the app in a browser once it starts")
		setPass   = flag.String("set-password", "", "set the login password and exit")
		showVer   = flag.Bool("version", false, "print the version and exit")
		printData = flag.Bool("print-data", false, "print the data file path and exit")
		idle      = flag.Duration("idle", auth.DefaultIdle,
			"lock the ledger after this much inactivity (0 disables)")
	)
	flag.Parse()

	if *showVer {
		fmt.Println("countnumbas", version)
		return
	}

	dir, err := resolveDataDir(*dataDir)
	if err != nil {
		log.Fatalf("resolve data dir: %v", err)
	}
	if *printData {
		fmt.Println(dir)
		return
	}

	authMgr, err := auth.Open(filepath.Join(dir, "auth"))
	if err != nil {
		log.Fatalf("auth: %v", err)
	}
	if *idle < 0 {
		log.Fatalf("idle timeout cannot be negative")
	}
	authMgr.SetIdle(*idle)

	// --set-password is the headless path for setting credentials, useful from
	// a systemd unit install script or a recovery shell.
	if *setPass != "" {
		if err := authMgr.SetPassword(*setPass); err != nil {
			log.Fatalf("set password: %v", err)
		}
		fmt.Println("password updated")
		return
	}

	db, err := store.Open(filepath.Join(dir, "ledger.json"))
	if err != nil {
		log.Fatalf("open ledger: %v", err)
	}
	journal, err := store.OpenJournal(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		log.Fatalf("open history: %v", err)
	}
	db.SetJournal(journal)

	assets, err := fs.Sub(distFS, "dist")
	if err != nil {
		log.Fatalf("embed assets: %v", err)
	}

	lg := log.New(os.Stderr, "", log.LstdFlags)
	srv := server.New(server.Config{
		Store:       db,
		Auth:        authMgr,
		Assets:      assets,
		RequireAuth: !*noAuth,
		Logger:      lg,
		// The only outbound-capable dependency. It stays idle until the owner
		// turns conversion on in Settings.
		FX: fx.New(),
	})

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// Generous write timeout: a large statement can take a moment to lay
		// out and compress.
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	url := urlFor(*addr)
	fmt.Printf("Countnumbas %s\n", version)
	fmt.Printf("  data   %s\n", dir)
	fmt.Printf("  url    %s\n", url)
	if !authMgr.Configured() && !*noAuth {
		fmt.Printf("  login  no password set yet — the first password you enter becomes the login\n")
	}
	if *noAuth {
		fmt.Printf("  auth   DISABLED (--no-auth)\n")
	}

	if *openPage {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(url)
		}()
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s: %v", *addr, err)
	}
	if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}

// resolveDataDir picks the ledger directory: the flag, COUNTNUMBAS_DATA, or
// ~/.countnumbas.
func resolveDataDir(flagVal string) (string, error) {
	if flagVal != "" {
		return filepath.Abs(flagVal)
	}
	if env := strings.TrimSpace(os.Getenv("COUNTNUMBAS_DATA")); env != "" {
		return filepath.Abs(env)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".countnumbas"), nil
}

// urlFor turns a listen address into something clickable.
func urlFor(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// openBrowser is best-effort: a headless or minimal system just gets the URL
// printed instead.
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch {
	case exists("xdg-open"):
		cmd = exec.Command("xdg-open", url)
	case exists("open"):
		cmd = exec.Command("open", url)
	default:
		return
	}
	_ = cmd.Start()
}

func exists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
