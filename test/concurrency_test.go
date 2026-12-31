package test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// TestLimiters_HighConcurrency fires 100 goroutines at one key with a limit
// of 50, once per algorithm, and expects exactly 50 allowed and 50 denied.
//
// EN — Every Limiter implementation must be safe for concurrent use, not
// just one of them: a Leaky Bucket without its mutex would pass a test that
// only covered the Token Bucket. The MockClock is frozen, so nothing refills
// or leaks during the race; the only thing tested is the read-modify-write
// under contention. Rates are positive anyway, because a zero rate would
// divide by zero when the limiter computes RetryAfter.
//
// PT — Toda implementação de Limiter precisa ser segura para uso
// concorrente, não só uma: um Leaky Bucket sem o mutex passaria num teste
// que só cobrisse o Token Bucket. O MockClock está congelado, então nada
// recarrega nem vaza durante a disputa; só o ler-modificar-escrever sob
// disputa é testado. As taxas são positivas mesmo assim, porque taxa zero
// dividiria por zero quando o limitador calcula o RetryAfter.
func TestLimiters_HighConcurrency(t *testing.T) {
	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(now)
	capacity := 50

	strategies := map[string]limiter.Limiter{
		"TokenBucket": limiter.NewTokenBucket(limiter.TokenBucketConfig{
			Capacity: capacity, RefillRate: 1.0, Clock: mockClock,
		}),
		"LeakyBucket": limiter.NewLeakyBucket(limiter.LeakyBucketConfig{
			Capacity: capacity, LeakRate: 1.0, Clock: mockClock,
		}),
		"SlidingWindowCounter": limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
			Limit: capacity, Window: time.Minute, Clock: mockClock,
		}),
	}

	// EN: since Go 1.22 each iteration has its own `name` and `lim`, so the
	// closure below captures the right limiter without a copy.
	// PT: desde o Go 1.22 cada iteração tem seu próprio `name` e `lim`, então
	// a closure abaixo captura o limitador certo sem precisar de cópia.
	for name, lim := range strategies {
		t.Run(name, func(t *testing.T) {
			runContention(t, lim, capacity, 100)
		})
	}
}

// runContention releases totalGoroutines at once against one key and checks
// that exactly `capacity` of them were allowed.
//
// EN — Starting gun: each goroutine signals readyWg and blocks on startGun.
// Only when all are parked does close(startGun) release them together;
// closing a channel wakes every receiver at once, which a send cannot do.
// Without the gun, early goroutines would finish before late ones exist,
// and the "concurrent" test would run almost serially.
//
// PT — Tiro de largada: cada goroutine sinaliza readyWg e bloqueia em
// startGun. Só quando todas estão paradas o close(startGun) solta todas
// juntas; fechar um canal acorda todos os receptores de uma vez, o que um
// envio não faz. Sem o tiro, as primeiras goroutines terminariam antes de
// as últimas existirem, e o teste "concorrente" rodaria quase em série.
func runContention(t *testing.T, tb limiter.Limiter, capacity, totalGoroutines int) {
	ctx := context.Background()
	// EN: shared by 100 goroutines, so only touched through sync/atomic;
	// a plain ++ here would itself be a data race.
	// PT: dividido por 100 goroutines, então só mexido via sync/atomic; um
	// ++ simples aqui seria ele mesmo um data race.
	var allowedCount int64
	var deniedCount int64

	startGun := make(chan struct{})
	var readyWg sync.WaitGroup
	var doneWg sync.WaitGroup

	readyWg.Add(totalGoroutines)
	doneWg.Add(totalGoroutines)

	for i := 0; i < totalGoroutines; i++ {
		go func() {
			defer doneWg.Done()
			readyWg.Done()

			<-startGun

			res, err := tb.Allow(ctx, "concurrent-key", 1)
			// EN: Errorf, not Fatalf: FailNow must run on the test's own
			// goroutine, never on one it started.
			// PT: Errorf, não Fatalf: o FailNow só pode rodar na goroutine
			// do próprio teste, nunca numa que ele criou.
			if err != nil {
				t.Errorf("unexpected error in goroutine: %v", err)
				return
			}

			if res.Allowed {
				atomic.AddInt64(&allowedCount, 1)
			} else {
				atomic.AddInt64(&deniedCount, 1)
			}
		}()
	}

	readyWg.Wait()
	close(startGun)
	// EN: Wait also orders memory: every atomic add above happens before the
	// plain reads of the counters below.
	// PT: o Wait também ordena a memória: todo add atômico acima acontece
	// antes das leituras simples dos contadores abaixo.
	doneWg.Wait()

	if allowedCount != int64(capacity) {
		t.Fatalf("expected exactly %d allowed requests, got %d", capacity, allowedCount)
	}

	expectedDenied := int64(totalGoroutines - capacity)
	if deniedCount != expectedDenied {
		t.Fatalf("expected exactly %d denied requests, got %d", expectedDenied, deniedCount)
	}

	// EN: one more call after the race proves the state is exactly empty,
	// with no slot leaked or double-counted.
	// PT: mais uma chamada depois da disputa prova que o estado está
	// exatamente vazio, sem vaga vazada nem contada duas vezes.
	res, err := tb.Allow(ctx, "concurrent-key", 1)
	if err != nil {
		t.Fatalf("unexpected error on final probe: %v", err)
	}

	if res.Allowed {
		t.Fatal("bucket should be completely exhausted")
	}
	if res.Remaining != 0 {
		t.Fatalf("expected remaining 0, got %d", res.Remaining)
	}

	t.Logf("High concurrency test passed: allowed=%d, denied=%d, remaining=%d", allowedCount, deniedCount, res.Remaining)
}
