package limiter

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestLocalAlgorithms(t *testing.T) {
	for _, alg := range []Algorithm{Fixed, SlidingLog, SlidingCounter, TokenBucket, LeakyBucket} {
		t.Run(string(alg), func(t *testing.T) {
			now := time.Unix(100, 0)
			l, err := NewLocal(Config{Algorithm: alg, Capacity: 2, Rate: 1, Window: time.Second}, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			for i := 0; i < 2; i++ {
				d, err := l.Allow(ctx, "a")
				if err != nil || !d.Allowed {
					t.Fatalf("request %d: %+v %v", i, d, err)
				}
			}
			d, err := l.Allow(ctx, "a")
			if err != nil || d.Allowed || d.RetryAfter <= 0 {
				t.Fatalf("excess: %+v %v", d, err)
			}
			d, err = l.Allow(ctx, "b")
			if err != nil || !d.Allowed {
				t.Fatalf("independent client: %+v %v", d, err)
			}
			now = now.Add(2 * time.Second)
			d, err = l.Allow(ctx, "a")
			if err != nil || !d.Allowed {
				t.Fatalf("recovery: %+v %v", d, err)
			}
			if n := l.Cleanup(time.Second); n != 1 {
				t.Fatalf("cleanup removed %d, want 1", n)
			}
		})
	}
}

func TestConcurrentBudget(t *testing.T) {
	for _, alg := range []Algorithm{Fixed, SlidingLog, SlidingCounter, TokenBucket, LeakyBucket} {
		t.Run(string(alg), func(t *testing.T) {
			l, err := NewLocal(Config{Algorithm: alg, Capacity: 10, Rate: 1, Window: time.Hour}, func() time.Time { return time.Unix(100, 0) })
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			results := make(chan bool, 100)
			for i := 0; i < 100; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					d, err := l.Allow(context.Background(), "same")
					if err != nil {
						t.Error(err)
					}
					results <- d.Allowed
				}()
			}
			wg.Wait()
			close(results)
			allowed := 0
			for v := range results {
				if v {
					allowed++
				}
			}
			if allowed != 10 {
				t.Fatalf("allowed %d, want 10", allowed)
			}
		})
	}
}

func BenchmarkTokenBucket(b *testing.B) {
	l, _ := NewLocal(Config{Algorithm: TokenBucket, Capacity: 1000, Rate: 1000}, nil)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = l.Allow(ctx, "client")
	}
}

func BenchmarkTokenBucketParallel(b *testing.B) {
	l, _ := NewLocal(Config{Algorithm: TokenBucket, Capacity: 1000, Rate: 1000}, nil)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, _ = l.Allow(ctx, "client")
		}
	})
}

func TestClockRollbackDoesNotRefillTwice(t *testing.T) {
	now := time.Unix(100, 0)
	l, _ := NewLocal(Config{Algorithm: TokenBucket, Capacity: 1, Rate: 1}, func() time.Time { return now })
	_, _ = l.Allow(context.Background(), "client")
	now = now.Add(-time.Second)
	d, _ := l.Allow(context.Background(), "client")
	if d.Allowed {
		t.Fatal("clock rollback refilled token")
	}
	now = now.Add(1500 * time.Millisecond)
	d, _ = l.Allow(context.Background(), "client")
	if d.Allowed {
		t.Fatal("rollback double-counted refill time")
	}
}

func TestSlidingCounterRetryAfterCrossesWindowBoundary(t *testing.T) {
	now := time.Unix(100, 0)
	l, err := NewLocal(Config{Algorithm: SlidingCounter, Capacity: 2, Window: time.Second}, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if d, err := l.Allow(context.Background(), "client"); err != nil || !d.Allowed {
			t.Fatalf("initial request %d: %+v, %v", i, d, err)
		}
	}
	d, err := l.Allow(context.Background(), "client")
	if err != nil || d.Allowed || d.RetryAfter != 1500*time.Millisecond {
		t.Fatalf("retry should include the next window's weighted count: %+v, %v", d, err)
	}
	now = now.Add(time.Second)
	d, _ = l.Allow(context.Background(), "client")
	if d.Allowed {
		t.Fatal("request at the next window boundary should still be limited")
	}
	now = now.Add(500 * time.Millisecond)
	d, _ = l.Allow(context.Background(), "client")
	if !d.Allowed {
		t.Fatal("request should be allowed after the advertised retry")
	}
}

func TestSwitcherRejectsRedisQuotaMismatch(t *testing.T) {
	redis := &RedisTokenBucket{capacity: 10, rate: 2}
	original := Config{Algorithm: TokenBucket, Capacity: 10, Rate: 2}
	s, err := NewSwitcher(original, "memory", redis)
	if err != nil {
		t.Fatal(err)
	}
	changed := Config{Algorithm: TokenBucket, Capacity: 20, Rate: 2}
	if err := s.Set(changed, "memory"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(changed, "redis"); err == nil {
		t.Fatal("mismatched Redis quota was accepted")
	}
	if err := s.Set(original, "redis"); err != nil {
		t.Fatalf("matching Redis quota was rejected: %v", err)
	}
}

func TestConcurrentSwitcherConfiguration(t *testing.T) {
	redis := &RedisTokenBucket{capacity: 10, rate: 2}
	original := Config{Algorithm: TokenBucket, Capacity: 10, Rate: 2}
	s, err := NewSwitcher(original, "memory", redis)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = s.Set(Config{Algorithm: Fixed, Capacity: 20, Window: time.Second}, "memory")
		}()
		go func() { defer wg.Done(); _ = s.Set(original, "redis") }()
	}
	wg.Wait()
}
func TestCleanupWorkerStops(t *testing.T) {
	l, _ := NewLocal(Config{Algorithm: TokenBucket, Capacity: 1, Rate: 1}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { l.RunCleanup(ctx, time.Millisecond, time.Second); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup worker did not stop")
	}
}
