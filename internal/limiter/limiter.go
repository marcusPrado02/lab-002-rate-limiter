// Package limiter holds the rate limiting algorithms behind one interface.
//
// EN — Token bucket, leaky bucket and sliding window answer the same
// question ("may this key spend n units now?") in different ways. Putting
// them behind one interface lets the HTTP middleware, the benchmarks and the
// tests swap the algorithm without changing any caller.
//
// PT — Token bucket, leaky bucket e sliding window respondem à mesma
// pergunta ("esta chave pode gastar n unidades agora?") de formas
// diferentes. Colocá-los atrás de uma interface só deixa o middleware HTTP,
// os benchmarks e os testes trocarem o algoritmo sem mudar quem chama.
package limiter

import (
	"context"
	"time"
)

// Limiter decides whether a request identified by key may go through.
//
// EN — key is whatever is being limited (user id, API key, IP). n is the
// cost of the request, usually 1; a bigger n lets an expensive call spend
// more units. The error is for invalid input or, later, a failing backend
// (Redis); a denied request is not an error, it is Result.Allowed == false.
// ctx is accepted now so a distributed backend can honour cancellation and
// deadlines without changing the signature.
//
// PT — key é o que está sendo limitado (id do usuário, chave de API, IP). n
// é o custo da requisição, normalmente 1; um n maior deixa uma chamada cara
// gastar mais unidades. O erro é para entrada inválida ou, mais tarde, um
// backend com falha (Redis); requisição negada não é erro, é
// Result.Allowed == false. ctx já entra agora para que um backend
// distribuído possa respeitar cancelamento e prazos sem mudar a assinatura.
type Limiter interface {
	// Allow uses the limiter's own clock.
	//
	// PT — Allow usa o relógio do próprio limitador.
	Allow(ctx context.Context, key string, n int) (Result, error)

	// AllowAt receives the time explicitly.
	//
	// EN — It is the real implementation; Allow only forwards to it with
	// clock.Now(). Passing the time in makes the decision a pure function of
	// (state, now), which is what tests and replays of recorded traffic need.
	//
	// PT — É a implementação de verdade; Allow só repassa para ela com
	// clock.Now(). Receber o tempo torna a decisão uma função pura de
	// (estado, agora), que é o que testes e reprodução de tráfego gravado
	// precisam.
	AllowAt(ctx context.Context, key string, n int, now time.Time) (Result, error)
}
