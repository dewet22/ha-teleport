package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	for range 2 {
		if err := pinProxy(path, "a:443"); err != nil {
			t.Fatal(err)
		}
	}
	if err := pinProxy(path, "b:443"); err == nil {
		t.Fatal("proxy change accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "a:443" {
		t.Fatal("original proxy lost")
	}
}
