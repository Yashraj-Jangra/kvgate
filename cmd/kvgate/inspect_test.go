package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestInspectCommand(t *testing.T) {
	path := "../../examples/model.safetensors.index.json"
	for _, tc := range []struct {
		args []string
		exit int
		want string
	}{
		{[]string{"inspect", path}, 0, "1.500 GiB (1610612736 bytes)"},
		{[]string{"inspect", "--format", "json", path}, 0, `"source":"metadata.total_size"`},
		{[]string{"inspect", "--help"}, 0, "usage:"},
		{[]string{"inspect", "--format", "sarif", path}, 2, "usage:"},
		{[]string{"inspect", "missing.json"}, 2, "kvgate inspect:"},
		{[]string{"inspect", "../../testdata/gpt2.json"}, 2, "metadata"},
	} {
		var out, stderr bytes.Buffer
		code := run(tc.args, &out, &stderr)
		if code != tc.exit || !strings.Contains(out.String()+stderr.String(), tc.want) {
			t.Errorf("%v: %d: %s %s", tc.args, code, out.String(), stderr.String())
		}
		if strings.Contains(tc.want, "source") && !json.Valid(out.Bytes()) {
			t.Fatal("invalid JSON")
		}
	}
}
