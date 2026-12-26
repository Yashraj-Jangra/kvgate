//go:build teams

package main

import (
	"bytes"
	"encoding/json"
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTeamInit(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "access.json")
	var out bytes.Buffer
	args := []string{"team", "init", file}
	if run(args, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	var k map[string]string
	if e := json.Unmarshal(out.Bytes(), &k); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(file)
	if e != nil || strings.Contains(string(b), k["key"]) || !strings.Contains(string(b), k["sha256"]) {
		t.Fatal("unexpected access file")
	}
	if run(args, &out, &out) != 2 {
		t.Fatal("overwrote access file")
	}
	s, _ := planner.New("")
	u, _ := url.Parse("http://127.0.0.1")
	db := filepath.Join(dir, "projects.db")
	_, closeDB, e := teamHandler(s, u, db, file, &out)
	if e != nil {
		t.Fatal(e)
	}
	closeDB()
	for _, a := range [][]string{{"backup", db, db + ".bak"}, {"restore", db + ".bak", db + ".copy"}, {"rollback", db + ".copy"}, {"migrate", db + ".copy"}} {
		if runTeam(a, &out, &out) != 0 {
			t.Fatal(out.String())
		}
	}
}
