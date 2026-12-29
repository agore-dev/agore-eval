package llm

import (
	"context"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultMaxRetries = 4
	DefaultRetryBase  = 500 * time.Millisecond
	DefaultRetryMax   = 30 * time.Second
)

// RetryPolicy controls retry behavior for transient upstream failures.
// MaxRetries is the number of additional attempts after the first one.
// MaxAttempts, when positive, is the total attempt count including the first
// attempt and takes precedence over MaxRetries.
type RetryPolicy struct {
	MaxRetries  int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	MaxAttempts int
}

func (p RetryPolicy) Normalize() RetryPolicy { return p.normalized() }

func (p RetryPolicy) normalized() RetryPolicy {
	switch {
	case p.MaxAttempts > 0:
		p.MaxRetries = p.MaxAttempts - 1
	case p.MaxRetries < 0:
		p.MaxRetries = 0
	case p.MaxRetries == 0:
		p.MaxRetries = DefaultMaxRetries
	}
	if p.BaseDelay <= 0 {
		p.BaseDelay = DefaultRetryBase
	}
	if p.MaxDelay <= 0 {
		p.MaxDelay = DefaultRetryMax
	}
	if p.MaxDelay < p.BaseDelay {
		p.MaxDelay = p.BaseDelay
	}
	return p
}

func (p RetryPolicy) backoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	delay := p.BaseDelay
	for i := 0; i < attempt && delay < p.MaxDelay; i++ {
		delay *= 2
	}
	if delay > p.MaxDelay {
		delay = p.MaxDelay
	}
	// Full-ish jitter in [0.5, 1.0] keeps behavior bounded while desynchronizing clients.
	factor := 0.5 + rand.Float64()*0.5
	return time.Duration(float64(delay) * factor)
}

func RetryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func ParseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(value); err == nil {
		if secs < 0 {
			secs = 0
		}
		return time.Duration(secs) * time.Second, true
	}
	if t, err := http.ParseTime(value); err == nil {
		d := t.Sub(now)
		if d < 0 {
			d = 0
		}
		return d, true
	}
	return 0, false
}

func SleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func RetryDelay(p RetryPolicy, attempt int, retryAfter http.Header, now time.Time) time.Duration {
	return retryDelay(p.Normalize(), attempt, retryAfter, now)
}

func retryDelay(p RetryPolicy, attempt int, retryAfter http.Header, now time.Time) time.Duration {
	delay := p.backoff(attempt)
	if retryAfter != nil {
		if d, ok := ParseRetryAfter(retryAfter.Get("Retry-After"), now); ok {
			delay = d
		}
	}
	if delay > p.MaxDelay {
		delay = p.MaxDelay
	}
	if delay < 0 {
		delay = 0
	}
	return delay
}
