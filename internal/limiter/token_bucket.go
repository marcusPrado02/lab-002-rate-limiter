package limiter

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
)

// ErrInvalidConfig is returned when a limiter is built with impossible
// settings (for example zero capacity or a zero refill rate).
//
// PT — Devolvido quando um limitador é criado com configuração impossível
// (por exemplo capacidade zero ou taxa de reposição zero).
var ErrInvalidConfig = errors.New("invalid limiter configuration")

// TokenBucketConfig holds the two numbers that define a token bucket.
//
// EN — Capacity is the burst: how many requests a key can make at once
// after being idle. RefillRate is the sustained rate in tokens per second.
// Capacity 5 with RefillRate 1 means "5 at once, then 1 per second". Clock
// is optional; nil means the real clock.
//
// PT — Capacity é a rajada: quantas requisições uma chave faz de uma vez
// depois de ficar parada. RefillRate é a taxa sustentada em tokens por
// segundo. Capacity 5 com RefillRate 1 quer dizer "5 de uma vez, depois 1
// por segundo". Clock é opcional; nil quer dizer o relógio real.
type TokenBucketConfig struct {
	Capacity   int
	RefillRate float64
	Clock      clock.Clock
}

// bucketState is the bucket of a single key.
//
// EN — tokens is a float64 because refill is continuous: after 0.5 s at
// 1 token/s the bucket holds half a token. Rounding to int at every step
// would lose those fractions and make the real rate lower than configured.
// lastRefill is when tokens was last brought up to date.
//
// PT — tokens é float64 porque a reposição é contínua: depois de 0,5 s a
// 1 token/s o balde tem meio token. Arredondar para int a cada passo
// perderia essas frações e deixaria a taxa real menor que a configurada.
// lastRefill é quando tokens foi atualizado pela última vez.
type bucketState struct {
	tokens     float64
	lastRefill time.Time
}

// TokenBucket is an in-memory token bucket limiter, one bucket per key.
//
// EN — A single mutex guards the whole map. It is the simplest correct
// option: every call reads and writes one bucket, and the map itself grows
// when a new key appears, so both need protection. The cost is that
// unrelated keys wait for each other; sharding the map is a later
// optimisation, measured by the benchmarks first.
//
// PT — Um mutex só protege o mapa inteiro. É a opção correta mais simples:
// toda chamada lê e escreve um balde, e o próprio mapa cresce quando aparece
// uma chave nova, então os dois precisam de proteção. O custo é que chaves
// sem relação esperam umas pelas outras; dividir o mapa em shards é uma
// otimização posterior, medida antes pelos benchmarks.
type TokenBucket struct {
	mu         sync.Mutex
	capacity   float64
	refillRate float64
	clock      clock.Clock
	buckets    map[string]*bucketState
}

// NewTokenBucket builds a TokenBucket from cfg.
//
// EN — Capacity is converted to float64 once here so the hot path does not
// convert it on every request. A nil Clock falls back to RealClock, so
// production code does not have to pass one. Returns a pointer because
// TokenBucket holds a mutex and must not be copied.
//
// PT — Capacity é convertido para float64 uma vez aqui para o caminho
// quente não converter a cada requisição. Um Clock nil cai para RealClock,
// então o código de produção não precisa passar um. Devolve ponteiro porque
// TokenBucket guarda um mutex e não pode ser copiado.
func NewTokenBucket(cfg TokenBucketConfig) *TokenBucket {
	clk := cfg.Clock
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &TokenBucket{
		capacity:   float64(cfg.Capacity),
		refillRate: cfg.RefillRate,
		clock:      clk,
		buckets:    make(map[string]*bucketState),
	}
}

// Allow asks the injected clock for the time and delegates to AllowAt.
//
// PT — Pede o tempo ao relógio injetado e delega para AllowAt.
func (tb *TokenBucket) Allow(ctx context.Context, key string, n int) (Result, error) {
	return tb.AllowAt(ctx, key, n, tb.clock.Now())
}

