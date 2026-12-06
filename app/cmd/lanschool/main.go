// lanschool is the teacher console. It offers two ways to see screens:
//
//  1. Agent devices: machines running lanschool-agent, found via UDP
//     broadcast, streamed via MJPEG proxy.
//  2. Browser screens (no install): students open the console's HTTPS
//     "join" page, click "Share my screen", and the browser itself
//     uploads JPEG frames (getDisplayMedia + canvas) to this server.
//     The dashboard lists active browser sharers and displays their
//     frames. The visible click acts as the on-screen consent.
package main

import (
	"context"
	_ "embed"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"lanschool/internal/cert"
	"lanschool/internal/discovery"
)

//go:embed dashboard.html
var dashboardHTML string

//go:embed join.html
var joinHTML string

const (
	maxFrameBytes = 512 * 1024
	sharerTimeout = 8 * time.Second
)

type consoleConfig struct {
	DiscoveryPort int    `json:"discovery_port"`
	Listen        string `json:"listen"`
	HTTPSPort     int    `json:"https_port"`
	TeacherName   string `json:"teacher_name"`
	Pin           string `json:"pin"`
}

func defaultConsoleConfig() consoleConfig {
	return consoleConfig{
		DiscoveryPort: discovery.DefaultUDPPrt,
		Listen:        "127.0.0.1:8080",
		HTTPSPort:     8443,
		TeacherName:   "Teacher",
		Pin:           "4821",
	}
}

func loadConsoleConfig(path string) consoleConfig {
	cfg := defaultConsoleConfig()
	if path == "" {
		if exe, err := os.Executable(); err == nil {
			path = filepath.Join(filepath.Dir(exe), "console_config.json")
		}
	}
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &cfg)
	}
	return cfg
}

// sharer is one browser-based screen sharer.
type sharer struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Since time.Time `json:"since"`

	mu        sync.Mutex
	lastFrame []byte
	lastTime  time.Time
}

func (s *sharer) active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.lastTime) < sharerTimeout
}

func (s *sharer) push(frame []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastFrame = frame
	s.lastTime = time.Now()
}

func (s *sharer) latest() ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.lastTime) >= sharerTimeout || s.lastFrame == nil {
		return nil, false
	}
	return s.lastFrame, true
}

type sharerStore struct {
	mu sync.Mutex
	m  map[string]*sharer
}

func newSharerStore() *sharerStore {
	return &sharerStore{m: map[string]*sharer{}}
}

func (st *sharerStore) get(id, name string) *sharer {
	st.mu.Lock()
	defer st.mu.Unlock()
	if s, ok := st.m[id]; ok {
		return s
	}
	s := &sharer{ID: id, Name: name, Since: time.Now(),
		lastTime: time.Now().Add(-sharerTimeout)}
	st.m[id] = s
	return s
}

func (st *sharerStore) list() []*sharer {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]*sharer, 0, len(st.m))
	for _, s := range st.m {
		if s.active() {
			out = append(out, s)
		}
	}
	return out
}

