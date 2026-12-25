package sim

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
)

// All rates are caller-supplied. Nil means unknown, never a zero price.
type Prices struct {
	Currency    string    `json:"currency"`
	Display     string    `json:"display,omitempty"`
	FX          *float64  `json:"fx,omitempty"`
	FXSource    string    `json:"fx_source,omitempty"`
	FXDate      string    `json:"fx_date,omitempty"`
	Provider    string    `json:"provider,omitempty"`
	RateDate    string    `json:"rate_date,omitempty"`
	Rental      *float64  `json:"rental_per_hour,omitempty"`
	HourLimit   *float64  `json:"hourly_budget,omitempty"`
	MonthLimit  *float64  `json:"monthly_budget,omitempty"`
	Purchase    *float64  `json:"purchase,omitempty"`
	KWh         *float64  `json:"per_kwh,omitempty"`
	ActiveW     *float64  `json:"active_watts,omitempty"`
	IdleW       *float64  `json:"idle_watts,omitempty"`
	Hours       float64   `json:"hours"`
	Busy        []float64 `json:"utilization_pct"`
	ActiveOnly  bool      `json:"only_bill_active"`
	Measured    *float64  `json:"measured_output_tps,omitempty"`
	Spread      float64   `json:"uncertainty_pct"`
	QuantRental *float64  `json:"quantized_per_hour,omitempty"`
}

func DefaultPrices() Prices {
	return Prices{Currency: "USD", Hours: 730, Busy: []float64{25, 50, 90}, Spread: 10}
}

