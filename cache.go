package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const maxBodyBytes = 8 << 20

type Entry struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       json.RawMessage   `json:"body"`
	StoredAt   time.Time         `json:"stored_at"`
	TTLSeconds int64             `json:"ttl_seconds"`
}

func (e Entry) Expired(now time.Time) bool {
	if e.TTLSeconds <= 0 {
		return false
	}
	return !now.Before(e.StoredAt.Add(time.Duration(e.TTLSeconds) * time.Second))
}

func RequestKey(method, rawURL string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(method))
	h.Write([]byte("|"))
	h.Write([]byte(rawURL))
	h.Write([]byte("|"))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

type DiskCache struct {
	Dir string
	TTL time.Duration
}

func NewDiskCache(dir string, ttl time.Duration) (*DiskCache, error) {
	if dir == "" {
		return nil, errors.New("cache directory is required")
	}
	if ttl < 0 {
		return nil, errors.New("ttl cannot be negative")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache directory: %w", err)
	}
	return &DiskCache{Dir: dir, TTL: ttl}, nil
}

func (c *DiskCache) path(key string) string {
	return filepath.Join(c.Dir, key+".json")
}

func (c *DiskCache) Get(key string) (Entry, bool, error) {
	data, err := os.ReadFile(c.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("read cache entry: %w", err)
	}
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		return Entry{}, false, fmt.Errorf("decode cache entry: %w", err)
	}
	if entry.Expired(time.Now().UTC()) {
		_ = os.Remove(c.path(key))
		return Entry{}, false, nil
	}
	return entry, true, nil
}

func (c *DiskCache) Put(key string, entry Entry) error {
	if entry.StoredAt.IsZero() {
		entry.StoredAt = time.Now().UTC()
	}
	if entry.TTLSeconds == 0 {
		entry.TTLSeconds = int64(c.TTL / time.Second)
	}
	if entry.TTLSeconds <= 0 {
		return errors.New("ttl must be at least one second")
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode cache entry: %w", err)
	}
	if err := os.WriteFile(c.path(key), data, 0o644); err != nil {
		return fmt.Errorf("write cache entry: %w", err)
	}
	return nil
}

func FetchJSON(ctx context.Context, client *http.Client, method, rawURL string, body []byte, ttl time.Duration, cache *DiskCache, refresh bool) (Entry, bool, error) {
	key := RequestKey(method, rawURL, body)
	if !refresh {
		entry, ok, err := cache.Get(key)
		if err != nil {
			return Entry{}, false, err
		}
		if ok {
			return entry, true, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return Entry{}, false, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Entry{}, false, fmt.Errorf("fetch response: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return Entry{}, false, fmt.Errorf("read response: %w", err)
	}
	if len(payload) > maxBodyBytes {
		return Entry{}, false, errors.New("response body is too large")
	}
	if !json.Valid(payload) {
		return Entry{}, false, errors.New("response body is not valid JSON")
	}
	headers := make(map[string]string)
	for name, values := range resp.Header {
		if len(values) > 0 {
			headers[name] = values[0]
		}
	}
	entry := Entry{
		Status:     resp.StatusCode,
		Headers:    headers,
		Body:       json.RawMessage(payload),
		StoredAt:   time.Now().UTC(),
		TTLSeconds: int64(ttl / time.Second),
	}
	if ttl > 0 {
		if err := cache.Put(key, entry); err != nil {
			return Entry{}, false, err
		}
	}
	return entry, false, nil
}
