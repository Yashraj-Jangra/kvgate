package model

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func fixtureGG(version, kind uint32, dim, start uint64, dup bool) []byte {
	b := new(bytes.Buffer)
	put := func(v any) { binary.Write(b, binary.LittleEndian, v) }
	str := func(s string) { put(uint64(len(s))); b.WriteString(s) }
	b.WriteString("GGUF")
	put(version)
	put(uint64(2))
	put(uint64(2))
	str("general.architecture")
	put(uint32(8))
	str("llama")
	if dup {
		str("general.architecture")
	} else {
		str("general.alignment")
	}
	put(uint32(4))
	put(uint32(32))
	str("w")
	put(uint32(1))
	put(dim)
	put(kind)
	put(uint64(0))
	str("bias")
	put(uint32(1))
	put(uint64(2))
	put(uint32(0))
	put(start)
	for b.Len()%32 != 0 {
		b.WriteByte(0)
	}
	b.Write(make([]byte, 168))
	return b.Bytes()
}
func TestGGUF(t *testing.T) {
	parse := func(b []byte) (*Payload, error) { return readGGUF(bytes.NewReader(b), uint64(len(b))) }
	for _, v := range []uint32{2, 3} {
		data := fixtureGG(v, 12, 256, 160, false)
		p, err := parse(data)
		if err != nil || p.Bytes != 152 || p.ByType["Q4_K"] != 144 || p.ByType["F32"] != 8 || p.Architecture != "llama" {
			t.Fatal(p, err)
		}
		for i := 0; i < len(data); i++ {
			if _, err = parse(data[:i]); err == nil {
				t.Fatal(i)
			}
		}
	}
	for _, bad := range [][]byte{fixtureGG(1, 12, 256, 160, false), fixtureGG(3, 100, 256, 160, false), fixtureGG(3, 12, 255, 160, false), fixtureGG(3, 12, 256, 145, false), fixtureGG(3, 12, 256, 128, false), fixtureGG(3, 0, math.MaxUint64, 160, false), fixtureGG(3, 12, 256, 160, true)} {
		if _, err := parse(bad); err == nil {
			t.Error("accepted invalid GGUF")
		}
	}
}
func FuzzGGUF(f *testing.F) {
	f.Add(fixtureGG(3, 12, 256, 160, false))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = readGGUF(bytes.NewReader(b), uint64(len(b))) })
}
