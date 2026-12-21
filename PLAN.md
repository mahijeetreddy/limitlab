# Distributed Rate Limiter in Go — roadmap

## Goal and approach

Build and demonstrate LimitLab, a production-inspired distributed rate limiting platform using Go, Redis, Docker, Kubernetes, Prometheus, Grafana, k6, and a React/TypeScript dashboard. Implement all phases autonomously, verify, and record progress. Do not mark a task complete without evidence.

```mermaid
flowchart LR
  C[Clients and dashboard] --> H[Go HTTP replicas]
  H --> L[Rate limiter interface]
  L --> M[Concurrent local algorithms]
  L --> R[Redis atomic Lua]
  H --> P[Prometheus] --> G[Grafana]
```

The current ten milestones remain the implementation sequence. Additions from the revised brief: implement all five local algorithms, a polished interactive React/TypeScript/Vite/Tailwind dashboard with traffic simulation and live topology, a local-only failure demo, front-end tests, a measured `BENCHMARKS.md`, and a final delivery report. Clearly label educational simulations versus real backend data. Only token bucket is initially promised in distributed mode; document support per algorithm. Never push or provision paid resources without approval.

## Milestone 1 — Project setup and Go fundamentals

1. Initialize a Go module.
2. Establish a clean project structure.
3. Configure Git and `.gitignore`.
4. Create a basic `net/http` server.
5. Implement `/health` and `/api/resource`.
6. Add structured logging.
7. Implement graceful shutdown.
8. Add environment-based configuration.
9. Write initial HTTP handler tests.

Learn Go modules and packages, interfaces and structs, handlers, context cancellation, error handling, and dependency injection. **Accept when:** the server starts and shuts down correctly, endpoints respond as expected, and automated tests pass.

## Milestone 2 — In-memory rate limiter

1. Compare fixed window, sliding window, token bucket, and leaky bucket algorithms.
2. Design a reusable `RateLimiter` interface.
3. Implement a token bucket with configurable capacity and refill rate.
4. Track independent limits per client.
5. Add HTTP middleware, HTTP 429 responses, and `Retry-After`.
6. Clean up inactive client entries.

Learn maps, pointers, time calculations, middleware, complexity, and memory management. **Accept when:** allowed and excess requests behave correctly, tokens replenish, clients remain independent, and deterministic tests with a controllable clock pass.

## Milestone 3 — Concurrency and thread safety

1. Expose races with concurrent requests and goroutines.
2. Add appropriate mutex synchronization; compare `Mutex` and `RWMutex`.
3. Examine contention and sharded locking where measurements justify it.
4. Make background cleanup safe and ensure workers terminate.
5. Add concurrent correctness tests and run `go test -race ./...`.

Learn goroutines, channels, locks, wait groups, atomics, race conditions, and context lifecycle. **Accept when:** the race detector passes, concurrent requests cannot exceed the budget, and background workers stop cleanly.

## Milestone 4 — Distributed architecture with Redis

1. Run multiple service instances and demonstrate the limits of independent memory state.
2. Add Redis through Docker Compose and `go-redis`.
3. Implement an atomic Lua token bucket using Redis server time and expiring keys.
4. Configure connection pooling and timeouts; select memory or Redis by configuration.
5. Add Redis integration tests, including cross-instance concurrency.

Learn distributed state, atomicity, consistency, latency, scripts, and horizontal scaling. **Accept when:** instances share one client budget, concurrent cross-instance requests remain correct, expired state is removed, and integration tests pass.

## Milestone 5 — Reliability and failure handling

1. Simulate Redis downtime.
2. Add configurable fail-open and fail-closed policies.
3. Bound request deadlines, cancellation, and safe retries.
4. Explore a circuit breaker; add readiness and liveness endpoints.
5. Validate startup configuration and document failure and recovery behavior.
6. Automate failure scenario tests.

Learn partial failures, availability versus consistency, retry safety, and backpressure. **Accept when:** failures cannot hang requests, policies behave as documented, recovery works, and failure tests pass.

## Milestone 6 — Additional algorithms

1. Implement fixed window, sliding window log, and sliding window counter.
2. Make the algorithm configurable.
3. Test each algorithm independently, document accuracy and memory costs, and benchmark fairly against token bucket.

Learn boundary conditions, burst handling, and CPU and memory trade-offs. **Accept when:** correctness tests pass, behavior is documented, and fair benchmark results exist.

## Milestone 7 — Observability

1. Expose `/metrics` with Prometheus counters for accepted and rejected requests.
2. Measure request latency, Redis latency and failures, and active clients where practical.
3. Avoid high-cardinality labels; add request correlation IDs.
4. Build Grafana dashboards and explore OpenTelemetry tracing.

**Accept when:** metrics are accessible, Grafana shows live traffic, and behavior is observable under load.

## Milestone 8 — Performance engineering

1. Write Go benchmarks and profile CPU and memory with pprof.
2. Build k6 scenarios for steady, burst, and concurrent traffic.
3. Compare memory and Redis implementations: throughput, p50/p95/p99 latency, CPU, and memory.
4. Identify bottlenecks, optimize from measured evidence, and record before-and-after results with hardware and configuration.

**Accept when:** benchmarks reproduce, claims have measurements, and correctness survives optimization.

## Milestone 9 — Docker and Kubernetes

1. Create a multi-stage Dockerfile with a non-root runtime user and complete Compose environment.
2. Set up kind or minikube; add Deployments, Services, ConfigMaps, and Secrets.
3. Configure probes, resource requests and limits, and multiple replicas.
4. Explore autoscaling; test pod termination and recovery.

**Accept when:** Compose and Kubernetes deployments work, replicas share Redis limits, and pod replacement preserves the shared budget.

## Milestone 10 — CI/CD and GitHub publication

1. Add GitHub Actions checks for formatting, lint, tests, race detection, integration tests, and Docker builds.
2. Document architecture with Mermaid, API curl examples, setup, deployment, benchmarks, Grafana screenshots, limitations, and future work.
3. Consult the user about an open-source license; scan for credentials and sensitive information.
4. Prepare the first release. Push or publish only with explicit user approval.

## Final demonstration

Run three service instances and distribute requests across them. Show why independent memory limits are insufficient, then show Redis enforcing a shared budget and returning HTTP 429 on excess requests. Show accepted and rejected traffic in Grafana, terminate one instance while limits continue, and demonstrate Redis failure and recovery.

## Future extensions

After the core project: multi-tenant limits, API key quotas, subscription tiers, dynamic configuration, hierarchical limits, gRPC middleware, consistent hashing, distributed Redis, AI token limits, AI inference gateway integration, and Azure Kubernetes Service deployment.
