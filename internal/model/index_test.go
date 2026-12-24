package model

import (
	"strings"
	"testing"
)

func TestInspectIndex(t *testing.T) {
	const valid = `{"metadata":{"total_size":1610612736},"weight_map":{"a":"1.safetensors","b":"1.safetensors","c":"2.safetensors"}}`
	got, err := InspectIndex(strings.NewReader(valid))
	if err != nil || got != (CheckpointIndex{1610612736, 1.5, 3, 2}) {
		t.Fatalf("index: %+v, %v", got, err)
	}
	for _, bad := range []string{
		"", "{}", "[]", valid + "{}", valid[:len(valid)-1],
		strings.Replace(valid, "1610612736", "1.1", 1),
		strings.Replace(valid, "1610612736", "-1", 1),
		strings.Replace(valid, "1610612736", "0", 1),
		strings.Replace(valid, "1610612736", "18446744073709551616", 1),
		strings.Replace(valid, "1610612736", `1,"total_size":2`, 1),
		strings.Replace(valid, "1.safetensors", "model.bin", 1),
		strings.Replace(valid, `"b"`, `"a"`, 1),
		strings.Replace(valid, `"b"`, `""`, 1),
		`{"metadata":{"total_size":1},"weight_map":{}}`,
		`{"metadata":{"total_size":1},"weight_map":{"x":null}}`,
	} {
		if _, err := InspectIndex(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := InspectIndex(strings.NewReader(valid + strings.Repeat(" ", maxIndexBytes))); err == nil {
		t.Fatal("accepted oversized file")
	}
}
