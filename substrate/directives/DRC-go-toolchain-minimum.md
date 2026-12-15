---
type: security
priority: high
area: toolchain
---

# Go 1.25 minimum toolchain and dependency security alignment

## Purpose & Context

This directive records and specifies the implementation of the Go toolchain minimum and dependency security decision explicitly approved by Luca on 2026-12-14, together with Luca's explicit patch-selection approval recorded on 2026-12-15 to pin exact Go `1.27.5` in both CI jobs that execute current `govulncheck`.

Before this alignment, both the main SDK module (`go.mod`) and the tooling module (`integration/tooling/go.mod`) declared `go 1.24.0` and resolved `golang.org/x/text v0.14.0`, which carries two recorded HIGH severity vulnerabilities. Raising the minimum Go toolchain to Go 1.25 (`1.25.0`) enables updating `golang.org/x/text` to `v0.41.0` across both module graphs, resolving both HIGH findings without introducing an exception or waiver. Exact `go1.25.0` serves as the minimum source-compatibility floor. Because Go 1.25 is no longer supported under Go's two-version release policy once Go 1.27 is released, repository documentation and production guidance require a supported, security-patched Go release (such as Go 1.26.x or 1.27.x) at runtime, and CI pins exact Go `1.27.5` in both `govulncheck` jobs while preserving the Go 1.25 minimum, distinct `1.25`/`1.26`/`1.27` job contexts, SQL race lock and coverage thresholds, audits, and policy.

## Actors and Roles

- **SDK maintainer**: Updates module manifests, lockfiles, documented Go minimum, and CI matrix configuration, and verifies all local and CI checks.
- **CI runner**: Executes the Go test matrix, contract and generation checks, SQL adapter suites, coverage threshold enforcement, and `govulncheck` security scans.
- **Downstream consumer**: Installs and compiles against the SDK using at least the Go 1.25 minimum toolchain.

## Implementation Requirements

### Module toolchain and dependency updates

1. Set the minimum Go version to `1.25.0` (Go 1.25) in both the main module (`go.mod`) and the tooling module (`integration/tooling/go.mod`).
2. Update `golang.org/x/text` to `v0.41.0` (the identified upstream version that fixes both recorded HIGH findings) and tidy both module graphs (`go.sum` and `integration/tooling/go.sum`) so no vulnerable `golang.org/x/text` version remains in either graph.
3. Align any documented minimum Go version in repository documentation with Go 1.25 while preserving existing runtime guidance that requires a supported, security-patched Go release in production.

### CI matrix and check preservation

1. In `.github/workflows/ci.yml`, replace the prior minimum Go matrix entry (`1.24.x`) with `1.25.x`, preserve `1.26.x` and the stable `1.27.x` matrix context, and pin exact `1.27.5` in both CI jobs executing current `govulncheck` (`golang.org/x/vuln/cmd/govulncheck@v1.9.0`): in `test`, select `'1.27.5'` via `go-version: ${{ matrix.go == '1.27.x' && '1.27.5' || matrix.go }}` and keep `if: matrix.go == '1.27.x'` on the `govulncheck` step; in `tooling-sql` (`Tooling SQL adapters`), set `go-version: '1.27.5'`. In both jobs, include the `Verify Go 1.27.5 for govulncheck` guard (`if: matrix.go == '1.27.x'` in `test`, unconditional in `tooling-sql`) asserting `GOTOOLCHAIN=local go env GOVERSION` equals `go1.27.5` and exporting `GOTOOLCHAIN=local` to `GITHUB_ENV`. Preserve the distinct `1.25.x`, `1.26.x`, and `1.27.x` job contexts without collapsing them.
2. Preserve all existing CI jobs, contract checks, code generation drift checks, `go vet`, `go test -race`, SQL adapter tests (PostgreSQL and MySQL/SQLite), verified SQL race lock behavior, coverage thresholds, `govulncheck` scans, release tooling checks (`npm test`, `npm audit --audit-level=high`), and runtime security policy without weakening or dropping any step.

### Verification under minimum toolchain

1. **Exact `go1.25.0` compilation, tests, and consumer verification**: Exercise the exact `go1.25.0` toolchain for compilation and full Go 1.25 test runs against both the main and tooling modules, and verify an isolated installed consumer module building and running against the SDK under exact `go1.25.0`. Exact `go1.25.0` remains a minimum source-compatibility floor, not a safe production runtime recommendation.
2. **Recorded Go `1.25.x` `govulncheck` scans and supported `1.27.x` security target**: Go `1.25` is no longer supported under Go's two-version release policy given Go `1.27`, so no security-patched Go `1.25.x` toolchain exists that resolves later standard library advisories. Actual `govulncheck` scans of both modules against exact `go1.25.0` and the latest available official `go1.25.14` target toolchain (recorded in `../../evidence/approved-delivery/go-1.25-scans/`) report standard library findings only (39 called, 12 imported, and 15 required on `go1.25.0`; 14 called, 4 imported, and 2 required on `go1.25.14`), with fixes in Go `1.26.x` and `1.27.x`. Record these real `1.25.x` scan findings rather than prescribing a nonexistent security-patched `1.25.x` release or declaring unpatched `1.25.x` standard library packages secure or passing.
3. **Production-supported `1.27.5` CI `govulncheck` scans**: Execute and preserve current `govulncheck` (`golang.org/x/vuln/cmd/govulncheck@v1.9.0`) on exact Go `1.27.5` in both CI jobs (`test` via `if: matrix.go == '1.27.x'` with `go-version` selecting `'1.27.5'`, and `tooling-sql` with `go-version: '1.27.5'`, each guarded by `Verify Go 1.27.5 for govulncheck`) as the production-supported security target.
4. **Mandatory module Trivy scans**: Run mandatory Trivy dependency scans against both module roots (`go.mod` and `integration/tooling/go.mod`) and verify both are clean of fixable HIGH vulnerabilities regardless of reachability, confirming `golang.org/x/text` remediation (`v0.41.0` or newer) without any waiver or exception.
5. **Preserved invariants**: Preserve verified SQL race lock behavior, existing coverage thresholds, release audits, and runtime security policy across all verification runs.

