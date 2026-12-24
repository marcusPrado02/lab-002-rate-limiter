// Package clock is the only place where the rate limiter reads the time.
//
// EN — Every algorithm (token bucket, leaky bucket, sliding window) decides
// based on how much time has passed. If they called time.Now() directly, a
// test would have to sleep for real seconds to see a refill, and the result
// would depend on the machine's speed. Injecting a Clock makes time an input:
// production uses RealClock, tests use MockClock and move time by hand, so
// every test is instant and gives the same answer on every run.
//
// PT — Todo algoritmo (token bucket, leaky bucket, sliding window) decide com
// base em quanto tempo passou. Se chamassem time.Now() direto, um teste teria
// de dormir segundos de verdade para ver uma reposição, e o resultado
// dependeria da velocidade da máquina. Injetar um Clock transforma o tempo em
// entrada: produção usa RealClock, testes usam MockClock e movem o tempo à
// mão, então todo teste é instantâneo e dá a mesma resposta em toda execução.
package clock

import (
	"sync"
	"time"
)

// Clock is the source of the current time.
//
// EN — One method is enough: the limiters only ever ask "what time is it
// now?". A small interface is easy to fake and keeps the domain free of the
// operating system clock.
//
// PT — Um método basta: os limitadores só perguntam "que horas são agora?".
// Uma interface pequena é fácil de simular e mantém o domínio livre do
// relógio do sistema operacional.
type Clock interface {
	Now() time.Time
}

// RealClock is the production Clock.
//
// EN — An empty struct: it has no state, costs zero bytes and can be used as
// a value (RealClock{}) without a constructor.
//
// PT — Uma struct vazia: não tem estado, ocupa zero bytes e pode ser usada
// como valor (RealClock{}) sem construtor.
type RealClock struct{}

// Now returns the operating system wall-clock time.
//
// EN — Value receiver: there is no state to share, so a copy is as good as
// the original.
//
// PT — Receiver por valor: não há estado para compartilhar, então uma cópia
// vale tanto quanto o original.
func (RealClock) Now() time.Time {
	return time.Now()
}

// MockClock is a Clock that only moves when a test tells it to.
//
// EN — The mutex is there because concurrency tests read Now() from many
// goroutines while the test calls Advance(); without it, go test -race would
// report a race in the clock itself, before the limiter is even tested.
// RWMutex lets many readers run Now() at the same time and gives Advance/Set
// exclusive access.
//
// PT — O mutex existe porque os testes de concorrência leem Now() de muitas
// goroutines enquanto o teste chama Advance(); sem ele, go test -race
// apontaria uma corrida no próprio relógio, antes mesmo de testar o
// limitador. RWMutex deixa vários leitores rodarem Now() ao mesmo tempo e dá
// acesso exclusivo a Advance/Set.
type MockClock struct {
	mu      sync.RWMutex
	current time.Time
}

// NewMockClock returns a MockClock stopped at initial.
//
// EN — It returns a pointer because MockClock holds a mutex: copying it would
// copy the lock, and the copy would no longer protect the same time value
// (go vet's copylocks check flags that).
//
// PT — Devolve ponteiro porque MockClock guarda um mutex: copiá-lo copiaria a
// trava, e a cópia deixaria de proteger o mesmo valor de tempo (a checagem
// copylocks do go vet aponta isso).
func NewMockClock(initial time.Time) *MockClock {
	return &MockClock{
		current: initial,
	}
}

// Now returns the simulated time under a read lock.
//
// PT — Devolve o tempo simulado sob trava de leitura.
func (m *MockClock) Now() time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// Advance moves the simulated time forward by d.
//
// EN — This is how tests replace time.Sleep: "wait 500 ms" becomes
// Advance(500 * time.Millisecond), which takes no real time.
//
// PT — É assim que os testes substituem time.Sleep: "esperar 500 ms" vira
// Advance(500 * time.Millisecond), que não gasta tempo real.
func (m *MockClock) Advance(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current = m.current.Add(d)
}

// Set jumps the simulated time to t.
//
// EN — Unlike Advance, it can also move time backwards, which lets a test
// check how a limiter reacts to a clock that goes back (for example after an
// NTP correction).
//
// PT — Ao contrário de Advance, também pode voltar o tempo, o que permite a
// um teste verificar como um limitador reage a um relógio que volta (por
// exemplo depois de uma correção do NTP).
func (m *MockClock) Set(t time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current = t
}
