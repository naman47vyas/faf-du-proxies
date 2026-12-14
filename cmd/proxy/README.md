# Challenge: Load-Balancing Reverse Proxy

## Context

Three identical fleet-manager instances (`fleet-1`, `fleet-2`, `fleet-3`) run
on their own VMs, backed by a shared Postgres on `fleet-0`. Clients currently
have to pick one replica's IP directly.

We proved that's broken. Hammering `fleet-1` alone with 2000 simulated
collectors (`cmd/loadgen`) pushed its p50 latency from ~1ms to ~330ms and
produced 1456 real errors — while `fleet-2`/`fleet-3` sat idle at
sub-millisecond response times the whole time. Two-thirds of the capacity
you provisioned went untouched, and the one node taking traffic fell over.

## The challenge

Build a reverse proxy that gives clients a single address to talk to, and
spreads their requests across `fleet-1/2/3` — so no single replica becomes
the bottleneck, and traffic stops going to a backend that's down.

It'll run on its own, fifth VM (not yet provisioned — you'll need to extend
`deploy/fleet/Vagrantfile` for it, or stand up something separate).

## Requirements

1. **Single entry point.** Clients hit the proxy's address, never a replica
   directly.
2. **Load distribution.** Forward each request to one backend from the pool.
   Start with round-robin; that's enough to prove the concept.
3. **Health-aware routing.** Poll each backend's `GET /healthz` on some
   interval. Stop routing to a backend that's failing; resume once it's
   healthy again.
4. **Transparent forwarding.** Method, headers, body, and the backend's real
   status code all need to pass through correctly — this is an HTTP-aware
   proxy, not a dumb TCP pipe.
5. **Visibility.** You need to be able to prove requests actually spread
   across all three backends — a log line or header naming which backend
   served each request is enough.

## Explicitly not required yet

Weighted or least-connections strategies, TLS termination, rate limiting,
caching, sticky sessions, retry-on-failure policy. That last one — what to
do when a backend fails mid-flight, after health-checks already said it was
fine — is worth designing carefully once the basics work; don't solve it
up front.

## Proving it works

Re-run the exact overload test from before, but pointed at the proxy
instead of `fleet-1` directly:

```sh
go run ./cmd/loadgen \
  -target http://<proxy-address>:<port> \
  -collectors 2000 -duration 30s -ramp-up 3s \
  -heartbeat-interval 200ms -jitter 0.2 -churn-rate 0.05 \
  -readers 50 -reader-rps 2000 -report-interval 5s \
  -label-prefix "load3-" -seed 7
```

Success looks like:

- Aggregate latency stays close to the idle baseline (~1-2ms), not the
  ~330ms single-node collapse.
- Request counts land roughly evenly across all three backends.
- Manually stopping one backend mid-run causes at most a brief error blip,
  not a sustained failure — the proxy should notice via health-checks and
  route around it.

## Suggested progression

Rough milestones, if you want checkpoints rather than building it all at
once:

1. Dumb round-robin forwarder, no health checks — prove request/response
   correctness first.
2. Add health-checking and exclude dead backends from rotation.
3. Re-run the overload test above and confirm the three success criteria.
4. Kill a backend mid-run (`docker stop` on one VM) and watch what happens
   — then decide how you want failure mid-flight handled.
