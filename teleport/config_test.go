package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func defaults() options {
	return options{Proxy: "proxy.example.org:443", Name: "ha-uk", Host: "homeassistant", HTTP: 8123, Token: "bootstrap-only"}
}

func TestResources(t *testing.T) {
	port := 22
	for _, tc := range []struct {
		web   bool
		ssh   *int
		count int
	}{{true, nil, 1}, {false, &port, 1}, {true, &port, 2}} {
		o := defaults()
		o.Web, o.SSH = tc.web, tc.ssh
		raw, err := o.config()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), o.Token) {
			t.Fatal("token in config")
		}
		var c struct {
			Apps struct {
				Apps []struct {
					Name, URI string
					Labels    map[string]string
				}
			} `json:"app_service"`
			SSH struct{ Enabled string } `json:"ssh_service"`
		}
		if err = json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		if len(c.Apps.Apps) != tc.count || c.SSH.Enabled != "no" {
			t.Fatal(string(raw))
		}
		for _, a := range c.Apps.Apps {
			service := a.Labels["service"]
			if a.Labels["site"] != o.Name {
				t.Fatal(a)
			}
			switch service {
			case "web":
				if !tc.web || a.Name != "ha-uk" || a.URI != "http://homeassistant:8123" {
					t.Fatal(a)
				}
			case "ssh":
				if tc.ssh == nil || a.Name != "ha-uk-ssh" || a.URI != "tcp://homeassistant:22" {
					t.Fatal(a)
				}
			default:
				t.Fatal(a)
			}
		}
	}
}

func TestRejectInvalid(t *testing.T) {
	for _, change := range []func(*options){
		func(o *options) { o.Web = false },
		func(o *options) { o.Proxy = "https://bad:443" },
		func(o *options) { o.Proxy = "user@host:443" },
		func(o *options) { o.Proxy = "proxy:65536" },
		func(o *options) { o.Host = "169.254.169.254" },
		func(o *options) { o.Host = "localhost" },
		func(o *options) { o.Host = "remote.example.org" },
		func(o *options) { o.Name = strings.Repeat("x", 60) },
		func(o *options) { o.HTTP = 0 },
		func(o *options) { o.SSH = new(int) },
		func(o *options) { o.Token = "secret\n" },
	} {
		o := defaults()
		o.Web = true
		change(&o)
		if _, err := o.config(); err == nil {
			t.Error("accepted invalid option")
		}
	}
}

func TestPin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy")
	if err := os.WriteFile(path, []byte("a:443"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkPin(path, "a:443"); err != nil {
		t.Fatal(err)
	}
	if err := checkPin(path, "b:443"); err == nil {
		t.Fatal("proxy change accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "a:443" {
		t.Fatal("original proxy lost")
	}
}

// A mistyped proxy_server must stay correctable until the agent has enrolled.
func TestPinAllowsCorrectionBeforeEnrolment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy")
	if err := checkPin(path, "typo.example.org:443"); err != nil {
		t.Fatal(err)
	}
	if err := checkPin(path, "proxy.example.org:443"); err != nil {
		t.Fatalf("correction rejected before enrolment: %v", err)
	}
}

func TestPinWrittenOnceReady(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy")
	var ready atomic.Bool
	probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer probe.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		pinWhenReady(ctx, probe.URL, path, "a:443", 10*time.Millisecond)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("pinned before the agent was ready")
	}
	ready.Store(true)
	<-done
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "a:443" {
		t.Fatalf("pin not written once ready: %q, %v", data, err)
	}
}
