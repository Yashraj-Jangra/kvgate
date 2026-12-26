package localfile

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestNoTruncation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "input")
	for _, size := range []int{0, YAML - 1, YAML, YAML + 1} {
		want := bytes.Repeat([]byte{'x'}, size)
		if err := os.WriteFile(p, want, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := Read(p, YAML)
		if size > YAML {
			if err == nil || got != nil {
				t.Fatal("oversize read returned partial data")
			}
		} else if err != nil || !bytes.Equal(got, want) {
			t.Fatal(size, err)
		}
	}
}
