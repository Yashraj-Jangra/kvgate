package model

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Payload counts serialized tensors only. No inference layout is implied.
type Payload struct {
	Format       string            `json:"format"`
	Bytes        uint64            `json:"payload_bytes"`
	Declared     uint64            `json:"declared_bytes,omitempty"`
	Tensors      int               `json:"tensors"`
	Shards       int               `json:"shards"`
	ByType       map[string]uint64 `json:"bytes_by_type"`
	Architecture string            `json:"architecture,omitempty"`
}

type span struct{ start, end uint64 }

func (p *Payload) add(dtype string, n uint64) error {
	if n > math.MaxUint64-p.Bytes {
		return fmt.Errorf("tensor size overflow")
	}
	p.Tensors++
	p.ByType[dtype] += n
	p.Bytes += n
	return nil
}

func multiply(a, b uint64) (uint64, error) {
	if a != 0 && b > math.MaxUint64/a {
		return 0, fmt.Errorf("tensor size overflow")
	}
	return a * b, nil
}

func regularSize(f *os.File) (uint64, error) {
	stat, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !stat.Mode().IsRegular() {
		return 0, fmt.Errorf("expected a regular file")
	}
	return uint64(stat.Size()), nil
}

// MeasureCheckpoint verifies the index against each named shard, or measures
// a standalone file. Tensor data is never loaded or hashed.
func MeasureCheckpoint(path string) (*Payload, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	size, err := regularSize(f)
	if err != nil {
		return nil, err
	}
	p := &Payload{Format: "safetensors", Shards: 1, ByType: map[string]uint64{}}
	if strings.HasSuffix(path, ".gguf") {
		return readGGUF(f, size)
	}
	if strings.HasSuffix(path, ".safetensors") {
		if err := p.readSafe(f, size, nil); err != nil {
			return nil, err
		}
		return p, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, maxIndexBytes+1))
	if err != nil {
		return nil, err
	}
	idx, err := InspectIndex(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	p.Declared, p.Shards = idx.DeclaredBytes, idx.Shards
	fields, _ := indexFields(data)
	weights, _ := indexFields(fields["weight_map"])
	shards := map[string]map[string]bool{}
	for name, raw := range weights {
		var shard string
		_ = json.Unmarshal(raw, &shard) // validated by InspectIndex
		if !filepath.IsLocal(shard) || filepath.Clean(shard) != filepath.FromSlash(shard) {
			return nil, fmt.Errorf("invalid local shard path %q", shard)
		}
		if shards[shard] == nil {
			shards[shard] = map[string]bool{}
		}
		shards[shard][name] = true
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for name, want := range shards {
		shard, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		n, err := regularSize(shard)
		if err == nil {
			err = p.readSafe(shard, n, want)
		}
		shard.Close()
		if err != nil {
			return nil, fmt.Errorf("shard %q: %w", name, err)
		}
	}
	if p.Declared != p.Bytes {
		return nil, fmt.Errorf("index declares %d bytes, measured %d bytes", p.Declared, p.Bytes)
	}
	return p, nil
}

func (p *Payload) readSafe(r io.Reader, size uint64, want map[string]bool) error {
	var n uint64
	if binary.Read(r, binary.LittleEndian, &n) != nil || n == 0 || n > maxIndexBytes || size < n+8 {
		return fmt.Errorf("invalid or truncated safetensors header (limit 16 MiB)")
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil || data[0] != '{' || !utf8.Valid(data) {
		return fmt.Errorf("invalid safetensors header")
	}
	tensors, err := indexFields(data)
	if err != nil {
		return err
	}
	if meta, ok := tensors["__metadata__"]; ok {
		fields, err := indexFields(meta)
		if err != nil {
			return err
		}
		for _, v := range fields {
			if v[0] != '"' {
				return fmt.Errorf("metadata must contain strings")
			}
		}
		delete(tensors, "__metadata__")
	}
	if len(tensors) == 0 {
		return fmt.Errorf("empty shard")
	}
	widths := map[string]uint64{"BOOL": 1, "U8": 1, "I8": 1, "F8_E4M3": 1, "F8_E5M2": 1, "F8_E8M0": 1, "U16": 2, "I16": 2, "F16": 2, "BF16": 2, "U32": 4, "I32": 4, "F32": 4, "U64": 8, "I64": 8, "F64": 8}
	spans := make([]span, 0, len(tensors))
	for name, raw := range tensors {
		if name == "" || want != nil && !want[name] {
			return fmt.Errorf("unexpected tensor %q", name)
		}
		delete(want, name)
		fields, err := indexFields(raw)
		if err != nil {
			return err
		}
		var dtype string
		var dims, offsets []*uint64
		if json.Unmarshal(fields["dtype"], &dtype) != nil || widths[dtype] == 0 {
			return fmt.Errorf("unsupported dtype %q for %q", dtype, name)
		}
		if json.Unmarshal(fields["shape"], &dims) != nil || dims == nil || len(dims) > 64 || json.Unmarshal(fields["data_offsets"], &offsets) != nil || len(offsets) != 2 || offsets[0] == nil || offsets[1] == nil {
			return fmt.Errorf("invalid shape or offsets for %q", name)
		}
		length := widths[dtype]
		for _, d := range dims {
			if d == nil {
				return fmt.Errorf("missing dimension")
			}
			length, err = multiply(length, *d)
			if err != nil {
				return err
			}
		}
		a, b := *offsets[0], *offsets[1]
		if b < a || b-a != length {
			return fmt.Errorf("offsets disagree with shape for %q", name)
		}
		spans = append(spans, span{a, b})
		if err := p.add(dtype, length); err != nil {
			return err
		}
	}
	for name := range want {
		return fmt.Errorf("missing tensor %q", name)
	}
	sortSpans(spans)
	var end uint64
	for _, s := range spans {
		if s.start != end {
			return fmt.Errorf("overlapping or incomplete tensor offsets")
		}
		end = s.end
	}
	if end != size-n-8 {
		return fmt.Errorf("tensor offsets disagree with file length")
	}
	return nil
}

func sortSpans(spans []span) {
	slices.SortFunc(spans, func(a, b span) int {
		if a.start < b.start || a.start == b.start && a.end < b.end {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
}
