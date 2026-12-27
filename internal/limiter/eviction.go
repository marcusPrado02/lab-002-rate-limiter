package limiter

import "time"

// EN — Eviction for the limiters' own per-key maps. This is where memory
// really grows: each limiter keeps its state in its own map, not in a Store.
// The package does not import store; the methods below satisfy
// store.Cleaner structurally, the same way the limiters satisfy Limiter.
//
// The rule for all three: a key may be deleted only when its state is
// already the same as a brand-new key's. A deleted key comes back on the
// next request as a fresh bucket, so deleting it earlier would reset the
// client's limit. Idle time beyond ttl only decides when to look.
//
// PT — Despejo para os maps por chave dos próprios limitadores. É aqui que a
// memória cresce de verdade: cada limitador guarda seu estado no próprio
// map, não num Store. O pacote não importa store; os métodos abaixo
// satisfazem store.Cleaner estruturalmente, do mesmo jeito que os
// limitadores satisfazem Limiter.
//
// A regra dos três: uma chave só pode ser apagada quando seu estado já é
// igual ao de uma chave nova. Uma chave apagada volta na próxima requisição
// como balde novo, então apagá-la antes zeraria o limite do cliente. O tempo
// parado acima de ttl só decide quando olhar.

// Cleanup evicts token buckets idle for more than ttl that would already be
// full again.
//
// EN — The refill is computed here without being stored: tokens plus
// idle × rate. A new key starts full, so only a bucket that has reached
// capacity is indistinguishable from it. Evicting a drained bucket would
// hand the client a free burst of Capacity tokens.
//
// PT — A reposição é calculada aqui sem ser gravada: tokens mais
// parado × taxa. Uma chave nova começa cheia, então só um balde que chegou à
// capacidade é indistinguível dela. Despejar um balde esvaziado daria ao
// cliente uma rajada grátis de Capacity tokens.
func (tb *TokenBucket) Cleanup(ttl time.Duration, now time.Time) int {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	deleted := 0
	for key, b := range tb.buckets {
		idle := now.Sub(b.lastRefill)
		if idle <= ttl {
			continue
		}
		if b.tokens+idle.Seconds()*tb.refillRate >= tb.capacity {
			delete(tb.buckets, key)
			deleted++
		}
	}
	return deleted
}

// Len returns the number of tracked keys.
//
// PT: devolve o número de chaves rastreadas.
func (tb *TokenBucket) Len() int {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	return len(tb.buckets)
}

// Cleanup evicts leaky buckets idle for more than ttl that would already be
// empty.
//
// EN — The mirror of the token bucket: a new key starts empty, so only a
// bucket whose water has fully leaked out may go.
//
// PT — O espelho do token bucket: uma chave nova começa vazia, então só um
// balde cuja água já vazou toda pode sair.
func (lb *LeakyBucket) Cleanup(ttl time.Duration, now time.Time) int {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	deleted := 0
	for key, s := range lb.buckets {
		idle := now.Sub(s.lastLeak)
		if idle <= ttl {
			continue
		}
		if s.water-idle.Seconds()*lb.leakRate <= 0 {
			delete(lb.buckets, key)
			deleted++
		}
	}
	return deleted
}

// Len returns the number of tracked keys.
//
// PT: devolve o número de chaves rastreadas.
func (lb *LeakyBucket) Len() int {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	return len(lb.buckets)
}

// Cleanup evicts sliding windows idle for more than ttl whose current and
// previous windows have both expired.
//
// EN — Measured from the start of the current window: after 2 windows the
// roll would reset both counters to zero, which is exactly a new key's
// state. After only 1 window, the old current count would still weigh in
// as the previous window.
//
// PT — Medido a partir do início da janela corrente: depois de 2 janelas a
// rotação zeraria os dois contadores, que é exatamente o estado de uma
// chave nova. Depois de só 1 janela, a contagem atual antiga ainda pesaria
// como janela anterior.
func (sw *SlidingWindowCounter) Cleanup(ttl time.Duration, now time.Time) int {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	deleted := 0
	for key, s := range sw.windows {
		idle := now.Sub(s.currentWindowStart)
		if idle > ttl && idle >= 2*sw.window {
			delete(sw.windows, key)
			deleted++
		}
	}
	return deleted
}

// Len returns the number of tracked keys.
//
// PT: devolve o número de chaves rastreadas.
func (sw *SlidingWindowCounter) Len() int {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return len(sw.windows)
}
