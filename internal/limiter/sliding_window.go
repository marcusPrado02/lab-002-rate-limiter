package limiter

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
)

// SlidingWindowConfig sets "at most Limit units per Window".
//
// EN — Unlike the buckets there is no rate: the rule is a count per period,
// for example 100 requests per minute. Clock is optional; nil means the
// real clock.
//
// PT — Ao contrário dos baldes, não há taxa: a regra é uma contagem por
// período, por exemplo 100 requisições por minuto. Clock é opcional; nil
// quer dizer o relógio real.
type SlidingWindowConfig struct {
	Limit  int
	Window time.Duration
	Clock  clock.Clock
}

// windowState keeps only two counters per key, not a log of timestamps.
//
// EN — currCount is what arrived in the current fixed window, prevCount is
// what arrived in the one before. Two ints per key instead of one timestamp
// per request is what makes the sliding window counter cheap; the price is
// that the result is an estimate that assumes the previous window's
// requests were spread evenly.
//
// PT — currCount é o que chegou na janela fixa atual, prevCount é o que
// chegou na anterior. Dois ints por chave em vez de um timestamp por
// requisição é o que deixa o sliding window counter barato; o preço é que o
// resultado é uma estimativa, que supõe que as requisições da janela
// anterior estavam espalhadas por igual.
type windowState struct {
	currentWindowStart time.Time
	prevCount          int
	currCount          int
}

// SlidingWindowCounter is an in-memory sliding window counter, one state
// per key, guarded by a single mutex like the other limiters.
//
// PT — Sliding window counter em memória, um estado por chave, protegido por
// um mutex só como os outros limitadores.
type SlidingWindowCounter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	clock   clock.Clock
	windows map[string]*windowState
}

// NewSlidingWindowCounter builds a SlidingWindowCounter, defaulting to
// RealClock.
//
// PT — Cria um SlidingWindowCounter, com RealClock como padrão.
func NewSlidingWindowCounter(cfg SlidingWindowConfig) *SlidingWindowCounter {
	clk := cfg.Clock
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &SlidingWindowCounter{
		limit:   cfg.Limit,
		window:  cfg.Window,
		clock:   clk,
		windows: make(map[string]*windowState),
	}
}

// Allow asks the injected clock for the time and delegates to AllowAt.
//
// PT — Pede o tempo ao relógio injetado e delega para AllowAt.
func (sw *SlidingWindowCounter) Allow(ctx context.Context, key string, n int) (Result, error) {
	return sw.AllowAt(ctx, key, n, sw.clock.Now())
}

// AllowAt rolls the windows forward to now and checks the weighted count.
//
// EN — estimate = prevCount × (1 − timeIntoCurrent / window) + currCount.
// At the start of a window the previous one counts in full; at the end it
// counts nothing. This removes the fixed window's flaw of allowing two full
// bursts back to back around a boundary.
//
// PT — estimativa = prevCount × (1 − tempoNaAtual / janela) + currCount. No
// início de uma janela a anterior conta inteira; no fim não conta nada. Isso
// elimina o defeito da janela fixa, que permite duas rajadas cheias
// seguidas em volta de uma fronteira.
func (sw *SlidingWindowCounter) AllowAt(ctx context.Context, key string, n int, now time.Time) (Result, error) {
	if n <= 0 {
		return Result{}, errors.New("n must be greater than zero")
	}

	sw.mu.Lock()
	defer sw.mu.Unlock()

	state, exists := sw.windows[key]
	if !exists {
		// EN: Truncate aligns windows to the clock (whole minutes for a 60 s
		// window), so every key shares the same boundaries.
		// PT: Truncate alinha as janelas ao relógio (minutos cheios para uma
		// janela de 60 s), então todas as chaves têm as mesmas fronteiras.
		windowStart := now.Truncate(sw.window)
		state = &windowState{
			currentWindowStart: windowStart,
			prevCount:          0,
			currCount:          0,
		}
		sw.windows[key] = state
	}

	// EN: two or more windows passed: both counters are too old to matter.
	// Exactly one passed: the current window becomes the previous one.
	// PT: passaram duas janelas ou mais: os dois contadores são velhos
	// demais para importar. Passou exatamente uma: a janela atual vira a
	// anterior.
	elapsed := now.Sub(state.currentWindowStart)
	if elapsed >= 2*sw.window {
		state.currentWindowStart = now.Truncate(sw.window)
		state.prevCount = 0
		state.currCount = 0
	} else if elapsed >= sw.window {
		state.currentWindowStart = state.currentWindowStart.Add(sw.window)
		state.prevCount = state.currCount
		state.currCount = 0
	}

	// EN: max(0, ...) guards against a negative weight if the clock went
	// backwards past the window start.
	// PT: max(0, ...) protege contra peso negativo se o relógio voltar para
	// antes do início da janela.
	timeIntoCurrent := now.Sub(state.currentWindowStart)
	weightPrev := math.Max(0.0, 1.0-(float64(timeIntoCurrent)/float64(sw.window)))
	estimatedCount := (float64(state.prevCount) * weightPrev) + float64(state.currCount)

	cost := float64(n)
	totalLimit := float64(sw.limit)

	if estimatedCount+cost <= totalLimit {
		state.currCount += n
		newEstimated := estimatedCount + cost
		remaining := int(math.Max(0, math.Floor(totalLimit-newEstimated)))
		timeUntilReset := state.currentWindowStart.Add(sw.window).Sub(now)

		return Result{
			Allowed:    true,
			Limit:      sw.limit,
			Remaining:  remaining,
			ResetAfter: timeUntilReset,
			RetryAfter: 0,
		}, nil
	}

	remaining := int(math.Max(0, math.Floor(totalLimit-estimatedCount)))
	timeUntilReset := state.currentWindowStart.Add(sw.window).Sub(now)

	// EN: RetryAfter solves the estimate for time. The request fits when
	// prevCount × weight + currCount + n <= limit, so the weight must drop
	// to (limit − currCount − n) / prevCount. If that is negative, the
	// current window alone is already too full and only the next window
	// helps. With no previous count, the decay cannot free anything either.
	// PT: RetryAfter resolve a estimativa para o tempo. A requisição cabe
	// quando prevCount × peso + currCount + n <= limite, então o peso precisa
	// cair para (limite − currCount − n) / prevCount. Se isso der negativo, a
	// janela atual sozinha já está cheia demais e só a próxima janela
	// resolve. Sem contagem anterior, o decaimento também não libera nada.
	var retryDuration time.Duration
	if state.prevCount > 0 {
		neededWeight := (totalLimit - float64(state.currCount) - cost) / float64(state.prevCount)
		if neededWeight < 0 {
			retryDuration = timeUntilReset
		} else {
			targetTimeInto := float64(sw.window) * (1.0 - neededWeight)
			neededDelay := targetTimeInto - float64(timeIntoCurrent)
			if neededDelay > 0 {
				retryDuration = time.Duration(neededDelay)
			} else {
				retryDuration = timeUntilReset
			}
		}
	} else {
		retryDuration = timeUntilReset
	}

	return Result{
		Allowed:    false,
		Limit:      sw.limit,
		Remaining:  remaining,
		ResetAfter: timeUntilReset,
		RetryAfter: retryDuration,
	}, nil
}
