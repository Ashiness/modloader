package cache

import (
	"path/filepath"
	"testing"
)

func TestNewLRUCache(t *testing.T) {
	c := NewLRUCache(2)

	if !c.Add("a", "1") || !c.Add("b", "2") {
		t.Fatal("expected Add to return true")
	}
	if c.Add("a", "3") {
		t.Fatal("duplicate key must return false")
	}

	if v, ok := c.Get("a"); !ok || v != "1" {
		t.Fatalf("got %q, %v", v, ok)
	}

	if !c.Add("c", "3") {
		t.Fatal("expected Add to return true")
	}
	if _, ok := c.Get("b"); ok {
		t.Fatal("expected b to be evicted")
	}

	if !c.Remove("a") {
		t.Fatal("expected Remove to return true")
	}
	if c.Remove("a") {
		t.Fatal("expected second Remove to return false")
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lru.txt")

	c, err := NewPersistentLRUCache(3, path)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	c.Add("k1", "v1")
	c.Add("k2", "v2")
	c.Add("k3", "v3")
	if err := c.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	c2, err := NewPersistentLRUCache(3, path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	for _, kv := range [][2]string{{"k1", "v1"}, {"k2", "v2"}, {"k3", "v3"}} {
		if v, ok := c2.Get(kv[0]); !ok || v != kv[1] {
			t.Fatalf("after reload: %q => %q, %v", kv[0], v, ok)
		}
	}
}
