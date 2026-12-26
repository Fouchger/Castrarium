package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/hibiken/asynq"

	"github.com/Fouchger/Castrarium/internal/httpapi"
)

// TestStopRetryingIfPermanent guards against a regression (#289) where a
// duplicate-grab or down-VPN error from a grab was retried by asynq's own
// backoff just like a transient one, instead of being left for the next
// hourly auto-search pass (or a manual "Search" click) to retry once the
// real condition has actually changed.
func TestStopRetryingIfPermanent(t *testing.T) {
	if err := stopRetryingIfPermanent(nil); err != nil {
		t.Errorf("expected nil to stay nil, got %v", err)
	}

	for _, base := range []error{httpapi.ErrDuplicateGrab, httpapi.ErrVPNTunnelDown} {
		wrapped := fmt.Errorf("grabbing %q from %s: %w", "Some.Release", "SomeIndexer", base)
		got := stopRetryingIfPermanent(wrapped)
		if !errors.Is(got, asynq.SkipRetry) {
			t.Errorf("stopRetryingIfPermanent(%v): expected it to wrap asynq.SkipRetry, got %v", base, got)
		}
		if !errors.Is(got, base) {
			t.Errorf("stopRetryingIfPermanent(%v): expected the original error to still be findable, got %v", base, got)
		}
	}

	other := errors.New("qbittorrent unreachable")
	if got := stopRetryingIfPermanent(other); errors.Is(got, asynq.SkipRetry) {
		t.Errorf("expected an unrelated error to retry normally, got %v wrapping SkipRetry", got)
	}
}
