package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPlainTerminalTranscript(t *testing.T) {
	for _, tc := range []struct{ name, term, noColor string }{
		{"pipe", "xterm-256color", ""}, {"dumb", "dumb", ""}, {"no color", "xterm", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TERM", tc.term)
			t.Setenv("NO_COLOR", tc.noColor)
			for _, ending := range []string{"\r\n", "\n"} {
				var out, stderr bytes.Buffer
				input := strings.Join([]string{"pin", "requests 80", "restore", "q", ""}, ending)
				rc := runPlanner("tui", []string{"--fullscreen"}, strings.NewReader(input), &out, &stderr)
				s := out.String()
				if rc != 0 || strings.Contains(s, "\x1b") || !strings.Contains(s, "33.46") || !strings.Contains(s, "FAIL") || strings.LastIndex(s, "PASS") < strings.LastIndex(s, "FAIL") {
					t.Fatalf("exit %d %s %.340s", rc, stderr.String(), s)
				}
			}
		})
	}
}
