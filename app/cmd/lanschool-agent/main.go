// lanschool-agent runs on the monitored device. It answers LAN discovery
// broadcasts and streams its screen as MJPEG to a teacher console that
// presents the correct PIN. Consent dialogs and a sharing indicator are
// shown natively (message boxes on Windows, zenity/osascript elsewhere).
package main

import (
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"lanschool/internal/capture"
	"lanschool/internal/dialog"
	"lanschool/internal/discovery"
)

type Config struct {
	Name          string  `json:"name"`
	Pin           string  `json:"pin"`
	DiscoveryPort int     `json:"discovery_port"`
	HTTPPort      int     `json:"http_port"`
	FPS           float64 `json:"fps"`
	JPEGQuality   int     `json:"jpeg_quality"`
	Scale         float64 `json:"scale"`
	AutoAccept    bool    `json:"auto_accept"`
	Fake          bool    `json:"-"`
}

func defaultConfig() Config {
	return Config{
		Name:          hostname(),
		Pin:           "4821",
		DiscoveryPort: discovery.DefaultUDPPrt,
		HTTPPort:      discovery.DefaultHTTP,
		FPS:           3,
		JPEGQuality:   60,
		Scale:         0.6,
		AutoAccept:    false,
	}
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "PC"
	}
	return h
}

func loadConfig(path string) Config {
	if path == "" {
		if exe, err := os.Executable(); err == nil {
			path = filepath.Join(filepath.Dir(exe), "agent_config.json")
		}
	}
	cfg := defaultConfig()
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			log.Printf("warning: bad config %s: %v (using defaults)", path, err)
		}
	}
	if cfg.Scale > 1 || cfg.Scale <= 0 {
		cfg.Scale = 0.6
	}
	return cfg
}

type streams struct {
	mu      sync.Mutex
	active  map[string]*streamState
}

type streamState struct {
	viewer   string
	indicatorStop func()
	cancel   chan struct{}
}

func main() {
	configPath := flag.String("config", "", "path to agent_config.json (default: next to the executable)")
	fake := flag.Bool("fake", false, "send a synthetic test pattern instead of the real screen")
	flag.Parse()

	cfg := loadConfig(*configPath)
	cfg.Fake = *fake
	grab := &capture.Grabber{Scale: cfg.Scale, Quality: cfg.JPEGQuality, Fake: cfg.Fake}

	s := &streams{active: map[string]*streamState{}}
	stopCh := make(chan struct{})

	go discovery.Respond(cfg.DiscoveryPort, cfg.HTTPPort, cfg.Name, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.active) > 0
	}, stopCh)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "lanschool agent %s is running\n", cfg.Name)
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		s.mu.Lock()
		defer s.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"name": cfg.Name, "sharing": len(s.active) > 0,
		})
	})
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		serveStream(w, r, cfg, grab, s)
	})

	addr := fmt.Sprintf(":%d", cfg.HTTPPort)
	log.Printf("agent %s listening on udp/%d + http%s (pin: %s)",
		cfg.Name, cfg.DiscoveryPort, addr, cfg.Pin)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func serveStream(w http.ResponseWriter, r *http.Request, cfg Config, grab *capture.Grabber, s *streams) {
	pin := r.URL.Query().Get("pin")
	if subtle.ConstantTimeCompare([]byte(pin), []byte(cfg.Pin)) != 1 {
		http.Error(w, "bad pin", http.StatusUnauthorized)
		return
	}
	viewer := r.URL.Query().Get("teacher")
	if viewer == "" {
		viewer = r.RemoteAddr
	}

	s.mu.Lock()
	if len(s.active) >= 3 {
		s.mu.Unlock()
		http.Error(w, "too many viewers", http.StatusTooManyRequests)
		return
	}
	s.mu.Unlock()

	if !cfg.AutoAccept && !dialog.AskConsent(viewer) {
		http.Error(w, "denied", http.StatusForbidden)
		return
	}

	st := &streamState{viewer: viewer, cancel: make(chan struct{})}
	st.indicatorStop = dialog.StartIndicator(viewer)
	s.mu.Lock()
	s.active[viewer] = st
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.active, viewer)
		s.mu.Unlock()
		st.indicatorStop()
	}()

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=lsframe")
	w.Header().Set("Cache-Control", "no-cache")
	mw := multipart.NewWriter(w)
	mw.SetBoundary("lsframe")

	interval := capture.FrameInterval(cfg.FPS)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-st.cancel:
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		jpeg, err := grab.GrabJPEG()
		if err != nil {
			log.Printf("capture error for %s: %v", viewer, err)
			return
		}
		part, err := mw.CreatePart(map[string][]string{
			"Content-Type": {"image/jpeg"},
		})
		if err != nil {
			return
		}
		if _, err := part.Write(jpeg); err != nil {
			return
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
}
