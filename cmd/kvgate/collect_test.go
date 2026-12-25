package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCollect(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/metrics", 302)
			return
		}
		if r.URL.Path != "/metrics" {
			http.Error(w, "private", 503)
			return
		}
		step := calls.Add(1)
		fmt.Fprintf(w, "vllm:generation_tokens_total %d %d\n", step*100, int64(1700000000000)+int64(step)*2000)
	}))
	defer server.Close()
	var b bytes.Buffer
	if run([]string{"monitor", "--url", server.URL + "/metrics", "--samples", "2", "--interval", "100ms"}, &b, &b) != 0 || !strings.Contains(b.String(), "50  false") {
		t.Fatal(b.String())
	}
	for _, url := range []string{server.URL + "/redirect", server.URL + "/bad", server.URL + "?private=1", "file:///tmp/foo", "https://private@example.org"} {
		if _, err := collectMetrics(context.Background(), url, 1, time.Second, time.Second); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("redirect followed")
	}
	server.Close()
	if run([]string{"monitor", "--url", server.URL}, &b, &b) != 2 {
		t.Fatal("unavailable endpoint")
	}
	if run([]string{"check", "--config", "../../examples/kvgate.yaml"}, &b, &b) != 0 {
		t.Fatal("monitor failure affected offline check")
	}
}
