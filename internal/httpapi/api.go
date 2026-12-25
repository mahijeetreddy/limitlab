package httpapi

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mahijeetreddy/limitlab/internal/limiter"
)

type API struct {
	Limiter        limiter.Limiter
	Ready          func() bool
	Logger         *slog.Logger
	Instance       string
	FailOpen       bool
	FailOpenNow    func() bool
	Offline        func() bool
	Demo           bool
	DemoLocalProxy bool
	DemoReplicas   int
	DemoSet        func(limiter.Config, string) error
	DemoCurrent    func() (limiter.Config, string)
	DemoFaultSet   func(bool, time.Duration, bool, bool) error
	DemoFaultState func() map[string]any
	Accepted       atomic.Uint64
	Rejected       atomic.Uint64
	Errors         atomic.Uint64
	LatencyBuckets [9]atomic.Uint64
	LatencyMicros  atomic.Uint64
	Requests       atomic.Uint64
	RedisMetrics   func() limiter.RedisStats
	ActiveClients  func() int
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		jsonOut(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		if a.Ready != nil && !a.Ready() {
			jsonOut(w, http.StatusServiceUnavailable, map[string]any{"status": "unavailable"})
			return
		}
		jsonOut(w, http.StatusOK, map[string]any{"status": "ready"})
	})
	mux.HandleFunc("GET /api/resource", a.resource)
	mux.HandleFunc("GET /api/stats", func(w http.ResponseWriter, _ *http.Request) {
		jsonOut(w, http.StatusOK, map[string]any{"accepted": a.Accepted.Load(), "rejected": a.Rejected.Load(), "errors": a.Errors.Load(), "instance": a.Instance})
	})
	mux.HandleFunc("GET /metrics", a.metrics)
	mux.HandleFunc("GET /api/events", a.events)
	mux.HandleFunc("GET /api/config", a.config)
	if a.Demo && a.DemoSet != nil {
		mux.HandleFunc("POST /api/demo/config", a.configure)
	}
	if a.Demo && a.DemoFaultSet != nil {
		mux.HandleFunc("POST /api/demo/fault", a.configureFault)
		mux.HandleFunc("GET /api/demo/fault", func(w http.ResponseWriter, _ *http.Request) { jsonOut(w, http.StatusOK, a.DemoFaultState()) })
	}
	if a.Demo {
		mux.HandleFunc("GET /debug/pprof/", func(w http.ResponseWriter, r *http.Request) {
			if !a.demoAllowed(r) {
				http.Error(w, "local demo only", http.StatusForbidden)
				return
			}
			pprof.Index(w, r)
		})
		mux.HandleFunc("GET /debug/pprof/profile", func(w http.ResponseWriter, r *http.Request) {
			if !a.demoAllowed(r) {
				http.Error(w, "local demo only", http.StatusForbidden)
				return
			}
			seconds := 5
			if requested := r.URL.Query().Get("seconds"); requested != "" {
				var err error
				seconds, err = strconv.Atoi(requested)
				if err != nil || seconds < 1 || seconds > 5 {
					http.Error(w, "seconds must be 1..5", http.StatusBadRequest)
					return
				}
			}
			query := r.URL.Query()
			query.Set("seconds", strconv.Itoa(seconds))
			r.URL.RawQuery = query.Encode()
			pprof.Profile(w, r)
		})
		mux.HandleFunc("GET /debug/pprof/heap", func(w http.ResponseWriter, r *http.Request) {
			if !a.demoAllowed(r) {
				http.Error(w, "local demo only", http.StatusForbidden)
				return
			}
			pprof.Handler("heap").ServeHTTP(w, r)
		})
	}
	return a.logRequests(mux)
}

func (a *API) config(w http.ResponseWriter, _ *http.Request) {
	if a.DemoCurrent == nil {
		jsonOut(w, http.StatusServiceUnavailable, map[string]any{"error": "configuration unavailable"})
		return
	}
	c, backend := a.DemoCurrent()
	jsonOut(w, http.StatusOK, map[string]any{"algorithm": c.Algorithm, "backend": backend, "capacity": c.Capacity, "rate": c.Rate, "window_ms": c.Window.Milliseconds(), "demo": a.Demo, "replicas": a.DemoReplicas})
}

