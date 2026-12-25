# LimitLab delivery report

## What was built

LimitLab is a Go HTTP service, a Redis-backed shared token bucket, a React learning dashboard, and local deployment and observability tooling. Five algorithms run in the process: fixed window, sliding window log, sliding window counter, token bucket, and leaky bucket. The Redis implementation provides a globally shared token bucket across replicas. The dashboard generates real requests and shows their outcomes; its algorithm playground is explicitly an educational browser simulation.

The service has readiness and liveness checks, structured logs with request IDs, Prometheus metrics, demo-only fault and configuration controls, and a live SSE statistics endpoint. Compose runs three backends, Redis, Nginx, Prometheus, and Grafana. Kubernetes manifests run three backend pods with probes, resource bounds, rolling updates, Redis storage, and an HPA declaration. CI is configured for Go, Redis, race, frontend, browser, and image checks.

## Architecture and directory map

The dashboard and k6 send traffic through Nginx to Go replicas. Each replica applies the same HTTP policy through a limiter interface. Local algorithms guard a per-process map with a mutex. The Redis backend runs one Lua script for read, refill, decision, write, and expiry using Redis server time. Prometheus scrapes each backend; Grafana reads Prometheus.

| Path | Responsibility |
| --- | --- |
| `cmd/limitlab` | Executable and shutdown |
| `internal/config` | Environment settings and validation |
| `internal/limiter` | Algorithms, Redis Lua, circuit breaker, tests |
| `internal/httpapi` | Routes, middleware, metrics, SSE, API tests |
| `web` | React dashboard, component and browser tests |
| `deploy` | Prometheus, Grafana, Kubernetes manifests |
| `load` | k6 scenario |
| `.github/workflows` | CI |
| `docs` | Actual dashboard screenshots |

## Run and inspect

1. Copy `.env.example` to `.env` and replace both values with unique passwords. `.env` is ignored by Git. A random local `.env` was generated on this machine.
2. Run `docker compose up --build -d` in the repository root.
3. Open the dashboard at `http://127.0.0.1:8088`, Grafana at `http://127.0.0.1:3000` (user `admin`, password from `.env`), and Prometheus at `http://127.0.0.1:9090`.
4. Use the dashboard's traffic controls, or follow the exact API and failure sequence in `README.md`. `deploy/k8s/README.md` contains Kubernetes commands.

The dashboard and observability ports bind to host loopback only. Demo administration is for this isolated local deployment.

## Verification

- Go unit, API, concurrency, and configuration tests passed; vet passed. A Linux container run of `go test -race ./...` with real Redis integration passed.
- Frontend formatting, lint, component test, build, and Playwright browser test against the rebuilt Compose application passed. The latest local review also passed Go tests, vet, Linux race detection with Redis integration, Nginx syntax, and Compose readiness.
- Three-replica quota test: 30 requests for one client produced 10 accepted and 20 rejected with Redis, versus 30 accepted with independent memory state.
- Stopping one backend preserved the shared quota. Stopping Redis caused readiness 503 and fail-closed 503; fail-open allowed requests; restarting Redis restored readiness and successful requests.
- Prometheus saw all three backends; Grafana health and the provisioned dashboard were verified before the final credential rotation. Compose was recreated with random local credentials and the dashboard browser test still passed.
- A kind cluster ran Redis, web, and three backend pods; quota was shared across pods and survived a backend pod replacement. The temporary cluster was deleted.
- `BENCHMARKS.md` records measured local Go and k6 runs, including p50/p95/p99 and resource snapshots.

## Important decisions and limits

The Redis script makes one quota decision atomically, avoiding oversubscription from independent replica state. Redis server time prevents replica clock differences from changing refill behavior. Timed-out mutations and protected proxy requests are not automatically retried because their outcome is unknown. The configured fail policy chooses availability or quota enforcement during an outage. The demo proxy is isolated on loopback; it has no production identity or authorization system. Only token bucket has distributed state. HPA scaling could not be evaluated without metrics-server. The initial private GitHub Actions run passed; the current review fixes remain local. A license has not been applied.

## Study topics

Read `LEARNINGS.md` and `DECISIONS.md`, then trace one request from `internal/httpapi` through the limiter interface and Redis Lua. Focus on mutex critical sections, context cancellation, token refill math, Redis script atomicity and time, expiry, uncertain timeout outcomes, circuit breakers, HTTP 429 semantics, readiness versus liveness, histogram percentiles, and Kubernetes service routing and pod replacement.

## Interview questions

1. Why can two Go replicas each enforcing a 10-request local limit admit 20 requests for one client?
2. Which steps must be atomic in a Redis token bucket, and why use Redis server time?
3. What can happen if a timed-out quota mutation is retried?
4. How do fail-open and fail-closed change the API's behavior during Redis downtime?
5. What does the mutex protect in the local algorithms, and when would sharding help?
6. Why do readiness and liveness probes answer different questions?
7. Why is a single k6 run with different 200/429 mixes insufficient to rank backend speed?

## Resume bullets supported by verification

- Built a Go and Redis rate limiting platform with five local algorithms and an atomic Lua token bucket shared across three replicas; verified a 10-request global quota under 30 cross-replica requests.
- Implemented fault handling with bounded Redis operations, a circuit breaker, fail-open/fail-closed policies, and readiness checks; exercised backend and Redis outages and recovery in Docker Compose.
- Delivered a React traffic dashboard, Prometheus and Grafana monitoring, Docker Compose, and kind Kubernetes deployment; passed Go race/integration tests and frontend browser tests.
- Measured a three-replica Redis load run at 191.60 requests/second with 2.81 ms p50, 4.41 ms p95, and 6.51 ms p99 in one local 30-second k6 sample. This is a test result, not a capacity guarantee.

## Publication checklist

- The authenticated GitHub owner is `mahijeetreddy`; the module path is `github.com/mahijeetreddy/limitlab`.
- Choose and approve an open-source license; MIT is a simple recommendation for this portfolio project. No license file has been added.
- Review the tracked files and screenshots; keep `.env`, profiles, test artifacts, and caches untracked.
- The repository is private at `https://github.com/mahijeetreddy/limitlab`; its initial GitHub Actions run passed. Review and push later changes only with explicit approval. Decide on a license before considering public release.
- Avoid exposing demo administration to the public internet. Add authentication, trusted identity, and TLS before any public deployment.