## Edge / Failure Cases

- **Transitive downgrade or stale lockfile**: If `go mod tidy` or a transitive dependency retains `golang.org/x/text` below `v0.41.0` in either module graph, `govulncheck` and Trivy will continue to flag the HIGH findings; both `go.sum` files must resolve `v0.41.0` or newer.
- **Unsupported Go `1.25.x` standard library advisories**: Scanning both exact `go1.25.0` and the latest available official `go1.25.14` toolchain reports standard library advisories whose fixes are in Go `1.26.x` and `1.27.x`, because the Go `1.25` patch line is no longer supported under Go's two-version release policy given Go `1.27`. Do not ignore those advisories, prescribe a nonexistent security-patched Go `1.25.x` release, or declare unpatched `1.25.x` stdlib secure or passing; record the real findings, keep `go1.25.0` strictly as the minimum source-compatibility floor, and use the supported, security-patched `1.27.5` target in CI for production-supported security scans and supported `1.26.x`/`1.27.x` releases for runtime guidance.
- **CI matrix and selector drift**: Dropping `1.26.x` or `1.27.x`, collapsing the distinct `1.25.x`, `1.26.x`, and `1.27.x` job contexts, leaving `1.27.x` unpinned or unverified by the `Verify Go 1.27.5 for govulncheck` guard in either `govulncheck` job (`test` or `tooling-sql`), or removing `govulncheck`, SQL service tests, SQL race lock checks, release audits, or coverage thresholds while updating the matrix violates the approval terms.
- **Consumer build incompatibility**: If generated code or public API types rely on features unavailable in Go 1.25, the isolated consumer verification under exact `go1.25.0` will fail and must be resolved before delivery.

## Acceptance Criteria

- [ ] `go.mod` and `integration/tooling/go.mod` specify Go 1.25 (`1.25.0`) as the minimum toolchain version.
- [ ] Both module graphs (`go.mod`/`go.sum` and `integration/tooling/go.mod`/`integration/tooling/go.sum`) resolve `golang.org/x/text` at `v0.41.0` or newer, and both module Trivy dependency inventories report zero fixable HIGH findings regardless of reachability, without any waiver or exception.
- [ ] Full Go 1.25 tests for both modules and an isolated installed consumer module build and run pass under exact `go1.25.0`, while real `govulncheck` scan findings for exact `go1.25.0` and latest available official `go1.25.14` across both modules are recorded (without ignoring stdlib advisories or declaring unpatched `1.25.x` stdlib secure or passing) and current `govulncheck` scans pass on exact Go `1.27.5` in both CI jobs (`test` and `tooling-sql`) for the production-supported target.
- [ ] `.github/workflows/ci.yml` replaces `1.24.x` with `1.25.x`, preserves `1.26.x` and the `1.27.x` matrix context, selects exact `1.27.5` for `matrix.go == '1.27.x'` in `test` (with `if: matrix.go == '1.27.x'`) and `go-version: '1.27.5'` in `tooling-sql`, and asserts the effective `go1.27.5` toolchain via the `Verify Go 1.27.5 for govulncheck` guard in both `govulncheck` jobs, while keeping distinct `1.25`/`1.26`/`1.27` job contexts, SQL race lock behavior, coverage or audit thresholds, and runtime policy intact.
- [ ] Documented Go minimum version references align with Go 1.25 and preserve the requirement to run a supported, security-patched Go release in production.

## Constraints / Non-goals

- Do not change server contracts, API schemas, or wire behavior.
- Do not request, record, or rely on any security exception or vulnerability waiver for the recorded `golang.org/x/text` HIGH findings or any fixable HIGH finding in either module's Trivy inventory.
- Do not treat exact `go1.25.0` or unsupported Go `1.25.x` as a safe production runtime recommendation, do not prescribe a nonexistent security-patched Go `1.25.x` release, and do not declare unpatched `go1.25.0` or `go1.25.14` stdlib scans clean or passing.
- Do not weaken coverage thresholds, SQL race lock tests, release audits, runtime policy, or CI checks, and do not collapse distinct `1.25`/`1.26`/`1.27` job contexts or leave `1.27.5` unpinned in either `govulncheck` job.
