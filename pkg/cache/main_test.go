package cache

import (
	"testing"
	"time"
)

// Without REDIS_ENABLED the cache is the in-memory LRU, which holds the
// per-alert-key rate limit counters.
func TestInMemoryCache(t *testing.T) {
	t.Setenv("REDIS_ENABLED", "")
	var c cacheInterface
	c.Init()
	events := &c.Events

	if _, err := events.GetInt64Item("missing"); err == nil {
		t.Error("GetInt64Item on a missing key should return an error")
	}

	if err := events.SetInt64Item("rate", 3, time.Minute); err != nil {
		t.Fatalf("SetInt64Item: %v", err)
	}
	if got, err := events.GetInt64Item("rate"); err != nil || got != 3 {
		t.Errorf("GetInt64Item = %d, %v; want 3, nil", got, err)
	}

	if err := events.SetItem("name", "value", time.Minute); err != nil {
		t.Fatalf("SetItem: %v", err)
	}
	if got, err := events.GetItem("name"); err != nil || got != "value" {
		t.Errorf("GetItem = %q, %v; want %q, nil", got, err, "value")
	}
	if _, err := events.GetInt64Item("name"); err == nil {
		t.Error("GetInt64Item on a string value should return an error")
	}

	if err := events.SetInt64Item("short", 1, time.Nanosecond); err != nil {
		t.Fatalf("SetInt64Item: %v", err)
	}
	time.Sleep(time.Millisecond)
	if _, err := events.GetInt64Item("short"); err == nil {
		t.Error("GetInt64Item on an expired key should return an error")
	}

	if err := events.DeleteItem("rate"); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if _, err := events.GetInt64Item("rate"); err == nil {
		t.Error("GetInt64Item after DeleteItem should return an error")
	}
}
