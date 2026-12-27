package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/store"
)

// TestReaper_LifecycleAndStop checks that the background loop really sweeps
// and that Stop ends it cleanly.
//
// EN — This is the only test in the project that depends on real time: the
// MockClock decides what "now" is, but it cannot fire the loop's
// time.Ticker. A stale key must exist before Start; with an empty store the
// wait loop below would never run, and a loop that never calls RunOnce
// would pass unnoticed.
//
// PT — Este é o único teste do projeto que depende de tempo real: o
// MockClock decide o que é "agora", mas não consegue disparar o time.Ticker
// do laço. Uma chave velha precisa existir antes do Start; com o store
// vazio, o laço de espera abaixo nunca rodaria, e um laço que nunca chama
// RunOnce passaria despercebido.
func TestReaper_LifecycleAndStop(t *testing.T) {
	memStore := store.NewMemoryStore()
	t0 := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(t0)
	memStore.Set("stale", "x", t0)
	// EN: one idle hour against a 50 ms TTL: the key is far past expiry.
	// PT: uma hora parada contra um TTL de 50 ms: a chave já expirou faz tempo.
	mockClock.Advance(time.Hour)

	reaper := store.NewReaper(store.ReaperConfig{
		Target:   memStore,
		Interval: time.Millisecond,
		TTL:      50 * time.Millisecond,
		Clock:    mockClock,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaper.Start(ctx)

	// EN: poll with a deadline instead of a fixed Sleep: the test finishes as
	// soon as the key is gone, and still gives a slow machine 2 s.
	// PT: polling com prazo em vez de um Sleep fixo: o teste termina assim
	// que a chave some, e ainda dá 2 s para uma máquina lenta.
	deadline := time.Now().Add(2 * time.Second)
	for memStore.Len() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("background loop never evicted the stale key")
		}
		time.Sleep(time.Millisecond)
	}

	// EN: Stop must return (not hang on wg.Wait) and be safe to call twice;
	// a second close of stopCh would panic.
	// PT: Stop precisa retornar (não travar no wg.Wait) e poder ser chamado
	// duas vezes; um segundo close de stopCh causaria panic.
	reaper.Stop()
	reaper.Stop()
}
