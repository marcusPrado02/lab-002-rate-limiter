package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/middleware"
)

// TestIntegration_LiveHTTPServer drives the middleware through a real HTTP
// server on loopback and checks what a client actually receives.
//
// EN — Unlike a ResponseRecorder, httptest.Server serializes the response
// onto a TCP socket, so a header set after WriteHeader is really lost here.
// The MockClock still controls time: the 4 requests happen at one instant,
// so the sliding window cannot leak a slot between them. One client ID is
// used, so the test does not prove that different IDs get separate quotas.
//
// PT — Ao contrário de um ResponseRecorder, o httptest.Server serializa a
// resposta num socket TCP, então um cabeçalho definido depois do
// WriteHeader se perde de verdade aqui. O MockClock continua controlando o
// tempo: as 4 requisições acontecem no mesmo instante, então a janela
// deslizante não libera vaga entre elas. Um só ID de cliente é usado, então
// o teste não prova que IDs diferentes têm cotas separadas.
func TestIntegration_LiveHTTPServer(t *testing.T) {
	mockClock := clock.NewMockClock(time.Now())

	sw := limiter.NewSlidingWindowCounter(limiter.SlidingWindowConfig{
		Limit:  3,
		Window: 60 * time.Second,
		Clock:  mockClock,
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("pong"))
	})

	mw := middleware.New(middleware.Config{
		Limiter:      sw,
		KeyExtractor: middleware.KeyByHeader("X-Client-ID"),
		Clock:        mockClock,
	})

	// EN: listens on 127.0.0.1 with a random port; ts.URL holds the address.
	// PT: escuta em 127.0.0.1 numa porta aleatória; ts.URL guarda o endereço.
	ts := httptest.NewServer(mw(handler))
	defer ts.Close()

	client := ts.Client()

	makeReq := func() (*http.Response, string) {
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/ping", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}
		req.Header.Set("X-Client-ID", "test-client-live")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("client.Do failed: %v", err)
		}
		// EN: reading and closing the body lets the client reuse the
		// keep-alive connection for the next request.
		// PT: ler e fechar o corpo deixa o cliente reusar a conexão
		// keep-alive na próxima requisição.
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)
		return resp, string(body)
	}

	// EN: requests 1, 2, 3 fill the limit of 3 and must be 200 OK.
	// PT: as requisições 1, 2 e 3 enchem o limite de 3 e devem ser 200 OK.
	for i := 1; i <= 3; i++ {
		resp, body := makeReq()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i, resp.StatusCode)
		}
		if body != "pong" {
			t.Fatalf("unexpected body: %q", body)
		}
	}

	// EN: the 4th goes over the limit. Retry-After is checked on the wire,
	// which the recorder-based test cannot do.
	// PT: a 4ª passa do limite. O Retry-After é checado no que trafegou, o
	// que o teste com recorder não consegue fazer.
	resp, body := makeReq()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("4th request expected 429, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
	t.Logf("Received expected 429 response: %s", body)
}
