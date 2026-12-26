package cache

import (
	"strconv"
	"testing"
	"time"
)

func TestCacheStaysBounded(t *testing.T) {
	c := New("test-bounded", "bounded", time.Hour)
	for i := 0; i < maxEntries+50; i++ {
		_, _ = Fetch(c, strconv.Itoa(i), func() (int, error) { return i, nil })
	}
	if got := c.Stats().Keys; got != maxEntries {
		t.Fatalf("keys = %d, want %d", got, maxEntries)
	}
}

func TestCacheDropsExpiredEntries(t *testing.T) {
	c := New("test-expiry", "expiry", time.Millisecond)
	_, _ = Fetch(c, "a", func() (int, error) { return 1, nil })
	time.Sleep(5 * time.Millisecond)
	_, _ = Fetch(c, "b", func() (int, error) { return 2, nil })
	if got := c.Stats().Keys; got != 1 {
		t.Fatalf("keys = %d, want 1", got)
	}
}
