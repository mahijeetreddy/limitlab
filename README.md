# LimitLab

**A distributed rate limiting playground built with Go and Redis.** LimitLab pairs a real protected HTTP endpoint with an interactive React dashboard. Explore local algorithms, generate traffic, and compare independent in-memory budgets with a shared Redis token bucket.

> Status: Go and frontend tests, Linux race detection, Redis integration, three-replica Compose, kind Kubernetes, failure demonstrations, and k6 load runs were verified locally. The initial private GitHub Actions run passed. See [PROGRESS.md](PROGRESS.md).

![LimitLab live three-replica dashboard](docs/dashboard-distributed.png)

![LimitLab algorithm playground and traffic signals](docs/playground-distributed.png)

## Architecture

```mermaid
flowchart LR
    Browser[Dashboard / k6] --> Proxy[Nginx load balancer]
    Proxy --> A[Go replica 1]
    Proxy --> B[Go replica 2]
    Proxy --> C[Go replica 3]
    A & B & C --> R[(Redis shared token buckets)]
    A & B & C --> P[Prometheus] --> G[Grafana]
```

Each Go replica also supports a local limiter. The HTTP API depends on a `Limiter` interface, so the endpoint and 429 behavior remain the same across backends. Redis uses a Lua script and Redis server time to make each token-bucket decision atomic across replicas. Local state uses a mutex to preserve budgets under concurrent requests.

## Quick start

### Local Go service and dashboard

Requires Go 1.27 and Node 24. The dashboard's live configuration controls require explicit local demo mode.

```powershell
$env:HTTP_ADDR='127.0.0.1:8080'
$env:DEMO_MODE='true'
go run ./cmd/limitlab
```

In a second terminal:

```powershell
cd web
npm ci
npm run dev
```

Open `http://127.0.0.1:5173`. If Go cannot write its default build cache on Windows, set `$env:GOCACHE` to a writable directory before `go run` or `go test`.

### Three-replica Docker Compose demo

Requires a running Docker engine. The dashboard is bound to the host loopback address. Create an ignored `.env` from `.env.example` and replace both values with unique passwords before starting Compose.

```sh
docker compose up --build -d
# Dashboard: http://127.0.0.1:8088
# Grafana: http://127.0.0.1:3000  (admin / LIMITLAB_GRAFANA_PASSWORD from .env)
# Prometheus: http://127.0.0.1:9090
```

Compose provisions three Go replicas, Redis with append-only persistence, Prometheus, Grafana, and an Nginx frontend. The dashboard configuration controls fan out to all three demo replicas. Do not expose the demo proxy or its administrative endpoints to a public network.

### Kubernetes

Build `limitlab-backend:dev` from the root Dockerfile and `limitlab-web:dev` from `web/Dockerfile`, then follow [deploy/k8s/README.md](deploy/k8s/README.md). The manifests include three backend replicas, Redis, a PVC, probes, resource bounds, ConfigMaps, a Secret reference, rolling updates, and an HPA. A local kind cluster successfully ran the deployment and a pod replacement test; the HPA needs metrics-server for CPU-based scaling.

## API

| Endpoint | Purpose |
| --- | --- |
| `GET /health` | Process liveness |
| `GET /ready` | Redis readiness when Redis is active |
| `GET /api/resource` | Protected sample resource; returns 200, 429, or 503 |
| `GET /api/stats` | Per-instance counters |
| `GET /api/events` | Server-sent live statistics events |
| `GET /api/config` | Current algorithm, backend, and quota parameters |
| `GET /metrics` | Prometheus counters and HTTP latency histogram |
| `POST /api/demo/config` | Local demo only: switch algorithm, backend, and quota parameters |
| `POST /api/demo/fault` | Local demo only: inject dependency or backend failure, latency, and fail policy |
| `GET /debug/pprof/` | Local demo only: Go profiling endpoints |

```sh
curl -i -H 'X-Demo-Client: alice' http://127.0.0.1:8080/api/resource
```

