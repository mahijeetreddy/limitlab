package limiter

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisTokenBucket keeps one shared bucket per client. Redis TIME, read inside
// the script, avoids disagreement between replica clocks.
type RedisTokenBucket struct {
	client         *redis.Client
	script         *redis.Script
	capacity       int
	rate           float64
	timeout        time.Duration
	mu             sync.Mutex
	failures       int
	openUntil      time.Time
	operations     atomic.Uint64
	errors         atomic.Uint64
	durationMicros atomic.Uint64
}

const tokenScript = `
local t = redis.call('TIME')
local now = tonumber(t[1]) + tonumber(t[2]) / 1000000
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local state = redis.call('HMGET', KEYS[1], 'tokens', 'at')
local tokens = tonumber(state[1]) or capacity
local at = tonumber(state[2]) or now
now = math.max(now, at)
tokens = math.min(capacity, tokens + math.max(0, now - at) * rate)
local allowed = 0
local retry = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
else
  retry = math.ceil((1 - tokens) / rate * 1000)
end
redis.call('HSET', KEYS[1], 'tokens', tokens, 'at', now)
redis.call('PEXPIRE', KEYS[1], math.ceil(capacity / rate * 1000) + 1000)
return {allowed, math.floor(tokens), retry}
`

func NewRedisTokenBucket(addr, password string, capacity int, rate float64, timeout time.Duration) (*RedisTokenBucket, error) {
	if err := (Config{Algorithm: TokenBucket, Capacity: capacity, Rate: rate}).Validate(); err != nil {
		return nil, err
	}
	if timeout <= 0 {
		return nil, errors.New("timeout must be positive")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: password, PoolSize: 20, DialTimeout: timeout, ReadTimeout: timeout, WriteTimeout: timeout, PoolTimeout: timeout})
	return &RedisTokenBucket{client: client, script: redis.NewScript(tokenScript), capacity: capacity, rate: rate, timeout: timeout}, nil
}

func (r *RedisTokenBucket) Allow(ctx context.Context, client string) (Decision, error) {
	if client == "" {
		return Decision{}, errors.New("client key required")
	}
	r.mu.Lock()
	if time.Now().Before(r.openUntil) {
		r.mu.Unlock()
		return Decision{}, errors.New("Redis circuit open")
	}
	r.mu.Unlock()
	op, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	// A digest bounds key length and prevents special characters in user input.
	digest := sha256.Sum256([]byte(client))
	// A quota change starts a new key space. Old keys expire on their own.
	key := fmt.Sprintf("limitlab:bucket:v1:%d:%g:%x", r.capacity, r.rate, digest)
	start := time.Now()
	result, err := r.script.Run(op, r.client, []string{key}, r.capacity, r.rate).Result()
	r.operations.Add(1)
	r.durationMicros.Add(uint64(time.Since(start).Microseconds()))
	if err != nil {
		r.errors.Add(1)
		// A caller cancellation is not evidence that Redis is unhealthy.
		if ctx.Err() == nil {
			r.recordFailure()
		}
		return Decision{}, err
	}
	r.mu.Lock()
	r.failures = 0
	r.openUntil = time.Time{}
	r.mu.Unlock()
	values, ok := result.([]interface{})
	if !ok || len(values) != 3 {
		return Decision{}, errors.New("unexpected Redis script result")
	}
	allowed, ok1 := values[0].(int64)
	remaining, ok2 := values[1].(int64)
	retry, ok3 := values[2].(int64)
	if !ok1 || !ok2 || !ok3 {
		return Decision{}, errors.New("invalid Redis script values")
	}
	return Decision{Allowed: allowed == 1, Remaining: int(remaining), RetryAfter: time.Duration(retry) * time.Millisecond}, nil
}

type RedisStats struct {
	Operations     uint64
	Errors         uint64
	DurationMicros uint64
	CircuitOpen    bool
}

func (r *RedisTokenBucket) Metrics() RedisStats {
	return RedisStats{Operations: r.operations.Load(), Errors: r.errors.Load(), DurationMicros: r.durationMicros.Load(), CircuitOpen: r.CircuitOpen()}
}
func (r *RedisTokenBucket) recordFailure() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failures++
	if r.failures >= 3 {
		r.openUntil = time.Now().Add(2 * time.Second)
		r.failures = 0
	}
}
func (r *RedisTokenBucket) CircuitOpen() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Now().Before(r.openUntil)
}
func (r *RedisTokenBucket) Ping(ctx context.Context) error {
	op, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	return r.client.Ping(op).Err()
}
func (r *RedisTokenBucket) Close() error { return r.client.Close() }
