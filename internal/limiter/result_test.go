package limiter_test

import (
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

func TestResult_StatusValidation(t *testing.T) {
	res := limiter.Result{
		Allowed:    true,
		Limit:      100,
		Remaining:  99,
		ResetAfter: 60 * time.Second,
		RetryAfter: 0,
	}

	if !res.Allowed {
		t.Fatalf("expected Allowed to be true")
	}
	if res.Limit != 100 || res.Remaining != 99 {
		t.Fatalf("unexpected limit/remaining: %d/%d", res.Limit, res.Remaining)
	}

	deniedRes := limiter.Result{
		Allowed:    false,
		Limit:      10,
		Remaining:  0,
		ResetAfter: 30 * time.Second,
		RetryAfter: 5 * time.Second,
	}
	if deniedRes.Allowed {
		t.Fatalf("expeceted Allowed to be false")
	}
	if deniedRes.RetryAfter != 5*time.Second {
		t.Fatalf("expected RetryAfter 5s, got %v", deniedRes.RetryAfter)
	}
}
