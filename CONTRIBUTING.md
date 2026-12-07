# Contributing

Use Go 1.22 or newer. Keep the package dependency-free unless a concrete benefit
justifies a dependency. Start with an issue for API or semantic changes, explain
the request behavior before/after, and include deterministic regression tests.
Use injected clocks in package tests; do not start cleanup workers accidentally.
Concurrency tests should use bounded synchronization rather than arbitrary sleeps.

Run `gofmt`, `go mod tidy`, `go test ./...`, `go test -race ./... -timeout 30s`,
`go test ./... -cover`, and `go vet ./...`. On Windows, race detection needs CGO
and a compatible C compiler on PATH. See the README for PowerShell commands.
Run the bounded benchmark command from the README for hot-path changes. Include
raw output and environment details; compare identical workloads and settings.
Do not compare race-instrumented numbers with ordinary benchmarks.

Public APIs need GoDoc and executable examples. Avoid changing admission semantics
silently. Keep v0.1 focused on the five in-memory algorithms and net/http middleware.
Use focused commits and explain correctness/performance tradeoffs in pull requests.

Release preparation uses semantic versions. For v0.x, document API changes in the
changelog. Before tagging, run CI, inspect the diff, verify the module path, review
the license, and follow `RELEASE_REPORT.md`. Pushing, tagging, and publishing require
the repository owner's approval. Never move an already published version tag.
