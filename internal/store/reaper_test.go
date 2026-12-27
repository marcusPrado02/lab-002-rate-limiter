package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/store"
)

// EN: compile-time proof that the store and every limiter can be a Reaper
// target. The limiter package never imports store; these lines fail the
// build if a Cleanup signature drifts.
// PT: prova em tempo de compilação de que o store e cada limitador podem ser
// alvo do Reaper. O pacote limiter nunca importa store; estas linhas quebram
// o build se a assinatura de um Cleanup mudar.
var (
	_ store.Cleaner = (*store.MemoryStore)(nil)
	_ store.Cleaner = (*limiter.TokenBucket)(nil)
	_ store.Cleaner = (*limiter.LeakyBucket)(nil)
	_ store.Cleaner = (*limiter.SlidingWindowCounter)(nil)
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

// TestReaper_DeterministicEviction checks one sweep against a known clock.
//
// EN — No ticker and no waiting: RunOnce is called directly and the
// MockClock sets every age exactly. Three keys are written at t0, one of
// them is written again at t0+45s, and the sweep runs at t0+65s with a 60 s
// TTL. The two untouched keys are 65 s idle and go; the refreshed one is
// only 20 s idle and stays, with its new value.
//
// PT — Sem ticker e sem espera: RunOnce é chamado direto e o MockClock
// define cada idade com exatidão. Três chaves são gravadas em t0, uma delas
// é gravada de novo em t0+45s, e a varredura roda em t0+65s com TTL de 60 s.
// As duas não tocadas estão paradas há 65 s e saem; a renovada está parada
// há só 20 s e fica, com o valor novo.
func TestReaper_DeterministicEviction(t *testing.T) {
	memStore := store.NewMemoryStore()
	t0 := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(t0)

	ttl := 60 * time.Second

	// EN: Interval is irrelevant here; Start is never called.
	// PT: Interval não importa aqui; Start nunca é chamado.
	reaper := store.NewReaper(store.ReaperConfig{
		Target:   memStore,
		Interval: 10 * time.Second,
		TTL:      ttl,
		Clock:    mockClock,
	})

	memStore.Set("key-stale-1", "data-1", t0)
	memStore.Set("key-stale-2", "data-2", t0)
	memStore.Set("key-active", "data-3", t0)

	if count := memStore.Len(); count != 3 {
		t.Fatalf("expected 3 entries initially, got %d", count)
	}

	// EN: t0+45s, still inside the TTL. Set (not Get) is what refreshes
	// LastAccess, so this is the write a limiter does after each decision.
	// PT: t0+45s, ainda dentro do TTL. Set (não Get) é o que renova
	// LastAccess, então esta é a gravação que um limitador faz depois de
	// cada decisão.
	mockClock.Advance(45 * time.Second)
	t45 := mockClock.Now()
	memStore.Set("key-active", "data-3-refreshed", t45)

	// EN: t0+65s. Stale keys: 65 s > 60 s, evicted. Active key: 20 s, kept.
	// PT: t0+65s. Chaves velhas: 65 s > 60 s, despejadas. Ativa: 20 s, fica.
	mockClock.Advance(20 * time.Second)

	deleted := reaper.RunOnce()
	if deleted != 2 {
		t.Fatalf("expected 2 stale keys deleted, got %d", deleted)
	}

	// EN: the returned count and the store's state must agree.
	// PT: a contagem devolvida e o estado do store precisam bater.
	if count := memStore.Len(); count != 1 {
		t.Fatalf("expected exactly 1 surviving key, got %d", count)
	}
	if _, ok := memStore.Get("key-stale-1"); ok {
		t.Fatalf("key-stale-1 should have been evicted")
	}
	if _, ok := memStore.Get("key-stale-2"); ok {
		t.Fatal("key-stale-2 should have been evicted")
	}
	if val, ok := memStore.Get("key-active"); !ok || val != "data-3-refreshed" {
		t.Fatalf("key-active should survive with value 'data-3-refreshed', got %v (ok=%v)", val, ok)
	}
}
