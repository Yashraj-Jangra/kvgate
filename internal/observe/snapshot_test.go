package observe

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestEngines(t *testing.T) {
	v, err := Snapshot(strings.NewReader(`vllm:kv_cache_usage_perc{model_name="private data"} 0.32 1700000000123
 vllm:num_requests_waiting 2
 vllm:num_requests_running 4
 vllm:num_preemptions_total 1
 DCGM_FI_DEV_FB_USED_BYTES 2147483648
 server_request_body{content="secret"} 1`), time.Time{})
	if err != nil || v.At.UnixMilli() != 1700000000123 || *v.Memory != 2 || *v.Cache != 32 || *v.Waiting != 2 || *v.Running != 4 || *v.Preemptions != 1 {
		t.Fatal(err, v)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "secret") {
		t.Fatal(string(b))
	}
	s, err := Snapshot(strings.NewReader(`sglang:token_usage 0.25
 sglang:num_queue_reqs 1
 sglang:num_running_reqs 5
 sglang:gen_throughput 45
 sglang:time_to_first_token_seconds_sum 0.4
 sglang:time_to_first_token_seconds_count 2
 DCGM_FI_DEV_FB_USED 1024`), stamp(0))
	if err != nil || *s.Memory != 1 || *s.Rate != 45 || *s.Cache != 25 || *s.Count != 2 || *s.Sum != .4 {
		t.Fatal(s, err)
	}
}
func TestAmbiguous(t *testing.T) {
	for _, s := range []string{"vllm:num_requests_running 1\nvllm:num_requests_running 2", "sglang:gen_throughput NaN", "sglang:num_queue_reqs 2 3\nsglang:num_running_reqs 3 4", "unused 4", "vllm:num_requests_waiting 2\nsglang:token_usage .2"} {
		if _, err := Snapshot(strings.NewReader(s), stamp(0)); err == nil {
			t.Fatal(s)
		}
	}
}
