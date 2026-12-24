// EN — External test package (clock_test, not clock): the tests can only use
// what is exported, exactly like the limiter will. If a test needs something
// unexported, that is a sign the public API is missing it.
//
// PT — Pacote de teste externo (clock_test, não clock): os testes só usam o
// que é exportado, exatamente como o limitador vai usar. Se um teste precisar
// de algo não exportado, é sinal de que falta isso na API pública.
package clock_test

import (
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
)

// TestMockClock_AdvanceAndSet checks that the mock moves only when told to.
//
// EN — Three checks in order: it starts at the given time, Advance adds a
// duration, Set jumps to an exact time. Times are compared with Equal, not
// ==: time.Time carries a location and a monotonic reading, so two values for
// the same instant can differ under ==.
//
// PT — Três checagens em ordem: começa no tempo dado, Advance soma uma
// duração, Set salta para um tempo exato. Os tempos são comparados com Equal,
// não com ==: time.Time carrega um fuso e uma leitura monotônica, então dois
// valores do mesmo instante podem ser diferentes com ==.
func TestMockClock_AdvanceAndSet(t *testing.T) {
	initial := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	mock := clock.NewMockClock(initial)

	if got := mock.Now(); !got.Equal(initial) {
		t.Fatalf("expected %v, got %v", initial, got)
	}

	// EN: 15 simulated seconds, zero real seconds.
	// PT: 15 segundos simulados, zero segundos reais.
	mock.Advance(15 * time.Second)
	expectedAfterAdvance := initial.Add(15 * time.Second)
	if got := mock.Now(); !got.Equal(expectedAfterAdvance) {
		t.Fatalf("expected %v after, got %v", expectedAfterAdvance, got)
	}

	target := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.Set(target)
	if got := mock.Now(); !got.Equal(target) {
		t.Fatalf("expected %v after set, got %v", target, got)
	}
}

// TestRealClock_now checks that RealClock reads the real time.
//
// EN — The exact value is unknown, so the test brackets it: the result must
// fall between two time.Now() calls made just before and just after. Both
// bounds are inclusive (Before/After are strict), because on a fast machine
// all three readings can be the same instant.
//
// PT — O valor exato é desconhecido, então o teste o cerca: o resultado tem
// de cair entre duas chamadas a time.Now() feitas logo antes e logo depois.
// Os dois limites são inclusivos (Before/After são estritos), porque numa
// máquina rápida as três leituras podem ser o mesmo instante.
func TestRealClock_now(t *testing.T) {
	realClock := clock.RealClock{}
	before := time.Now()
	got := realClock.Now()
	after := time.Now()

	if got.Before(before) || got.After(after) {
		t.Fatalf("realClock.Now() = %v outside bounds [%v, %v]", got, before, after)
	}
}
