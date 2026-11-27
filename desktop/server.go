package desktop

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"sleep-sound/eventlog"
	"sleep-sound/startup"
)

//go:embed dashboard.html
var dashboard embed.FS

type dashboardServer struct {
	server *http.Server
	url    string
}

func startDashboard(events *eventlog.Log) (*dashboardServer, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for dashboard: %w", err)
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		listener.Close()
		return nil, fmt.Errorf("create dashboard access token: %w", err)
	}
	token := hex.EncodeToString(tokenBytes)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		data, err := dashboard.ReadFile("dashboard.html")
		if err != nil {
			http.Error(w, "Dashboard unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	authorized := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Sleep-Sound-Token") != token {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("/api/events", authorized(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, events.Recent(time.Now().Add(-24*time.Hour)))
	}))
	mux.HandleFunc("/api/startup", authorized(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			enabled, err := startup.Enabled()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, map[string]bool{"enabled": enabled})
		case http.MethodPut:
			var request struct {
				Enabled *bool `json:"enabled"`
			}
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&request); err != nil || request.Enabled == nil {
				http.Error(w, "Expected JSON with an enabled boolean", http.StatusBadRequest)
				return
			}
			var trailing interface{}
			if err := decoder.Decode(&trailing); err != io.EOF {
				http.Error(w, "Unexpected data after startup setting", http.StatusBadRequest)
				return
			}
			if err := startup.SetEnabled(*request.Enabled); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			enabled, err := startup.Enabled()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if enabled != *request.Enabled {
				http.Error(w, "Startup setting did not match the requested state after update", http.StatusInternalServerError)
				return
			}
			writeJSON(w, map[string]bool{"enabled": enabled})
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			ShowError(fmt.Sprintf("Dashboard server stopped: %v", err))
		}
	}()
	return &dashboardServer{
		server: server,
		url:    fmt.Sprintf("http://%s/?token=%s", listener.Addr().String(), token),
	}, nil
}

func (d *dashboardServer) close() error {
	return d.server.Close()
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("Write dashboard response: %v", err)
	}
}
