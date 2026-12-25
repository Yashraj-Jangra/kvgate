package report

import (
	"bytes"
	"encoding/csv"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"strings"
	"testing"
)

func TestCSV(t *testing.T) {
	r := sampleResult(false)
	r.Inputs = append(r.Inputs, budget.Input{Source: " =evil()", Value: "a,b\nc"})
	var b bytes.Buffer
	if err := WriteCSV(&b, r, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(b.Bytes())).ReadAll()
	if err != nil || len(rows) < 10 || !strings.Contains(b.String(), "' =evil()") || !strings.Contains(b.String(), "KVG001") {
		t.Fatal(err, b.String())
	}
	if WriteCSV(failingWriter{}, r, nil) == nil {
		t.Error("writer failure lost")
	}
}
