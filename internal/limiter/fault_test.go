package limiter

import (
	"context"
	"testing"
	"time"
)

type allowAll struct{}

func (allowAll) Allow(context.Context, string) (Decision, error) { return Decision{Allowed: true}, nil }
func TestFaultInjectionAndCancellation(t *testing.T) {
	f := NewFault(allowAll{})
	if err := f.Set(true, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Allow(context.Background(), "a"); err == nil {
		t.Fatal("expected injected error")
	}
	if err := f.Set(false, time.Second); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, err := f.Allow(ctx, "a"); err == nil {
		t.Fatal("expected cancellation")
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("cancellation was slow")
	}
	if err := f.Set(false, 0); err != nil {
		t.Fatal(err)
	}
	d, err := f.Allow(context.Background(), "a")
	if err != nil || !d.Allowed {
		t.Fatalf("recovery: %+v %v", d, err)
	}
}
