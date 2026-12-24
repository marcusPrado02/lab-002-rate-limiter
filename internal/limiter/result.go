package limiter

import "time"

// Result is the answer of a limiter for one request.
//
// EN — The fields map one to one onto the HTTP headers the middleware will
// send: Limit → RateLimit-Limit, Remaining → RateLimit-Remaining,
// ResetAfter → RateLimit-Reset and, on a 429, RetryAfter → Retry-After. The
// algorithm fills them in, so the HTTP layer never needs to know which
// algorithm is running.
//
// PT — Os campos correspondem um a um aos headers HTTP que o middleware vai
// enviar: Limit → RateLimit-Limit, Remaining → RateLimit-Remaining,
// ResetAfter → RateLimit-Reset e, num 429, RetryAfter → Retry-After. O
// algoritmo os preenche, então a camada HTTP nunca precisa saber qual
// algoritmo está rodando.
type Result struct {
	// EN: whether the request may go through.
	// PT: se a requisição pode passar.
	Allowed bool

	// EN: the maximum burst (bucket capacity).
	// PT: a rajada máxima (capacidade do balde).
	Limit int

	// EN: whole units still available after this request.
	// PT: unidades inteiras ainda disponíveis depois desta requisição.
	Remaining int

	// EN: how long until the bucket is full again if nothing else arrives.
	// PT: quanto falta para o balde encher de novo se nada mais chegar.
	ResetAfter time.Duration

	// EN: how long the client must wait before this same request would be
	// allowed; zero when Allowed is true.
	// PT: quanto o cliente precisa esperar até esta mesma requisição ser
	// permitida; zero quando Allowed é true.
	RetryAfter time.Duration
}
