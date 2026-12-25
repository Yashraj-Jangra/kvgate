package sim

import (
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/engine"
	"testing"
)

func fixture() *budget.Result {
	return &budget.Result{NumLayers: 2, FullLayers: 2, KVPerTokenKiB: 1024 * 1024, BlockSize: 2, MaxModelLen: 64, GPUCount: 1, Devices: []budget.Device{{CapacityGiB: 10}}}
}
func TestPlacementAndWindow(t *testing.T) {
	r := fixture()
	r.Engine = &engine.Profile{AllocationPct: 90}
	r.FullLayers = 1
	r.SlidingLayers = 1
	r.SlidingWindow = 3
	r.GPUCount = 2
	r.Devices = append(r.Devices, budget.Device{Index: 1, WeightGiB: 2, OverheadGiB: 1, CapacityGiB: 10})
	pct := 80.0
	m, err := memory(r, &pct, Profile{FragmentPct: 20})
	if err != nil || m.Device != 1 || m.Available != 8 || m.kv(7) != 6 || m.shared(Request{Prefix: 5}) != 2 {
		t.Fatal(m, err)
	}
}
func TestCacheLRU(t *testing.T) {
	c := cache{entries: map[int]*entry{}}
	for _, id := range []int{2, 1, 3} {
		if ok, _ := c.take(Request{PrefixID: id}, 1, 2, 2, 4); !ok {
			t.Fatal(id)
		}
		c.drop(id, 1)
	}
	if c.entries[1] != nil || c.evicted != 1 {
		t.Fatal(c)
	}
	c.expire(3, 1)
	if len(c.entries) > 0 || c.evicted != 2 {
		t.Fatal(c)
	}
}
