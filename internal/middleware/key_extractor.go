package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// KeyExtractor decides which bucket a request is charged to.
//
// EN — The limiter only sees a string key; this function is the policy of
// who shares a quota. Per IP, per API key or per route are different
// products, and a wrong choice either lets one client dodge its limit or
// makes many clients share one.
//
// PT — O limitador só enxerga uma chave string; esta função é a política de
// quem divide uma cota. Por IP, por chave de API ou por rota são produtos
// diferentes, e uma escolha errada ou deixa um cliente escapar do limite ou
// faz muitos clientes dividirem um só.
type KeyExtractor func(r *http.Request) string

// KeyByIP keys requests by client IP, trusting exactly trustedProxies hops.
//
// EN — Every proxy appends the address it received the connection from to
// the right of X-Forwarded-For, so the leftmost entries are whatever the
// client wrote. With N trusted proxies the real client is the N-th entry
// from the right; anything to its left can be forged. With 0, the headers
// are ignored and only the TCP peer (RemoteAddr) counts, because anyone can
// send them. The header values are not checked to be valid IPs.
//
// PT — Cada proxy acrescenta à direita do X-Forwarded-For o endereço de quem
// se conectou a ele, então as entradas mais à esquerda são o que o cliente
// escreveu. Com N proxies confiáveis, o cliente real é a N-ésima entrada a
// partir da direita; tudo à esquerda dela pode ser forjado. Com 0, os
// cabeçalhos são ignorados e só o par TCP (RemoteAddr) conta, porque
// qualquer um pode enviá-los. Os valores dos cabeçalhos não são validados
// como IPs.
func KeyByIP(trustedProxies int) KeyExtractor {
	return func(r *http.Request) string {
		if trustedProxies > 0 {
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				parts := strings.Split(xff, ",")
				// EN: N-th from the right. A chain shorter than N clamps to
				// the leftmost entry instead of indexing out of range.
				// PT: N-ésima a partir da direita. Uma cadeia menor que N
				// fica na entrada mais à esquerda em vez de sair do índice.
				idx := len(parts) - trustedProxies
				if idx < 0 {
					idx = 0
				}
				if clientIP := strings.TrimSpace(parts[idx]); clientIP != "" {
					return clientIP
				}
			}
			// EN: single-value header some proxies (nginx) set instead.
			// PT: cabeçalho de valor único que alguns proxies (nginx) usam.
			if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
				return xri
			}
		}

		// EN: RemoteAddr is "host:port"; the port changes per connection, so
		// keeping it would give each new connection a fresh bucket.
		// PT: RemoteAddr é "host:porta"; a porta muda a cada conexão, então
		// mantê-la daria um balde novo a cada conexão.
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err == nil && host != "" {
			return host
		}
		return r.RemoteAddr
	}
}

// KeyByHeader keys requests by the value of headerName, such as an API key.
//
// EN — Requests without the header all fall into one shared "anonymous"
// bucket: unauthenticated traffic is limited as a group, and a client
// cannot get a fresh quota by omitting the header.
//
// PT — Requisições sem o cabeçalho caem todas num balde "anonymous"
// compartilhado: o tráfego não autenticado é limitado em grupo, e um cliente
// não ganha cota nova omitindo o cabeçalho.
func KeyByHeader(headerName string) KeyExtractor {
	return func(r *http.Request) string {
		val := strings.TrimSpace(r.Header.Get(headerName))
		if val == "" {
			return "anonymous"
		}
		return val
	}
}

// KeyByPath keys requests by "METHOD:path", one quota per route for everyone.
//
// EN — Protects an endpoint, not a client: all callers of POST /orders share
// one budget. The query string is left out, so ?a=1 and ?a=2 hit the same
// bucket.
//
// PT — Protege um endpoint, não um cliente: todos que chamam POST /orders
// dividem um orçamento. A query string fica de fora, então ?a=1 e ?a=2
// caem no mesmo balde.
func KeyByPath() KeyExtractor {
	return func(r *http.Request) string {
		return fmt.Sprintf("%s:%s", r.Method, r.URL.Path)
	}
}
