package model

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func safeFixture(header string, n int) []byte {
	b := new(bytes.Buffer)
	binary.Write(b, binary.LittleEndian, uint64(len(header)))
	b.WriteString(header)
	b.Write(make([]byte, n))
	return b.Bytes()
}

func TestMeasureCheckpoint(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := `{"a":{"dtype":"F16","shape":[2],"data_offsets":[0,4]}}`
	b := `{"b":{"dtype":"U8","shape":[],"data_offsets":[0,1]}}`
	idx := `{"metadata":{"total_size":5},"weight_map":{"a":"a.safetensors","b":"b.safetensors"}}`
	path := put("model.index.json", []byte(idx))
	put("a.safetensors", safeFixture(a, 4))
	if _, err := MeasureCheckpoint(path); err == nil {
		t.Fatal("missing shard")
	}
	put("b.safetensors", safeFixture(b, 1))
	p, err := MeasureCheckpoint(path)
	if err != nil || p.Bytes != 5 || p.Tensors != 2 || p.ByType["F16"] != 4 || p.Declared != 5 {
		t.Fatal(p, err)
	}
	for _, bad := range []string{strings.Replace(idx, ":5", ":6", 1), strings.Replace(idx, `"a"`, `"x"`, 1), strings.Replace(idx, "a.safe", "../a.safe", 1)} {
		if _, err := MeasureCheckpoint(put("bad.json", []byte(bad))); err == nil {
			t.Error(bad)
		}
	}
	for _, bad := range []string{a[:len(a)-1], strings.Replace(a, "[2]", "[9223372036854775808]", 1), strings.Replace(a, "0,4", "1,5", 1), strings.Replace(a, `"F16"`, `"F16","dtype":"I16"`, 1), strings.Replace(a, "[2]", "[null]", 1)} {
		if _, err := MeasureCheckpoint(put("bad.safetensors", safeFixture(bad, 4))); err == nil {
			t.Error(bad)
		}
	}
}
func FuzzSafetensors(f *testing.F) {
	f.Add(`{"a":{"dtype":"I8","shape":[],"data_offsets":[0,1]}}`)
	f.Fuzz(func(t *testing.T, h string) {
		data := safeFixture(h, 1)
		p := Payload{ByType: map[string]uint64{}}
		_ = p.readSafe(bytes.NewReader(data), uint64(len(data)), nil)
	})
}
