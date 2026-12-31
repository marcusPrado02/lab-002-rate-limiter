// Command server is a demo HTTP server for the rate limiters.
//
// EN — This package is the composition root: it builds the clock, the
// limiters, the reapers and the middlewares and wires them together. It
// holds no rate-limiting rule of its own; every decision lives in
// internal/limiter and internal/middleware.
//
// PT — Este pacote é a raiz de composição: monta o relógio, os
// limitadores, os reapers e os middlewares e liga uns aos outros. Não tem
// regra de rate limiting própria; toda decisão mora em internal/limiter e
// internal/middleware.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/middleware"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/store"
)

func main() {
	port := "8080"
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	// EN: the only place that picks the real clock; tests inject a MockClock.
	// PT: o único lugar que escolhe o relógio real; os testes injetam um MockClock.
	realClock := clock.RealClock{}

	// EN: Token Bucket: burst of 5, refilling 1 token per second.
	// PT: Token Bucket: rajada de 5, recarregando 1 token por segundo.

	tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
		Capacity:   5,
		RefillRate: 1.0,
		Clock:      realClock,
	})

	// EN: Sliding Window Counter: 5 requests per 60-second window.
	// PT: Sliding Window Counter: 5 requisições por janela de 60 segundos.
	sw := limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
		Limit:  5,
		Window: 60 * time.Second,
		Clock:  realClock,
	})

	// EN: one TTL reaper per limiter, because the per-key state that grows
	// lives inside each limiter. Every new IP or API key adds an entry; the
	// reaper drops entries idle for 2 minutes, so memory stays bounded.
	// PT: um reaper de TTL por limitador, porque o estado por chave que
	// cresce mora dentro de cada limitador. Cada IP ou API key nova acrescenta
	// uma entrada; o reaper apaga as paradas há 2 minutos, então a memória
	// fica limitada.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, target := range []store.Cleaner{tb, sw} {
		reaper := store.NewReaper(store.ReaperConfig{
			Target:   target,
			Interval: 30 * time.Second,
			TTL:      2 * time.Minute,
			Clock:    realClock,
		})
		reaper.Start(ctx)
		defer reaper.Stop()
	}

	mux := http.NewServeMux()

	// EN: endpoint 1, limited by client IP. KeyByIP(0) trusts no proxy and
	// uses RemoteAddr: right when the server faces clients directly.
	// FailOpen: a broken limiter lets traffic through instead of a 503.
	// PT: endpoint 1, limitado pelo IP do cliente. KeyByIP(0) não confia em
	// proxy nenhum e usa o RemoteAddr: certo quando o servidor fala direto
	// com os clientes. FailOpen: um limitador quebrado deixa o tráfego passar
	// em vez de dar 503.
	ipMiddleware := middleware.New(middleware.Config{
		Limiter:      tb,
		KeyExtractor: middleware.KeyByIP(0),
		Clock:        realClock,
		FailOpen:     true,
	})
	mux.Handle("/api/token-bucket", ipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok","message":"Token bucket request processed successfully"}`+"\n")
	})))

	// EN: endpoint 2, limited by the X-API-Key header; each key has its own
	// quota, and requests without the header share the "anonymous" one.
	// PT: endpoint 2, limitado pelo cabeçalho X-API-Key; cada chave tem sua
	// própria cota, e as requisições sem o cabeçalho dividem a de "anonymous".
	apiKeyMiddleware := middleware.New(middleware.Config{
		Limiter:      sw,
		KeyExtractor: middleware.KeyByHeader("X-API-Key"),
		Clock:        realClock,
		FailOpen:     true,
	})
	mux.Handle("/api/sliding-window", apiKeyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok","message":"Sliding window request processed successfully"}`+"\n")
	})))

	// EN: left outside any middleware, so a load balancer's health probes
	// never consume quota or get a 429.
	// PT: fica fora de qualquer middleware, então as sondas de saúde de um
	// load balancer nunca gastam cota nem levam 429.
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok\n"))
	})

	// EN: explicit timeouts; the zero value waits forever, so a slow client
	// could hold a connection open indefinitely (Slowloris).
	// PT: timeouts explícitos; o valor zero espera para sempre, então um
	// cliente lento poderia segurar uma conexão aberta sem fim (Slowloris).
	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// EN: buffered with room for one: signal.Notify never blocks, so an
	// unbuffered channel could miss the signal.
	// PT: com buffer de um: o signal.Notify nunca bloqueia, então um canal
	// sem buffer poderia perder o sinal.
	stopSig := make(chan os.Signal, 1)
	signal.Notify(stopSig, os.Interrupt, syscall.SIGTERM)

	// EN: ListenAndServe blocks, so it runs in its own goroutine and main
	// stays free to wait for the signal. ErrServerClosed is the normal
	// return after Shutdown, not a failure.
	// PT: o ListenAndServe bloqueia, então roda em goroutine própria e o
	// main fica livre para esperar o sinal. ErrServerClosed é o retorno
	// normal depois do Shutdown, não uma falha.
	go func() {
		log.Printf("Rate Limiter demo server listening on port %s", port)
		log.Printf("Endpoints:")
		log.Printf("  GET /api/token-bucket   (Limit: 5 req burst, 1 req/s refill by IP)")
		log.Printf("  GET /api/sliding-window (Limit: 5 req/min by X-API-Key header)")
		log.Printf("  GET /healthz            (Public health probe)")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-stopSig
	log.Println("Shutting down rate limiter server gracefully...")

	// EN: Shutdown stops accepting new connections and waits up to 5s for
	// in-flight requests. After main returns, the deferred calls stop the
	// reapers. log.Fatalf would skip them, but the process is ending anyway.
	// PT: o Shutdown para de aceitar conexões novas e espera até 5s pelas
	// requisições em andamento. Quando o main retorna, os defer param os
	// reapers. O log.Fatalf os pularia, mas o processo está acabando de
	// qualquer jeito.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("server shutdown failed: %v", err)
	}
	log.Println("Server exited cleanly.")
}
