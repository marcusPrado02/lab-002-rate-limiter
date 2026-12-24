package limiter

import (
	"context"
	"time"
)

type Limiter interface {
	Allow(ctx context.Context, key string, n int) (Result, error)
	AllowAt(ctx context.Context, key string, n int, now time.Time) (Result, error)
}
