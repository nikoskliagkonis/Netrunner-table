// Netrunner Τραπέζι — Windows launcher.
// Σερβίρει την εφαρμογή τοπικά (127.0.0.1) και την ανοίγει σε παράθυρο εφαρμογής
// του Edge ή του Chrome. Κατεβάζει αυτόματα την τελευταία έκδοση όταν υπάρχει
// σύνδεση· αλλιώς δουλεύει με την αποθηκευμένη ή την ενσωματωμένη.
package main

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

//go:embed www
var embedded embed.FS

const (
	addr   = "127.0.0.1:47815"
)

var remotes = []string{"https://nikoskliagkonis.github.io/Netrunner-table/", "https://nikoskliagkonis.github.io/netrunner-table/"}

var files = []string{"index.html", "jszip.min.js", "manifest.webmanifest",
	"icons/icon-192.png", "icons/icon-512.png", "icons/icon-maskable-512.png",
	"icons/apple-touch-icon.png", "decks/decklists-core-genesis.md"}

func msg(text string) {
	u := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString("Netrunner Τραπέζι")
	u.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40)
}

func appDir() string {
	b := os.Getenv("LOCALAPPDATA")
	if b == "" {
		b, _ = os.UserConfigDir()
	}
	d := filepath.Join(b, "NetrunnerTrapezi")
	os.MkdirAll(d, 0o755)
	return d
}

// update κατεβάζει τα αρχεία της τελευταίας έκδοσης στο cache (ατομικά ανά αρχείο).
func update(cache string) {
	cl := &http.Client{Timeout: 6 * time.Second}
	remote := ""
	for _, u := range remotes {
		if r, err := cl.Head(u + "index.html"); err == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				remote = u
				break
			}
		}
	}
	if remote == "" {
		return
	}
	var wg sync.WaitGroup
	for _, f := range files {
		wg.Add(1)
		go func(f string) {
			defer wg.Done()
			r, err := cl.Get(remote + f + "?t=" + time.Now().Format("20060102150405"))
			if err != nil {
				return
			}
			defer r.Body.Close()
			if r.StatusCode != 200 {
				return
			}
			b, err := io.ReadAll(r.Body)
			if err != nil || len(b) == 0 {
				return
			}
			if f == "index.html" && !strings.Contains(string(b), "<script>") {
				return
			}
			p := filepath.Join(cache, filepath.FromSlash(f))
			os.MkdirAll(filepath.Dir(p), 0o755)
			tmp := p + ".tmp"
			if os.WriteFile(tmp, b, 0o644) == nil {
				os.Rename(tmp, p)
			}
		}(f)
	}
	wg.Wait()
}

func handler(cache string) http.Handler {
	sub, _ := fs.Sub(embedded, "www")
	emb := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if p == "sw.js" { // χωρίς service worker: οι ενημερώσεις έρχονται από τον launcher
			http.NotFound(w, r)
			return
		}
		lp := filepath.Join(cache, filepath.FromSlash(p))
		if !strings.Contains(p, "..") {
			if st, err := os.Stat(lp); err == nil && !st.IsDir() {
				http.ServeFile(w, r, lp)
				return
			}
		}
		emb.ServeHTTP(w, r)
	})
}

func findBrowser() string {
	pf := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")}
	rel := []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`,
		`BraveSoftware\Brave-Browser\Application\brave.exe`}
	for _, r := range rel {
		for _, b := range pf {
			if b == "" {
				continue
			}
			p := filepath.Join(b, r)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

func main() {
	dir := appDir()
	cache := filepath.Join(dir, "www")
	url := "http://" + addr + "/"

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// Τρέχει ήδη: απλώς άνοιξε άλλο παράθυρο.
		openWindow(dir, url)
		return
	}
	done := make(chan struct{})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ch := make(chan struct{})
		go func() { update(cache); close(ch) }()
		select {
		case <-ch:
		case <-ctx.Done():
		}
		close(done)
	}()
	<-done // περιμένει έως 5" για ενημέρωση, μετά ξεκινά με ό,τι υπάρχει
	srv := &http.Server{Handler: handler(cache)}
	go srv.Serve(ln)
	openWindow(dir, url)
	srv.Close()
}

func openWindow(dir, url string) {
	b := findBrowser()
	if b == "" {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		msg("Δεν βρέθηκε Edge ή Chrome — άνοιξε η εφαρμογή στον προεπιλεγμένο browser.\nΚλείσε αυτό το μήνυμα μόνο όταν τελειώσεις το παιχνίδι.")
		return
	}
	cmd := exec.Command(b, "--app="+url, "--user-data-dir="+filepath.Join(dir, "profile"),
		"--window-size=1400,900", "--no-first-run", "--no-default-browser-check",
		"--disable-features=Translate")
	if err := cmd.Start(); err != nil {
		msg("Δεν άνοιξε ο browser: " + err.Error())
		return
	}
	cmd.Wait()
	// Ο browser μπορεί να παραδώσει σε ήδη ανοιχτή διεργασία· περίμενε όσο το προφίλ είναι κλειδωμένο.
	lock := filepath.Join(dir, "profile", "lockfile")
	for i := 0; i < 60*60*12; i++ {
		f, err := os.OpenFile(lock, os.O_RDWR, 0)
		if err != nil && os.IsNotExist(err) {
			return
		}
		if err == nil {
			f.Close()
			return
		}
		time.Sleep(time.Second)
	}
}
