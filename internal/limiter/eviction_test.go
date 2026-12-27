package limiter_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// TestTokenBucket_CleanupOnlyEvictsRefilledBuckets is the M2 gate test.
//
// EN — Capacity 10 at 0.1 token/s: a drained bucket needs 100 s to be full.
// At t=60s every key is idle beyond the 30 s TTL, but "drained" would hold
// only 6 tokens; evicting it would let the attacker back in with 10. At
// t=1h every bucket is full, so eviction loses nothing and must free all
// 1001 keys. Replacing the refill check with `true` makes this test fail.
//
// PT — Capacidade 10 a 0,1 token/s: um balde esvaziado precisa de 100 s para
// encher. Em t=60s toda chave está parada além do TTL de 30 s, mas
// "drained" teria só 6 tokens; despejá-la deixaria o atacante voltar com
// 10. Em t=1h todo balde está cheio, então o despejo não perde nada e
// precisa liberar as 1001 chaves. Trocar a checagem de reposição por `true`
// faz este teste falhar.
func TestTokenBucket_CleanupOnlyEvictsRefilledBuckets(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(t0)

	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{Capacity: 10, RefillRate: 0.1, Clock: mockClock})
	ttl := 30 * time.Second

	// EN: one attacker drains its bucket; 1000 one-shot keys simulate a scan.
	// PT: um atacante esvazia o balde; 1000 chaves de uso único simulam uma
	// varredura.
	tb.Allow(ctx, "drained", 10)
	for i := 0; i < 1000; i++ {
		tb.Allow(ctx, "sparse-"+strconv.Itoa(i), 1)
	}

	// EN: t=60s, 0 + 60 × 0.1 = 6 < 10: "drained" must stay, so asking for
	// 10 tokens is still denied.
	// PT: t=60s, 0 + 60 × 0,1 = 6 < 10: "drained" precisa ficar, então pedir
	// 10 tokens ainda é negado.
	mockClock.Set(t0.Add(60 * time.Second))
	tb.Cleanup(ttl, mockClock.Now())
	if res, _ := tb.Allow(ctx, "drained", 10); res.Allowed {
		t.Fatal("drained bucket was evicted before refilling: eviction granted a free burst")
	}

	// EN: t=1h, every bucket is back at capacity: all keys must go.
	// PT: t=1h, todo balde voltou à capacidade: todas as chaves precisam sair.
	mockClock.Set(t0.Add(time.Hour))
	tb.Cleanup(ttl, mockClock.Now())
	if n := tb.Len(); n != 0 {
		t.Fatalf("expected all idle, refilled keys evicted, %d remain", n)
	}
}
