package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func enrol(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "host_uuid"), []byte("uuid"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPin(t *testing.T) {
	dir := t.TempDir()
	enrol(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "ha-proxy"), []byte("a:443"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkPin(dir, "a:443"); err != nil {
		t.Fatal(err)
	}
	if err := checkPin(dir, "b:443"); err == nil {
		t.Fatal("proxy change accepted")
	}
	data, err := os.ReadFile(filepath.Join(dir, "ha-proxy"))
	if err != nil || string(data) != "a:443" {
		t.Fatal("original proxy lost")
	}
}

// A mistyped proxy_server must stay correctable until the agent has enrolled,
// including a pin left by a version that recorded it before enrolment.
func TestPinAllowsCorrectionBeforeEnrolment(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ha-proxy"), []byte("typo.example.org:443"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkPin(dir, "proxy.example.org:443"); err != nil {
		t.Fatalf("correction rejected before enrolment: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ha-proxy")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale pin kept")
	}
}

// An enrolled agent without a pin, for example after a stop before the pin was
// written, is pinned at startup rather than left unguarded.
func TestPinWrittenAtStartupWhenEnrolled(t *testing.T) {
	dir := t.TempDir()
	enrol(t, dir)
	if err := checkPin(dir, "a:443"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ha-proxy"))
	if err != nil || string(data) != "a:443" {
		t.Fatalf("enrolled agent not pinned: %q, %v", data, err)
	}
}

func TestPinWrittenOnEnrolment(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		pinOnEnrolment(ctx, dir, "a:443", 10*time.Millisecond)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "ha-proxy")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("pinned before enrolment")
	}
	enrol(t, dir)
	<-done
	data, err := os.ReadFile(filepath.Join(dir, "ha-proxy"))
	if err != nil || string(data) != "a:443" {
		t.Fatalf("pin not written on enrolment: %q, %v", data, err)
	}
}
