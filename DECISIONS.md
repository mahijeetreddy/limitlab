# Architectural decisions

## 2026-12-20 — Autonomous implementation

The revised project brief supersedes the initial mentorship-only workflow. Implement all phases autonomously, explain meaningful decisions, and record verified results. Do not push or publish without approval.

## 2026-12-20 — One HTTP contract, two state backends

The protected endpoint depends on `Limiter.Allow(ctx, client)`. A mutex-protected local implementation supports five algorithms. A Redis implementation supports token bucket through one atomic Lua script using Redis server time. This keeps middleware behavior consistent while allowing shared quotas across replicas. Distributed versions of the other algorithms would need separate atomic state designs and are not silently simulated.

## 2026-12-20 — Simple synchronization first

The local limiter uses one mutex for its map and per-client state. This has clear correctness under concurrent requests and O(1) state access except sliding log cleanup. It may contend at high concurrency; sharding should follow measurements. A background cleanup loop stops on context cancellation.

## 2026-12-20 — Bounded Redis failures without mutation retries

Redis operations have a 250 ms default deadline and a three-failure, two-second circuit breaker. The API applies fail-open or fail-closed policy. Retrying a timed-out token consumption can double-charge a client, so quota mutations are not retried automatically.

## 2026-12-20 — Local demo controls

The browser can change live local algorithm settings through an explicit demo endpoint. It is disabled by default and restricted to loopback, with a separate proxy override for the isolated Compose network. The frontend sends configuration to each demo replica. Production Kubernetes manifests leave demo controls disabled.

## 2026-12-20 — Visual simulation labels

The algorithm playground is an educational simulation. The traffic chart and HTTP status counters come from real requests. In the Compose configuration, topology nodes use each replica's readiness and request count; physical node placement and request animations remain illustrative. This distinction prevents a polished UI from implying measurements that were not made.
