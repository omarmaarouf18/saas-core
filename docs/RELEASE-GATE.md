# Release Gate Specification: Quick Delivery SaaS Platform

## 1. Purpose & Scope

This specification defines the explicit, automated quality gates and release criteria that must be satisfied before promoting code to staging or deploying to production.

The policy applies to all microservices (`api-gateway`, `auth-service`, `chat-service`, `notification-service`, `user-service`), the shared runtime modules (`shared/infra`), ops tooling (`kyc-reviewer-console`), and client applications (`frontend/`).

Release verification operates under a **zero-trust, evidence-based** policy: no release candidate may proceed on verbal assertions or partial test runs. Every stage requires deterministic, machine-verifiable exit codes.

---

## 2. CI/CD Release Pipeline Topology

Release validation is split across three distinct enforcement tiers:

```
+---------------------------------------------------------------------------------------------------+
| Tier 1: Local Pre-Push & Pre-Merge Gate                                                           |
| Hook: .githooks/pre-push | make check (only what changed) or make ci-full (everything)            |
| - gofmt -l . (zero unformatted files)                                                             |
| - Commit SHA reachability & drift check (all 40-char SHAs exist in branch history)                |
| - Go version consistency across go.mod, go.work, Dockerfiles, CI (tools/versions.env)             |
| - docgen checks (AST sync, dependency version locks, status alignment)                            |
| - make contract-test (in-process AST reflection & schema contract tests: tests/contracts/)        |
| - Unit, vet, and component integration tests for all 5 services and shared/infra                 |
| - gosec static security analysis & govulncheck dependency vulnerability scan                     |
| - Flutter analyze & unit/widget test suite (frontend/)                                            |
| - Frontend composition gate (scripts/frontend_composition_gate.sh)                                |
+---------------------------------------------------------------------------------------------------+
                                                │
                                                ▼ PASS
+---------------------------------------------------------------------------------------------------+
| Tier 2: CI Automated Verification Gate                                                            |
| Workflow: .github/workflows/ci.yml                                                                |
| - Job: lint-formatting (format, SHA refs, Go version, compose files, script tests)                |
| - Job: secret-scan (gitleaks)                                                                     |
| - Job: contracts-test (tests/contracts)                                                           |
| - Job: e2e-hermetic (real binaries against fake peers)                                            |
| - Job: build-test (Matrix across api-gateway, auth, chat, notif, user, shared/infra)              |
| - Job: flutter-test (Flutter analyze, composition gate, and widget tests)                         |
| - Informational: make backend-frontend-parity-check (never fails the job)                         |
+---------------------------------------------------------------------------------------------------+
                                                │
                                                ▼ PASS
+---------------------------------------------------------------------------------------------------+
| Tier 3: Staging Parity & End-to-End Release Gate                                                  |
| Workflow: .github/workflows/release-gate-e2e.yml | Topology: infrastructure/staging/              |
| - Automated container orchestration: Caddy edge proxy, API Gateway, 4 backend services,           |
|   KYC Reviewer Console, MongoDB 7, Redis 7 Alpine with mTLS certificates                          |
| - Suite 1: Critical User Journeys (CUJ-A through CUJ-I, 9/9 journeys pass)                        |
| - Suite 2: Systematic API Contract Suite (one test per service)                                   |
| - Suite 3: Standalone Security Regression Suite (6 attack classes, 100% pass)                     |
+---------------------------------------------------------------------------------------------------+
```

---

## 3. Concrete Quality Gate Criteria

Before a commit is released to production, the gates marked **BLOCKING** below must pass. `make release` enforces them by refusing a commit whose `CI Gate` or `Release Gate E2E` run is not green:

