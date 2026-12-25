package sim

import (
	"math"
	"reflect"
	"testing"
)

func ptr(v float64) *float64 { return &v }
func TestPricing(t *testing.T) {
	p := DefaultPrices()
	p.Busy = []float64{50}
	p.Hours = 100
	p.Rental = ptr(2)
	p.Purchase = ptr(1000)
	p.KWh = ptr(.2)
	p.ActiveW = ptr(300)
	p.IdleW = ptr(100)
	p.Measured = ptr(100)
	p.QuantRental = ptr(1.5)
	p.MonthLimit = ptr(390)
	p.HourLimit = ptr(4)
	rows, err := p.Costs(2)
	if err != nil {
		t.Fatal(err)
	}
	r := rows[0]
	// Two devices cost 400 to rent, with 200 idle. 40 kWh costs 8.
	// Active production is 50 * 3600 * 100 = 18M measured output tokens.
	if r.Monthly.Value != 400 || *r.IdleCost != 200 || r.Power.Value != 8 || r.Payback.Value != 2000.0/392 || r.Million.Value != 400.0/18 || r.Savings.Value != 100 || !r.Exceeded || r.Million.High <= r.Million.Value || r.Million.Low >= r.Million.Value {
		t.Fatal(r)
	}
	p.ActiveOnly = true
	p.Display = "INR"
	p.FX = ptr(80)
	p.FXSource = "example"
	p.FXDate = "2026-01-01"
	a, err := p.Costs(2)
	if err != nil || a[0].Monthly.Value != 16000 || *a[0].IdleCost != 0 || a[0].Exceeded {
		t.Fatal(a, err)
	}
	b, _ := p.Costs(2)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("prices changed")
	}
}
func TestUnknownPrices(t *testing.T) {
	p := DefaultPrices()
	a, _ := p.Costs(1)
	if a[0].Monthly != nil || a[0].Million != nil || len(a[0].Notes) < 3 {
		t.Fatal(a)
	}
	p.Rental = ptr(0)
	a, _ = p.Costs(1)
	if a[0].Monthly == nil || a[0].Million != nil {
		t.Fatal(a)
	}
	p.Measured = ptr(100)
	p.Busy = []float64{0}
	a, _ = p.Costs(1)
	if a[0].Million != nil {
		t.Fatal("idle throughput")
	}
	p.Provider = "example"
	if _, err := p.Costs(1); err == nil {
		t.Fatal("undated rate")
	}
	p.RateDate = "2026-02-28"
	p.Display = "GBP"
	if _, err := p.Costs(1); err == nil {
		t.Fatal("missing FX")
	}
	p.Display = ""
	p.Rental = ptr(math.NaN())
	if _, err := p.Costs(1); err == nil {
		t.Fatal("NaN price")
	}
}
