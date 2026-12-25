package limiter

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"
)

type Algorithm string

const (
	Fixed          Algorithm = "fixed"
	SlidingLog     Algorithm = "sliding-log"
	SlidingCounter Algorithm = "sliding-counter"
	TokenBucket    Algorithm = "token-bucket"
	LeakyBucket    Algorithm = "leaky-bucket"
)

type Decision struct {
	Allowed    bool          `json:"allowed"`
	Remaining  int           `json:"remaining"`
	RetryAfter time.Duration `json:"-"`
}

type Limiter interface {
	Allow(context.Context, string) (Decision, error)
}
type Clock func() time.Time

type Config struct {
	Algorithm Algorithm
	Capacity  int
	Rate      float64 // tokens or queued requests per second
	Window    time.Duration
}

func (c Config) Validate() error {
	if c.Capacity < 1 || c.Capacity > 1000000 {
		return errors.New("capacity must be 1..1000000")
	}
	switch c.Algorithm {
	case Fixed, SlidingLog, SlidingCounter:
		if c.Window <= 0 || c.Window > 24*time.Hour {
			return errors.New("window must be within 24 hours")
		}
	case TokenBucket, LeakyBucket:
		if c.Rate < 0.000001 || c.Rate > 1000000 || math.IsNaN(c.Rate) || math.IsInf(c.Rate, 0) {
			return errors.New("rate must be finite and within 0.000001..1000000")
		}
	default:
		return errors.New("unknown algorithm")
	}
	return nil
}

type entry struct {
	at       time.Time
	tokens   float64
	level    float64
	window   int64
	count    int
	previous int
	log      []time.Time
}

// Local uses one mutex to protect the map and each client's state. It favors simple,
// auditable correctness; sharding can be added if benchmarks show contention.
type Local struct {
	mu      sync.Mutex
	config  Config
	now     Clock
	clients map[string]*entry
}

func NewLocal(c Config, now Clock) (*Local, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	return &Local{config: c, now: now, clients: make(map[string]*entry)}, nil
}

func (l *Local) Allow(ctx context.Context, client string) (Decision, error) {
	if err := ctx.Err(); err != nil {
		return Decision{}, err
	}
	if client == "" {
		return Decision{}, errors.New("client key required")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.clients[client]
	if e == nil {
		e = &entry{at: now, tokens: float64(l.config.Capacity), window: now.UnixNano() / l.config.WindowOrSecond().Nanoseconds()}
		l.clients[client] = e
	}
	if now.Before(e.at) {
		now = e.at
	}
	var d Decision
	switch l.config.Algorithm {
	case Fixed:
		d = l.fixed(e, now)
	case SlidingLog:
		d = l.slidingLog(e, now)
	case SlidingCounter:
		d = l.slidingCounter(e, now)
	case TokenBucket:
		d = l.tokenBucket(e, now)
	case LeakyBucket:
		d = l.leakyBucket(e, now)
	}
	e.at = now
	return d, nil
}

func (c Config) WindowOrSecond() time.Duration {
	if c.Window > 0 {
		return c.Window
	}
	return time.Second
}
func reject(wait time.Duration) Decision {
	if wait < time.Millisecond {
		wait = time.Millisecond
	}
	return Decision{RetryAfter: wait}
}

func (l *Local) fixed(e *entry, now time.Time) Decision {
	w := l.config.Window.Nanoseconds()
	idx := now.UnixNano() / w
	if idx != e.window {
		e.window, e.count = idx, 0
	}
	if e.count >= l.config.Capacity {
		return reject(time.Duration((idx+1)*w - now.UnixNano()))
	}
	e.count++
	return Decision{Allowed: true, Remaining: l.config.Capacity - e.count}
}

func (l *Local) slidingLog(e *entry, now time.Time) Decision {
	cutoff := now.Add(-l.config.Window)
	i := 0
	for i < len(e.log) && !e.log[i].After(cutoff) {
		i++
	}
	if i > 0 {
		copy(e.log, e.log[i:])
		e.log = e.log[:len(e.log)-i]
	}
	if len(e.log) >= l.config.Capacity {
		return reject(e.log[0].Add(l.config.Window).Sub(now))
	}
	e.log = append(e.log, now)
	return Decision{Allowed: true, Remaining: l.config.Capacity - len(e.log)}
}

func (l *Local) slidingCounter(e *entry, now time.Time) Decision {
	w := l.config.Window.Nanoseconds()
	idx := now.UnixNano() / w
	if idx != e.window {
		if idx == e.window+1 {
			e.previous = e.count
		} else {
			e.previous = 0
		}
		e.count, e.window = 0, idx
	}
	fraction := float64(now.UnixNano()%w) / float64(w)
	estimate := float64(e.count) + float64(e.previous)*(1-fraction)
	if estimate+1 > float64(l.config.Capacity)+1e-9 {
		wait := time.Duration(float64(w) * (1 - fraction))
		if e.count >= l.config.Capacity {
			wait += time.Duration(math.Ceil(float64(w) / float64(e.count)))
		} else if e.previous > 0 {
			needed := 1 - (float64(l.config.Capacity-e.count-1) / float64(e.previous))
			wait = time.Duration(math.Ceil(math.Max(1, (needed-fraction)*float64(w))))
		}
		return reject(wait)
	}
	e.count++
	return Decision{Allowed: true, Remaining: int(math.Max(0, math.Floor(float64(l.config.Capacity)-estimate-1)))}
}

func elapsed(now, before time.Time) float64 { return math.Max(0, now.Sub(before).Seconds()) }
func (l *Local) tokenBucket(e *entry, now time.Time) Decision {
	e.tokens = math.Min(float64(l.config.Capacity), e.tokens+elapsed(now, e.at)*l.config.Rate)
	if e.tokens < 1 {
		return reject(time.Duration(math.Ceil((1 - e.tokens) / l.config.Rate * float64(time.Second))))
	}
	e.tokens--
	return Decision{Allowed: true, Remaining: int(math.Floor(e.tokens))}
}

// Leaky bucket models queue admission. A request is accepted into the bounded
// queue; processing is represented by a constant drain rate, not delayed here.
func (l *Local) leakyBucket(e *entry, now time.Time) Decision {
	e.level = math.Max(0, e.level-elapsed(now, e.at)*l.config.Rate)
	if e.level+1 > float64(l.config.Capacity)+1e-9 {
		return reject(time.Duration(math.Ceil((e.level + 1 - float64(l.config.Capacity)) / l.config.Rate * float64(time.Second))))
	}
	e.level++
	return Decision{Allowed: true, Remaining: int(math.Floor(float64(l.config.Capacity) - e.level))}
}

func (l *Local) Active() int { l.mu.Lock(); defer l.mu.Unlock(); return len(l.clients) }
func (l *Local) Cleanup(idle time.Duration) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	removed := 0
	for key, e := range l.clients {
		if now.Sub(e.at) > idle {
			delete(l.clients, key)
			removed++
		}
	}
	return removed
}
func (l *Local) RunCleanup(ctx context.Context, interval, idle time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.Cleanup(idle)
		}
	}
}
