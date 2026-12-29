package llm

import (
	"context"
	"sync"
	"time"
)

// Gate enforces per-model concurrency and RPM limits. A nil Gate is a no-op.
type Gate struct {
	sem    chan struct{}
	rpm    int
	Window time.Duration

	mu     sync.Mutex
	stamps []time.Time
}

func NewGate(concurrency, rpm int) *Gate {
	g := &Gate{rpm: rpm, Window: time.Minute}
	if concurrency > 0 {
		g.sem = make(chan struct{}, concurrency)
	}
	return g
}

func (g *Gate) Acquire(ctx context.Context) (func(), error) {
	if g == nil {
		return func() {}, nil
	}
	releaseSem := func() {}
	if g.sem != nil {
		select {
		case g.sem <- struct{}{}:
			var once sync.Once
			releaseSem = func() { once.Do(func() { <-g.sem }) }
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if g.rpm <= 0 {
		return releaseSem, nil
	}
	window := g.Window
	if window <= 0 {
		window = time.Minute
	}
	for {
		now := time.Now()
		g.mu.Lock()
		cutoff := now.Add(-window)
		keep := g.stamps[:0]
		for _, ts := range g.stamps {
			if ts.After(cutoff) {
				keep = append(keep, ts)
			}
		}
		g.stamps = keep
		if len(g.stamps) < g.rpm {
			g.stamps = append(g.stamps, now)
			g.mu.Unlock()
			return releaseSem, nil
		}
		wait := g.stamps[0].Add(window).Sub(now)
		g.mu.Unlock()
		if wait <= 0 {
			wait = time.Millisecond
		}
		if err := SleepContext(ctx, wait); err != nil {
			releaseSem()
			return nil, err
		}
	}
}
