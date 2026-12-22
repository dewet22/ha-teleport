package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestStatus(t *testing.T) {
	var ready atomic.Bool
	probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer probe.Close()

	var restarts atomic.Uint64
	handler := statusHandler(probe.URL, "19.0.3", &restarts)
	for _, want := range []struct {
		ready    bool
		restarts uint64
	}{
		{false, 0},
		{true, 0},
		{false, 1},
		{true, 1},
	} {
		ready.Store(want.ready)
		restarts.Store(want.restarts)
		status := httptest.NewRecorder()
		handler.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/status", nil))
		var got struct {
			Ready    bool   `json:"ready"`
			Restarts uint64 `json:"restarts"`
			Version  string `json:"version"`
		}
		if err := json.Unmarshal(status.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if status.Code != http.StatusOK || got.Ready != want.ready || got.Restarts != want.restarts || got.Version != "19.0.3" {
			t.Fatalf("unexpected status %d: %+v", status.Code, got)
		}
	}

	probe.Close()
	for _, path := range []string{"/health", "/status"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s returned %d with diagnostics offline", path, response.Code)
		}
		if path == "/status" {
			var got struct{ Ready bool }
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil || got.Ready {
				t.Fatalf("expected offline readiness, got %s", response.Body)
			}
		}
	}
}
