package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yashraj-Jangra/kvgate/internal/localfile"
)

func TestOfflineReadLimits(t *testing.T) {
	for _, tc := range []struct {
		flag string
		size int64
	}{
		{"--config", localfile.YAML}, {"--model-config", localfile.Model}, {"--prompt", localfile.Prompt},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "oversize")
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, tc.size+1); err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			args := []string{"check", "--config", "../../examples/kvgate.yaml", tc.flag, path}
			if code := run(args, &out, &stderr); code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), "input exceeds") {
				t.Fatalf("code %d stderr %.150s", code, stderr.String())
			}
		})
	}
}
