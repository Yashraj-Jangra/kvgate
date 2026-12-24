package model

import (
	"encoding/binary"
	"fmt"
	"io"
	"unicode/utf8"
)

// Each entry describes one serialized GGML block, including its scales.
// https://github.com/ggml-org/llama.cpp/blob/master/ggml/src/ggml-common.h
var blocks = map[uint32]struct {
	name            string
	elements, bytes uint64
}{
	0: {"F32", 1, 4}, 1: {"F16", 1, 2}, 2: {"Q4_0", 32, 18}, 3: {"Q4_1", 32, 20},
	6: {"Q5_0", 32, 22}, 7: {"Q5_1", 32, 24}, 8: {"Q8_0", 32, 34},
	10: {"Q2_K", 256, 84}, 11: {"Q3_K", 256, 110}, 12: {"Q4_K", 256, 144}, 13: {"Q5_K", 256, 176}, 14: {"Q6_K", 256, 210},
	24: {"I8", 1, 1}, 25: {"I16", 1, 2}, 26: {"I32", 1, 4}, 27: {"I64", 1, 8}, 28: {"F64", 1, 8}, 30: {"BF16", 1, 2},
}

const ggLimit = 64 << 20

type ggReader struct{ io.LimitedReader }

func (g *ggReader) read(v any) error { return binary.Read(&g.LimitedReader, binary.LittleEndian, v) }
func (g *ggReader) str(limit uint64) (string, error) {
	var n uint64
	if g.read(&n) != nil || n > limit || n > uint64(g.N) {
		return "", fmt.Errorf("invalid GGUF string length")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(g, b); err != nil || !utf8.Valid(b) {
		return "", fmt.Errorf("invalid GGUF string")
	}
	return string(b), nil
}

func (g *ggReader) skip(kind uint32) error {
	n := uint64(1)
	if kind == 9 {
		if g.read(&kind) != nil || kind == 9 || g.read(&n) != nil || n > 1<<24 {
			return fmt.Errorf("invalid or nested GGUF array")
		}
	}
	if kind == 8 {
		for ; n > 0; n-- {
			var bytes uint64
			if g.read(&bytes) != nil || bytes > uint64(g.N) {
				return fmt.Errorf("invalid GGUF string")
			}
			if _, err := io.CopyN(io.Discard, g, int64(bytes)); err != nil {
				return err
			}
		}
		return nil
	}
	widths := [...]int64{1, 1, 2, 2, 4, 4, 4, 1, 0, 0, 8, 8, 8}
	if kind >= uint32(len(widths)) {
		return fmt.Errorf("unknown GGUF metadata type %d", kind)
	}
	_, err := io.CopyN(io.Discard, g, int64(n)*widths[kind])
	return err
}

func readGGUF(r io.Reader, size uint64) (*Payload, error) {
	g := &ggReader{io.LimitedReader{R: r, N: ggLimit}}
	var header struct {
		Magic           [4]byte
		Version         uint32
		Tensors, Fields uint64
	}
	if g.read(&header) != nil || string(header.Magic[:]) != "GGUF" || header.Version < 2 || header.Version > 3 || header.Fields > 65536 || header.Tensors == 0 || header.Tensors > 1<<20 {
		return nil, fmt.Errorf("invalid GGUF header, expected little-endian v2 or v3 with 1..1048576 tensors and at most 65536 fields")
	}
	p := &Payload{Format: fmt.Sprintf("GGUF v%d", header.Version), ByType: map[string]uint64{}, Shards: 1}
	alignment := uint32(32)
	keys := map[string]bool{}
	for i := uint64(0); i < header.Fields; i++ {
		k, err := g.str(65535)
		var kind uint32
		if err != nil || k == "" || keys[k] || g.read(&kind) != nil {
			return nil, fmt.Errorf("invalid or duplicate GGUF field %q", k)
		}
		keys[k] = true
		switch k {
		case "general.alignment":
			if kind != 4 || g.read(&alignment) != nil || alignment == 0 || alignment%8 != 0 {
				return nil, fmt.Errorf("invalid GGUF alignment")
			}
		case "general.architecture":
			p.Architecture, err = g.str(1024)
			if kind != 8 || err != nil {
				return nil, fmt.Errorf("invalid GGUF architecture")
			}
		default:
			if err := g.skip(kind); err != nil {
				return nil, fmt.Errorf("GGUF field %q: %w", k, err)
			}
		}
	}
	names := map[string]bool{}
	a := uint64(alignment)
	var spans []span
	for i := uint64(0); i < header.Tensors; i++ {
		name, err := g.str(64)
		var rank, kind uint32
		var start uint64
		if err != nil || name == "" || names[name] || g.read(&rank) != nil || rank < 1 || rank > 4 {
			return nil, fmt.Errorf("invalid or duplicate GGUF tensor %q", name)
		}
		names[name] = true
		dims := make([]uint64, rank)
		if g.read(dims) != nil || g.read(&kind) != nil || g.read(&start) != nil || start%a != 0 {
			return nil, fmt.Errorf("invalid GGUF descriptor %q", name)
		}
		block, ok := blocks[kind]
		if !ok || dims[0]%block.elements != 0 {
			return nil, fmt.Errorf("unsupported GGML type %d or incomplete row block in %q", kind, name)
		}
		dims[0] /= block.elements
		n := block.bytes
		for _, dim := range dims {
			n, err = multiply(n, dim)
			if err != nil || n == 0 {
				return nil, fmt.Errorf("invalid GGUF dimensions for %q", name)
			}
		}
		if start > size || n > size-start {
			return nil, fmt.Errorf("invalid GGUF offset for %q", name)
		}
		if err = p.add(block.name, n); err != nil {
			return nil, err
		}
		spans = append(spans, span{start, start + n})
	}
	sortSpans(spans)
	offset := (uint64(ggLimit-g.N) + a - 1) / a * a
	var end uint64
	for _, s := range spans {
		if offset > size || s.end > size-offset || s.start < end {
			return nil, fmt.Errorf("overlapping or truncated GGUF payload")
		}
		end = s.end
	}
	return p, nil
}
