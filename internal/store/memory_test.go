package store_test

import (
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/store"
)

// TestMemoryStore_SetGetDelete checks the basic life of one key.
//
// EN — The key is missing, then present with the stored value, then missing
// again after Delete. The ok flag is checked every time: a nil value and a
// missing key are different things.
//
// PT — A chave não existe, depois existe com o valor gravado, depois deixa
// de existir após Delete. O ok é checado toda vez: um valor nil e uma chave
// ausente são coisas diferentes.
func TestMemoryStore_SetGetDelete(t *testing.T) {
	s := store.NewMemoryStore()
	now := time.Date(2026, 10, 15, 14, 0, 0, 0, time.UTC)

	if _, ok := s.Get("ip-1"); ok {
		t.Fatal("expected key to not exist initially")
	}

	s.Set("ip-1", "state-data", now)

	val, ok := s.Get("ip-1")
	if !ok || val != "state-data" {
		t.Fatalf("expected 'state-data', got %v (ok=%v)", val, ok)
	}

	s.Delete("ip-1")
	if _, ok := s.Get("ip-1"); ok {
		t.Fatal("expected key to be deleted")
	}
}
