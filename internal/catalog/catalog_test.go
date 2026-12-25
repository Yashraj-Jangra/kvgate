package catalog

import "testing"

func TestCatalog(t *testing.T) {
	s, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"apple-m4-32gb", "aws-g5.xlarge", "custom", "kimi-k2", "h100-80gb", "gaudi3-128gb", "mi300x-192gb"} {
		if len(s.Find(id, true).Records) != 1 {
			t.Fatal(id)
		}
	}
	if len(s.Find("embedding", false).Records) != 1 {
		t.Fatal("search")
	}
	s.Records = append(s.Records, s.Records[0])
	if s.Validate() == nil {
		t.Fatal("duplicate accepted")
	}
}
