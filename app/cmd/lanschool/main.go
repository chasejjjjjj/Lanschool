// lanschool is the teacher console. It opens a local dashboard in the
// browser: devices running lanschool-agent on the LAN are discovered via
// UDP broadcast, and clicking one streams its screen (MJPEG) right in the
// browser tab.
package main

import (
	"context"
	_ "embed"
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
	"sync"
	"time"

	"lanschool/internal/discovery"
)

//go:embed dashboard.html
var dashboardHTML string

type consoleConfig struct {
	DiscoveryPort int    `json:"discovery_port"`
	Listen        string `json:"listen"`
	TeacherName   string `json:"teacher_name"`
}

func defaultConsoleConfig() consoleConfig {
	return consoleConfig{
		DiscoveryPort: discovery.DefaultUDPPrt,
		Listen:        "127.0.0.1:8080",
		TeacherName:   "Teacher",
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

func main() {
	configPath := flag.String("config", "", "path to console_config.json")
	noBrowser := flag.Bool("no-browser", false, "do not auto-open the dashboard")
	flag.Parse()
	cfg := loadConsoleConfig(*configPath)

	var inflight sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, dashboardHTML)
	})
	mux.HandleFunc("/api/devices", func(w http.ResponseWriter, r *http.Request) {
		inflight.Lock()
		devices := discovery.Discover(cfg.DiscoveryPort, 1500*time.Millisecond)
		inflight.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(devices)
	})
	mux.HandleFunc("/api/view", func(w http.ResponseWriter, r *http.Request) {
		serveView(w, r, cfg)
	})

	url := "http://" + cfg.Listen
	log.Printf("teacher dashboard: %s", url)
	if !*noBrowser {
		go openBrowser(url)
	}
	log.Fatal(http.ListenAndServe(cfg.Listen, mux))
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
