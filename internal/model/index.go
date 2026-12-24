package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const maxIndexBytes = 16 << 20

// CheckpointIndex describes a publisher's declarations, not resident VRAM.
// No paths named in the index are opened.
type CheckpointIndex struct {
	DeclaredBytes uint64  `json:"declared_bytes"`
	DeclaredGiB   float64 `json:"declared_gib"`
	Tensors       int     `json:"tensors"`
	Shards        int     `json:"shards"`
}

// InspectIndex reads the Hugging Face sharded safetensors index format.
func InspectIndex(r io.Reader) (CheckpointIndex, error) {
	var result CheckpointIndex
	data, err := io.ReadAll(io.LimitReader(r, maxIndexBytes+1))
	if err != nil {
		return result, err
	}
	if len(data) > maxIndexBytes || !utf8.Valid(data) {
		return result, fmt.Errorf("expected a UTF-8 index of at most 16 MiB")
	}
	root, err := indexFields(data)
	if err != nil {
		return result, fmt.Errorf("index: %w", err)
	}
	meta, err := indexFields(root["metadata"])
	if err != nil {
		return result, fmt.Errorf("metadata: %w", err)
	}
	var size uint64
	if err := json.Unmarshal(meta["total_size"], &size); err != nil || size == 0 {
		return result, fmt.Errorf("metadata.total_size must be a positive integer byte count")
	}
	weights, err := indexFields(root["weight_map"])
	if err != nil || len(weights) == 0 {
		return result, fmt.Errorf("weight_map must be a nonempty object with unique tensor names")
	}
	shards := make(map[string]struct{})
	for tensor, raw := range weights {
		var shard string
		if strings.TrimSpace(tensor) == "" || json.Unmarshal(raw, &shard) != nil ||
			!strings.HasSuffix(shard, ".safetensors") || strings.TrimSuffix(shard, ".safetensors") == "" {
			return result, fmt.Errorf("weight_map must map nonempty tensor names to .safetensors files")
		}
		shards[shard] = struct{}{}
	}
	return CheckpointIndex{DeclaredBytes: size, DeclaredGiB: float64(size) / (1 << 30),
		Tensors: len(weights), Shards: len(shards)}, nil
}

// encoding/json normally overwrites duplicate names. Reject them so a repeated
// tensor or size field cannot silently change the reported counts.
func indexFields(data []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok || fields[key] != nil {
			return nil, fmt.Errorf("invalid or duplicate object key")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = value
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') {
		return nil, fmt.Errorf("unterminated object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected content after object")
	}
	return fields, nil
}
