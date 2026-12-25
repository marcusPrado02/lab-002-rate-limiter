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

// TestSlidingWindow_BoundarySpikePrevention checks the attack that breaks a
// fixed window.
//
// EN — The attacker sends 100 requests at t=59s, just before a boundary,
// and 100 more at t=61s, just after it. A fixed window resets at t=60s and
// lets all 200 through in 2 seconds, twice the limit. The sliding window
// still weighs the previous window at 59/60 at t=61s, so only one or two
// get in. The fixed window baseline runs the same scenario in the same test
// to prove the scenario really crosses a boundary.
//
// PT — O atacante manda 100 requisições em t=59s, logo antes de uma
// fronteira, e mais 100 em t=61s, logo depois. Uma janela fixa zera em t=60s
// e deixa as 200 passarem em 2 segundos, o dobro do limite. A janela
// deslizante ainda pesa a janela anterior em 59/60 em t=61s, então só uma ou
// duas entram. A janela fixa de referência roda o mesmo cenário no mesmo
// teste para provar que o cenário realmente atravessa uma fronteira.
func TestSlidingWindow_BoundarySpikePrevention(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(start)

	limit := 100
	window := 60 * time.Second

	sw := limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
		Limit:  limit,
		Window: window,
		Clock:  mockClock,
	})

	mockClock.Advance(59 * time.Second)
	for i := 1; i <= 100; i++ {
		res, err := sw.Allow(ctx, "attacker", 1)
		if err != nil || !res.Allowed {
			t.Fatalf("request %d at 59s should be allowed: %v", i, err)
		}
	}

	// EN: t=61s, 1 s into window 2. Estimate 100 × 59/60 ≈ 98.3, so about
	// floor(100 − 98.3) = 1 more fits.
	// PT: t=61s, 1 s dentro da janela 2. Estimativa 100 × 59/60 ≈ 98,3,
	// então cabe mais cerca de floor(100 − 98,3) = 1.
	mockClock.Advance(2 * time.Second)

	allowedInWindow2 := 0
	deniedInWindow2 := 0

	for i := 1; i <= 100; i++ {
		res, err := sw.Allow(ctx, "attacker", 1)
		if err != nil {
			t.Fatalf("unexpected error on request %d at 61s: %v", i, err)
		}
		if res.Allowed {
			allowedInWindow2++
		} else {
			deniedInWindow2++
		}
	}

	// EN: control group. Same times, naive algorithm: 100 in window [0, 60)
	// and 100 in window [60, 120), all accepted.
	// PT: grupo de controle. Mesmos horários, algoritmo ingênuo: 100 na
	// janela [0, 60) e 100 na janela [60, 120), todas aceitas.
	fw := newFixedWindow(limit, window)
	fixedAllowed := 0
	for i := 0; i < 100; i++ {
		if fw.allow(start.Add(59 * time.Second)) {
			fixedAllowed++
		}
	}
	for i := 0; i < 100; i++ {
		if fw.allow(start.Add(61 * time.Second)) {
			fixedAllowed++
		}
	}
	if fixedAllowed != 200 {
		t.Fatalf("baseline fixed window should allow 200 across the boundary, got %d", fixedAllowed)
	}
	if allowedInWindow2 > 2 {
		t.Fatalf("sliding window failed to prevent boundary spike: allowed %d requests (expected <= 2)", allowedInWindow2)
	}
	if deniedInWindow2 < 98 {
		t.Fatalf("expected at least 98 requests to be denied at the boundary, got %d denied", deniedInWindow2)
	}

	t.Logf("spike prevented: allowed=%d, denied=%d at the boundary", allowedInWindow2, deniedInWindow2)
}

// fixedWindow is a minimal fixed window counter used only as a baseline.
//
// EN — It lives in the test file on purpose: it is not a production
// limiter, it exists to show the flaw the sliding window fixes. The count
// resets whenever now falls into a new Truncate-aligned window.
//
// PT — Fica no arquivo de teste de propósito: não é um limitador de
// produção, existe para mostrar o defeito que a janela deslizante corrige. A
// contagem zera sempre que now cai numa nova janela alinhada por Truncate.
type fixedWindow struct {
	limit  int
	window time.Duration
	start  time.Time
	count  int
}

func newFixedWindow(limit int, window time.Duration) *fixedWindow {
	return &fixedWindow{limit: limit, window: window}
}

func (f *fixedWindow) allow(now time.Time) bool {
	if ws := now.Truncate(f.window); !ws.Equal(f.start) {
		f.start, f.count = ws, 0
	}
	if f.count+1 > f.limit {
		return false
	}
	f.count++
	return true
}

// TestSlidingWindow_ApproximationWorstCase pins down the known error of the
// estimate.
//
// EN — The formula assumes the previous window's requests were spread
// evenly. An attacker who packs 100 requests at t=59.9s and comes back at
// t=119s sees the previous weight drop to 1/60 (≈ 1.7 requests) and gets
// 98 more in, so the real 60 s window (59.9s, 119s] holds 198 for a limit
// of 100. This test does not describe a desired behaviour: it documents the
// limitation, and it fails if a change to the formula moves that number.
// When the limit must be strict, use a sliding window log instead.
//
// PT — A fórmula supõe que as requisições da janela anterior estavam
// espalhadas por igual. Um atacante que concentra 100 requisições em
// t=59,9s e volta em t=119s vê o peso anterior cair para 1/60 (≈ 1,7
// requisição) e consegue mais 98, então a janela real de 60 s
// (59,9s, 119s] tem 198 para um limite de 100. Este teste não descreve um
// comportamento desejado: documenta a limitação, e falha se uma mudança na
// fórmula mexer nesse número. Quando o limite precisa ser estrito, use um
// sliding window log.
func TestSlidingWindow_ApproximationWorstCase(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(start)

	sw := limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
		Limit:  100,
		Window: 60 * time.Second,
		Clock:  mockClock,
	})

	mockClock.Set(start.Add(59900 * time.Millisecond))
	for i := 0; i < 100; i++ {
		if res, _ := sw.Allow(ctx, "k", 1); !res.Allowed {
			t.Fatalf("request %d at 59.9s should be allowed", i+1)
		}
	}

	mockClock.Set(start.Add(119 * time.Second))
	allowed := 0
	for i := 0; i < 100; i++ {
		if res, _ := sw.Allow(ctx, "k", 1); res.Allowed {
			allowed++
		}
	}
	if allowed != 98 {
		t.Fatalf("expected the documented approximation to admit 98 more requests, got %d", allowed)
	}
	t.Logf("true 60s window holds %d requests for limit 100: Sliding Window Counter is an approximation", 100+allowed)
}
