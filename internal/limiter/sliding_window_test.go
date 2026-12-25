package limiter_test

import (
	"context"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// TestSlidingWindowCounter_BasicQuotaAndLinearDecay checks the quota and the
// weighted decay of the previous window.
//
// EN — Limit 10 per 60 s. Ten requests at t=0 use the whole quota and the
// eleventh is blocked. The two later checks show what makes this a sliding
// window: the old count does not vanish at the boundary, it fades linearly
// as the current window advances.
//
// PT — Limite de 10 por 60 s. Dez requisições em t=0 usam a cota inteira e a
// décima primeira é bloqueada. As duas checagens seguintes mostram o que faz
// disto uma janela deslizante: a contagem antiga não some na fronteira, ela
// diminui linearmente conforme a janela atual avança.
func TestSlidingWindowCounter_BasicQuotaAndLinearDecay(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(start)

	sw := limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
		Limit:  10,
		Window: 60 * time.Second,
		Clock:  mockClock,
	})

	for i := 1; i <= 10; i++ {
		res, err := sw.Allow(ctx, "client-sw", 1)
		if err != nil || !res.Allowed {
			t.Fatalf("request %d should be allowed: %v", i, err)
		}
	}

	res, err := sw.Allow(ctx, "client-sw", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Allowed {
		t.Fatalf("11th request at t=0s should be blocked")
	}

	// EN: t=60s, start of the next window. The previous window still counts
	// with weight 1.0: 10 × 1.0 + 0 = 10, so the request is blocked. A fixed
	// window would reset here and let a second burst of 10 through.
	// PT: t=60s, início da próxima janela. A janela anterior ainda conta com
	// peso 1,0: 10 × 1,0 + 0 = 10, então a requisição é bloqueada. Uma janela
	// fixa zeraria aqui e deixaria passar uma segunda rajada de 10.
	mockClock.Advance(60 * time.Second)
	res, _ = sw.Allow(ctx, "client-sw", 1)
	if res.Allowed {
		t.Fatal("request at t=60s should be blocked because full weight of previous window still applies")
	}

	// EN: t=90s, 30 s into the window. Weight (60−30)/60 = 0.5, estimate
	// 10 × 0.5 = 5; one more makes 6 ≤ 10, so it passes with 10 − 6 = 4 left.
	// PT: t=90s, 30 s dentro da janela. Peso (60−30)/60 = 0,5, estimativa
	// 10 × 0,5 = 5; mais uma dá 6 ≤ 10, então passa e sobram 10 − 6 = 4.
	mockClock.Advance(30 * time.Second)
	res, err = sw.Allow(ctx, "client-sw", 1)
	if err != nil || !res.Allowed {
		t.Fatalf("request at t=90s should be allowed (decayed to 5): %v, res: %+v", err, res)
	}
	if res.Remaining != 4 {
		t.Fatalf("expected remaining 4, got %d", res.Remaining)
	}
}
