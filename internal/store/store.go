// Package store holds per-key limiter state and evicts keys that went idle.
//
// EN — Without eviction, every distinct key (one per IP, for example) stays
// in memory forever, and a scan from many addresses grows the process until
// it is killed. Time always enters as a parameter, never from time.Now(), so
// eviction can be tested with a mock clock.
//
// PT — Sem despejo, cada chave distinta (uma por IP, por exemplo) fica na
// memória para sempre, e uma varredura vinda de muitos endereços faz o
// processo crescer até ser morto. O tempo sempre entra como parâmetro, nunca
// por time.Now(), então o despejo pode ser testado com um relógio falso.
package store

import (
	"time"
)

// Entry is a stored value plus the instant it was last written.
//
// EN — LastAccess is what Cleanup compares against the TTL.
//
// PT — LastAccess é o que Cleanup compara com o TTL.
type Entry struct {
	Value      any
	LastAccess time.Time
}

// Store is the contract for per-key state with TTL eviction.
//
// EN — Get is read-only and does not refresh LastAccess; only Set does, so
// callers write back after each decision. Cleanup removes entries idle for
// longer than ttl and returns how many it removed.
//
// PT — Get é só leitura e não renova LastAccess; só Set renova, então quem
// usa grava de volta depois de cada decisão. Cleanup remove as entradas
// paradas há mais de ttl e devolve quantas removeu.
type Store interface {
	Get(key string) (any, bool)
	Set(key string, val any, now time.Time)
	Delete(key string)
	Cleanup(ttl time.Duration, now time.Time) int
	Len() int
}
