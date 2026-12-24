package model

import "testing"

func TestContradictoryDecoder(t *testing.T) {
	prefix := `{"num_hidden_layers":2,"num_attention_heads":4,"hidden_size":16,`
	for _, field := range []string{`"hidden_size":32`, `"num_key_value_heads":1,"num_kv_heads":2`, `"sliding_window":32,"max_window_layers":3`, `"vocab_size":-2`, `"kv_lora_rank":0,"qk_rope_head_dim":64`, `"layer_types":["full_attention","linear_attention"]`} {
		if _, err := Parse([]byte(prefix + field + "}")); err == nil {
			t.Error(field)
		}
	}
	if _, err := Parse([]byte(prefix + `"num_key_value_heads":null,"unused_metadata":{} }`)); err != nil {
		t.Fatal(err)
	}
}
func FuzzDecoder(f *testing.F) {
	f.Add(`{"num_hidden_layers":1,"num_attention_heads":1,"hidden_size":64}`)
	f.Fuzz(func(t *testing.T, data string) {
		s, err := Parse([]byte(data))
		if err == nil && s.KVElementsPerToken() <= 0 {
			t.Fatal("nonpositive KV")
		}
	})
}
