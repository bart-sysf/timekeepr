package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func exec(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, nil, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"--version"}} {
		code, out, errs := exec(t, args...)
		if code != 2 || out != "" || !strings.Contains(errs, "Usage:") {
			t.Errorf("%v: code %d out %q err %q", args, code, out, errs)
		}
	}
}

func TestVersion(t *testing.T) {
	code, out, _ := exec(t, "version")
	if code != 0 || out != "dev\n" {
		t.Fatalf("code %d out %q", code, out)
	}
	old := version
	version = "1.2.3"
	defer func() { version = old }()
	if _, out, _ := exec(t, "version"); out != "1.2.3\n" {
		t.Fatalf("out %q", out)
	}
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(404)
		}
	}))
	defer ok.Close()
	if code, _, errs := exec(t, "healthcheck", "--url", ok.URL+"/healthz"); code != 0 || errs != "" {
		t.Errorf("200: code %d err %q", code, errs)
	}
	code, _, errs := exec(t, "healthcheck", "--url", ok.URL+"/other")
	if code != 1 || !strings.Contains(errs, "404") {
		t.Errorf("404: code %d err %q", code, errs)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	_ = ln.Close()
	code, _, errs = exec(t, "healthcheck", "--url", "http://"+addr+"/healthz")
	if code != 1 || errs == "" {
		t.Errorf("unreachable: code %d err %q", code, errs)
	}
}

func TestHealthcheckBadFlagExitsOne(t *testing.T) {
	if code, _, errs := exec(t, "healthcheck", "--bogus"); code != 1 || errs == "" {
		t.Errorf("code %d err %q", code, errs)
	}
}

func TestHealthcheckTimesOut(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer slow.Close()
	start := time.Now()
	code, _, errs := exec(t, "healthcheck", "--url", slow.URL)
	if code != 1 || errs == "" || time.Since(start) > 5*time.Second {
		t.Errorf("code %d err %q after %s", code, errs, time.Since(start))
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func TestServeRejectsBadConfig(t *testing.T) {
	var errb bytes.Buffer
	code := run(context.Background(), []string{"serve"}, []string{"TIMEKEEPR_LISTN=:1"}, nil, nil, &errb)
	if code != 1 || strings.TrimSpace(errb.String()) != "config: unknown variable TIMEKEEPR_LISTN" {
		t.Fatalf("code %d err %q", code, errb.String())
	}
}

func TestServeRunsAndStops(t *testing.T) {
	dir := t.TempDir()
	addr := freeAddr(t)
	env := []string{"TIMEKEEPR_LISTEN=" + addr, "TIMEKEEPR_DATA_DIR=" + dir, "TIMEKEEPR_LOG_LEVEL=debug", "TIMEKEEPR_DEV=true"}
	ctx, cancel := context.WithCancel(context.Background())
	var out, errb bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"serve"}, env, nil, &out, &errb) }()

	ready := false
	for range 100 {
		if resp, err := http.Get("http://" + addr + "/readyz"); err == nil {
			ready = resp.StatusCode == 200
			_ = resp.Body.Close()
			if ready {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		cancel()
		t.Fatalf("server never became ready: %s", errb.String())
	}

	// A second server on the same data directory must refuse to start.
	var errb2 bytes.Buffer
	code := run(context.Background(), []string{"serve"},
		[]string{"TIMEKEEPR_LISTEN=" + freeAddr(t), "TIMEKEEPR_DATA_DIR=" + dir, "TIMEKEEPR_DEV=true"}, nil, nil, &errb2)
	if want := "database: another TimeKeepr server is using " + dir; code != 1 || !strings.Contains(errb2.String(), want) {
		t.Errorf("second serve: code %d err %q", code, errb2.String())
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}
	log := errb.String()
	for _, want := range []string{`"msg":"starting"`, `"version":"dev"`, addr, dir, `"msg":"shutdown"`} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %s: %s", want, log)
		}
	}

}

func TestServeWarnsWithoutTrustedProxies(t *testing.T) {
	const warning = "no trusted proxies configured: all clients behind a proxy share one login limit"
	for proxies, want := range map[string]int{"": 1, "172.16.240.0/24": 0} {
		addr := freeAddr(t)
		env := []string{"TIMEKEEPR_LISTEN=" + addr, "TIMEKEEPR_DATA_DIR=" + t.TempDir(),
			"TIMEKEEPR_EXTERNAL_ORIGIN=https://timekeepr.example.com"}
		if proxies != "" {
			env = append(env, "TIMEKEEPR_TRUSTED_PROXIES="+proxies)
		}
		ctx, cancel := context.WithCancel(context.Background())
		var errb bytes.Buffer
		done := make(chan int, 1)
		go func() { done <- run(ctx, []string{"serve"}, env, nil, nil, &errb) }()
		ready := false
		for range 100 {
			if resp, err := http.Get("http://" + addr + "/readyz"); err == nil {
				ready = resp.StatusCode == 200
				_ = resp.Body.Close()
				if ready {
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		cancel()
		if code := <-done; code != 0 || !ready {
			t.Fatalf("exit %d, ready %v: %s", code, ready, errb.String())
		}
		if got := strings.Count(errb.String(), warning); got != want {
			t.Errorf("proxies %q: %d warnings, want %d: %s", proxies, got, want, errb.String())
		}
	}
}