// AllowAt refills the bucket of key up to now, then tries to spend n tokens.
//
// EN — Lazy refill: no goroutine adds tokens on a timer. Each call computes
// how much time passed since lastRefill and adds elapsed × rate at once,
// capped at capacity. That keeps an idle key free (no work, no timer) and
// makes the result exact for any gap, from a microsecond to a day.
//
// PT — Reposição preguiçosa: nenhuma goroutine adiciona tokens num timer.
// Cada chamada calcula quanto tempo passou desde lastRefill e soma
// tempo × taxa de uma vez, limitado à capacidade. Isso deixa uma chave
// parada de graça (sem trabalho, sem timer) e torna o resultado exato para
// qualquer intervalo, de um microssegundo a um dia.
func (tb *TokenBucket) AllowAt(ctx context.Context, key string, n int, now time.Time) (Result, error) {
	// EN: checked before taking the lock: bad input should not make other
	// keys wait.
	// PT: checado antes de pegar a trava: entrada inválida não deve fazer
	// outras chaves esperarem.
	if n <= 0 {
		return Result{}, errors.New("n must be greater than zero")
	}

	tb.mu.Lock()
	defer tb.mu.Unlock()

	b, exists := tb.buckets[key]
	if !exists {
		// EN: a key seen for the first time starts full, so a new client
		// gets the whole burst right away.
		// PT: uma chave vista pela primeira vez começa cheia, então um
		// cliente novo recebe a rajada inteira de imediato.
		b = &bucketState{
			tokens:     tb.capacity,
			lastRefill: now,
		}
		tb.buckets[key] = b
	} else {
		// EN: elapsed > 0 guards against a clock that went backwards (NTP
		// correction, MockClock.Set): a negative gap would remove tokens.
		// Not moving lastRefill in that case means the time is counted
		// once the clock catches up.
		// PT: elapsed > 0 protege contra um relógio que voltou (correção do
		// NTP, MockClock.Set): um intervalo negativo tiraria tokens. Não
		// mover lastRefill nesse caso faz o tempo ser contado quando o
		// relógio alcançar.
		elapsed := now.Sub(b.lastRefill).Seconds()
		if elapsed > 0 {
			b.tokens = math.Min(tb.capacity, b.tokens+(elapsed*tb.refillRate))
			b.lastRefill = now
		}
	}

	cost := float64(n)
	totalCapInt := int(tb.capacity)

	if b.tokens >= cost {
		b.tokens -= cost
		// EN: Floor, not rounding: 0.6 tokens left is not enough for one
		// more request, so the client must see 0, not 1.
		// PT: Floor, não arredondamento: sobrar 0,6 token não basta para
		// mais uma requisição, então o cliente tem de ver 0, não 1.
		remaining := int(math.Floor(b.tokens))
		// EN: time to refill the missing tokens at the configured rate.
		// PT: tempo para repor os tokens que faltam na taxa configurada.
		missingToFull := tb.capacity - b.tokens
		resetDuration := time.Duration((missingToFull / tb.refillRate) * float64(time.Second))

		return Result{
			Allowed:    true,
			Limit:      totalCapInt,
			Remaining:  remaining,
			ResetAfter: resetDuration,
			RetryAfter: 0,
		}, nil
	}

	// EN: denied. Nothing is spent: a rejected request must not push the
	// client further back. RetryAfter is the time to earn the missing
	// tokens, (n − tokens) / rate, rounded up to the next nanosecond so a
	// client that waits exactly that long is never refused by a rounding
	// error.
	// PT: negado. Nada é gasto: uma requisição recusada não pode empurrar o
	// cliente mais para trás. RetryAfter é o tempo para ganhar os tokens que
	// faltam, (n − tokens) / taxa, arredondado para cima até o próximo
	// nanossegundo para que um cliente que espere exatamente isso nunca seja
	// recusado por erro de arredondamento.
	deficit := cost - b.tokens
	retrySeconds := deficit / tb.refillRate
	retryDuration := time.Duration(math.Ceil(retrySeconds * float64(time.Second)))
	missingToFull := tb.capacity - b.tokens
	resetDuration := time.Duration((missingToFull / tb.refillRate) * float64(time.Second))

	return Result{
		Allowed:    false,
		Limit:      totalCapInt,
		Remaining:  int(math.Floor(b.tokens)),
		ResetAfter: resetDuration,
		RetryAfter: retryDuration,
	}, nil
}
