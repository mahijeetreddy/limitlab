# Progress

Updated 2026-12-24. The initial project was pushed to a private GitHub repository and its first Actions run passed. The code review fixes below are local and have not been pushed.

## Verified

- [x] Go HTTP service, configuration validation, structured logs, request IDs, timeouts, graceful shutdown, health/readiness, protected endpoint, and demo-only controls.
- [x] Five local algorithms, per-client state, cleanup, injectable clock, deterministic and concurrent correctness tests.
- [x] Redis token bucket with one atomic Lua decision, Redis server time, expiry, operation deadlines, circuit breaker, and fail-open/fail-closed behavior. The real Redis cross-instance integration test passed.
- [x] React dashboard with real traffic controls, per-replica status, live response chart, educational algorithm playground, fault lab, and SSE statistics. Lint, component test, production build, and Playwright browser test passed against the rebuilt three-replica Compose deployment. Screenshots are in `docs/`.
- [x] Prometheus scraped all three backends; provisioned Grafana dashboard and health endpoint responded successfully.
- [x] Docker Compose ran three backend replicas, Redis, frontend, Prometheus, and Grafana. With a 10-request quota and 30 requests across replicas, Redis accepted 10 and rejected 20; local memory accepted 30. Stopping one backend preserved shared quota enforcement. Redis outage produced readiness 503 and fail-closed 503; fail-open returned 200; recovery restored readiness.
- [x] `go test ./...` and `go vet ./...` passed. Linux container `go test -race ./...` passed with Redis integration enabled. Frontend lint, component, build, and browser tests passed. Compose configuration parsed.
- [x] k6 ran against three replicas; measured throughput and p50/p95/p99 are in `BENCHMARKS.md`.
- [x] A kind Kubernetes cluster using the supported Kubernetes 1.33 node image ran all three backend pods, Redis, and web. A shared 10-request quota yielded 10 accepted/20 rejected across three pods. Deleting a backend pod did not reset its Redis budget. The temporary cluster was removed after validation.
- [x] Private GitHub repository `mahijeetreddy/limitlab` received initial commit `22dd03b`; its first GitHub Actions run `50723704891` completed successfully.
- [x] Review fixed protected-request proxy retries, Redis quota mismatch during live mode switching, sliding-counter `Retry-After` across a window boundary, canceled-request circuit-breaker accounting, excessive demo profiling duration, dashboard request pacing and stale in-flight updates, and fault-state loading across replicas. Added focused regression tests and frontend formatting checks.
- [x] After the review fixes, `go test ./...`, `go vet ./...`, Linux `go test -race ./...` with real Redis integration, frontend formatting/lint/component/build, Nginx syntax, Compose readiness, and Playwright against the rebuilt Compose dashboard passed.

## Remaining limits

- [ ] The current review fixes are local; remote CI has only verified the earlier initial commit.
- [ ] The Kubernetes HPA could not report CPU utilization in the temporary kind cluster because metrics-server was absent. The HPA manifest applied; scaling behavior remains unverified.
- [ ] Production authentication, trusted client identity, TLS/ingress, and multi-tenant policy management are outside this local learning deployment. Demo controls must stay on loopback-only deployments.
- [ ] A license needs the user's approval before it is applied. The repository is private; no public release or paid cloud provisioning has occurred.

## Environment and resumption

Go 1.27.1, Node 24.16.0, npm 11.13.0, Docker Desktop, and kubectl were used on Windows amd64. The default Go cache was blocked; set `GOCACHE` to the workspace `.gocache` when needed. Windows race detection lacks a local C compiler, so it ran in a Linux container. The module path matches GitHub owner `mahijeetreddy`. Start with `README.md`, then `DECISIONS.md`, `LEARNINGS.md`, and `BENCHMARKS.md`.
