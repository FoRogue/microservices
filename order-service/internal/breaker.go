package internal

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// Each upstream has independent state. An old in-flight request must not
// undo a newer trip. After the cooldown only one probe may enter.
type breaker struct {
	mu         sync.Mutex
	failures   int
	until      time.Time
	probing    bool
	generation uint64
}

func (b *breaker) enter() (uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.probing || time.Now().Before(b.until) {
		return 0, false
	}
	b.probing = !b.until.IsZero()
	return b.generation, true
}

func (b *breaker) finish(generation uint64, failed bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if generation != b.generation {
		return false
	}
	b.probing = false
	if !failed {
		b.failures = 0
		b.until = time.Time{}
		return false
	}
	b.failures++
	if b.failures < 3 {
		return false
	}
	b.generation++
	b.until = time.Now().Add(3 * time.Second)
	return true
}

// Only the authenticated profile and product GETs use this policy.
func (c *Clients) get(ctx context.Context, b *breaker, url string, headers http.Header, response any) (int, error) {
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		generation, ok := b.enter()
		if !ok {
			slog.Warn("circuit open", "url", url)
			return http.StatusServiceUnavailable, errDependency
		}
		code, err := c.getOnce(ctx, url, headers, response)
		var network net.Error
		transient := code >= 500 && code <= 599 || (errors.As(err, &network) && !errors.Is(err, context.Canceled))
		opened := b.finish(generation, transient)
		if !transient {
			return code, err
		}
		slog.Warn("upstream GET failed", "url", url, "attempt", attempt, "status", code, "opened", opened, "error", err)
		if opened || attempt == 3 {
			return code, err
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(time.Duration(attempt) * 50 * time.Millisecond):
		}
	}
}
