package limiter_test

import (
	"context"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// TestLeakyBucket_BufferAndLeak checks filling, overflow and draining.
//
// EN — Capacity 3, leak 1 unit/s. Three requests fill the buffer (Remaining
// 2, 1, 0) and the fourth overflows with RetryAfter 1s, the time for one
// unit to drain. After 2 s the water is 3 − 2 = 1, so a request of 2 fits
// exactly and leaves the buffer full again.
//
// PT — Capacidade 3, escoamento 1 unidade/s. Três requisições enchem o
// buffer (Remaining 2, 1, 0) e a quarta transborda com RetryAfter 1s, o
// tempo para uma unidade escoar. Depois de 2 s a água é 3 − 2 = 1, então uma
// requisição de 2 cabe exatamente e deixa o buffer cheio de novo.
func TestLeakyBucket_BufferAndLeak(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(now)

	lb := limiter.NewLeakyBucket(limiter.LeakyBucketConfig{
		Capacity: 3,
		LeakRate: 1.0,
		Clock:    mockClock,
	})

	for i := 1; i <= 3; i++ {
		res, err := lb.Allow(ctx, "client-lb", 1)
		if err != nil || !res.Allowed {
			t.Fatalf("request %d should be allowed: %v", i, err)
		}
		expectedRemaining := 3 - i
		if res.Remaining != expectedRemaining {
			t.Fatalf("request %d: expected remaining %d, got %d", i, expectedRemaining, res.Remaining)
		}
	}

	res, err := lb.Allow(ctx, "client-lb", 1)
	if err != nil {
		t.Fatalf("unexpected error on 4th request: %v", err)
	}
	if res.Allowed {
		t.Fatalf("4th request should overflow the buffer")
	}
	if res.Remaining != 0 {
		t.Fatalf("expected remaining 0, got %d", res.Remaining)
	}
	if res.RetryAfter != 1*time.Second {
		t.Fatalf("expected RetryAfter 1s, got %v", res.RetryAfter)
	}

	// EN: the denied request added nothing, so only the 3 accepted units
	// are draining.
	// PT: a requisição negada não somou nada, então só as 3 unidades
	// aceitas estão escoando.
	mockClock.Advance(2 * time.Second)

	res, err = lb.Allow(ctx, "client-lb", 2)
	if err != nil || !res.Allowed {
		t.Fatalf("expected 2 units to be accepted after leak: %v, res: %+v", err, res)
	}
	if res.Remaining != 0 {
		t.Fatalf("expected buffer full (remaining 0), got %d", res.Remaining)
	}
}
