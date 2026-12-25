package observe

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Snapshot reads a single pre-filtered Prometheus text scrape. Labels are
// discarded and duplicate series are rejected instead of guessing aggregation.
// A zero fallback requires timestamps on the scrape.
func Snapshot(r io.Reader, fallback time.Time) (Sample, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil || len(b) > MaxBytes {
		return Sample{}, fmt.Errorf("cannot read snapshot up to 1 MiB")
	}
	var s Sample
	family := ""
	for i, line := range bytes.Split(b, []byte{'\n'}) {
		text := strings.TrimSpace(string(line))
		cut := strings.IndexAny(text, "{ \t")
		if cut < 1 {
			continue
		}
		name, tail := text[:cut], text[cut:]
		var field **float64
		factor := 1.0
		switch name {
		case "process_start_time_seconds":
			field = &s.Started
		case "vllm:kv_cache_usage_perc", "vllm:gpu_cache_usage_perc", "sglang:token_usage":
			field = &s.Cache
			factor = 100
		case "vllm:num_requests_waiting", "sglang:num_queue_reqs":
			field = &s.Waiting
		case "vllm:num_requests_running", "sglang:num_running_reqs":
			field = &s.Running
		case "vllm:num_preemptions_total", "vllm:num_preemptions":
			field = &s.Preemptions
		case "vllm:generation_tokens_total", "vllm:generation_tokens", "sglang:generation_tokens_total":
			field = &s.Tokens
		case "sglang:gen_throughput":
			field = &s.Rate
		case "vllm:time_to_first_token_seconds_count", "sglang:time_to_first_token_seconds_count":
			field = &s.Count
		case "vllm:time_to_first_token_seconds_sum", "sglang:time_to_first_token_seconds_sum":
			field = &s.Sum
		case "DCGM_FI_DEV_FB_USED_BYTES", "kvgate_device_memory_used_bytes":
			field = &s.Memory
			factor = 1.0 / (1 << 30)
		case "DCGM_FI_DEV_FB_USED":
			field = &s.Memory
			factor = 1.0 / 1024
		default:
			continue
		}
		if prefix, _, ok := strings.Cut(name, ":"); ok {
			if family != "" && family != prefix {
				return Sample{}, fmt.Errorf("use one engine per snapshot")
			}
			family = prefix
		}
		if *field != nil {
			return Sample{}, fmt.Errorf("duplicate %s series, filter to one target first", name)
		}
		bad := func() (Sample, error) { return Sample{}, fmt.Errorf("invalid measurement on line %d", i+1) }
		if tail[0] == '{' {
			end := strings.LastIndexByte(tail, '}')
			if end < 1 {
				return bad()
			}
			tail = tail[end+1:]
		}
		values := strings.Fields(tail)
		if len(values) < 1 || len(values) > 2 {
			return bad()
		}
		n, e := strconv.ParseFloat(values[0], 64)
		if e != nil {
			return bad()
		}
		*field = number(n * factor)
		if len(values) == 2 {
			ms, e := strconv.ParseInt(values[1], 10, 64)
			if e != nil {
				return bad()
			}
			at := time.UnixMilli(ms).UTC()
			if !s.At.IsZero() && !at.Equal(s.At) {
				return Sample{}, fmt.Errorf("mixed timestamps, use one scrape per snapshot")
			}
			s.At = at
		}
	}
	if s.At.IsZero() {
		s.At = fallback
	}
	if err := (Recording{Samples: []Sample{s}}).Validate(); err != nil {
		return Sample{}, err
	}
	return s, nil
}
