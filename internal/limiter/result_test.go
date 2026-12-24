package limiter_test

import (
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// TestResult_StatusValidation pins down the shape of Result.
//
// EN — Result has no behaviour yet, so this test mostly guards the field
// names and types: if a field is renamed or changes type, it stops
// compiling. It builds the two cases the middleware cares about, an allowed
// request (RetryAfter 0) and a denied one (RetryAfter > 0).
//
// PT — Result ainda não tem comportamento, então este teste protege
// principalmente os nomes e tipos dos campos: se um campo for renomeado ou
// mudar de tipo, ele para de compilar. Monta os dois casos que importam ao
// middleware, uma requisição permitida (RetryAfter 0) e uma negada
// (RetryAfter > 0).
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
		t.Fatalf("expected Allowed to be false")
	}
	if deniedRes.RetryAfter != 5*time.Second {
		t.Fatalf("expected RetryAfter 5s, got %v", deniedRes.RetryAfter)
	}
}
