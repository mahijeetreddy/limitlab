# Benchmarks

All results below are measured local runs on 2026-12-20. They are samples, not capacity guarantees.

## Go token bucket microbenchmark

- Host: Windows amd64, 13th Gen Intel Core i7-1355U; Go 1.27.1.
- Command: `go test -run '^$' -bench BenchmarkTokenBucket -benchmem ./internal/limiter` with a workspace-local `GOCACHE`.
- One shared client key, capacity 1000, refill 1000 tokens/second, one benchmark goroutine. Most iterations reject after the initial budget is consumed.
- Result: `BenchmarkTokenBucket-12  29480335  38.63 ns/op  0 B/op  0 allocs/op`.

This measures a mostly rejected local decision path, not HTTP throughput.

A later two-second run with CPU and heap profile capture measured `BenchmarkTokenBucket-12  33419838  77.41 ns/op  0 B/op  0 allocs/op` and `BenchmarkTokenBucketParallel-12  10507420  199.1 ns/op  0 B/op  0 allocs/op`. The parallel case shares one client key and one limiter mutex across benchmark goroutines, so lock contention is expected. Profile files `cpu.prof` and `mem.prof` were produced locally and excluded from Git. This Go installation did not include `go tool pprof`, so profile hot spots were not analyzed; no optimization claim is based on them.

## Three-replica HTTP load

Compose ran three Go backends behind Nginx, Redis 8.12.2, Prometheus, Grafana, and the frontend on Docker Desktop. k6 1.8.3 ran in a container on the same Compose network. The script used 20 virtual users, five synthetic client IDs, about 100 ms between iterations per user, and considered both 200 and intentional 429 responses valid. Each mode was run once for 30 seconds; the response mix differs because local memory gives each replica its own quota.

| Backend | Requests | Throughput | p50 | p95 | p99 | Accepted | HTTP 429 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Redis shared | 5,766 | 191.60/s | 2.81 ms | 4.41 ms | 6.51 ms | 345 | 5,421 |
| Local memory | 5,727 | 190.27/s | 1.68 ms | 8.57 ms | 34.08 ms | 1,035 | 4,692 |

All k6 checks passed. k6's `http_req_failed` statistic reports intentional 429s as failures (94.01% in the Redis run), so use the explicit 200/429 check for this quota demonstration. A separate 20-second Redis run measured 3,825 requests at 190.53/s, p50 2.86 ms, p95 5.82 ms, and p99 14.71 ms.

A single `docker stats --no-stream` sample during that shorter run showed CPU and memory: web 9.99% / 13.1 MiB; backends 8.28% / 14.37 MiB, 6.81% / 16.48 MiB, and 9.44% / 18.87 MiB; Redis 4.81% / 13.75 MiB; Prometheus 0.79% / 42.65 MiB; Grafana 2.56% / 431.9 MiB; k6 24.30% / 24.74 MiB. These are instantaneous readings, not averages.

The two load runs are useful for demonstrating quota scope. Different response mixes, one run per mode, and colocated load generation prevent a defensible backend speed comparison. Repeat runs under a controlled environment before making one.
