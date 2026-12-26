//go:build teams

package team

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccess(t *testing.T) {
	key, d, e := Key()
	if e != nil {
		t.Fatal(e)
	}
	proxy, sig, e := Key()
	if e != nil {
		t.Fatal(e)
	}
	raw := `{"retention_days":7,"proxy_sha256":"` + sig + `","members":[{"id":"root","role":"admin","sha256":"` + d + `"},{"id":"ann","role":"guest","subject":"ann@example.org","projects":["abc"]}]}`
	a, e := access(raw)
	if e != nil {
		t.Fatal(e)
	}
	for _, b := range []string{strings.Replace(raw, sig, d, 1), strings.Replace(raw, "guest", "owner", 1), strings.Replace(raw, "abc", "*", 1), raw + "{}", strings.Replace(raw, "ann\",", "root\",", 1)} {
		if _, e := access(b); e == nil {
			t.Fatal("accepted bad access file")
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.SetBasicAuth("root", key)
	if m, ok := a.auth(r); !ok || !m.allows("x") {
		t.Fatal("basic")
	}
	r.SetBasicAuth("ann", key)
	if _, ok := a.auth(r); ok {
		t.Fatal("wrong basic identity")
	}
	r.Header.Del("Authorization")
	r.Header.Set("X-Kvgate-Subject", "ann@example.org")
	if _, ok := a.auth(r); ok {
		t.Fatal("no proxy credential")
	}
	r.Header.Set("X-Kvgate-Proxy", proxy)
	if m, ok := a.auth(r); !ok || m.allows("x") || !m.allows("abc") {
		t.Fatal("sso")
	}
	r.Header.Set("Authorization", "Bearer "+key)
	if _, ok := a.auth(r); ok {
		t.Fatal("mixed credentials")
	}
}