func main() {
	configPath := flag.String("config", "", "path to console_config.json")
	noBrowser := flag.Bool("no-browser", false, "do not auto-open the dashboard")
	flag.Parse()
	cfg := loadConsoleConfig(*configPath)

	sharers := newSharerStore()
	var discoveryMu sync.Mutex

	pinOK := func(pin string) bool {
		return subtle.ConstantTimeCompare([]byte(pin), []byte(cfg.Pin)) == 1
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, dashboardHTML)
	})
	mux.HandleFunc("/join", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, joinHTML)
	})

	mux.HandleFunc("/api/devices", func(w http.ResponseWriter, r *http.Request) {
		discoveryMu.Lock()
		devices := discovery.Discover(cfg.DiscoveryPort, 1500*time.Millisecond)
		discoveryMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(devices)
	})

	mux.HandleFunc("/api/myip", func(w http.ResponseWriter, r *http.Request) {
		var ips []string
		addrs, err := net.InterfaceAddrs()
		if err == nil {
			for _, a := range addrs {
				if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
					ips = append(ips, ipnet.IP.String())
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"ips": ips, "https_port": cfg.HTTPSPort,
		})
	})

	// Browser sharers push frames here (HTTPS join page).
	mux.HandleFunc("/api/push", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		id := sanitizeID(r.URL.Query().Get("id"))
		if id == "" {
			http.Error(w, "missing id", http.StatusBadRequest)
			return
		}
		name := sanitizeName(r.URL.Query().Get("name"))
		frame, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFrameBytes))
		if err != nil || len(frame) < 100 {
			http.Error(w, "bad frame", http.StatusBadRequest)
			return
		}
		sharers.get(id, name).push(frame)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("/api/sharers", func(w http.ResponseWriter, r *http.Request) {
		if !pinOK(r.URL.Query().Get("pin")) {
			http.Error(w, "bad pin", http.StatusUnauthorized)
			return
		}
		type entry struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Since int64  `json:"since"`
		}
		var out []entry
		for _, s := range sharers.list() {
			out = append(out, entry{ID: s.ID, Name: s.Name, Since: s.Since.UnixMilli()})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})

	mux.HandleFunc("/api/live/", func(w http.ResponseWriter, r *http.Request) {
		if !pinOK(r.URL.Query().Get("pin")) {
			http.Error(w, "bad pin", http.StatusUnauthorized)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/live/"), "/")
		if len(parts) != 2 || parts[1] != "latest.jpg" {
			http.NotFound(w, r)
			return
		}
		s := sharers.get(sanitizeID(parts[0]), "")
		frame, ok := s.latest()
		if !ok {
			http.Error(w, "no frame", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(frame)
	})

	// Existing agent-device MJPEG proxy.
	mux.HandleFunc("/api/view", func(w http.ResponseWriter, r *http.Request) {
		serveView(w, r, cfg)
	})

	handler := logRequests(mux)

	// HTTP: teacher dashboard (localhost) + everything, for testing.
	dashURL := "http://" + cfg.Listen
	go func() {
		log.Printf("teacher dashboard: %s", dashURL)
		if !*noBrowser {
			go openBrowser(dashURL)
		}
		if err := http.ListenAndServe(cfg.Listen, handler); err != nil {
			log.Printf("http server: %v", err)
		}
	}()

	// HTTPS: student join page + frame uploads. Screen capture requires a
	// secure origin, so we self-sign on first run.
	if cfg.HTTPSPort > 0 {
		dir := "."
		if exe, err := os.Executable(); err == nil {
			dir = filepath.Dir(exe)
		}
		c, err := cert.Ensure(dir)
		if err != nil {
			log.Printf("https disabled (cert error): %v", err)
		} else {
			srv := &http.Server{
				Addr:    fmt.Sprintf(":%d", cfg.HTTPSPort),
				Handler: handler,
				TLSConfig: &tls.Config{Certificates: []tls.Certificate{c}},
			}
			log.Printf("student join page: https://<this-pc-ip>:%d/join", cfg.HTTPSPort)
			go func() {
				if err := srv.ListenAndServeTLS("", ""); err != nil {
					log.Printf("https server: %v", err)
				}
			}()
		}
	}

	select {} // serve forever
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/devices" && r.URL.Path != "/api/sharers" {
			log.Printf("%s %s %s", r.RemoteAddr, r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}

func sanitizeID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 64 {
		s = s[:64]
	}
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 40 {
		s = s[:40]
	}
	return strings.Map(func(r rune) rune {
		if r < 32 || r == '<' || r == '>' || r == '&' || r == '"' || r == '\'' {
			return -1
		}
		return r
	}, s)
}

func serveView(w http.ResponseWriter, r *http.Request, cfg consoleConfig) {
	q := r.URL.Query()
	host := q.Get("host")
	port := q.Get("port")
	pin := q.Get("pin")
	teacher := q.Get("teacher")
	if teacher == "" {
		teacher = cfg.TeacherName
	}
	if net.ParseIP(host) == nil {
		http.Error(w, "bad host", http.StatusBadRequest)
		return
	}
	target := fmt.Sprintf("http://%s:%s/stream?pin=%s&teacher=%s",
		host, port, url.QueryEscape(pin), url.QueryEscape(teacher))

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		http.Error(w, "agent unreachable: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		http.Error(w, string(msg), resp.StatusCode)
		return
	}
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.Header().Set("Cache-Control", "no-cache")
	io.Copy(w, resp.Body)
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
	_ = cmd.Run()
}
