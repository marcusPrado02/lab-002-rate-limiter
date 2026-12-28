package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/middleware"
)

// TestKeyByIP_Extraction checks which address KeyByIP trusts in each setup.
//
// EN — The attacker's value is always 6.6.6.6. The cases pin both sides of
// the rule: with no trusted proxy the header is ignored, and with N proxies
// the N-th entry from the right wins over anything written to its left.
// Taking the leftmost entry fails the one-proxy case.
//
// PT — O valor do atacante é sempre 6.6.6.6. Os casos fixam os dois lados da
// regra: sem proxy confiável o cabeçalho é ignorado, e com N proxies a
// N-ésima entrada a partir da direita vence o que estiver escrito à
// esquerda dela. Pegar a entrada mais à esquerda reprova o caso de um proxy.
func TestKeyByIP_Extraction(t *testing.T) {
	tests := []struct {
		name           string
		trustedProxies int
		remoteAddr     string
		headers        map[string]string
		expected       string
	}{
		{
			name:       "Direct RemoteAddr without proxy",
			remoteAddr: "192.168.1.100:54321",
			expected:   "192.168.1.100",
		},
		{
			name:       "No trusted proxy: spoofed X-Forwarded-For is ignored",
			remoteAddr: "192.168.1.100:54321",
			headers:    map[string]string{"X-Forwarded-For": "6.6.6.6"},
			expected:   "192.168.1.100",
		},
		{
			// EN: the client forged 6.6.6.6; the proxy appended the real peer.
			// PT: o cliente forjou 6.6.6.6; o proxy acrescentou o par real.
			name:           "One trusted proxy: rightmost entry is the client",
			trustedProxies: 1,
			remoteAddr:     "10.0.0.1:8080",
			headers:        map[string]string{"X-Forwarded-For": "6.6.6.6, 203.0.113.195"},
			expected:       "203.0.113.195",
		},
		{
			// EN: 3 entries, 3 proxies: the 3rd from the right is index 0.
			// PT: 3 entradas, 3 proxies: a 3ª a partir da direita é o índice 0.
			name:           "Chain of three trusted proxies",
			trustedProxies: 3,
			remoteAddr:     "10.0.0.1:8080",
			headers:        map[string]string{"X-Forwarded-For": "203.0.113.195, 70.41.3.18, 150.172.238.178"},
			expected:       "203.0.113.195",
		},
		{
			name:           "X-Real-IP fallback behind a trusted proxy",
			trustedProxies: 1,
			remoteAddr:     "10.0.0.1:8080",
			headers:        map[string]string{"X-Real-IP": "198.51.100.42"},
			expected:       "198.51.100.42",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}

			key := middleware.KeyByIP(tc.trustedProxies)(req)
			if key != tc.expected {
				t.Fatalf("expected key %q, got %q", tc.expected, key)
			}
		})
	}
}

// TestKeyByHeader_And_KeyByPath checks the two non-IP strategies on one
// request.
//
// EN — The same request gives a per-client key (the API key) and a
// per-route key ("METHOD:path"). The "anonymous" fallback is not covered
// here.
//
// PT — A mesma requisição dá uma chave por cliente (a chave de API) e uma
// por rota ("MÉTODO:caminho"). O fallback "anonymous" não é coberto aqui.
func TestKeyByHeader_And_KeyByPath(t *testing.T) {
	headerExtractor := middleware.KeyByHeader("X-API-Key")
	pathExtractor := middleware.KeyByPath()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", nil)
	req.Header.Set("X-API-Key", "secret-key-123")

	if key := headerExtractor(req); key != "secret-key-123" {
		t.Fatalf("expected 'secret-key-123', got %q", key)
	}
	if key := pathExtractor(req); key != "POST:/api/v1/orders" {
		t.Fatalf("expected 'POST:/api/v1/orders' got %q", key)
	}
}
