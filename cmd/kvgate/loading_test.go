package main

import (
	"bytes"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestLoadingFeedback(t *testing.T) {
	for _, animated := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			var out bytes.Buffer
			stop := startLoading(&out, animated)
			synctest.Wait()
			time.Sleep(100 * time.Millisecond)
			stop()
			if out.Len() != 0 {
				t.Fatal("short loads should be silent")
			}
			stop = startLoading(&out, animated)
			synctest.Wait()
			time.Sleep(650 * time.Millisecond)
			stop()
			want := 1
			if animated {
				want = 3
			}
			if strings.Count(out.String(), "Loading planner inputs") != want || !strings.HasSuffix(out.String(), "\r\033[2K") {
				t.Errorf("animated=%t, output=%q", animated, out.String())
			}
		})
	}
}

func TestRedirectedTerminal(t *testing.T) {
	var out bytes.Buffer
	if runPlanner("tui", nil, strings.NewReader("q\n"), &out, &out) != 0 ||
		!strings.HasPrefix(out.String(), "KVGATE") || strings.ContainsAny(out.String(), "\r\033") {
		t.Fatalf("expected a plain transcript, got %q", out.String())
	}
}
