package main

import (
	"bytes"
	"testing"
)

func TestNoAnonymousFallback(t *testing.T) {
	var b bytes.Buffer
	t.Setenv("KVGATE_DB", "")
	t.Setenv("KVGATE_TEAM_FILE", "missing.json")
	if runPlanner("web", []string{"--port", "0"}, &b, &b, &b) != 2 {
		t.Fatal("incomplete team config")
	}
	t.Setenv("KVGATE_DB", "missing.db")
	if runPlanner("web", []string{"--port", "0"}, &b, &b, &b) != 2 {
		t.Fatal("missing access file")
	}
	if runPlanner("web", []string{"--port", "0", "--origin", "http://example.org"}, &b, &b, &b) != 2 {
		t.Fatal("unsafe team origin")
	}
}
