package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRequestKeyIncludesMethodURLAndBody(t *testing.T) {
	base := RequestKey("GET", "https://api.test/items", nil)
	if base == RequestKey("POST", "https://api.test/items", nil) {
		t.Fatal("method should change the key")
	}
	if base == RequestKey("GET", "https://api.test/items?page=2", nil) {
		t.Fatal("url should change the key")
	}
	if base == RequestKey("GET", "https://api.test/items", []byte(`{"q":"go"}`)) {
		t.Fatal("body should change the key")
	}
}

func TestDiskCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cache, err := NewDiskCache(dir, time.Minute)
	if err != nil {
		t.Fatalf("NewDiskCache: %v", err)
	}
	key := RequestKey("GET", "https://api.test/roundtrip", nil)
	entry := Entry{Status: 200, Body: json.RawMessage(`{"ok":true}`), TTLSeconds: 60}
	if err := cache.Put(key, entry); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, ok, err := cache.Get(key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !ok {
		t.Fatal("expected a cache hit")
	}
	if got.Status != 200 || string(got.Body) != `{"ok":true}` {
		t.Fatalf("unexpected entry: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, key+".json")); err != nil {
		t.Fatalf("cache file missing: %v", err)
	}
}

func TestDiskCacheExpiresEntries(t *testing.T) {
	cache, err := NewDiskCache(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatalf("NewDiskCache: %v", err)
	}
	key := RequestKey("GET", "https://api.test/expired", nil)
	entry := Entry{
		Status:     200,
		Body:       json.RawMessage(`{"ok":false}`),
		StoredAt:   time.Now().Add(-2 * time.Minute),
		TTLSeconds: 60,
	}
	if err := cache.Put(key, entry); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, ok, err := cache.Get(key); err != nil {
		t.Fatalf("Get: %v", err)
	} else if ok {
		t.Fatal("expected a cache miss")
	}
}

func TestFetchJSONCachesAndRefreshes(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"value":42}`)
	}))
	defer server.Close()
	cache, err := NewDiskCache(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatalf("NewDiskCache: %v", err)
	}
	client := server.Client()
	first, hit, err := FetchJSON(context.Background(), client, "GET", server.URL, nil, time.Minute, cache, false)
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	if hit {
		t.Fatal("first fetch should be a miss")
	}
	if string(first.Body) != `{"value":42}` {
		t.Fatalf("unexpected body: %s", first.Body)
	}
	_, hit, err = FetchJSON(context.Background(), client, "GET", server.URL, nil, time.Minute, cache, false)
	if err != nil {
		t.Fatalf("cached fetch: %v", err)
	}
	if !hit {
		t.Fatal("second fetch should be a hit")
	}
	if hits != 1 {
		t.Fatalf("expected one server hit, got %d", hits)
	}
	_, hit, err = FetchJSON(context.Background(), client, "GET", server.URL, nil, time.Minute, cache, true)
	if err != nil {
		t.Fatalf("refresh fetch: %v", err)
	}
	if hit {
		t.Fatal("refresh fetch should be a miss")
	}
	if hits != 2 {
		t.Fatalf("expected two server hits, got %d", hits)
	}
}

func TestFetchJSONRejectsNonJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "plain text")
	}))
	defer server.Close()
	cache, err := NewDiskCache(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatalf("NewDiskCache: %v", err)
	}
	_, _, err = FetchJSON(context.Background(), server.Client(), "GET", server.URL, nil, time.Minute, cache, false)
	if err == nil {
		t.Fatal("expected an error for a non-JSON response")
	}
}
