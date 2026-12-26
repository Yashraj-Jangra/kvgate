// Package localfile bounds local configuration and prompt reads before decoding.
package localfile

import (
	"fmt"
	"io"
	"os"
)

const (
	YAML   = 1 << 20
	Model  = 16 << 20
	Prompt = 32 << 20
)

// Read accepts exactly limit bytes. The extra byte distinguishes overflow
// from a complete input even when the file size changes during the read.
func Read(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return b, nil
}
