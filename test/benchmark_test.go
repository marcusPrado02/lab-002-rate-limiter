package test

import (
	"context"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// The three benchmarks below measure one Allow call on a single hot key.
//
// EN — The key's state is created on the first call and reused after that,
// so the loop measures the steady path: arithmetic on numbers already on
// the heap, which is why it reports 0 allocs/op. The MockClock never moves,
// so nothing refills or slides: after the first 1 000 000 calls the limit
// is spent and the remaining iterations measure the rejection path. Both
// paths take the same lock and do nearly the same math, so the number still
// stands for "one Allow".
//
// PT — O estado da chave é criado na primeira chamada e reaproveitado
// depois, então o laço mede o caminho estável: aritmética sobre números que
// já estão no heap, e por isso dá 0 allocs/op. O MockClock nunca anda, então
// nada recarrega nem desliza: depois das primeiras 1 000 000 chamadas o
// limite acaba e as iterações restantes medem o caminho da recusa. Os dois
// caminhos pegam o mesmo lock e fazem quase a mesma conta, então o número ainda
// vale como "um Allow".
func BenchmarkTokenBucket_Allow(b *testing.B) {
	ctx := context.Background()
	mockClock := clock.NewMockClock(time.Now())
	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   1_000_000,
		RefillRate: 100_000.0,
		Clock:      mockClock,
	})

	// EN: ResetTimer drops the setup above from the measurement;
	// ReportAllocs adds B/op and allocs/op even without -benchmem.
	// PT: ResetTimer tira o preparo acima da medição; ReportAllocs mostra
	// B/op e allocs/op mesmo sem -benchmem.
	b.ResetTimer()
	b.ReportAllocs()

	// EN: b.N is chosen by the framework, growing until the run lasts ~1s.
	// PT: b.N é escolhido pelo framework, crescendo até a execução durar ~1s.
	for i := 0; i < b.N; i++ {
		_, _ = tb.Allow(ctx, "bench-key", 1)
	}
}

func BenchmarkLeakyBucket_Allow(b *testing.B) {
	ctx := context.Background()
	mockClock := clock.NewMockClock(time.Now())
	lb := limiter.NewLeakyBucket(limiter.LeakyBucketConfig{
		Capacity: 1_000_000,
		LeakRate: 100_000.0,
		Clock:    mockClock,
	})

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, _ = lb.Allow(ctx, "bench-key", 1)
	}
}

// EN: about twice the cost of the buckets: it keeps two counters and
// weights the previous window by how much of it still overlaps.
// PT: cerca do dobro do custo dos baldes: guarda dois contadores e pondera
// a janela anterior pelo quanto dela ainda se sobrepõe.
func BenchmarkSlidingWindow_Allow(b *testing.B) {
	ctx := context.Background()
	mockClock := clock.NewMockClock(time.Now())
	sw := limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
		Limit:  1_000_000,
		Window: 60 * time.Second,
		Clock:  mockClock,
	})

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, _ = sw.Allow(ctx, "bench-key", 1)
	}
}
