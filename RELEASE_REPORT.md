# v0.1.0 preparation audit (historical snapshot)

This report preserves the audit recorded before publication. The owner subsequently
approved the publication sequence on 2026-12-07. For current release status, see
[the v0.1.0 release](https://github.com/surajkumarsikhar/rate-limiter/releases/tag/v0.1.0)
and [hosted CI](https://github.com/surajkumarsikhar/rate-limiter/actions).

Original audit status (2026-12-07): implemented and verified locally on
`release/v0.1.0`; no push or tag had been performed at that point.

## 1. Executive summary

Completed the existing library rather than replacing it. All five algorithms now
share a consistent API and worker lifecycle; net/http middleware, deterministic
and concurrent tests, documentation, benchmarks and CI are present. Local tests,
race detection, vet, formatting, module consistency, examples and an isolated
consumer installation passed. Hosted Linux CI and public version installation
remain publication-time checks, not claimed successes.

The original checkout was clean on `main`, tracking `origin/main`, at `bd61ac2`.
The actual module remote is `https://github.com/surajkumarsikhar/rate-limiter.git`.
A read-only GitHub repository metadata request confirmed it is public, uses `main`,
and had no existing license. No repository settings were changed.

## 2. Completed checklist

- All five algorithms, validation, cleanup, shutdown, backward-clock policy.
- Common interface, factory and compatible algorithm-specific constructors.
- Shared worker lifecycle safe for repeated/concurrent initialization and shutdown.
- HTTP middleware and identity/error behavior verified with httptest.
- Edge, concurrency, automatic cleanup, allocation and lifecycle tests.
- Race detection on two Go versions; coverage, vet, formatting and tidy checks.
- Bounded benchmarks with raw outputs and preserved historical measurements.
- GoDoc, executable examples, README, contributing guide, changelog and MIT draft.
- Go 1.22 compatibility verified on the actual Go 1.22.12 toolchain.
- GitHub Actions workflow created and its YAML structure validated locally.
- Exact versioned `go get` tested against a local module proxy in a separate consumer.
- Focused local commits; publication commands prepared below.

See [RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md) for the maintained checklist.

## 3. Repository structure

```text
rate-limiter/
  go.mod                         actual GitHub module path; Go 1.22.0
  limiter.go                     Limiter, Config, Algorithm, factory, validation
  fixed-window.go                FixedWindow, legacy New/RateLimiter aliases
  token-bucket.go                 fractional lazy replenishment
  sliding_window_log.go           exact timestamp log; lazy ring growth
  sliding_window_counter.go       two weighted counters
  leaky_bucket.go                 fractional lazy draining
  clock.go                       shared wall-clock high-water policy
  worker.go                      one-worker lifecycle and periodic runner
  ring_buffer.go                 existing generic FIFO, compatibility preserved
  middleware.go                  net/http adaptation and peer-IP extraction
  doc.go                         package GoDoc
  *_test.go                      existing tests plus edge/lifecycle/HTTP tests
  example_test.go                 executable public API examples
  benchmark_test.go              comparable bounded workloads
  *_bench_test.go                 retained historical benchmark names
  benchmarks/                    raw runs and methodology/comparison report
  .github/workflows/go.yml        Linux Go 1.22.x / 1.26.x validation
  README.md, CONTRIBUTING.md, LICENSE, CHANGELOG.md
  RELEASE_CHECKLIST.md, RELEASE_NOTES.md, RELEASE_REPORT.md
  .gitattributes, .gitignore
```

`.cache/` contains ignored toolchains, build cache, original-checkout archive, and
local consumer/example fixtures. Generated coverage files are ignored. They are
not library dependencies or release files.

## 4. Architecture overview

Each algorithm retains its own map, mutex and accounting logic. A small composed
`lifecycle` owns cancellation and completion of at most one worker. Its lock is
separate from the quota lock; `Close` waits without holding either algorithm lock.
An initialization attempt after Close cannot restart the worker. No reflection,
framework, global mutable state, sharding, or third-party dependency was added.

A shared clock helper strips monotonic readings and clamps wall time to the last
observed value while under the algorithm lock. The high-water mark is global to
each instance, so deleting a key cannot reopen a backward-clock quota exploit.
All time-dependent algorithms use this documented wall-clock policy.

Fixed/counter windows use `time.Time.Truncate`, avoiding UnixNano overflow.
Counter admission compares full-width integer products equivalent to
`previous*(1-elapsed/window) + current + 1 <= limit`, avoiding float rounding and
integer overflow. This makes the arithmetic exact, not the rolling-window estimate.

The log retains the existing ring-buffer design, adds private growth, allocates at
most eight initial slots, and grows to observed demand. The public ring and state
type names remain for source compatibility; mutable state fields remain private.

## 5. Public API overview

```go
type Limiter interface {
    Allow(key string) bool
    Close()
}

NewLimiter(Config) (Limiter, error)
NewFixedWindow(time.Duration, int) (*FixedWindow, error)
NewTokenBucket(int, float64, time.Duration) (*TokenBucket, error)
NewSlidingWindowLog(time.Duration, int) (*SlidingWindowLog, error)
NewSlidingWindowCounter(time.Duration, int) (*SlidingWindowCounter, error)
NewLeakyBucket(int, float64, time.Duration) (*LeakyBucket, error)
Middleware(Limiter, MiddlewareOptions) func(http.Handler) http.Handler
RemoteIP(*http.Request) (string, error)
```

This is an API outline; see executable examples for complete Go programs. Config
rejects fields belonging to other algorithms. Rates are requests/second. Factory
cleanup defaults are a window or one minute; direct bucket constructors require
an explicit positive interval. All constructors validate before starting workers.

`New(window, limit)` and `RateLimiter` remain aliases for Fixed Window, so the new
factory is called `NewLimiter` rather than breaking `New`. Allow and Close are
concurrency-safe; instances must not be copied or used as zero values. Close stops
cleanup and waits, while preserving quota and subsequent Allow calls.

## 6. Changes made and audit findings

The initial repository had three working algorithms, a counter constructor without
Allow, no leaky bucket, and minimal surviving tests compared with the historical
prompt. Fixed Window had only a shutdown test. Existing source tests and benchmark
names were retained; missing coverage was supplied rather than claimed to exist.

Completed both missing algorithms. Centralized lifecycle management to prevent
cancel-function overwrites, repeated workers, leaks and concurrent shutdown races.
Fixed rollback-driven quota resets and log chronology problems. Added robust
window arithmetic, float capacity bounds and consistent configuration errors.

Window alignment changed from Unix-epoch division to Go zero-time truncation;
common second/minute/hour periods align normally, while unusual periods and
pre-epoch timestamps can differ. The change and the stricter backward-clock policy
are documented. No future distributed, frontend or infrastructure features were
implemented.

## 7. Tests executed and actual results

| Check | Actual result |
| --- | --- |
| Original checkout `go test ./...` | PASS, Go 1.26.4 Windows AMD64 |
| Modified `go test ./...` | PASS, Go 1.26.4 |
| Modified `go test ./...` | PASS, downloaded official Go 1.22.12 |
| `go vet ./...` | PASS on both Go versions |
| `gofmt` on repository Go files | Applied; no formatting differences remain |
| `go mod tidy` | PASS; no dependencies or go.sum required |
| `git diff --check` | PASS |
| Executable examples in example_test.go | PASS, compiled and expected output verified |
| Both standalone README Go programs | Compiled separately with `go test ./...` |
| Workflow YAML parsing and matrix/permission checks | PASS using PyYAML BaseLoader |
| Versioned local-proxy consumer | PASS; all five algorithms and HTTP exercised |

Tests include validation (nil clocks, invalid/mixed config, NaN/infinite rates,
invalid capacities/durations), first/accepted/rejected requests, separate users,
empty core keys, exact boundaries, fractional rates, inactivity, backward clocks
including after cleanup, cleanup preserving active quotas, dates outside UnixNano
range, maximum duration/count products, lazy ring growth/wraparound, retained
reference clearing, parallel requests, concurrent Close, worker duplicate-start
and stop races, custom HTTP identities/rejections, invalid keys, IPv6 normalization,
forwarded-header spoofing resistance and concurrent HTTP admission.

## 8. Race detector results

`go test -race ./... -timeout 30s` **passed on both Go 1.26.4 and Go 1.22.12** on
Windows AMD64 with CGO enabled and MSYS2 UCRT GCC 16.2.0.

The first attempt failed because GCC was absent from this process's PATH. It was
found at `C:\msys64\ucrt64\bin\gcc.exe`; prepending that directory for the command
resolved the environment issue. No system PATH changes were made. The default Go
build cache also denied an early access, so subsequent commands used the ignored
project-local `.cache/go-build` directory.

The minimum-version toolchain initially could not download under restricted
network permissions. The approved download to `.cache/go-mod` succeeded. These
initial environment failures are not reported as test successes.

## 9. Coverage results

`go test ./... -coverprofile=coverage.out` measured **99.7% statement coverage** on
Go 1.26.4. Algorithm, configuration, clock, middleware and ring functions were fully
covered in that run. The remaining uncovered statement was in the worker's
cancellation/tick selection path. Coverage is not proof of correctness; meaningful
boundary, cleanup and concurrency assertions are the primary evidence.

## 10. Benchmark comparison

See [benchmarks/README.md](benchmarks/README.md) for complete raw-backed tables,
ns/op, B/op, allocs/op, workload definitions and the historical baseline.

Comparable warmed suite, median of three 200 ms runs on Go 1.26.4, Windows AMD64,
Intel Core i3-1315U, GOMAXPROCS=8:

| Algorithm | Accepted ns/op | Rejected ns/op | Parallel rejected ns/op |
| --- | ---: | ---: | ---: |
| Fixed Window | 47.35 | 36.87 | 102.80 |
| Token Bucket | 36.02 | 34.26 | 107.10 |
| Sliding Window Log | 39.99 | 29.54 | 106.00 |
| Sliding Window Counter | 42.14 | 35.65 | 111.50 |
| Leaky Bucket | 34.87 | 32.34 | 108.70 |

All these rows measured **0 B/op, 0 allocs/op**. New-key and growth costs are
reported separately. The suite also exercises multiple keys, active refill/drain,
window rotation and timestamp expiration with bounded memory.

The original-name comparison uses matching 100,000-iteration runs. Example observed
medians: log rejected 33.19 -> 46.77 ns/op; token rejected 48.52 -> 53.36; fixed
parallel 82.03 -> 99.46. Large cold log-fill bytes rose 24 -> 55 B/op from incremental
growth. This trades sparse-key memory safety for extra allocations during growth.
Clock protection and robust timestamp arithmetic also have costs. The shared host
produced large outliers, so percentage changes are descriptive, not statistical
proof. The longer new suite cannot be directly compared to historical loops.

## 11. Known limitations

- In-memory, single-process state; no shared quotas, persistence or restart recovery.
- No hard identity cap; untrusted/high-cardinality keys can exhaust memory.
- One mutex and map-wide cleanup scans can create tail latency under contention.
- Log memory grows with active traffic and retains peak ring capacity until deletion.
  Go maps may retain backing storage after cleanup; RSS need not immediately fall.
- Counter is approximate; Leaky Bucket does not provide queued traffic shaping.
- Float rounding affects bucket thresholds; huge capacities and tiny rates are not
  a promise of arbitrary numerical precision. Capacity is capped at 2^53.
- Time adjustments affect quotas. Backward time freezes recovery; forward time can
  restore capacity. Very long time differences are subject to Go duration saturation.
- Closed limiters still admit requests but no longer automatically remove idle keys.
- No fairness, weighted costs, dynamic reconfiguration, public clock hook, metrics,
  Retry-After or remaining-quota metadata.

## 12. Remaining risks and publication gates

No known critical correctness issue remains from this review, within the documented
usage. Local verification does not establish production suitability for every
workload. High-cardinality memory and cleanup contention need application-level
sizing. Review the proposed MIT license and semantic changes before publication.

The CI workflow exists and parses, but has not run on GitHub because nothing has
been pushed. Linux execution and the hosted action environment remain unverified.
The public Go proxy cannot install an unpublished tag; public installation must be
checked after approved publication. Local installation used synthetic version
metadata in an isolated proxy with checksum lookup disabled only for that fixture.
No actual Git tag or public release was created for the test.

## 13. Installation instructions

After publication, from a consumer module:

```sh
go get github.com/surajkumarsikhar/rate-limiter@v0.1.0
```

Import `ratelimiter "github.com/surajkumarsikhar/rate-limiter"`. The exact command
was verified with a local file-backed Go module proxy in `.cache/consumer`, then
`go run .` printed `all five algorithms and HTTP consumer passed`. This verifies
packaging and consumer compilation; it does not claim upstream tag availability.

## 14. Release notes

[RELEASE_NOTES.md](RELEASE_NOTES.md) is ready to use for the GitHub release body.
[CHANGELOG.md](CHANGELOG.md) records features, fixes and compatibility changes.
Both clearly mark this as a prepared, unpublished release. The README includes
installation, factory/constructor/HTTP examples, algorithm comparisons, complexity,
concurrency, memory, lifecycle, benchmarks, contributing and roadmap guidance.

## 15. Local commits and proposed publication commands

Completed locally on `release/v0.1.0`:

- `bdc6c5e` - `feat: complete five limiters with shared lifecycle and clock safety`
- `9cd7549` - `feat: add configurable net/http rate limiting middleware`
- `c3d68bd` - `perf: add bounded comparable benchmarks and regression report`
- Documentation/CI/report commit follows these three; inspect `git log -4 --oneline`
  for its exact hash. The report cannot contain its own commit hash.

**None of the following publication actions has been performed. Owner approval is
required by the original request.** First publish the review branch:

```sh
git push -u origin release/v0.1.0
```

Wait for both Go-version CI jobs to pass and review the license/API/performance
changes. Then, if approved and `main` has not diverged, publish the reviewed commit:

```sh
git switch main
git pull --ff-only origin main
git merge --ff-only release/v0.1.0
git push origin main
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
gh release create v0.1.0 --verify-tag --title "v0.1.0" --notes-file RELEASE_NOTES.md
```

If the repository requires PRs, use its reviewed PR merge process before tagging.
If fast-forward fails, resolve divergence and rerun checks instead of forcing.
If a tag already exists, stop and inspect it; never overwrite a published tag.
`gh release` requires an authenticated GitHub CLI, not verified in this preparation.
The Go package needs the tag; a GitHub release entry is additional presentation.
Finally verify the public `go get` command from a fresh consumer with normal proxy
and checksum settings. Update documentation's unpublished status with the actual
publication date as part of the approved release sequence.

## 16. Recommended roadmap

- v0.2: profile real workloads; consider explicit key bounds, cleanup scheduling,
  and additional configuration based on measurements.
- v0.3: Redis-backed distributed limiting with documented consistency semantics.
- v0.4: metrics and observability.
- v0.5: interactive algorithm playground.
- Later: NPM SDK and adaptive-limiting research if justified by demand.
- v1.0: stable public API and compatibility guarantees.

No roadmap implementation is included in this release.
