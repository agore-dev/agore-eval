package llm

import (
	"context"
	"sync"
	"time"
)

// Gate enforces per-endpoint concurrency, RPM, minimum pacing interval, and
// shared cooldown. A nil Gate is a no-op.
type Gate struct {
	sem         chan struct{}
	rpm         int
	Window      time.Duration
	MinInterval time.Duration

	mu          sync.Mutex
	stamps      []time.Time
	nextAllowed time.Time
}

// NewGate creates a Gate. The optional third argument sets the minimum
// interval between requests admitted by Acquire.
func NewGate(concurrency, rpm int, minInterval ...time.Duration) *Gate {
	g := &Gate{rpm: rpm, Window: time.Minute}
	if concurrency > 0 {
		g.sem = make(chan struct{}, concurrency)
	}
	if len(minInterval) > 0 && minInterval[0] > 0 {
		g.MinInterval = minInterval[0]
	}
	return g
}

// Cooldown pushes the shared endpoint admission time forward by at least d.
// It never holds any lock while calling into Acquire.
func (g *Gate) Cooldown(d time.Duration) {
	if g == nil || d <= 0 {
		return
	}
	until := time.Now().Add(d)
	g.mu.Lock()
	if until.After(g.nextAllowed) {
		g.nextAllowed = until
	}
	g.mu.Unlock()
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
	window := g.Window
	if window <= 0 {
		window = time.Minute
	}
	for {
		now := time.Now()
		g.mu.Lock()
		wait := time.Duration(0)
		if g.nextAllowed.After(now) {
			wait = g.nextAllowed.Sub(now)
		}
		if g.rpm > 0 {
			cutoff := now.Add(-window)
			keep := g.stamps[:0]
			for _, ts := range g.stamps {
				if ts.After(cutoff) {
					keep = append(keep, ts)
				}
			}
			g.stamps = keep
			if len(g.stamps) >= g.rpm {
				rpmWait := g.stamps[0].Add(window).Sub(now)
				if rpmWait > wait {
					wait = rpmWait
				}
			}
		}
		if wait <= 0 {
			if g.MinInterval > 0 {
				g.nextAllowed = now.Add(g.MinInterval)
			}
			if g.rpm > 0 {
				g.stamps = append(g.stamps, now)
			}
			g.mu.Unlock()
			return releaseSem, nil
		}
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
