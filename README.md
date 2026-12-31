# lab-002-rate-limiter

Biblioteca e middleware HTTP multi-algoritmo de alto desempenho para limitação de taxa (*rate limiting*) em Go, com zero dependências externas, resposta `429 Too Many Requests` (RFC 6585 §4) e `Retry-After` (RFC 9110 §10.2.3).

## Destaques da Arquitetura

- **3 Algoritmos Canônicos:** Token Bucket com lazy refill analítico, Leaky Bucket *as a meter* (equivalente ao Token Bucket — provado por teste de propriedade) e Sliding Window Counter (aproximação que neutraliza o spike de fronteira do Fixed Window; pior caso documentado em teste).
- **Eficiência Computacional $O(1)$:** Reposição passiva calculada analiticamente no instante da requisição ($\Delta t \times \text{rate}$), sem goroutines ou timers por chave.
- **Proteção Ativa de Memória:** Mecanismo de *TTL Reaper* em segundo plano que varre os próprios limitadores, despejando apenas chaves cujo estado já é igual ao de uma chave nova (prevenindo vazamentos com IPs esparsos sem dar rajada grátis).
- **Cabeçalhos:** `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset` (convenção de facto, não padronizada) e `Retry-After` (RFC 9110).
- **100% Determinístico:** Abstração de relógio (`Clock`) que elimina o uso de `time.Sleep` em testes de unidade.
- **Seguro sob Concorrência:** 100 goroutines disputando um limite de 50, em cada um dos três algoritmos, resultam em exatamente 50 aceites e 50 recusas sob `go test -race`.

## Estrutura

```
cmd/server/          servidor de demonstração (raiz de composição)
internal/clock/      Clock real e MockClock
internal/limiter/    Token Bucket, Leaky Bucket, Sliding Window Counter
internal/store/      MemoryStore e TTL Reaper
internal/middleware/ middleware HTTP, extratores de chave, 429/Retry-After
test/                teste de concorrência e benchmarks
```

## Quick Start (Como Biblioteca)

> Os pacotes vivem em `internal/`: o `go` só permite importá-los de dentro deste módulo (ver a seção *Internal Directories* da documentação do comando `go`, `go help gopath`, e o documento de design "Go 1.4 Internal Packages"). O trecho abaixo vale para código **deste** repositório; para consumo externo, os pacotes precisariam ser promovidos para fora de `internal/` (v2).

```go
import (
    "github.com/marcusPrado02/lab-002-rate-limiter/internal/clock"
    "github.com/marcusPrado02/lab-002-rate-limiter/internal/limiter"
    "github.com/marcusPrado02/lab-002-rate-limiter/internal/middleware"
)

// 1. Instanciar algoritmo
tb := limiter.NewTokenBucket(limiter.TokenBucketConfig{
    Capacity:   100,
    RefillRate: 10.0, // 10 req/s
    Clock:      clock.RealClock{},
})

// 2. Acoplar middleware HTTP
rateLimiterMw := middleware.New(middleware.Config{
    Limiter:      tb,
    KeyExtractor: middleware.KeyByIP(0), // 0 = sem proxy confiável: usa só RemoteAddr
    FailOpen:     true,
})

http.Handle("/api/", rateLimiterMw(myHandler))
```

## Executando o Servidor de Demonstração

```bash
go run ./cmd/server
```

| Endpoint | Limite | Chave |
|---|---|---|
| `GET /api/token-bucket` | rajada de 5, recarga de 1 req/s | IP do cliente |
| `GET /api/sliding-window` | 5 req por janela de 60 s | cabeçalho `X-API-Key` |
| `GET /healthz` | sem limite | — |

A porta padrão é `8080`; use `PORT=9090 go run ./cmd/server` para trocar.

## Homologação via cURL (Aceite em Terminal Real)

Em outro terminal, execute uma rajada contra o endpoint `/api/token-bucket` (capacidade de 5 requisições):

```bash
# As 5 primeiras requisições retornam 200 OK com decremento de cota.
# -i no grep: o Go grava o cabeçalho como "X-Ratelimit-Remaining".
for i in {1..5}; do
  curl -si http://localhost:8080/api/token-bucket | grep -iE "(HTTP/|X-RateLimit-Remaining)"
done

# A 6ª requisição imediata recebe 429 Too Many Requests com Retry-After:
curl -i http://localhost:8080/api/token-bucket
```

### Saída Real

```http
HTTP/1.1 429 Too Many Requests
Content-Type: application/json
Retry-After: 1
X-Ratelimit-Limit: 5
X-Ratelimit-Remaining: 0
X-Ratelimit-Reset: 1798682053
Date: Thu, 31 Dec 2026 01:54:08 GMT
Content-Length: 117

{"error":"too_many_requests","message":"Rate limit exceeded. Please retry after 1 seconds.","retry_after_seconds":1}
```

`X-Ratelimit-Reset` é um instante Unix absoluto; `Retry-After` é um atraso em segundos, arredondado para cima.

Aguarde 1 segundo e dispare novamente:

```bash
curl -si http://localhost:8080/api/token-bucket | grep "HTTP/"
# HTTP/1.1 200 OK
```

## Testes e Benchmarks

```bash
# Rodar todos os testes com detector de race conditions
go test -race ./...

# Rodar microbenchmarks de alocação de memória
go test -run='^$' -bench=. -benchmem ./test/...
```

Medido num AMD Ryzen 7 5825U (Go 1.23+):

| Benchmark | ns/op | B/op | allocs/op |
|---|---|---|---|
| TokenBucket | 36 | 0 | 0 |
| LeakyBucket | 38 | 0 | 0 |
| SlidingWindow | 70 | 0 | 0 |
