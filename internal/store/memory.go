package store

import (
	"sync"
	"time"
)

// MemoryStore is an in-memory Store safe for concurrent use.
//
// EN — A sync.RWMutex lets many Get and Len calls run in parallel; only
// Set, Delete and Cleanup take the exclusive lock. Entries are stored as
// pointers, and Set always replaces the pointer instead of mutating the
// old Entry, so a value read under RLock is never changed underneath.
//
// PT — Um sync.RWMutex deixa muitas chamadas de Get e Len rodarem em
// paralelo; só Set, Delete e Cleanup pegam o lock exclusivo. As entradas são
// guardadas como ponteiros, e Set sempre troca o ponteiro em vez de alterar
// a Entry antiga, então um valor lido sob RLock nunca muda por baixo.
type MemoryStore struct {
	mu      sync.RWMutex
	entries map[string]*Entry
}

// NewMemoryStore returns an empty MemoryStore.
//
// EN — The map must be created here: writing to a nil map panics.
//
// PT — O map precisa ser criado aqui: escrever num map nil causa panic.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		entries: make(map[string]*Entry),
	}
}

// Get returns the value for key without touching LastAccess.
//
// EN — Read-only, so it only needs RLock. The lock is released before the
// return instead of with defer, keeping the critical section to the map
// lookup alone.
//
// PT — Só leitura, então basta o RLock. O lock é liberado antes do retorno
// em vez de com defer, deixando a seção crítica só na consulta ao map.
func (s *MemoryStore) Get(key string) (any, bool) {
	s.mu.RLock()
	entry, exists := s.entries[key]
	s.mu.RUnlock()

	if !exists {
		return nil, false
	}
	return entry.Value, true
}

// Set stores val under key and marks it as accessed at now.
//
// EN — This is the only call that keeps a key alive for Cleanup.
//
// PT — Esta é a única chamada que mantém uma chave viva para o Cleanup.
func (s *MemoryStore) Set(key string, val any, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries[key] = &Entry{
		Value:      val,
		LastAccess: now,
	}
}

// Delete removes key. Deleting a missing key is a no-op.
//
// PT: remove key. Apagar uma chave que não existe não faz nada.
func (s *MemoryStore) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.entries, key)
}

// Cleanup removes entries idle for longer than ttl and returns the count.
//
// EN — Deleting from a map while ranging over it is allowed in Go. The
// comparison is strict (>): an entry idle for exactly ttl survives. Note
// that delete frees the values for the GC, but the map's internal buckets
// never shrink.
//
// PT — Apagar de um map enquanto se percorre ele é permitido em Go. A
// comparação é estrita (>): uma entrada parada exatamente ttl sobrevive.
// Note que delete libera os valores para o GC, mas os buckets internos do
// map nunca encolhem.
func (s *MemoryStore) Cleanup(ttl time.Duration, now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	deleted := 0
	for key, entry := range s.entries {
		if now.Sub(entry.LastAccess) > ttl {
			delete(s.entries, key)
			deleted++
		}
	}
	return deleted
}

// Len returns the number of stored keys.
//
// PT: devolve o número de chaves guardadas.
func (s *MemoryStore) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries)
}
