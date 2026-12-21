package limiter

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"
)

func TestRedisSharedBudget(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("REDIS_TEST_ADDR not set")
	}
	password := os.Getenv("REDIS_TEST_PASSWORD")
	a, err := NewRedisTokenBucket(addr, password, 10, 0.001, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := NewRedisTokenBucket(addr, password, 10, 0.001, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := a.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	key := t.Name() + time.Now().Format(time.RFC3339Nano)
	var wg sync.WaitGroup
	results := make(chan bool, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			backend := a
			if n%2 == 1 {
				backend = b
			}
			d, err := backend.Allow(context.Background(), key)
			if err != nil {
				t.Error(err)
			}
			results <- d.Allowed
		}(i)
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
		t.Fatalf("shared budget allowed %d, want 10", allowed)
	}
}