func currency(s string) bool {
	return s == "USD" || s == "EUR" || s == "GBP" || s == "INR"
}
func dated(s, date string) bool {
	_, err := time.Parse("2006-01-02", date)
	return err == nil && strings.TrimSpace(s) != "" && len(s) <= 120 && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (p Prices) validate() error {
	if p.Rental == nil && (p.HourLimit != nil || p.MonthLimit != nil || p.QuantRental != nil) {
		return fmt.Errorf("supply rental_per_hour to enforce a rental budget or compare a quantized rate")
	}
	if !currency(p.Currency) || p.Display != "" && !currency(p.Display) {
		return fmt.Errorf("choose USD, INR, EUR or GBP")
	}
	if p.Display != "" && p.Display != p.Currency {
		if p.FX == nil || !(*p.FX >= 1e-8 && *p.FX <= 1e8) || !dated(p.FXSource, p.FXDate) {
			return fmt.Errorf("conversion needs a positive FX multiplier, source and YYYY-MM-DD date")
		}
	} else if p.FX != nil || p.FXSource != "" || p.FXDate != "" {
		return fmt.Errorf("provide FX fields only for a different display currency")
	}
	if (p.Provider != "" || p.RateDate != "") && !dated(p.Provider, p.RateDate) {
		return fmt.Errorf("provider pricing needs a source and YYYY-MM-DD date")
	}
	if !(p.Hours >= 0.01 && p.Hours <= 744 && p.Spread >= 0 && p.Spread <= 95) || len(p.Busy) < 1 || len(p.Busy) > 12 {
		return fmt.Errorf("expected 0.01–744 hours, uncertainty 0–95%% and 1–12 utilization scenarios")
	}
	for _, v := range p.Busy {
		if !(v >= 0 && v <= 100) || (v > 0 && v < 0.001) {
			return fmt.Errorf("utilization must be zero or 0.001–100%%")
		}
	}
	for _, v := range []*float64{p.Rental, p.HourLimit, p.MonthLimit, p.Purchase, p.KWh, p.ActiveW, p.IdleW, p.QuantRental} {
		if v != nil && !(*v >= 0 && *v <= 1e12) {
			return fmt.Errorf("prices, budgets and power must be finite and nonnegative up to 1e12")
		}
	}
	if p.Measured != nil && !(*p.Measured >= 1e-6 && *p.Measured <= 1e12) {
		return fmt.Errorf("measured aggregate output tokens/second must be positive (1e-6–1e12)")
	}
	return nil
}

type Range struct {
	Value float64 `json:"estimate"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
}
type Cost struct {
	Busy     float64  `json:"utilization_pct"`
	Idle     float64  `json:"idle_hours"`
	Hourly   *Range   `json:"hourly_rental"`
	Monthly  *Range   `json:"monthly_rental"`
	IdleCost *float64 `json:"idle_rental"`
	Power    *Range   `json:"monthly_electricity"`
	Purchase *Range   `json:"purchase"`
	Payback  *Range   `json:"break_even_months"`
	Million  *Range   `json:"rental_per_million_output_tokens"`
	Savings  *Range   `json:"monthly_quantized_savings"`
	Exceeded bool     `json:"over_budget"`
	Notes    []string `json:"notes"`
}

func (p Prices) Costs(n int) ([]Cost, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	if n < 1 {
		return nil, fmt.Errorf("device count must be positive")
	}
	fx := 1.0
	if p.FX != nil {
		fx = *p.FX
	}
	units := float64(n) * fx
	d := p.Spread / 100
	band := func(v float64) *Range { return &Range{v, v * (1 - d), v * (1 + d)} }
	var rows []Cost
	for _, u := range p.Busy {
		active := p.Hours * (u / 100)
		row := Cost{Busy: u, Idle: p.Hours - active, Notes: []string{}}
		note := func(s string) { row.Notes = append(row.Notes, s) }
		budget := func(label string, v *Range, limit *float64) {
			if limit == nil {
				return
			}
			cap := *limit * fx
			if v.Value > cap {
				row.Exceeded = true
				note(label + " rental exceeds budget")
			} else {
				note(label + " rental within budget")
			}
			if v.Low <= cap && v.High > cap {
				note(label + " decision changes within price uncertainty")
			}
		}
		if p.Rental == nil {
			note("Supply an hourly rental rate for rental totals and unit cost.")
		} else {
			billed := p.Hours
			if p.ActiveOnly {
				billed = active
			}
			row.Hourly = band(*p.Rental * units)
			row.Monthly = band(row.Hourly.Value * billed)
			idle := row.Hourly.Value * (billed - active)
			row.IdleCost = &idle
			if p.Measured != nil && active > 0 {
				tokens := *p.Measured * active * 3600 / 1e6
				row.Million = &Range{row.Monthly.Value / tokens, row.Monthly.Low / (tokens * (1 + d)), row.Monthly.High / (tokens * (1 - d))}
			}
			if p.QuantRental != nil {
				q := band(*p.QuantRental * units * billed)
				row.Savings = &Range{row.Monthly.Value - q.Value, row.Monthly.Low - q.High, row.Monthly.High - q.Low}
				if row.Savings.Low <= 0 {
					note("Quantized rental savings are not guaranteed in this range.")
				}
			} else {
				note("Supply a separate quantized rental rate to price memory savings.")
			}
		}
		budget("Hourly", row.Hourly, p.HourLimit)
		budget("Monthly", row.Monthly, p.MonthLimit)
		if p.Measured == nil {
			note("Unit cost needs measured aggregate output tokens/s during active time.")
		}
		if active == 0 {
			note("No active hours for a unit cost.")
		}
		if p.KWh != nil && (active == 0 || p.ActiveW != nil) && (row.Idle == 0 || p.IdleW != nil) {
			wh := 0.0
			if active > 0 {
				wh += *p.ActiveW * active
			}
			if row.Idle > 0 {
				wh += *p.IdleW * row.Idle
			}
			row.Power = band(wh / 1000 * units * (*p.KWh))
		} else {
			note("Electricity needs a kWh price and watts for each occupied power state.")
		}
		if p.Purchase != nil {
			row.Purchase = band(*p.Purchase * units)
		}
		if row.Purchase == nil || row.Power == nil || row.Monthly == nil {
			note("Break-even needs purchase, rental and electricity costs.")
		} else if row.Monthly.Value <= row.Power.Value {
			note("No finite break-even at central rates. Electricity meets or exceeds rent.")
		} else {
			central := row.Purchase.Value / (row.Monthly.Value - row.Power.Value)
			high := row.Monthly.Low - row.Power.High
			if math.IsInf(central, 0) {
				note("Break-even exceeds the supported numeric range.")
			} else if high <= 0 || math.IsInf(row.Purchase.High/high, 0) {
				note(fmt.Sprintf("Central break-even %.2f months. No finite upper bound under uncertainty.", central))
			} else {
				row.Payback = &Range{central, row.Purchase.Low / (row.Monthly.High - row.Power.Low), row.Purchase.High / high}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
