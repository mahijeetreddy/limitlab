package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/mahijeetreddy/limitlab/internal/config"
	"github.com/mahijeetreddy/limitlab/internal/httpapi"
	"github.com/mahijeetreddy/limitlab/internal/limiter"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	if cfg.Demo && !cfg.DemoLocalProxy && !httpapi.IsLocal(cfg.Addr) {
		logger.Error("demo mode requires a loopback HTTP_ADDR")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var redisBackend *limiter.RedisTokenBucket
	if cfg.Backend == "redis" || cfg.Demo {
		r, err := limiter.NewRedisTokenBucket(cfg.RedisAddr, cfg.RedisPassword, cfg.Limit.Capacity, cfg.Limit.Rate, cfg.OperationTimeout)
		if err != nil {
			logger.Error("create Redis limiter", "error", err)
			os.Exit(1)
		}
		defer r.Close()
		redisBackend = r
	}
	backend, err := limiter.NewSwitcher(cfg.Limit, cfg.Backend, redisBackend)
	if err != nil {
		logger.Error("create limiter", "error", err)
		os.Exit(1)
	}
	go backend.RunCleanup(ctx, time.Minute, 10*time.Minute)
	fault := limiter.NewFault(backend)
	var failOpen atomic.Bool
	failOpen.Store(cfg.FailOpen)
	var offline atomic.Bool
	ready := func() bool {
		unavailable, _ := fault.State()
		if unavailable || offline.Load() {
			return false
		}
		_, mode := backend.Current()
		if mode == "redis" {
			pingCtx, cancel := context.WithTimeout(ctx, cfg.OperationTimeout)
			defer cancel()
			return redisBackend.Ping(pingCtx) == nil
		}
		return true
	}
	faultSet := func(unavailable bool, latency time.Duration, backendOffline bool, open bool) error {
		if err := fault.Set(unavailable, latency); err != nil {
			return err
		}
		offline.Store(backendOffline)
		failOpen.Store(open)
		return nil
	}
	faultState := func() map[string]any {
		unavailable, latency := fault.State()
		return map[string]any{"redis_unavailable": unavailable, "latency_ms": latency.Milliseconds(), "backend_offline": offline.Load(), "fail_open": failOpen.Load(), "simulated": true}
	}
	api := &httpapi.API{Limiter: fault, Ready: ready, Logger: logger, Instance: cfg.Instance, FailOpen: cfg.FailOpen, FailOpenNow: failOpen.Load, Offline: offline.Load, Demo: cfg.Demo, DemoLocalProxy: cfg.DemoLocalProxy, DemoReplicas: cfg.DemoReplicas, DemoSet: backend.Set, DemoCurrent: backend.Current, DemoFaultSet: faultSet, DemoFaultState: faultState}
	api.ActiveClients = backend.ActiveClients
	if redisBackend != nil {
		api.RedisMetrics = redisBackend.Metrics
	}
	server := &http.Server{Addr: cfg.Addr, Handler: api.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", cfg.Addr, "instance", cfg.Instance)
		done <- server.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped")
}
