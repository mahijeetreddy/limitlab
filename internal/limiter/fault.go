package limiter

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Fault models a slow or unavailable dependency in explicit local demo mode.
// It wraps a real limiter, so ordinary traffic continues through the backend.
type Fault struct {
	next    Limiter
	mu      sync.RWMutex
	fail    bool
	latency time.Duration
}

func NewFault(next Limiter) *Fault { return &Fault{next: next} }
func (f *Fault) Set(fail bool, latency time.Duration) error {
	if latency < 0 || latency > 2*time.Second {
		return errors.New("latency must be 0..2000ms")
	}
	f.mu.Lock()
	f.fail = fail
	f.latency = latency
	f.mu.Unlock()
	return nil
}
func (f *Fault) State() (bool, time.Duration) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.fail, f.latency
}
func (f *Fault) Allow(ctx context.Context, client string) (Decision, error) {
	fail, delay := f.State()
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return Decision{}, ctx.Err()
		case <-timer.C:
		}
	}
	if fail {
		return Decision{}, errors.New("injected dependency failure")
	}
	return f.next.Allow(ctx, client)
}
