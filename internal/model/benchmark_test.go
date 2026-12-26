package model

import (
	"bytes"
	"os"
	"testing"
)

// Exercise unknown metadata without adding a large generated fixture to Git.
func paddedModel(t testing.TB) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Replace(raw, []byte("{"), []byte(`{"padding":"`+string(bytes.Repeat([]byte("x"), 128<<10))+`",`), 1)
}

func TestLargeModelMetadata(t *testing.T) {
	input := paddedModel(t)
	if _, err := Parse(input); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{input[:len(input)/2], append(input, '{'), bytes.Repeat([]byte("["), 12000)} {
		if _, err := Parse(bad); err == nil {
			t.Fatal("accepted malformed model")
		}
	}
}

func BenchmarkModelParse(b *testing.B) {
	input := paddedModel(b)
	b.ReportAllocs()
	b.SetBytes(int64(len(input)))
	for b.Loop() {
		if _, err := Parse(input); err != nil {
			b.Fatal(err)
		}
	}
}
