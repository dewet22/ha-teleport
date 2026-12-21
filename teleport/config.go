package main

import (
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

type options struct {
	Proxy string `json:"proxy_server"`
	Name  string `json:"name"`
	Host  string `json:"host"`
	Web   bool   `json:"web_enabled"`
	HTTP  int    `json:"http_port"`
	SSH   *int   `json:"ssh_port"`
	Token string `json:"join_token"`
}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var token = regexp.MustCompile("^[A-Za-z0-9._-]{1,512}$")

func validPort(n int) bool { return n > 0 && n <= 65535 }

func dnsName(s string) bool {
	if len(s) > 253 || !strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyz") {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

func (o options) config() ([]byte, error) {
	host, port, err := net.SplitHostPort(o.Proxy)
	n, e := strconv.Atoi(port)
	if err != nil || !dnsName(host) || e != nil || !validPort(n) || strconv.Itoa(n) != port {
		return nil, errors.New("proxy_server must be a DNS name and port")
	}
	if !label.MatchString(o.Name) || len(o.Name) > 59 {
		return nil, errors.New("invalid name")
	}
	ip, _ := netip.ParseAddr(o.Host)
	if !(ip.Is4() && ip.IsPrivate()) && !(dnsName(o.Host) && !strings.Contains(o.Host, ".") && o.Host != "localhost") {
		return nil, errors.New("host must be a local hostname or private IPv4 address")
	}
	if !validPort(o.HTTP) || (o.SSH != nil && !validPort(*o.SSH)) {
		return nil, errors.New("invalid port")
	}
	if !o.Web && o.SSH == nil {
		return nil, errors.New("enable web_enabled or supply ssh_port")
	}
	if o.Token != "" && !token.MatchString(o.Token) {
		return nil, errors.New("invalid join_token")
	}
	var apps []any
	add := func(name, service, scheme string, p int) {
		apps = append(apps, map[string]any{"name": name, "uri": scheme + "://" + o.Host + ":" + strconv.Itoa(p), "labels": map[string]string{"site": o.Name, "service": service}})
	}
	if o.Web {
		add(o.Name, "web", "http", o.HTTP)
	}
	if o.SSH != nil {
		add(o.Name+"-ssh", "ssh", "tcp", *o.SSH)
	}
	disabled := map[string]string{"enabled": "no"}
	return json.Marshal(map[string]any{
		"version":      "v3",
		"teleport":     map[string]string{"nodename": o.Name, "proxy_server": o.Proxy, "data_dir": state},
		"auth_service": disabled, "proxy_service": disabled, "ssh_service": disabled,
		"app_service": map[string]any{"enabled": "yes", "apps": apps},
	})
}
