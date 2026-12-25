# Engineering learnings

## Go modules and packages

`go.mod` names the import prefix and pins dependency versions through `go.sum`. The code separates configuration, limiter state, HTTP behavior, and the executable entry point into packages. Dependencies are passed to the API as fields, which makes handlers testable without a live Redis server.

## Concurrency and algorithms

`net/http` serves requests concurrently. Updating a map or a token balance without synchronization can exceed a budget or race. The local limiter's mutex makes each decision a critical section. Fixed window and sliding counter need constant state per client; sliding log stores request timestamps and can use O(limit) memory. Token bucket accumulates fractional tokens, allowing bounded bursts. Leaky bucket is implemented as queue admission with a modeled drain rate.

## Distributed atomicity

Separate Redis reads and writes would allow two replicas to approve the same last token. Lua executes a read, refill, decision, write, and expiration atomically on the Redis server. Redis `TIME` avoids disagreement between Go instance clocks. The key expires after a full refill period so inactive clients do not remain forever.

## Failure behavior

Context deadlines bound Redis latency. A timeout does not prove a mutation failed, so retrying it can spend two tokens. The circuit breaker avoids repeated waits during an outage and retries after a cooldown. Fail-open favors availability; fail-closed favors quota enforcement. `/health` checks process liveness; `/ready` checks the active Redis dependency.

The same uncertain-outcome rule applies at the reverse proxy: retrying a protected GET after an upstream failure can consume another token. Request cancellation should not count as a Redis outage in the circuit breaker. A sliding counter can remain full past a window boundary because the previous window still has fractional weight, so its `Retry-After` must account for that interval.

## Observability

Structured `slog` JSON messages carry request IDs, paths, status, and duration. Prometheus counters use bounded outcome labels; adding client IDs as labels would cause high cardinality. The HTTP duration histogram yields latency distributions; Redis metrics track operation count, errors, elapsed time, and circuit state. Browser-observed p50/p95/p99 values are session samples, not server-side measurements.

## Environment findings

Go 1.27.1, Node 24.16.0, npm 11.13.0, Git 2.43.0, Docker CLI 27.2.0, and kubectl were found. The default Go build cache path had access errors; a workspace-local `GOCACHE` allowed tests. Windows race detection needs a C compiler, so race and Redis integration tests ran in a Linux container. Docker Desktop was started, and Compose and kind deployments were verified. Playwright ran browser end-to-end tests and produced visually inspected screenshots. A kind HPA needs metrics-server to supply CPU utilization; without it, the deployment runs but autoscaling cannot be evaluated.
