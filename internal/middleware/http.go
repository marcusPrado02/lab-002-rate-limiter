package middleware

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
	"github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
)

// ErrorResponse is the JSON body of a 429 response.
//
// EN — RetryAfterSeconds repeats the Retry-After header in the body, so a
// client that only parses JSON still knows how long to wait. The two must
// always carry the same number.
//
// PT — RetryAfterSeconds repete no corpo o cabeçalho Retry-After, para que
// um cliente que só lê JSON também saiba quanto esperar. Os dois precisam
// sempre trazer o mesmo número.
type ErrorResponse struct {
	Error             string `json:"error"`
	Message           string `json:"message"`
	RetryAfterSeconds int    `json:"retry_after_seconds"`
}

// Config configures the rate limit middleware.
//
// EN — Limiter is required. KeyExtractor defaults to KeyByIP(0), the only
// choice that is safe without knowing the proxy setup. Clock defaults to the
// real one. FailOpen decides what happens when the limiter itself errors.
//
// PT — Limiter é obrigatório. KeyExtractor tem padrão KeyByIP(0), a única
// escolha segura sem conhecer os proxies. Clock tem padrão o relógio real.
// FailOpen decide o que acontece quando o próprio limitador dá erro.
type Config struct {
	Limiter      limiter.Limiter
	KeyExtractor KeyExtractor
	Clock        clock.Clock
	FailOpen     bool
}

// New returns a decorator that rate limits any http.Handler.
//
// EN — The signature func(http.Handler) http.Handler is the net/http
// convention, so the middleware chains with any router or other middleware
// without depending on them. Each request costs 1 unit; the decision is
// taken before next runs, so a rejected request never reaches the handler.
//
// PT — A assinatura func(http.Handler) http.Handler é a convenção do
// net/http, então o middleware se encadeia com qualquer roteador ou outro
// middleware sem depender deles. Cada requisição custa 1 unidade; a decisão
// é tomada antes de next rodar, então uma requisição rejeitada nunca chega
// ao handler.
func New(cfg Config) func(next http.Handler) http.Handler {
	clk := cfg.Clock
	if clk == nil {
		clk = clock.RealClock{}
	}
	keyExt := cfg.KeyExtractor
	if keyExt == nil {
		keyExt = KeyByIP(0)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyExt(r)
			// EN: read once, so AllowAt and X-RateLimit-Reset use the same instant.
			// PT: lido uma vez, para AllowAt e X-RateLimit-Reset usarem o mesmo instante.
			now := clk.Now()

			res, err := cfg.Limiter.AllowAt(r.Context(), key, 1, now)
			if err != nil {
				// EN: fail-open keeps the service up and unprotected; fail-closed
				// keeps it protected and down. 503, not 429: the client did
				// nothing wrong.
				// PT: fail-open mantém o serviço no ar e sem proteção; fail-closed
				// mantém protegido e fora do ar. 503, não 429: o cliente não fez
				// nada de errado.
				if cfg.FailOpen {
					next.ServeHTTP(w, r)
					return
				}
				http.Error(w, "Rate limiter error", http.StatusServiceUnavailable)
				return
			}

			// EN: X-RateLimit-* is a de facto convention, not an RFC; it is sent
			// on every answer so clients can slow down before hitting 429.
			// Reset is an absolute Unix time, unlike Retry-After.
			// PT: X-RateLimit-* é convenção de fato, não RFC; vai em toda
			// resposta para o cliente desacelerar antes do 429. Reset é um
			// horário Unix absoluto, ao contrário do Retry-After.
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(res.Limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))

			resetUnix := now.Add(res.ResetAfter).Unix()
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetUnix, 10))

			if !res.Allowed {
				// EN: Retry-After is whole delay-seconds (RFC 9110). Round up:
				// 2.5 s truncated to 2 brings the client back too early for
				// another 429. Never 0, which would invite an instant retry.
				// PT: Retry-After é delay-seconds inteiro (RFC 9110). Arredonda
				// para cima: 2,5 s truncado para 2 traz o cliente cedo demais
				// para outro 429. Nunca 0, que convidaria a retentar na hora.
				retrySec := int(math.Ceil(res.RetryAfter.Seconds()))
				if retrySec <= 0 {
					retrySec = 1
				}
				// EN: headers must be set before WriteHeader; after it they are
				// silently dropped on a real connection.
				// PT: os cabeçalhos precisam ser definidos antes do WriteHeader;
				// depois dele são descartados em silêncio numa conexão real.
				w.Header().Set("Retry-After", strconv.Itoa(retrySec))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)

				json.NewEncoder(w).Encode(ErrorResponse{
					Error:             "too_many_requests",
					Message:           fmt.Sprintf("Rate limit exceeded. Please retry after %d seconds.", retrySec),
					RetryAfterSeconds: retrySec,
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
