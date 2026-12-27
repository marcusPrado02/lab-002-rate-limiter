package store

import (
	"context"
	"sync"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
)

// Cleaner is anything that can evict idle keys.
//
// EN — The Reaper depends on this one method, not on Store, because the
// per-key state that really grows lives inside each limiter's own map. The
// MemoryStore satisfies it today; the limiters will too.
//
// PT — O Reaper depende só deste método, não de Store, porque o estado por
// chave que de fato cresce mora no map de cada limitador. O MemoryStore já o
// satisfaz; os limitadores também vão satisfazer.
type Cleaner interface {
	Cleanup(ttl time.Duration, now time.Time) int
}

// ReaperConfig configures a Reaper.
//
// EN — Interval is how often the loop sweeps; TTL is how long a key may sit
// idle before it is evicted. Clock is optional and defaults to the real one.
//
// PT — Interval é de quanto em quanto tempo o laço varre; TTL é quanto tempo
// uma chave pode ficar parada antes de ser despejada. Clock é opcional e o
// padrão é o relógio real.
type ReaperConfig struct {
	Target   Cleaner
	Interval time.Duration
	TTL      time.Duration
	Clock    clock.Clock
}

// Reaper runs Cleanup on its target periodically in a background goroutine.
//
// EN — mu guards running and stopCh, so Start and Stop are safe to call from
// different goroutines and more than once. wg lets Stop wait until the loop
// goroutine has actually returned.
//
// PT — mu protege running e stopCh, então Start e Stop podem ser chamados de
// goroutines diferentes e mais de uma vez. wg deixa Stop esperar até a
// goroutine do laço ter de fato retornado.
type Reaper struct {
	target   Cleaner
	interval time.Duration
	ttl      time.Duration
	clock    clock.Clock
	stopCh   chan struct{}
	wg       sync.WaitGroup
	running  bool
	mu       sync.Mutex
}

// NewReaper builds a stopped Reaper; call Start to begin sweeping.
//
// PT: cria um Reaper parado; chame Start para começar a varrer.
func NewReaper(cfg ReaperConfig) *Reaper {
	clk := cfg.Clock
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Reaper{
		target:   cfg.Target,
		interval: cfg.Interval,
		ttl:      cfg.TTL,
		clock:    clk,
		stopCh:   make(chan struct{}),
	}
}

// Start launches the sweep loop. Calling it while running does nothing.
//
// EN — The loop has two ways out: Stop closes stopCh, and cancelling ctx
// closes ctx.Done(). A new stopCh is made on each Start because a closed
// channel cannot be reopened. The ticker is real time: the Clock decides
// what "now" is for the TTL, not when the sweeps happen.
//
// PT — O laço tem duas saídas: Stop fecha stopCh, e cancelar ctx fecha
// ctx.Done(). Um stopCh novo é criado a cada Start porque um canal fechado
// não pode ser reaberto. O ticker é tempo real: o Clock decide o que é
// "agora" para o TTL, não quando as varreduras acontecem.
func (r *Reaper) Start(ctx context.Context) {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return
	}
	r.running = true
	r.stopCh = make(chan struct{})
	r.mu.Unlock()

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		// EN: without Stop, the ticker would keep firing after the loop ends.
		// PT: sem Stop, o ticker continuaria disparando depois do fim do laço.
		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()

		for {
			select {
			case <-r.stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.RunOnce()
			}
		}
	}()
}

// RunOnce runs one sweep synchronously and returns how many keys it evicted.
//
// EN — Exported so tests can sweep deterministically with a MockClock,
// without waiting for the ticker.
//
// PT — Exportado para os testes varrerem de forma determinística com um
// MockClock, sem esperar o ticker.
func (r *Reaper) RunOnce() int {
	return r.target.Cleanup(r.ttl, r.clock.Now())
}

// Stop ends the loop and blocks until its goroutine has returned.
//
// EN — Idempotent: a second call sees running == false and returns. Closing
// a channel twice panics, which is why the flag is checked under the lock.
// wg.Wait runs after Unlock, so the loop is never blocked on mu while Stop
// waits for it.
//
// PT — Idempotente: uma segunda chamada vê running == false e retorna.
// Fechar um canal duas vezes causa panic, por isso a flag é checada sob o
// lock. wg.Wait roda depois do Unlock, então o laço nunca fica preso no mu
// enquanto Stop espera por ele.
func (r *Reaper) Stop() {
	r.mu.Lock()
	if !r.running {
		r.mu.Unlock()
		return
	}
	r.running = false
	close(r.stopCh)
	r.mu.Unlock()

	r.wg.Wait()
}
