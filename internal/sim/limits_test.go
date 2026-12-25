package sim

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRequiredRate(t *testing.T) {
	p := DefaultPrices()
	p.MonthLimit = ptr(100)
	if _, err := p.Costs(1); err == nil {
		t.Fatal("missing price for explicit budget")
	}
	p.Rental = ptr(1)
	p.Busy = []float64{100}
	p.KWh = ptr(1)
	p.ActiveW = ptr(950)
	p.Purchase = ptr(300)
	a, err := p.Costs(1)
	if err != nil || !a[0].Exceeded || a[0].Payback != nil || !strings.Contains(strings.Join(a[0].Notes, " "), "No finite upper bound") {
		t.Fatal(a, err)
	}
	if _, err = json.Marshal(a); err != nil {
		t.Fatal(err)
	}
	p.IdleW = ptr(10)
	p.Measured = ptr(1)
	p.Rental = ptr(0)
	p.MonthLimit = ptr(0)
	a, err = p.Costs(1)
	if err != nil || a[0].Exceeded || a[0].Million.Value != 0 {
		t.Fatal(a, err)
	}
}
