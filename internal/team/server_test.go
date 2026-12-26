//go:build teams

package team

import (
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestProtectedRoutes(t *testing.T) {
	s := testStore(t)
	sess, e := planner.New("")
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse("https://plan.example")
	admin, d, _ := Key()
	guest, g, _ := Key()
	h := s.Handler(u, sess, Access{Members: []Member{{ID: "root", Role: "admin", SHA: d}, {ID: "guest", Role: "guest", SHA: g, Projects: []string{"alpha"}}}, Days: 7})
	request := func(path, key, body string, code int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, u.String()+path, strings.NewReader(body))
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		r.Header.Set("Content-Type", "application/json")
		if body != "no header" {
			r.Header.Set("X-Kvgate-Write", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	for _, p := range []string{"/", "/app.js", "/api/session", "/metrics", "/api/team"} {
		request(p, "", "", 401)
	}
	request("/healthz", "", "", 200)
	request("/readyz", "", "", 200)
	if !strings.Contains(request("/api/v1/health", "", "", 401), "authentication") {
		t.Fatal("expected typed auth error")
	}
	request("/api/v1/models", guest, "", 200)
	request("/metrics", guest, "", 403)
	request("/metrics", admin, "", 200)
	request("/api/team", admin, "no header", 403)
	request("/api/team", admin, strings.Repeat(" ", 18000)+"{}", 400)
	create := `{"Action":"create","Project":"alpha"}`
	request("/api/team", guest, create, 403)
	request("/api/team", admin, create, 204)
	request("/api/team", admin, strings.Replace(create, "alpha", "beta", 1), 204)
	request("/api/team", admin, `{"Action":"save","Project":"alpha","Kind":"policy","Name":"safe","Data":{"MaxVRAMPct":90}}`, 204)
	request("/api/team?project=beta", guest, "", 403)
	request("/api/team?audit", guest, "", 403)
	request("/api/team?audit", admin, "", 200)
	if b := request("/api/team", guest, "", 200); strings.Contains(b, "beta") || strings.Contains(b, g) || !strings.Contains(b, "alpha") {
		t.Fatal(b)
	}
	if !strings.Contains(request("/api/team?project=alpha", guest, "", 200), "safe") {
		t.Fatal("no policy")
	}
	s.Close()
	request("/readyz", "", "", 503)
}
