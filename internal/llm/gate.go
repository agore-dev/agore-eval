package llm

import (
	"context"
	"math/rand/v2"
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
	window := g.Window
	if window <= 0 {
		window = time.Minute
	}
	for {
		// Wait for cooldown and pacing first, then for the RPM sliding window.
		// This loop never holds the concurrency semaphore.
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
					if rpmWait > 0 {
						// Small jitter desynchronizes goroutines woken by the same deadline.
						rpmWait += time.Duration(rand.Int64N(int64(2 * time.Millisecond)))
						if rpmWait > wait {
							wait = rpmWait
						}
					}
				}
			}
			g.mu.Unlock()
			if wait <= 0 {
				break
			}
			if err := SleepContext(ctx, wait); err != nil {
				return nil, err
			}
		}
		// Acquire the concurrency slot last so waiting on cooldown/RPM never
		// blocks other requests from using free slots.
		if g.sem != nil {
			select {
			case g.sem <- struct{}{}:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		var once sync.Once
		release := func() {
			once.Do(func() {
				if g.sem != nil {
					<-g.sem
				}
			})
		}
		// Re-check and reserve admission under the lock now that a slot is held;
		// if another goroutine consumed the window meanwhile, release and retry.
		now := time.Now()
		g.mu.Lock()
		ready := !g.nextAllowed.After(now)
		if ready && g.rpm > 0 {
			cutoff := now.Add(-window)
			keep := g.stamps[:0]
			for _, ts := range g.stamps {
				if ts.After(cutoff) {
					keep = append(keep, ts)
				}
			}
			g.stamps = keep
			if len(g.stamps) >= g.rpm {
				ready = false
			}
		}
		if !ready {
			g.mu.Unlock()
			release()
			continue
		}
		if g.MinInterval > 0 {
			g.nextAllowed = now.Add(g.MinInterval)
		}
		if g.rpm > 0 {
			g.stamps = append(g.stamps, now)
		}
		g.mu.Unlock()
		return release, nil
	}
}
