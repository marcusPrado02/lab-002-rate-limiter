package middleware_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/middleware"
)

// TestMiddleware_HeadersAndRejection drains a 2-token bucket from one IP and
// checks every answer.
//
// EN — The MockClock never moves, so no token comes back between requests:
// 200 with Remaining 1, 200 with Remaining 0, then 429. The rate of 0.4
// token/s makes the wait 2.5 s, a fraction on purpose: only rounding up
// gives "3"; truncating gives "2" and milliseconds give "2500".
//
// PT — O MockClock nunca anda, então nenhum token volta entre as
// requisições: 200 com Remaining 1, 200 com Remaining 0, depois 429. A taxa
// de 0,4 token/s faz a espera ser 2,5 s, fracionária de propósito: só
// arredondar para cima dá "3"; truncar dá "2" e milissegundos dão "2500".
func TestMiddleware_HeadersAndRejection(t *testing.T) {
	now := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	mockClock := clock.NewMockClock(now)

	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   2,
		RefillRate: 0.4,
		Clock:      mockClock,
	})

	// EN: stands in for the real handler; reaching it means "allowed".
	// PT: faz o papel do handler real; chegar nele significa "permitido".
	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	mw := middleware.New(middleware.Config{
		Limiter:      tb,
		KeyExtractor: middleware.KeyByIP(0),
		Clock:        mockClock,
	})

	server := mw(dummyHandler)

	// EN: same RemoteAddr on all three, so they share one bucket.
	// PT: mesmo RemoteAddr nas três, então dividem um balde.
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/resource", nil)
	req1.RemoteAddr = "1.2.3.4:1234"
	server.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}
	if rec1.Header().Get("X-RateLimit-Limit") != "2" {
		t.Fatalf("expected limit 2, got %s", rec1.Header().Get("X-RateLimit-Limit"))
	}
	if rec1.Header().Get("X-RateLimit-Remaining") != "1" {
		t.Fatalf("expected remaining 1, got %s", rec1.Header().Get("X-RateLimit-Remaining"))
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/resource", nil)
	req2.RemoteAddr = "1.2.3.4:1234"
	server.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec2.Code)
	}
	if rec2.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("expected remaining 0, got %s", rec2.Header().Get("X-RateLimit-Remaining"))
	}

	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/resource", nil)
	req3.RemoteAddr = "1.2.3.4:1234"
	server.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rec3.Code)
	}
	// EN: rec3.Header() is the live map, so a header set after WriteHeader
	// still shows here; only a real server (or rec3.Result()) drops it.
	// PT: rec3.Header() é o map vivo, então um cabeçalho definido depois do
	// WriteHeader ainda aparece aqui; só um servidor real (ou rec3.Result())
	// o descarta.
	retryAfterStr := rec3.Header().Get("Retry-After")
	if retryAfterStr != "3" {
		t.Fatalf("expected Retry-After \"3\" (ceil of 2.5s), got %q", retryAfterStr)
	}
	retryAfterSec, _ := strconv.Atoi(retryAfterStr)

	// EN: the body must agree with the header.
	// PT: o corpo precisa bater com o cabeçalho.
	var errResp middleware.ErrorResponse
	if err := json.Unmarshal(rec3.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode JSON error body: %v", err)
	}
	if errResp.Error != "too_many_requests" {
		t.Fatalf("expected error 'too_many_requests', got %q", errResp.Error)
	}
	if errResp.RetryAfterSeconds != retryAfterSec {
		t.Fatalf("expected %d seconds in JSON body, got %d", retryAfterSec, errResp.RetryAfterSeconds)
	}
}

// brokenLimiter fails every call, like a limiter whose shared store is down.
//
// EN — It implements limiter.Limiter in the test package itself: the
// middleware only sees the interface, so a fake with two methods is enough
// to force the error path without a real backend.
//
// PT — Implementa limiter.Limiter no próprio pacote de teste: o middleware
// só enxerga a interface, então um falso com dois métodos basta para forçar
// o caminho de erro sem um backend real.
type brokenLimiter struct{}

func (brokenLimiter) Allow(ctx context.Context, key string, n int) (limiter.Result, error) {
	return limiter.Result{}, fmt.Errorf("storage connection failure")
}

func (brokenLimiter) AllowAt(ctx context.Context, key string, n int, now time.Time) (limiter.Result, error) {
	return limiter.Result{}, fmt.Errorf("storage connection failure")
}

// TestMiddleware_FailOpenPolicy checks that a broken limiter lets traffic
// through when FailOpen is set.
//
// EN — Status 200 alone is not enough: the body proves the real handler
// ran, not that the middleware answered 200 by itself.
//
// PT — Só o status 200 não basta: o corpo prova que o handler real rodou, e
// não que o middleware respondeu 200 sozinho.
func TestMiddleware_FailOpenPolicy(t *testing.T) {
	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("business-success"))
	})

	mw := middleware.New(middleware.Config{
		Limiter:  brokenLimiter{},
		FailOpen: true,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/orders", nil)
	mw(dummyHandler).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on fail-open, got %d", rec.Code)
	}
	if rec.Body.String() != "business-success" {
		t.Fatalf("expected business-success body, got %q", rec.Body.String())
	}
}

// TestMiddleware_FailClosedPolicy checks that a broken limiter blocks
// traffic with 503 when FailOpen is false.
//
// EN — 503, not 429: the failure is the server's, so clients must not read
// it as "you sent too much".
//
// PT — 503, não 429: a falha é do servidor, então o cliente não pode
// entendê-la como "você mandou demais".
func TestMiddleware_FailClosedPolicy(t *testing.T) {
	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mw := middleware.New(middleware.Config{
		Limiter:  brokenLimiter{},
		FailOpen: false,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/orders", nil)
	mw(dummyHandler).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable on fail-closed, got %d", rec.Code)
	}
}
