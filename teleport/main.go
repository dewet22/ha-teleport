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
// with. Nothing is pinned until enrolment succeeds, so a mistyped first attempt
// can still be corrected through the app options.
func checkPin(path, proxy string) error {
	previous, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if string(previous) != proxy {
		return fmt.Errorf("proxy_server %q differs from %q, the proxy this app enrolled with; restore it, or reinstall the app to enrol with a new proxy (see Recovery in the documentation)", proxy, previous)
	}
	return nil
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

	if _, err = os.Stat(state + "/host_uuid"); errors.Is(err, os.ErrNotExist) && o.Token == "" {
		return errors.New("first enrolment requires join_token")
	}
	if err = checkPin(state+"/ha-proxy", o.Proxy); err != nil {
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
	if _, err = os.Stat(state + "/ha-proxy"); errors.Is(err, os.ErrNotExist) {
		go pinWhenReady(ctx, "http://"+diagnosticsAddr+"/readyz", state+"/ha-proxy", o.Proxy, time.Second)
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

// pinWhenReady records proxy_server once the agent first reports ready, which
// it only does after joining the cluster.
func pinWhenReady(ctx context.Context, readyURL, path, proxy string, interval time.Duration) {
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, readyURL, nil)
		if err != nil {
			return
		}
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				if err = writeAtomic(path, proxy); err != nil {
					log.Printf("could not record proxy_server: %v", err)
				}
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func writeAtomic(path, data string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(data), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
