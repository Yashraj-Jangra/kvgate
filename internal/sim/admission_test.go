package sim

import "testing"

func TestBlockedTurnKeepsReusablePrefix(t *testing.T) {
	c := cache{entries: map[int]*entry{}}
	q := Request{PrefixID: 1}
	c.take(q, 0, 2, 2, 10)
	c.drop(1, 0)
	c.expire(1, 2)
	if ok, _ := c.take(Request{}, 1, 8, 0, 10); !ok {
		t.Fatal("admit")
	}
	if ok, _ := c.take(Request{}, 1, 4, 0, 10); ok || c.evicted != 0 {
		t.Fatal("impossible admission evicted idle data")
	}
	if ok, hit := c.take(q, 1, 2, 2, 10); !ok || !hit {
		t.Fatal("lost prefix")
	}
}