type demoConfig struct {
	Algorithm limiter.Algorithm `json:"algorithm"`
	Backend   string            `json:"backend"`
	Capacity  int               `json:"capacity"`
	Rate      float64           `json:"rate"`
	WindowMS  int64             `json:"window_ms"`
}

func (a *API) configure(w http.ResponseWriter, r *http.Request) {
	if !a.demoAllowed(r) {
		jsonOut(w, http.StatusForbidden, map[string]any{"error": "local demo only"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var v demoConfig
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&v); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]any{"error": "invalid configuration body"})
		return
	}
	if v.WindowMS < 1 || v.WindowMS > 86400000 {
		jsonOut(w, http.StatusBadRequest, map[string]any{"error": "window_ms must be 1..86400000"})
		return
	}
	c := limiter.Config{Algorithm: v.Algorithm, Capacity: v.Capacity, Rate: v.Rate, Window: time.Duration(v.WindowMS) * time.Millisecond}
	if err := a.DemoSet(c, v.Backend); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	a.config(w, r)
}
func (a *API) demoAllowed(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && (a.DemoLocalProxy || host == "127.0.0.1" || host == "::1")
}

type demoFault struct {
	Unavailable    bool  `json:"redis_unavailable"`
	LatencyMS      int64 `json:"latency_ms"`
	BackendOffline bool  `json:"backend_offline"`
	FailOpen       bool  `json:"fail_open"`
}

func (a *API) configureFault(w http.ResponseWriter, r *http.Request) {
	if !a.demoAllowed(r) {
		jsonOut(w, http.StatusForbidden, map[string]any{"error": "local demo only"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var v demoFault
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&v); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]any{"error": "invalid fault body"})
		return
	}
	if v.LatencyMS < 0 || v.LatencyMS > 2000 {
		jsonOut(w, http.StatusBadRequest, map[string]any{"error": "latency_ms must be 0..2000"})
		return
	}
	if err := a.DemoFaultSet(v.Unavailable, time.Duration(v.LatencyMS)*time.Millisecond, v.BackendOffline, v.FailOpen); err != nil {
		jsonOut(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	jsonOut(w, http.StatusOK, a.DemoFaultState())
}

func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func clientKey(r *http.Request, demo bool) string {
	// Explicit synthetic client IDs are useful for the local demo. A production
	// identity layer should use authenticated identities rather than this header.
	if id := r.Header.Get("X-Demo-Client"); demo && id != "" && len(id) <= 128 {
		return id
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
func (a *API) resource(w http.ResponseWriter, r *http.Request) {
	if a.Offline != nil && a.Offline() {
		jsonOut(w, http.StatusServiceUnavailable, map[string]any{"error": "injected backend offline", "instance": a.Instance})
		return
	}
	d, err := a.Limiter.Allow(r.Context(), clientKey(r, a.Demo))
	if err != nil {
		a.Errors.Add(1)
		if a.Logger != nil {
			a.Logger.Error("limiter error", "error", err)
		}
		failOpen := a.FailOpen
		if a.FailOpenNow != nil {
			failOpen = a.FailOpenNow()
		}
		if !failOpen {
			jsonOut(w, http.StatusServiceUnavailable, map[string]any{"error": "limiter unavailable"})
			return
		}
		w.Header().Set("X-RateLimit-Policy", "fail-open")
	} else {
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(d.Remaining))
		if !d.Allowed {
			a.Rejected.Add(1)
			seconds := int(math.Ceil(d.RetryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			jsonOut(w, http.StatusTooManyRequests, map[string]any{"error": "rate limit exceeded", "retry_after_ms": d.RetryAfter.Milliseconds(), "instance": a.Instance})
			return
		}
	}
	a.Accepted.Add(1)
	jsonOut(w, http.StatusOK, map[string]any{"message": "request accepted", "instance": a.Instance, "at": time.Now().UTC().Format(time.RFC3339Nano)})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) { r.status = status; r.ResponseWriter.WriteHeader(status) }
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (a *API) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 128 {
			id = strconv.FormatInt(time.Now().UnixNano(), 36)
		}
		w.Header().Set("X-Request-ID", id)
		start := time.Now()
		rw := &recorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rw, r)
		elapsed := time.Since(start)
		a.Requests.Add(1)
		a.LatencyMicros.Add(uint64(elapsed.Microseconds()))
		for i, bound := range []time.Duration{5 * time.Millisecond, 10 * time.Millisecond, 25 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond, 500 * time.Millisecond, time.Second} {
			if elapsed <= bound {
				a.LatencyBuckets[i].Add(1)
			}
		}
		a.LatencyBuckets[8].Add(1)
		if a.Logger != nil {
			a.Logger.Info("http request", "method", r.Method, "path", r.URL.Path, "status", rw.status, "duration_ms", time.Since(start).Milliseconds(), "request_id", id)
		}
	})
}

