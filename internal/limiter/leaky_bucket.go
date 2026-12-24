package limiter

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
)

// LeakyBucketConfig holds the two numbers that define a leaky bucket.
//
// EN — Capacity is the size of the buffer: how much work can be queued
// before new requests are refused. LeakRate is how many units drain per
// second, which is the steady output rate. Clock is optional; nil means the
// real clock.
//
// PT — Capacity é o tamanho do buffer: quanto trabalho pode ficar enfileirado
// antes de novas requisições serem recusadas. LeakRate é quantas unidades
// escoam por segundo, que é a taxa de saída constante. Clock é opcional; nil
// quer dizer o relógio real.
type LeakyBucketConfig struct {
	Capacity int
	LeakRate float64
	Clock    clock.Clock
}

// leakState is the bucket of a single key.
//
// EN — water is how much is queued now; it starts at 0 and grows with each
// accepted request. It is a float64 for the same reason as the token
// bucket: draining is continuous and fractions must not be lost.
//
// PT — water é quanto está enfileirado agora; começa em 0 e cresce a cada
// requisição aceita. É float64 pelo mesmo motivo do token bucket: o
// escoamento é contínuo e as frações não podem se perder.
type leakState struct {
	water    float64
	lastLeak time.Time
}

// LeakyBucket is an in-memory leaky bucket limiter, one bucket per key.
//
// EN — It is the mirror image of TokenBucket: the token bucket starts full
// and is spent, the leaky bucket starts empty and is filled. The practical
// difference is the shape of the traffic: a token bucket lets a full burst
// through at once, a leaky bucket accepts the burst into the buffer but
// treats it as work that drains at a fixed rate.
//
// PT — É a imagem espelhada do TokenBucket: o token bucket começa cheio e é
// gasto, o leaky bucket começa vazio e é enchido. A diferença prática é a
// forma do tráfego: um token bucket deixa uma rajada inteira passar de uma
// vez, um leaky bucket aceita a rajada no buffer mas a trata como trabalho
// que escoa a uma taxa fixa.
type LeakyBucket struct {
	mu       sync.Mutex
	capacity float64
	leakRate float64
	clock    clock.Clock
	buckets  map[string]*leakState
}

// NewLeakyBucket builds a LeakyBucket from cfg, defaulting to RealClock.
//
// PT — Cria um LeakyBucket a partir de cfg, com RealClock como padrão.
func NewLeakyBucket(cfg LeakyBucketConfig) *LeakyBucket {
	clk := cfg.Clock
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &LeakyBucket{
		capacity: float64(cfg.Capacity),
		leakRate: cfg.LeakRate,
		clock:    clk,
		buckets:  make(map[string]*leakState),
	}
}

// Allow asks the injected clock for the time and delegates to AllowAt.
//
// PT — Pede o tempo ao relógio injetado e delega para AllowAt.
func (lb *LeakyBucket) Allow(ctx context.Context, key string, n int) (Result, error) {
	return lb.AllowAt(ctx, key, n, lb.clock.Now())
}

// AllowAt drains the bucket of key up to now, then tries to add n units.
//
// EN — Lazy leak, like the token bucket's lazy refill: no timer drains the
// water; each call subtracts elapsed × rate at once, floored at 0.
//
// PT — Escoamento preguiçoso, como a reposição do token bucket: nenhum timer
// esvazia a água; cada chamada subtrai tempo × taxa de uma vez, com piso 0.
func (lb *LeakyBucket) AllowAt(ctxx context.Context, key string, n int, now time.Time) (Result, error) {
	if n <= 0 {
		return Result{}, errors.New("n must be greater than zero")
	}

	lb.mu.Lock()
	defer lb.mu.Unlock()

	state, exists := lb.buckets[key]
	if !exists {
		state = &leakState{
			water:    0,
			lastLeak: now,
		}
		// EN: the pointer must be stored; otherwise every call would start
		// from an empty bucket and nothing would ever be refused.
		// PT: o ponteiro precisa ser guardado; senão toda chamada começaria
		// de um balde vazio e nada seria recusado.
		lb.buckets[key] = state
	} else {
		// EN: max(0, ...) keeps a long idle period from making the water
		// negative, which would act as extra credit. elapsed > 0 ignores a
		// clock that went backwards.
		// PT: max(0, ...) impede que um período longo parado deixe a água
		// negativa, o que funcionaria como crédito extra. elapsed > 0 ignora
		// um relógio que voltou.
		elapsed := now.Sub(state.lastLeak).Seconds()
		if elapsed > 0 {
			state.water = math.Max(0, state.water-(elapsed*lb.leakRate))
			state.lastLeak = now
		}
	}

	cost := float64(n)
	totalCapInt := int(lb.capacity)

	if state.water+cost <= lb.capacity {
		state.water += cost
		remaining := int(math.Floor(lb.capacity - state.water))
		// EN: time until all queued water has drained.
		// PT: tempo até toda a água enfileirada escoar.
		resetDuration := time.Duration((state.water / lb.leakRate) * float64(time.Second))

		return Result{
			Allowed:    true,
			Limit:      totalCapInt,
			Remaining:  remaining,
			ResetAfter: resetDuration,
			RetryAfter: 0,
		}, nil
	}

	// EN: denied; nothing is added. RetryAfter is the time for the excess
	// to drain, (water + n − capacity) / rate, rounded up like in the token
	// bucket.
	// PT: negado; nada é somado. RetryAfter é o tempo para o excesso escoar,
	// (água + n − capacidade) / taxa, arredondado para cima como no token
	// bucket.
	excess := (state.water + cost) - lb.capacity
	retrySeconds := excess / lb.leakRate
	retryDuration := time.Duration(math.Ceil(retrySeconds * float64(time.Second)))
	resetDuration := time.Duration((state.water / lb.leakRate) * float64(time.Second))

	return Result{
		Allowed:    false,
		Limit:      totalCapInt,
		Remaining:  int(math.Floor(math.Max(0, lb.capacity-state.water))),
		ResetAfter: resetDuration,
		RetryAfter: retryDuration,
	}, nil
}
