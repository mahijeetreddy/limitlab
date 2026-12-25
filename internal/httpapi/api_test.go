package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mahijeetreddy/limitlab/internal/limiter"
)

type failedLimiter struct{}

func (failedLimiter) Allow(context.Context, string) (limiter.Decision, error) {
	return limiter.Decision{}, errors.New("backend down")
}

func TestFailurePolicy(t *testing.T) {
	for _, tc := range []struct {
		open bool
		want int
	}{{false, 503}, {true, 200}} {
		a := &API{Limiter: failedLimiter{}, FailOpen: tc.open}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/resource", nil))
		if w.Code != tc.want {
			t.Fatalf("fail-open=%v: got %d want %d", tc.open, w.Code, tc.want)
		}
	}
}

func TestDemoControlIsLoopbackOnly(t *testing.T) {
	c := limiter.Config{Algorithm: limiter.Fixed, Capacity: 2, Window: time.Second}
	switcher, err := limiter.NewSwitcher(c, "memory", nil)
	if err != nil {
		t.Fatal(err)
	}
	a := &API{Limiter: switcher, Demo: true, DemoSet: switcher.Set, DemoCurrent: switcher.Current}
	body := `{"algorithm":"fixed","backend":"memory","capacity":3,"rate":1,"window_ms":1000}`
	remote := httptest.NewRequest("POST", "/api/demo/config", strings.NewReader(body))
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, remote)
	if w.Code != 403 {
		t.Fatalf("remote config: %d", w.Code)
	}
	local := httptest.NewRequest("POST", "/api/demo/config", strings.NewReader(body))
	local.RemoteAddr = "127.0.0.1:1234"
	w = httptest.NewRecorder()
	a.Handler().ServeHTTP(w, local)
	if w.Code != 200 {
		t.Fatalf("local config: %d %s", w.Code, w.Body.String())
	}
	got, _ := switcher.Current()
	if got.Capacity != 3 {
		t.Fatalf("capacity=%d", got.Capacity)
	}
}

func TestEventStream(t *testing.T) {
	l, _ := limiter.NewLocal(limiter.Config{Algorithm: limiter.TokenBucket, Capacity: 1, Rate: 1}, nil)
	a := &API{Limiter: l, Instance: "test"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/events", nil).WithContext(ctx)
	a.Handler().ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "event: stats") {
		t.Fatalf("stream: %d %s", w.Code, w.Body.String())
	}
}

func TestDemoProfileDurationIsBounded(t *testing.T) {
	l, _ := limiter.NewLocal(limiter.Config{Algorithm: limiter.TokenBucket, Capacity: 1, Rate: 1}, nil)
	a := &API{Limiter: l, Demo: true}
	h := a.Handler()
	for _, path := range []string{"/debug/pprof/profile?seconds=0", "/debug/pprof/profile?seconds=6", "/debug/pprof/profile?seconds=invalid"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: got %d, want 400", path, w.Code)
		}
	}
}

func TestEndpoints(t *testing.T) {
	l, _ := limiter.NewLocal(limiter.Config{Algorithm: limiter.Fixed, Capacity: 1, Window: time.Hour}, func() time.Time { return time.Unix(100, 0) })
	a := &API{Limiter: l, Ready: func() bool { return true }, Instance: "test", Demo: true}
	h := a.Handler()
	for _, path := range []string{"/health", "/ready"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	for i, want := range []int{200, 429} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		r.Header.Set("X-Demo-Client", "alice")
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("request %d: %d, want %d", i, w.Code, want)
		}
		if want == 429 && w.Header().Get("Retry-After") == "" {
			t.Fatal("missing Retry-After")
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}
