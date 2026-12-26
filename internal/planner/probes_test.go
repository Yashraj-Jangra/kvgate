package planner

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestOperationalProbes(t *testing.T) {
	s, e := New("")
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse("http://127.0.0.1:8787")
	h := s.HostedHandler(u, nil, func() error { return errors.New("sensitive") })
	for _, tc := range []struct {
		path string
		code int
	}{{"/healthz", 200}, {"/readyz", 503}, {"/api/session", 200}, {"/metrics", 200}} {
		r := httptest.NewRequest("GET", u.String()+tc.path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b := w.Body.String()
		if w.Code != tc.code || strings.Contains(b, "sensitive") {
			t.Fatal(tc, w.Code)
		}
		if tc.path == "/metrics" && (!strings.Contains(b, "kvgate_requests_total 1\n") || strings.Contains(b, "llama")) {
			t.Fatal(b)
		}
	}
}