| # | Quality Gate Area | Verification Command / Target | Pipeline Job Name | Pass Threshold | Blocking Level |
| :-: | :--- | :--- | :--- | :---: | :---: |
| 1 | **Code Formatting & Repository Integrity** | `gofmt -l .`, SHA check, `scripts/check-go-version.sh`, `scripts/compose-validate.sh` | `ci.yml / lint-formatting` | 0 format issues, 0 broken SHA refs (doc drift is tested in `build-test (shared/infra)`) | **BLOCKING** |
| 2 | **Unit & Module Integration Suites** | `make ci-full` | `ci.yml / build-test` | 100% PASS across all 5 services + `shared/infra` | **BLOCKING** |
| 3 | **Route & Schema Parity Check** | `make backend-frontend-parity-check` | `ci.yml / lint-formatting` (`continue-on-error`) | Report of routes without a consumer in the app or console | Informational |
| 4 | **Inter-Service Schema Contracts** | `make contract-test` | Local gate & `ci.yml / contracts-test` | 100% PASS (0 drift) | **BLOCKING** |
| 5 | **Staging Critical User Journeys (CUJs)** | `go test -v ./tests/e2e -run "TestCUJ_"` | `release-gate-e2e.yml / e2e-release-gate` | 9/9 Journeys Pass (CUJ-A through CUJ-I) | **BLOCKING** |
| 6 | **Systematic API Contract Suite** | `go test -v ./tests/e2e -run "TestContract_"` | `release-gate-e2e.yml / e2e-release-gate` | 100% PASS (HTTP codes & schemas) | **BLOCKING** |
| 7 | **Standalone Security Regression Suite** | `go test -v ./tests/e2e -run "TestSecurity_"` | `release-gate-e2e.yml / e2e-release-gate` | 6/6 Attack Class Test Suites Pass | **BLOCKING** |
| 8 | **Static Security & Vulnerability Analysis** | `gosec ./...` && `govulncheck ./...` | `ci.yml / build-test` | 0 high/critical vulnerabilities | **BLOCKING** |
| 9 | **Client Application Gate** | `cd frontend && flutter test` | `ci.yml / flutter-test` | 100% PASS, 0 analyzer errors | **BLOCKING** |

---

## 4. Release Decision Matrix

Promotion decisions are evaluated strictly against the following state matrix:

### 🟢 GREEN: Full Release Permitted
* **Criteria**: All blocking gates pass without exception. No flakiness observed in staging runs.
* **Action**:
  1. The owner runs `make release` (see [RELEASE.md](RELEASE.md)).
  2. `build-and-publish.yml` publishes the images and the VM deploys them by itself.
* **Required Sign-Off**: the owner.

### 🟡 YELLOW: Conditional Release / Staging-Only Deploy
* **Criteria**:
  - Non-functional cosmetic or documentation-only defect discovered in non-critical client UI.
  - Parity check passes, but a companion alias deprecation warning is active.
  - Minor performance degradation under non-peak staging load not impacting transactional invariants.
* **Action**: Permitted to deploy to Staging or QA testing environments for human review. **PROHIBITED** from deploying to Production.
* **Required Sign-Off**: the owner decides when it becomes GREEN.

### 🔴 RED: Release Hard Blocked
* **Criteria**: Any of the following occurs:
  - Any single failure in unit tests, integration tests, or CUJ journeys.
  - Contract testing detects schema drift or unhandled status codes on any endpoint.
  - Security regression failure (JWT tampering accepted, rate limiter bypassed, CORS misconfigured, or RBAC matrix violation).
  - Static security scan (`gosec` or `govulncheck`) surfaces an unmitigated vulnerability.
  - Git repository drift or fabricated commit SHA detected.
* **Action**: Immediate halt. Rollback candidate immediately. Pipeline automatically aborts deployment.

---

## 5. Emergency Hotfixes

There is no way around the gates in the tools: a hotfix goes through `make hotfix` and the same two GitHub gates, then `make release` ([RELEASE.md §5](RELEASE.md#5-hotfix-workflow-make-hotfix)). If GitHub itself is down, release through GitLab, whose pipeline runs the tests ([runbooks/GITHUB-DOWN.md](runbooks/GITHUB-DOWN.md)).

The only exception is the owner's production CD hotfix in [CLAUDE.md](../CLAUDE.md): when the deploy pipeline itself is broken, the owner may commit the fix directly to `main` and must fast-forward `logic-exploitation` right after.

After any hotfix, add a regression test that reproduces the original defect, and record the incident in the changelog entry of the fix.
