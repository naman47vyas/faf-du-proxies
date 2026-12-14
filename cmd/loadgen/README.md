# loadgen

A configurable load generator for the fleet manager (`cmd/server`). Simulates
a fleet of OTel collectors checking in, plus a control plane reading fleet
state, so you can see how the server behaves under realistic traffic before
putting a proxy in front of it.

## Traffic model

Two kinds of simulated clients run concurrently:

- **Virtual collectors** (`-collectors`): each one registers once via
  `POST /collectors`, then loops for the rest of the run sending
  `POST /collectors/{id}/heartbeat` on a jittered interval
  (`-heartbeat-interval` ± `-jitter`). On each tick there's a `-churn-rate`
  chance it instead deregisters and re-registers, simulating a collector
  restarting.
- **Readers** (`-readers`): a fixed-size pool of goroutines sharing a global
  rate limit (`-reader-rps`) that poll `GET /collectors` (list) or
  `GET /collectors/{id}` (single, chosen by `-read-single-ratio`), simulating
  a dashboard or controller watching the fleet.

Registrations are spread out over `-ramp-up` instead of firing all at once.
Latency and status codes are recorded per operation (`register`, `heartbeat`,
`list`, `get`, `deregister`) and reported as a live table every
`-report-interval`, plus a final summary when the run ends.

404s from readers during ramp-up are expected — they're querying collector
IDs that haven't registered yet.

## Build

```sh
go build -o loadgen ./cmd/loadgen
```

For deploying to a VM:

```sh
GOOS=linux GOARCH=amd64 go build -o loadgen ./cmd/loadgen
scp loadgen user@vm:/path/to/loadgen
```

It's a single static binary — no runtime dependencies to install on the VM.

## Usage

```sh
go run ./cmd/loadgen -target http://localhost:8080 -collectors 50 -duration 30s
```

Stop early any time with Ctrl+C (SIGINT/SIGTERM) — it prints whatever stats
it collected before exiting.

### Flags

| Flag                  | Default                 | Meaning |
|------------------------|--------------------------|---------|
| `-config`              | *(none)*                 | Path to a JSON config file. Flags below override its fields. |
| `-target`              | `http://localhost:8080`  | Base URL of the fleet manager. |
| `-collectors`          | `50`                     | Number of virtual collectors to simulate. |
| `-duration`            | `30s`                    | Total run duration. |
| `-ramp-up`             | `5s`                     | Window over which initial registrations are spread. |
| `-heartbeat-interval`  | `5s`                     | Per-collector heartbeat interval. |
| `-jitter`              | `0.2`                    | Heartbeat interval jitter, fraction in `[0,1]`. |
| `-churn-rate`          | `0`                      | Probability per tick a collector deregisters+re-registers instead of heartbeating. |
| `-readers`             | `2`                      | Number of concurrent reader goroutines. |
| `-reader-rps`          | `5`                      | Total read requests/sec across all readers. |
| `-read-single-ratio`   | `0.5`                    | Fraction of reads that hit `GET /collectors/{id}` vs `GET /collectors`. |
| `-timeout`             | `5s`                     | Per-request timeout. |
| `-report-interval`     | `5s`                     | Live stats print interval (`0` disables). |
| `-seed`                | *(current time)*         | RNG seed, for reproducible runs. |
| `-label-prefix`        | *(empty)*                | Prefix for synthetic collector IDs. Use a distinct prefix per VM so concurrent runs against the same target don't collide on IDs. |
| `-out`                 | *(none)*                 | Path to write the final report as JSON. |

### Config file

For reuse across VMs, put the same settings in a JSON file instead of typing
flags every time. Duration fields are Go duration strings (`"30s"`, `"5m"`):

```json
{
  "target": "http://10.0.1.20:8080",
  "collectors": 200,
  "duration": "2m",
  "ramp_up": "15s",
  "heartbeat_interval": "10s",
  "jitter": 0.3,
  "churn_rate": 0.05,
  "readers": 4,
  "reader_rps": 10,
  "read_single_ratio": 0.7,
  "request_timeout": "5s",
  "report_interval": "10s",
  "seed": 1,
  "label_prefix": "vm1-"
}
```

```sh
./loadgen -config fleet-load.json
```

Any flag passed alongside `-config` overrides that field from the file —
e.g. `./loadgen -config fleet-load.json -duration 5m` runs the file's
settings but for 5 minutes instead.

## Output

Live and final reports look like:

```
== live (elapsed 6s, 234 reqs, 39.0 req/s, 26 errors) ==
OP          COUNT  ERRORS  MIN  AVG  P50  P90  P99  MAX
register    36     0       1ms  2ms  1ms  2ms  3ms  11ms
heartbeat   53     0       1ms  1ms  1ms  2ms  2ms  2ms
list        69     0       0s   1ms  1ms  1ms  3ms  6ms
get         70     26      0s   1ms  1ms  1ms  1ms  5ms
deregister  6      0       1ms  2ms  1ms  2ms  2ms  2ms
```

`ERRORS` counts non-2xx responses and transport-level failures (connection
refused, timeout, etc.) together.

With `-out report.json`, the final snapshot (including a per-status-code
breakdown per operation) is written as JSON, for diffing between runs or
across VMs:

```json
{
  "target": "http://localhost:8080",
  "collectors": 30,
  "elapsed_ms": 12001,
  "seed": 42,
  "operations": [
    { "Op": "get", "Count": 118, "Errors": 26, "P50": 658418, "...": "...",
      "Statuses": { "200": 92, "404": 26 } }
  ]
}
```

Note: latency fields in the JSON output are `time.Duration` nanosecond
counts (e.g. `658418` = 658.418µs), not milliseconds.

## Example scenarios

Smoke test, quick sanity check:

```sh
./loadgen -target http://localhost:8080 -collectors 10 -duration 10s
```

Steady-state fleet simulation with some churn:

```sh
./loadgen -target http://vm-host:8080 -collectors 500 -duration 5m \
  -ramp-up 30s -heartbeat-interval 10s -churn-rate 0.02 \
  -readers 5 -reader-rps 20
```

Multiple load-gen VMs hitting one server — give each a unique prefix and seed
so their synthetic collector IDs don't collide:

```sh
# vm1
./loadgen -config fleet-load.json -label-prefix vm1- -seed 1
# vm2
./loadgen -config fleet-load.json -label-prefix vm2- -seed 2
```
