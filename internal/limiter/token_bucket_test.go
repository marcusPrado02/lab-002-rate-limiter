package limiter_test

import (
	"context"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// TestTokenBucket_InitialBurstAndExhaustion checks the burst and the first
// denial.
//
// EN — The clock never moves in this test, so no token is refilled: the
// bucket starts with 5, five requests drain it one by one (Remaining goes
// 4, 3, 2, 1, 0) and the sixth is denied with a positive RetryAfter. With a
// real clock, a slow machine could refill a fraction between calls and make
// the test flaky; the MockClock removes that.
//
// PT — O relógio nunca anda neste teste, então nenhum token é reposto: o
// balde começa com 5, cinco requisições o esvaziam uma a uma (Remaining vai
// 4, 3, 2, 1, 0) e a sexta é negada com RetryAfter positivo. Com relógio
// real, uma máquina lenta poderia repor uma fração entre as chamadas e
// deixar o teste instável; o MockClock elimina isso.
func TestTokenBucket_InitialBurstAndExhaustion(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(now)

	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   5,
		RefillRate: 1.0,
		Clock:      mockClock,
	})

	for i := 1; i <= 5; i++ {
		res, err := tb.Allow(ctx, "user-1", 1)
		if err != nil {
			t.Fatalf("unexpected error on request %d: %v", i, err)
		}
		if !res.Allowed {
			t.Fatalf("request %d should have been allowed", i)
		}
		expectedRemaining := 5 - i
		if res.Remaining != expectedRemaining {
			t.Fatalf("request %d: expected remaining %d, got %d", i, expectedRemaining, res.Remaining)
		}
	}

	// EN: bucket empty and no time passed: denied, and the client is told
	// to wait (1 token at 1 token/s = 1 s).
	// PT: balde vazio e nenhum tempo passou: negado, e o cliente é avisado
	// para esperar (1 token a 1 token/s = 1 s).
	res, err := tb.Allow(ctx, "user-1", 1)
	if err != nil {
		t.Fatalf("unexpected error on 6th request: %v", err)
	}
	if res.Allowed {
		t.Fatal("6th request should be rejected due to token exhaustion")
	}
	if res.Remaining != 0 {
		t.Fatalf("expected remaining 0, got %d", res.Remaining)
	}
	if res.RetryAfter <= 0 {
		t.Fatalf("expected positive RetryAfter, got %v", res.RetryAfter)
	}
}