Successful responses include `X-RateLimit-Remaining`; rejected requests include `Retry-After` in seconds and return HTTP 429. `X-Demo-Client` is honored only in demo mode. Without authentication, non-demo client identity falls back to the remote IP address; this is a deliberate limitation, especially behind shared proxies or NAT.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | Listen address |
| `INSTANCE_ID` | `local` | Instance name in responses and logs |
| `BACKEND` | `memory` | `memory` or `redis` |
| `ALGORITHM` | `token-bucket` | One of the five local algorithms; Redis supports token bucket |
| `CAPACITY` | `10` | Maximum request budget or queue size |
| `REFILL_RATE` | `2` | Tokens or queued requests per second |
| `WINDOW` | `10s` | Window for fixed and sliding algorithms |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_PASSWORD` | empty | Redis password |
| `OP_TIMEOUT` | `250ms` | Redis operation deadline |
| `FAIL_OPEN` | `false` | Accept requests when limiter errors if true |
| `DEMO_MODE` | `false` | Enable synthetic client IDs and demo controls |
| `DEMO_LOCAL_PROXY` | `false` | Allow Compose's internal proxy to call demo controls |

The server validates configuration at startup, uses JSON structured logs, sets HTTP timeouts, and shuts down on interruption. Demo mode requires a loopback bind unless `DEMO_LOCAL_PROXY=true`; use that override only in an isolated local container network with loopback-only host port mapping.

## Algorithms

| Algorithm | Local | Redis | Per-request work | State per client | Trade-off |
| --- | --- | --- | --- | --- | --- |
| Fixed window | Yes | No | O(1) | O(1) | Simple, boundary bursts |
| Sliding window log | Yes | No | O(n) worst case cleanup | O(limit) | Exact rolling count, higher memory |
| Sliding window counter | Yes | No | O(1) | O(1) | Approximate rolling count |
| Token bucket | Yes | Yes | O(1) | O(1) | Allows bounded bursts and steady refill |
| Leaky bucket | Yes | No | O(1) | O(1) | Bounded queue admission with steady modeled drain |

The leaky bucket here models admission to a queue; it does not delay or schedule HTTP processing. The algorithm playground is an **educational browser simulation**. The traffic chart is based on actual HTTP responses. In Compose, replica health and traffic counts come from per-instance endpoints; the physical placement in the topology is illustrative.

The dashboard uses React, TypeScript, Vite, Tailwind CSS, a shadcn-style Radix button, Recharts, Lucide icons, and Motion. Its failure laboratory injects synthetic faults only in local demo mode. Actual Redis and container failures require stopping those services.

## Reproducible demo sequence

1. Start Compose and open the dashboard. Generate traffic with one client and a 10-request quota; inspect 200 and 429 responses and the Grafana traffic panels.
2. Select in-memory mode in the dashboard and repeat. Each replica has its own budget. Select distributed mode and repeat to see the shared Redis budget. A mode change resets local state; Redis keys expire after the bucket can fully refill.
3. Run `k6 run load/k6-smoke.js` if k6 is installed, or use the dashboard traffic controls. To run the pinned container image on Compose's network: `docker run --rm --network limitlab_default -v "${PWD}/load:/scripts:ro" -e BASE_URL=http://web:8080 grafana/k6:1.8.3 run /scripts/k6-smoke.js`.
4. Stop a replica: `docker compose stop backend1`. Continue requests and check quota enforcement. Restore it with `docker compose start backend1`.
5. Stop Redis: `docker compose stop redis`. With default fail-closed policy, requests return 503 after a bounded timeout; readiness fails. Restart Redis with `docker compose start redis` and observe recovery. To compare fail-open, set `FAIL_OPEN=true` for replicas and recreate them, then repeat.

The multi-replica, quota, backend failure, Redis outage, and recovery scenarios were executed locally. Exact outcomes are in [PROGRESS.md](PROGRESS.md).

## Tests and measurement

```sh
go test ./...
go test -race ./...        # requires a C compiler on Windows; runs in Linux CI
go vet ./...
go test -run '^$' -bench BenchmarkTokenBucket -benchmem ./internal/limiter
(cd web && npm ci && npm run format:check && npm run lint && npm test && npm run build && npm run test:e2e)
docker compose config --quiet
```

Set `REDIS_TEST_ADDR` (and optionally `REDIS_TEST_PASSWORD`) to run the cross-instance Redis integration test. Executed microbenchmark and k6 measurements are in [BENCHMARKS.md](BENCHMARKS.md). CI covers race detection, Redis integration, Go vet/format, frontend formatting/lint/component/end-to-end tests/build, and image builds. The initial private GitHub Actions run passed; the current review fixes remain local. The screenshots above came from a passing Playwright test against the three-replica Compose deployment.

## Security and limitations

- Demo controls must remain on a local-only deployment. There is no production authentication or multi-tenant identity layer.
- A Redis outage uses a bounded operation timeout, a small circuit breaker, and the configured fail-open or fail-closed policy. Neither the Redis client nor the demo proxy retries a protected request after an uncertain quota mutation. A stopped backend can therefore cause a transient 502 before Nginx routes later requests to healthy replicas.
- Only token bucket has a distributed implementation. Additional distributed algorithms, OpenTelemetry tracing, and production identity and authorization remain future work.
- The module path matches GitHub owner `mahijeetreddy`. No license has been selected or applied.

See [DELIVERY.md](DELIVERY.md) for the final report and publication checklist, plus [PLAN.md](PLAN.md), [PROGRESS.md](PROGRESS.md), [LEARNINGS.md](LEARNINGS.md), and [DECISIONS.md](DECISIONS.md) for the roadmap, verification status, concepts, and trade-offs.
