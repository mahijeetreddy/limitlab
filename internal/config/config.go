package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/mahijeetreddy/limitlab/internal/limiter"
)

type Config struct {
	Addr             string
	Instance         string
	Backend          string
	RedisAddr        string
	RedisPassword    string
	FailOpen         bool
	Demo             bool
	DemoLocalProxy   bool
	DemoReplicas     int
	Limit            limiter.Config
	OperationTimeout time.Duration
}

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
func Load() (Config, error) {
	c := Config{Addr: env("HTTP_ADDR", ":8080"), Instance: env("INSTANCE_ID", "local"), Backend: env("BACKEND", "memory"), RedisAddr: env("REDIS_ADDR", "localhost:6379"), RedisPassword: os.Getenv("REDIS_PASSWORD")}
	var err error
	c.Limit.Algorithm = limiter.Algorithm(env("ALGORITHM", "token-bucket"))
	if c.Limit.Capacity, err = strconv.Atoi(env("CAPACITY", "10")); err != nil {
		return c, fmt.Errorf("CAPACITY: %w", err)
	}
	if c.Limit.Rate, err = strconv.ParseFloat(env("REFILL_RATE", "2"), 64); err != nil {
		return c, fmt.Errorf("REFILL_RATE: %w", err)
	}
	if c.Limit.Window, err = time.ParseDuration(env("WINDOW", "10s")); err != nil {
		return c, fmt.Errorf("WINDOW: %w", err)
	}
	if c.OperationTimeout, err = time.ParseDuration(env("OP_TIMEOUT", "250ms")); err != nil {
		return c, fmt.Errorf("OP_TIMEOUT: %w", err)
	}
	if c.FailOpen, err = strconv.ParseBool(env("FAIL_OPEN", "false")); err != nil {
		return c, fmt.Errorf("FAIL_OPEN: %w", err)
	}
	if c.Demo, err = strconv.ParseBool(env("DEMO_MODE", "false")); err != nil {
		return c, fmt.Errorf("DEMO_MODE: %w", err)
	}
	if c.DemoLocalProxy, err = strconv.ParseBool(env("DEMO_LOCAL_PROXY", "false")); err != nil {
		return c, fmt.Errorf("DEMO_LOCAL_PROXY: %w", err)
	}
	if c.DemoReplicas, err = strconv.Atoi(env("DEMO_REPLICAS", "1")); err != nil || c.DemoReplicas < 1 || c.DemoReplicas > 10 {
		return c, errors.New("DEMO_REPLICAS must be 1..10")
	}
	if c.Backend != "memory" && c.Backend != "redis" {
		return c, errors.New("BACKEND must be memory or redis")
	}
	if c.Backend == "redis" && c.Limit.Algorithm != limiter.TokenBucket {
		return c, errors.New("Redis supports token-bucket only")
	}
	if c.OperationTimeout <= 0 {
		return c, errors.New("OP_TIMEOUT must be positive")
	}
	if err := c.Limit.Validate(); err != nil {
		return c, err
	}
	return c, nil
}
