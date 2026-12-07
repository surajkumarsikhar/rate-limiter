# Benchmark report

Date: 2026-12-07. Go 1.26.4, Windows AMD64, Intel Core i3-1315U, GOMAXPROCS=8.
All numbers below are medians of three runs, without race instrumentation.
This is a shared development machine; scheduling, CPU frequency and warm-up cause
visible outliers. These are accounting microbenchmarks, not HTTP throughput guarantees.

## Comparable steady-state suite

Raw output: [steady-state.txt](steady-state.txt). Run:

```sh
go test '-run=^$' '-bench=Benchmark(Algorithms|TimeProgression)$' -benchmem '-benchtime=200ms' -count=3
```

| Algorithm | Accepted ns/op | Rejected ns/op | Parallel ns/op | 64 keys ns/op | Time progression ns/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| Fixed Window | 47.35 | 36.87 | 102.80 | 32.80 | 36.77 |
| Token Bucket | 36.02 | 34.26 | 107.10 | 43.59 | 40.17 |
| Sliding Window Log | 39.99 | 29.54 | 106.00 | 44.15 | 40.71 |
| Sliding Window Counter | 42.14 | 35.65 | 111.50 | 41.94 | 56.97 |
| Leaky Bucket | 34.87 | 32.34 | 108.70 | 33.61 | 34.59 |

All steady-state rows report **0 B/op and 0 allocs/op**. Initial map/state and
ring growth are warmed before timing. New-key results are separate:

| Algorithm | NewUserBatch ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Fixed Window | 120.20 | 32 | 1 |
| Token Bucket | 143.60 | 32 | 1 |
| Sliding Window Log | 264.50 | 248 | 3 |
| Sliding Window Counter | 164.40 | 48 | 1 |
| Leaky Bucket | 146.60 | 32 | 1 |

### Workload definitions

- Accepted: one key, quota 128, frozen time within each batch; advance one hour
  every 128 requests. Includes amortized expiration/rotation, with bounded memory.
- Rejected: one pre-exhausted key and a frozen clock.
- Parallel: `RunParallel` on the same exhausted key; measures mutex contention
  on rejection, not concurrent accepted throughput.
- MultipleKeys: round-robin across 64 preallocated keys; advance time after each
  key has consumed 128 admissions.
- NewUserBatch: rotate through 1,024 precomputed identities and reclaim all idle
  state once per batch. Includes amortized cleanup and map growth; excludes key
  string creation. Memory is bounded independently of benchmark iteration count.
- TimeProgression: advance 500 ms for rate-2 buckets (refill/drain one unit), or
  20 seconds for 10-second window algorithms (rotation/expiration); quota one.
  Clock arithmetic and the interface call are included.
- All use injected clocks with workers disabled. Real `time.Now`, HTTP handling,
  identity extraction, networking and worker scheduling are excluded.

## Original checkout versus prepared release

Baseline was taken from an isolated archive of original commit `bd61ac2` before
using the modified implementation. Original tests passed. Raw output:
[baseline.txt](baseline.txt), [release.txt](release.txt). Both use:

```sh
go test '-run=^$' '-bench=.' -benchmem '-benchtime=100000x' -count=3
```

Only benchmark names present in the original checkout are compared here. The
100,000-iteration accepted-log workload is the same number of requests at one
fixed timestamp; the release additionally bounds larger runs at 100,000 slots.
Its loop has a new batch-boundary check and the implementation now grows lazily.

| Existing benchmark | Baseline ns/op | Release ns/op | Change | Baseline B/op | Release B/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| FixedWindowParallel | 82.03 | 99.46 | +21.2% | 0 | 0 |
| SlidingWindowLogRejected | 33.19 | 46.77 | +40.9% | 0 | 0 |
| SlidingWindowLogAccepted | 50.11 | 78.13 | +55.9% | 24 | 55 |
| SlidingWindowLogParallel | 91.92 | 96.41 | +4.9% | 0 | 0 |
| SlidingWindowLogExpiration | 56.54 | 75.16 | +32.9% | 0 | 0 |
| TokenBucketRejected | 48.52 | 53.36 | +10.0% | 0 | 0 |
| TokenBucketAccepted | 68.30 | 58.90 | -13.8% | 0 | 0 |
| TokenBucketParallel | 75.50 | 102.60 | +35.9% | 0 | 0 |
| TokenBucketRefill | 65.15 | 74.65 | +14.6% | 0 | 0 |

All original-name rows round to 0 allocs/op because their initial allocations
are amortized over 100,000 operations; this does not mean cold paths allocate
nothing. The accepted log reports increased bytes from geometric buffer growth
(55 versus 24 B/op), while avoiding the full configured allocation for sparse keys.
Its warmed accepted path in the comparable suite allocates nothing.

Observed regressions are consistent with clock high-water tracking, wall-clock
normalization, robust window alignment and lazy log growth. These are explicit
correctness/memory tradeoffs. These short runs have large outliers (including the
original token accepted samples), so percentage changes are descriptive only;
they do not establish statistically significant speedups or regressions. The longer
comparable suite must not be treated as directly interchangeable with these runs.
No mutex sharding or speculative low-level optimization was introduced.

## Historical user-provided measurements

These predate this session and were not independently reproduced under identical
settings. Some used different iteration counts. Preserve for context, not rankings.

| Historical workload | Fixed Window ns/op | Token Bucket ns/op | Optimized Log ns/op |
| --- | ---: | ---: | ---: |
| Rejected | 17.23 | 21.20 | 21.95 |
| Accepted | 17.74 | 21.36 | 24.68 |
| Parallel | 64.28 | 75.58 | 79.54 |
| Replenishment | N/A | 27.04 | N/A |
| Timestamp expiration | N/A | N/A | 27.70 |

| Historical log metric | Slice | Ring buffer |
| --- | ---: | ---: |
| Rejected ns/op | 22.73 | 21.95 |
| Accepted ns/op | 69.22 | 24.68 |
| Parallel ns/op | 107.10 | 79.54 |
| Expiration ns/op | 43.14 | 27.70 |
| Accepted B/op | 127 | 24 |
| Expiration B/op | 48 | 0 |

Historical fixed/token steady paths reported 0 B/op and 0 allocs/op. Differences
in environments, clocks, benchmark loops and iteration policies prevent a direct
causal comparison with the new suite.
