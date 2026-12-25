package limiter

import (
	"context"
	"testing"
	"time"
)

func TestCanceledRequestsDoNotOpenRedisCircuit(t *testing.T) {
	r, err := NewRedisTokenBucket("127.0.0.1:1", "", 10, 2, 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 3; i++ {
		if _, err := r.Allow(ctx, "client"); err == nil {
			t.Fatal("canceled request unexpectedly succeeded")
		}
	}
	if r.CircuitOpen() {
		t.Fatal("caller cancellations opened the Redis circuit")
	}
}
