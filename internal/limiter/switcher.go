package limiter

import (
	"context"
	"errors"
	"sync"
	"time"
)

type Switcher struct {
	mu      sync.RWMutex
	active  Limiter
	redis   *RedisTokenBucket
	config  Config
	backend string
}

func NewSwitcher(c Config, backend string, redis *RedisTokenBucket) (*Switcher, error) {
	s := &Switcher{redis: redis}
	if err := s.Set(c, backend); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Switcher) Allow(ctx context.Context, client string) (Decision, error) {
	s.mu.RLock()
	active := s.active
	s.mu.RUnlock()
	return active.Allow(ctx, client)
}
func (s *Switcher) Set(c Config, backend string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if backend != "memory" && backend != "redis" {
		return errors.New("unknown backend")
	}
	if backend == "redis" && (s.redis == nil || c.Algorithm != TokenBucket) {
		return errors.New("Redis demo requires a configured token bucket")
	}
	if backend == "redis" && s.config.Capacity != 0 && (s.config.Capacity != c.Capacity || s.config.Rate != c.Rate) {
		return errors.New("Redis quota parameters require a service restart")
	}
	local, err := NewLocal(c, nil)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config = c
	s.backend = backend
	if backend == "redis" {
		s.active = s.redis
	} else {
		s.active = local
	}
	return nil
}
func (s *Switcher) Current() (Config, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config, s.backend
}
func (s *Switcher) ActiveClients() int {
	s.mu.RLock()
	local, ok := s.active.(*Local)
	s.mu.RUnlock()
	if !ok {
		return -1
	}
	return local.Active()
}
func (s *Switcher) RunCleanup(ctx context.Context, interval, idle time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			local, ok := s.active.(*Local)
			s.mu.RUnlock()
			if ok {
				local.Cleanup(idle)
			}
		}
	}
}
