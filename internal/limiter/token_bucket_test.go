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

// TestTokenBucket_RefillOverTime checks RetryAfter and the lazy refill math.
//
// EN — With rate 2 tokens/s, an empty bucket needs 1/2 = 500 ms for one
// token, so that is the exact RetryAfter. After 2.5 s the bucket has earned
// 2.5 × 2 = 5 tokens; spending 4 leaves 1. Every call uses the same key: a
// different key would get a new, full bucket and hide the refill.
//
// PT — Com taxa de 2 tokens/s, um balde vazio precisa de 1/2 = 500 ms para
// um token, então esse é o RetryAfter exato. Depois de 2,5 s o balde ganhou
// 2,5 × 2 = 5 tokens; gastar 4 deixa 1. Toda chamada usa a mesma chave: uma
// chave diferente ganharia um balde novo e cheio e esconderia a reposição.
func TestTokenBucket_RefillOverTime(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(now)

	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   10,
		RefillRate: 2.0,
		Clock:      mockClock,
	})

	res, err := tb.Allow(ctx, "client-a", 10)
	if err != nil || !res.Allowed || res.Remaining != 0 {
		t.Fatalf("failed to consume initial capacity: %v, res: %+v", err, res)
	}

	// EN: a denial is not an error, so both must be checked: err == nil and
	// Allowed == false.
	// PT: negação não é erro, então os dois precisam ser checados:
	// err == nil e Allowed == false.
	res, err = tb.Allow(ctx, "client-a", 1)
	if err != nil || res.Allowed {
		t.Fatalf("expected rejection, got allowed: %v", res.Allowed)
	}
	if res.RetryAfter != 500*time.Millisecond {
		t.Fatalf("expected RetryAfter 500ms, got %v", res.RetryAfter)
	}

	// EN: the denied request above spent nothing, so the bucket is still at
	// 0 and the 2.5 s refill lands on exactly 5 tokens.
	// PT: a requisição negada acima não gastou nada, então o balde continua
	// em 0 e a reposição de 2,5 s chega exatamente a 5 tokens.
	mockClock.Advance(2500 * time.Millisecond)

	res, err = tb.Allow(ctx, "client-a", 4)
	if err != nil || !res.Allowed {
		t.Fatalf("expected request to succeed after refill: %v, res: %+v", err, res)
	}
	if res.Remaining != 1 {
		t.Fatalf("expected remaining 1 token, got %d", res.Remaining)
	}
}

// TestTokenBucket_KeyIsolation checks that each key has its own bucket.
//
// EN — Exhausting key-1 must not affect key-2: one abusive client cannot
// lock out everybody else. The clock never moves, so key-2 can only pass if
// it got a separate, full bucket.
//
// PT — Esgotar key-1 não pode afetar key-2: um cliente abusivo não pode
// bloquear todos os outros. O relógio nunca anda, então key-2 só passa se
// recebeu um balde próprio e cheio.
func TestTokenBucket_KeyIsolation(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2028, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(now)

	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   2,
		RefillRate: 1.0,
		Clock:      mockClock,
	})

	// EN: result ignored on purpose; this call only drains key-1.
	// PT: resultado ignorado de propósito; esta chamada só esvazia key-1.
	tb.Allow(ctx, "key-1", 2)
	res1, _ := tb.Allow(ctx, "key-1", 1)
	if res1.Allowed {
		t.Fatalf("key-1 should be exhausted")
	}

	res2, err := tb.Allow(ctx, "key-2", 2)
	if err != nil || !res2.Allowed {
		t.Fatalf("key-2 should be allowed with full capacity: %v", err)
	}
	if res2.Remaining != 0 {
		t.Fatalf("key2 remaining expected 0, got %d", res2.Remaining)
	}
}

// TestTokenBucket_InvalidInputs checks that n <= 0 is rejected as an error.
//
// EN — A cost of 0 would always pass and a negative cost would add tokens,
// turning the limiter into a way around itself. No Clock is passed, so this
// also covers the RealClock fallback in NewTokenBucket.
//
// PT — Um custo 0 sempre passaria e um custo negativo somaria tokens,
// transformando o limitador num jeito de burlar a si mesmo. Nenhum Clock é
// passado, então isto também cobre o fallback para RealClock em
// NewTokenBucket.
func TestTokenBucket_InvalidInputs(t *testing.T) {
	ctx := context.Background()
	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   5,
		RefillRate: 1.0,
	})

	if _, err := tb.Allow(ctx, "k", 0); err == nil {
		t.Fatalf("expected error for n <= 0")
	}
	if _, err := tb.Allow(ctx, "k", -2); err == nil {
		t.Fatalf("expected error for negative n")
	}
}

// TestTokenBucket_RefillCappedAtCapacity checks the min(C, ...) in the refill.
//
// EN — One idle hour at 10 tokens/s would be 36000 tokens without the cap.
// With it, the bucket holds at most Capacity (5): the burst after a long
// pause is the same as for a new key, and the sixth request is denied.
//
// PT — Uma hora parada a 10 tokens/s daria 36000 tokens sem o limite. Com
// ele, o balde guarda no máximo Capacity (5): a rajada depois de uma pausa
// longa é a mesma de uma chave nova, e a sexta requisição é negada.
func TestTokenBucket_RefillCappedAtCapacity(t *testing.T) {
	ctx := context.Background()
	mockClock := clock.NewMockClock(time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC))

	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   5,
		RefillRate: 10.0,
		Clock:      mockClock,
	})

	if res, _ := tb.Allow(ctx, "idle", 5); !res.Allowed {
		t.Fatalf("initial burst of 5 should be allowed")
	}
	mockClock.Advance(time.Hour)

	res, err := tb.Allow(ctx, "idle", 5)
	if err != nil || !res.Allowed || res.Remaining != 0 {
		t.Fatalf("expected full burst of 5 with remaining 0, got %+v (err=%v)", res, err)
	}
	if res, _ := tb.Allow(ctx, "idle", 1); res.Allowed {
		t.Fatalf("request beyond Capacity must be denied: refill must be capped with min(C, ...)")
	}
}
