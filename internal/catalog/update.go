package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

const maxSnapshot = 4 << 20

func decode(r io.Reader) (Snapshot, error) {
	var s Snapshot
	data, err := io.ReadAll(io.LimitReader(r, maxSnapshot+1))
	if err != nil {
		return s, err
	}
	if len(data) > maxSnapshot {
		return s, fmt.Errorf("catalog exceeds 4 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&s); err != nil {
		return s, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return s, fmt.Errorf("trailing snapshot data")
	}
	return s, s.Validate()
}

func Load(path string) (Snapshot, error) {
	if path == "" {
		return Builtin()
	}
	f, err := os.Open(path)
	if err != nil {
		return Snapshot{}, err
	}
	defer f.Close()
	return decode(f)
}

// Update explicitly downloads one digest-pinned reference snapshot. Never
// execute its contents or consult it while evaluating a budget.
func Update(endpoint, digest, path, token string, transport http.RoundTripper) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || path == "" || token == "" {
		return fmt.Errorf("expected a trusted HTTPS URL without credentials or query, destination path and KVGATE_CATALOG_TOKEN")
	}
	pin, err := hex.DecodeString(digest)
	if err != nil || len(pin) != sha256.Size {
		return fmt.Errorf("expected a SHA-256 digest")
	}
	client := http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("catalog download failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("catalog HTTP status %d", res.StatusCode)
	}
	h := sha256.New()
	snapshot, err := decode(io.TeeReader(res.Body, h))
	if err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), pin) {
		return fmt.Errorf("catalog digest mismatch")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(snapshot)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
