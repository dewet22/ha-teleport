package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	state           = "/data/teleport"
	agentBinary     = "/usr/local/bin/teleport"
	diagnosticsAddr = "127.0.0.1:8100"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// checkPin refuses a proxy_server that differs from the one the agent enrolled
// with. Teleport writes host_uuid only once it has joined, so before that any
// pin is stale (earlier versions pinned the first attempt) and the address can
// still be corrected. An enrolled agent without a pin is pinned now.
func checkPin(dir, proxy string) error {
	pin := filepath.Join(dir, "ha-proxy")
	if !enrolled(dir) {
		if err := os.Remove(pin); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	previous, err := os.ReadFile(pin)
	if errors.Is(err, os.ErrNotExist) {
		return writeAtomic(pin, proxy)
	}
	if err != nil {
		return err
	}
	if string(previous) != proxy {
		return fmt.Errorf("proxy_server %q differs from %q, the proxy this app enrolled with; restore it, or reinstall the app to enrol with a new proxy (see Recovery in the documentation)", proxy, previous)
	}
	return nil
}

func enrolled(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "host_uuid"))
	return err == nil
}

func run() error {
	raw, err := os.ReadFile("/data/options.json")
	if err != nil {
		return err
	}
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return errors.New("malformed Supervisor options")
	}
	config, err := o.config()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(state, 0700); err != nil {
		return err
	}
	if err = os.Chown(state, 65532, 65532); err != nil {
		return err
	}
	if err = syscall.Setgroups(nil); err != nil {
		return err
	}
	if err = syscall.Setgid(65532); err != nil {
		return err
	}
	if err = syscall.Setuid(65532); err != nil {
		return err
	}

	if !enrolled(state) && o.Token == "" {
		return errors.New("first enrolment requires join_token")
	}
	if err = checkPin(state, o.Proxy); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("/dev/shm", "teleport-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "teleport.yaml")
	if err = os.WriteFile(path, config, 0600); err != nil {
		return err
	}
	args := []string{"start", "--config=" + path, "--diag-addr=" + diagnosticsAddr}
	if o.Token != "" {
		secret := filepath.Join(dir, "token")
		if err = os.WriteFile(secret, []byte(o.Token), 0600); err != nil {
			return err
		}
		args = append(args, "--token="+secret)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	var restarts atomic.Uint64
	handler := statusHandler("http://"+diagnosticsAddr+"/readyz", agentVersion(ctx), &restarts)
	go func() {
		srv := http.Server{Addr: ":8099", ReadHeaderTimeout: 5 * time.Second, Handler: handler}
		if err := srv.ListenAndServe(); err != nil {
			log.Print(err)
			stop()
		}
	}()
	if !enrolled(state) {
		go pinOnEnrolment(ctx, state, o.Proxy, time.Second)
	}
	delay := time.Second
	for attempt := uint64(0); ctx.Err() == nil; attempt++ {
		cmd := exec.CommandContext(ctx, agentBinary, args...)
		cmd.Env = []string{"HOME=" + dir, "TELEPORT_TOOLS_VERSION=off", "PATH=/usr/local/bin:/usr/bin"}
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 10 * time.Second
		start := time.Now()
		if err = cmd.Start(); err != nil {
			return err
		}
		restarts.Store(attempt)
		err = cmd.Wait()
		if ctx.Err() != nil {
			break
		}
		if time.Since(start) > 5*time.Minute {
			delay = time.Second
		}
		wait := delay + rand.N(delay)
		log.Printf("Teleport stopped (%v), retrying in %v. Check connectivity and enrolment.", err, wait)
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		delay = min(delay*2, 30*time.Second)
	}
	return nil
}

// pinOnEnrolment records proxy_server as soon as the agent first joins.
func pinOnEnrolment(ctx context.Context, dir, proxy string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for !enrolled(dir) {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
	if err := writeAtomic(filepath.Join(dir, "ha-proxy"), proxy); err != nil {
		log.Printf("could not record proxy_server: %v", err)
	}
}

func writeAtomic(path, data string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(data), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
