package cache

import (
	"net"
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

// A Redis that accepts connections but never answers must not hold up an
// alert: each cache call ends at defaultTimeout, as with go-redis v8.
func TestRedisCallEndsAtTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		var conns []net.Conn
		defer func() {
			for _, conn := range conns {
				_ = conn.Close()
			}
		}()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conns = append(conns, conn)
		}
	}()

	host, port, _ := net.SplitHostPort(listener.Addr().String())
	t.Setenv("REDIS_ENABLED", "true")
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	var c cacheInterface
	c.Init()
	t.Cleanup(func() { _ = c.Events.Client.Close() })

	start := time.Now()
	if err := c.Events.SetItem("key", "value", time.Minute); err == nil {
		t.Error("SetItem succeeded without an answer from Redis")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("SetItem took %s, want about %s", elapsed.Round(time.Millisecond), defaultTimeout)
	}
}