func (a *API) metrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = fmt.Fprintf(w, "# HELP limitlab_requests_total Protected API requests by outcome.\n# TYPE limitlab_requests_total counter\nlimitlab_requests_total{outcome=\"accepted\"} %d\nlimitlab_requests_total{outcome=\"rejected\"} %d\nlimitlab_requests_total{outcome=\"error\"} %d\n", a.Accepted.Load(), a.Rejected.Load(), a.Errors.Load())
	_, _ = fmt.Fprint(w, "# HELP limitlab_http_duration_seconds HTTP request duration.\n# TYPE limitlab_http_duration_seconds histogram\n")
	for i, bound := range []string{"0.005", "0.01", "0.025", "0.05", "0.1", "0.25", "0.5", "1", "+Inf"} {
		_, _ = fmt.Fprintf(w, "limitlab_http_duration_seconds_bucket{le=\"%s\"} %d\n", bound, a.LatencyBuckets[i].Load())
	}
	_, _ = fmt.Fprintf(w, "limitlab_http_duration_seconds_sum %g\nlimitlab_http_duration_seconds_count %d\n", float64(a.LatencyMicros.Load())/1e6, a.Requests.Load())
	if a.RedisMetrics != nil {
		m := a.RedisMetrics()
		open := 0
		if m.CircuitOpen {
			open = 1
		}
		_, _ = fmt.Fprintf(w, "# HELP limitlab_redis_operations_total Redis token decisions.\n# TYPE limitlab_redis_operations_total counter\nlimitlab_redis_operations_total %d\n# HELP limitlab_redis_errors_total Redis operation errors.\n# TYPE limitlab_redis_errors_total counter\nlimitlab_redis_errors_total %d\n# HELP limitlab_redis_operation_duration_seconds Redis operation duration.\n# TYPE limitlab_redis_operation_duration_seconds summary\nlimitlab_redis_operation_duration_seconds_sum %g\nlimitlab_redis_operation_duration_seconds_count %d\n# HELP limitlab_redis_circuit_open Circuit breaker state.\n# TYPE limitlab_redis_circuit_open gauge\nlimitlab_redis_circuit_open %d\n", m.Operations, m.Errors, float64(m.DurationMicros)/1e6, m.Operations, open)
	}
	if a.ActiveClients != nil {
		if n := a.ActiveClients(); n >= 0 {
			_, _ = fmt.Fprintf(w, "# HELP limitlab_active_clients Local client entries.\n# TYPE limitlab_active_clients gauge\nlimitlab_active_clients %d\n", n)
		}
	}
}

func (a *API) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	send := func() bool {
		body, err := json.Marshal(map[string]any{"accepted": a.Accepted.Load(), "rejected": a.Rejected.Load(), "errors": a.Errors.Load(), "instance": a.Instance})
		if err != nil {
			return false
		}
		if _, err = fmt.Fprintf(w, "event: stats\ndata: %s\n\n", body); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send() {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-deadline.C:
			return
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}

func IsLocal(addr string) bool {
	return strings.HasPrefix(addr, "127.0.0.1:") || strings.HasPrefix(addr, "localhost:")
}
