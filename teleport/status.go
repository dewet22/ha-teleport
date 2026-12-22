package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

func agentVersion(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, agentBinary, "version").Output()
	fields := strings.Fields(string(output))
	if err != nil || len(fields) < 2 || fields[0] != "Teleport" {
		return "unknown"
	}
	return strings.TrimPrefix(fields[1], "v")
}

func statusHandler(readyURL, version string, restarts *atomic.Uint64) http.Handler {
	client := &http.Client{Timeout: 2 * time.Second}
	mux := http.NewServeMux()
	// The watchdog checks the launcher even while the agent is retrying.
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		ready := false
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, readyURL, nil)
		if err == nil {
			if resp, err := client.Do(req); err == nil {
				ready = resp.StatusCode == http.StatusOK
				resp.Body.Close()
			}
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(struct {
			Ready    bool   `json:"ready"`
			Restarts uint64 `json:"restarts"`
			Version  string `json:"version"`
		}{ready, restarts.Load(), version})
	})
	return mux
}
