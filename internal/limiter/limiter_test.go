package limiter_test

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// EN — Compile-time interface checks. Each line converts a nil pointer to
// the interface and throws it away (_). If an algorithm stops satisfying
// Limiter (a method renamed, a signature changed), the build fails here
// with a clear message, before any test runs. A nil pointer is enough
// because only the type matters; nothing is allocated.
//
// PT — Checagens de interface em tempo de compilação. Cada linha converte
// um ponteiro nil para a interface e o descarta (_). Se um algoritmo deixar
// de satisfazer Limiter (método renomeado, assinatura mudada), a compilação
// falha aqui com uma mensagem clara, antes de qualquer teste rodar. Um
// ponteiro nil basta porque só o tipo importa; nada é alocado.
var (
	_ limiter.Limiter = (*limiter.TokenBucket)(nil)
	_ limiter.Limiter = (*limiter.LeakyBucket)(nil)
	_ limiter.Limiter = (*limiter.SlidingWindowCounter)(nil)
)

// TestLimiter_InterfacePolymorphism runs the same check on all three
// algorithms through the Limiter interface.
//
// EN — Table-driven test: each entry is a name and a limiter, and t.Run
// gives each one its own subtest (go test -run 'Polymorphism/LeakyBucket'
// runs one alone). The caller only sees limiter.Limiter, which is exactly
// how the HTTP middleware will use them. The three share one MockClock but
// it never moves, so they do not interfere with each other.
//
// PT — Teste dirigido por tabela: cada entrada é um nome e um limitador, e
// t.Run dá a cada um seu próprio subteste (go test -run
// 'Polymorphism/LeakyBucket' roda um sozinho). Quem chama só enxerga
// limiter.Limiter, que é exatamente como o middleware HTTP vai usá-los. Os
// três dividem um MockClock, mas ele nunca anda, então um não interfere no
// outro.
func TestLimiter_InterfacePolymorphism(t *testing.T) {
	ctx := context.Background()
	mockClock := clock.NewMockClock(time.Now())

	strategies := []struct {
		name    string
		limiter limiter.Limiter
	}{
		{
			name: "TokenBucket",
			limiter: limiter.NewTokenBucket(limiter.TokenBucketConfig{
				Capacity:   5,
				RefillRate: 1.0,
				Clock:      mockClock,
			}),
		},
		{
			name: "LeakyBucket",
			limiter: limiter.NewLeakyBucket(limiter.LeakyBucketConfig{
				Capacity: 5,
				LeakRate: 1.0,
				Clock:    mockClock,
			}),
		},
		{
			name: "SlidingWindowCounter",
			limiter: limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
				Limit:  5,
				Window: 60 * time.Second,
				Clock:  mockClock,
			}),
		},
	}

	for _, tc := range strategies {
		t.Run(tc.name, func(t *testing.T) {
			res, err := tc.limiter.Allow(ctx, "polymorphic-client", 1)
			if err != nil {
				t.Fatalf("%s returned error: %v", tc.name, err)
			}
			if !res.Allowed {
				t.Fatalf("%s should have allowed initial request", tc.name)
			}
			if res.Limit != 5 {
				t.Fatalf("%s limit expected 5, got %d", tc.name, res.Limit)
			}
		})
	}
}

// TestLeakyBucketMeter_EquivalentToTokenBucket checks that the leaky bucket
// as a meter makes the same decisions as the token bucket.
//
// EN — With the same capacity and rate, water in the leaky bucket is always
// capacity − tokens in the token bucket, so both must allow and deny the
// same requests with the same Remaining. Instead of a few hand-picked
// cases, 10 000 random steps (random gaps and costs) are compared one by
// one. The seed is fixed (42), so a failure is reproducible: the same run
// fails at the same step every time. AllowAt receives the time directly,
// so no Clock is needed at all.
//
// PT — Com a mesma capacidade e taxa, a água no leaky bucket é sempre
// capacidade − tokens no token bucket, então os dois precisam permitir e
// negar as mesmas requisições com o mesmo Remaining. Em vez de alguns casos
// escolhidos à mão, 10 000 passos aleatórios (intervalos e custos
// aleatórios) são comparados um a um. A semente é fixa (42), então uma
// falha é reproduzível: a mesma execução falha no mesmo passo toda vez.
// AllowAt recebe o tempo direto, então nenhum Clock é necessário.
func TestLeakyBucketMeter_EquivalentToTokenBucket(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{Capacity: 10, RefillRate: 4})
	lb := limiter.NewLeakyBucket(limiter.LeakyBucketConfig{Capacity: 10, LeakRate: 4})

	rng := rand.New(rand.NewSource(42))
	now := t0
	for i := 0; i < 10_000; i++ {
		// EN: steps of 125 ms at 4 units/s add or drain multiples of 0.5,
		// which float64 represents exactly, so the two algorithms never
		// drift apart by rounding and any mismatch is a real bug.
		// PT: passos de 125 ms a 4 unidades/s somam ou escoam múltiplos de
		// 0,5, que o float64 representa exatamente, então os dois algoritmos
		// nunca se afastam por arredondamento e qualquer diferença é um bug
		// de verdade.
		now = now.Add(time.Duration(rng.Intn(8)) * 125 * time.Millisecond)
		n := 1 + rng.Intn(4)
		rt, _ := tb.AllowAt(ctx, "k", n, now)
		rl, _ := lb.AllowAt(ctx, "k", n, now)
		if rt.Allowed != rl.Allowed || rt.Remaining != rl.Remaining {
			t.Fatalf("step %d (n=%d): token=%+v leaky=%+v", i, n, rt, rl)
		}
	}
}
