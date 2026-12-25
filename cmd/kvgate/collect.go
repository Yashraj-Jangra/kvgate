package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/Yashraj-Jangra/kvgate/internal/observe"
)

// Deliberately CLI-only. Never forward a URL from an imported document,
// hosted planner or redirect, and never include response text in errors.
func collectMetrics(ctx context.Context, endpoint string, count int, interval, timeout time.Duration) ([]observe.Sample, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("use an explicit HTTP(S) metrics URL without credentials, query or fragment")
	}
	if count < 1 || count > 1024 || interval < 100*time.Millisecond || interval > time.Hour || timeout <= 0 || timeout > time.Minute {
		return nil, fmt.Errorf("use 1–1024 samples, interval 100ms–1h and positive timeout up to 1m")
	}
	client := &http.Client{Timeout: timeout, Transport: &http.Transport{MaxResponseHeaderBytes: 64 << 10}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	rows := make([]observe.Sample, 0, count)
	for i := 0; i < count; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(interval):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("invalid metrics endpoint")
		}
		req.Header.Set("Accept", "text/plain; version=0.0.4")
		res, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("sample %d unavailable, check endpoint, TLS and timeout", i+1)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return nil, fmt.Errorf("sample %d returned HTTP %d", i+1, res.StatusCode)
		}
		s, err := observe.Snapshot(res.Body, time.Now().UTC())
		res.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("sample %d: %w", i+1, err)
		}
		if i > 0 && !s.At.After(rows[i-1].At) {
			return nil, fmt.Errorf("sample %d timestamp did not advance", i+1)
		}
		rows = append(rows, s)
	}
	return rows, nil
}
