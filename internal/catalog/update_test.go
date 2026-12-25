package catalog

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPinnedUpdate(t *testing.T) {
	s, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(s)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing auth")
		}
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/other", 302)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	pin := fmt.Sprintf("%x", sha256.Sum256(data))
	path := filepath.Join(t.TempDir(), "new.json")
	fetch := func(suffix, hash string) error {
		return Update(server.URL+suffix, hash, path, "test", server.Client().Transport)
	}
	if fetch("/redirect", pin) == nil || fetch("", fmt.Sprintf("%064d", 0)) == nil {
		t.Fatal("unverified catalog accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
	if err = fetch("", pin); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || len(loaded.Records) != len(s.Records) || fetch("", pin) == nil {
		t.Fatal("snapshot mismatch or overwrite")
	}
}
