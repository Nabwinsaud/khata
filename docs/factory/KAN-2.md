# KAN-2: Add a health check endpoint

| | |
|---|---|
| Status | ✅ merged and closed |
| Ticket | [KAN-2](https://arsenalgopher.atlassian.net/browse/KAN-2) |
| Risk / size | low / trivial |
| Pull request | [#1](https://github.com/Nabwinsaud/khata/pull/1) |
| Merged commit | `add6cf3acf` |
| Time | 6.2 min |
| Cost | $2.70 |
| Retries | none |

## The ticket

We need a simple way to check that the server is running, for uptime checks later.
What to build
GET /healthz returns 200 with JSON:
{"status": "ok", "version": "abc1234"}version is the git commit the binary was built from (Go puts it in debug.ReadBuildInfo() under vcs.revision, shorten it to 7 characters). If it isn't there, use "dev".

No auth, no database work. It should be fast and never fail while the process is up.

Done when
curl localhost:8080/healthz returns the JSON above

there's a test for the handler

the README API table lists the new endpoint

## Spec written by the factory

<details><summary>Show spec</summary>

# Spec: KAN-2 Add a health check endpoint

## Goal
Give uptime checks a cheap, reliable way to confirm the khata server is running and which build is live. `GET /healthz` returns HTTP 200 with a small JSON body: a fixed `status` of `"ok"` and the short git commit the binary was built from, or `"dev"` if that isn't known. It needs no auth, doesn't touch the store, and can't fail while the process is up.

## Acceptance criteria
1. **AC1: healthy response.** Given a running server, when a client sends `GET /healthz`, then the response status is `200`, `Content-Type` is `application/json`, and the body is a JSON object with exactly two string fields, `status` and `version`, and `status == "ok"`.
2. **AC2: version from build info.** Given build info whose settings include `vcs.revision` = `abc1234def5678...` (40 hex chars), when the version is worked out, then it is the first 7 characters (`"abc1234"`).
3. **AC3: fallback to dev.** Given build info isn't available (`ok == false` / nil info), or has no `vcs.revision` setting, or has an empty `vcs.revision`, when the version is worked out, then it is `"dev"`.
4. **AC4: short revision kept whole.** Given `vcs.revision` is shorter than 7 characters (e.g. `"abc12"`), when the version is worked out, then the whole value is used without panicking (`"abc12"`).
5. **AC5: no dependency on data.** Given an empty store (no groups), when `GET /healthz` is requested, then it still returns 200 / `status: ok`. The handler never calls the store.
6. **AC6: method restriction.** Given the route is registered as `GET /healthz`, when a client sends `POST /healthz`, then the server returns `405 Method Not Allowed` (standard Go 1.22 mux behaviour).
7. **AC7: README.** The API table in `README.md` has a row for `GET` `/healthz` with a short description, e.g. `health check: {"status": "ok", "version": "<commit>"}`.

## API / data changes
- New route in `internal/web/web.go` `Routes()`: `mux.HandleFunc("GET /healthz", s.healthz)`. It is **not** under `/api/` because it is an ops endpoint, matching the ticket's path. It goes through the existing `logRequests` middleware like every other route.
- Response (200, `application/json`, written with the existing `writeJSON` helper):
  ```json
  {"status": "ok", "version": "abc1234"}
  ```
  Use a small struct with `json:"status"` and `json:"version"` tags, or a `map[string]string`. Either is fine; follow the existing `writeJSON` pattern.
- Version derivation:
  - Add a pure, unexported function in `internal/web`, e.g. `buildVersion(info *debug.BuildInfo, ok bool) string`. It returns the first 7 chars of the `vcs.revision` setting, the whole value if it is shorter than 7, and `"dev"` if info is unavailable, nil, missing the setting, or the value is empty. Use named constants for `7` and `"dev"`.
  - Work it out **once** in `web.New` (call `debug.ReadBuildInfo()` there) and store it on `Server` (e.g. `version string`). The handler only writes the stored value, so it's fast, has no I/O, and has no failure path.
- No store, ledger, or schema changes. No new dependencies (only `runtime/debug` from the stdlib). `cmd/khata/main.go` doesn't change.

## UI changes
None. No HTML templates are touched.

## Out of scope
- Readiness/liveness split, dependency checks, uptime/start time, Go version, `vcs.modified` / dirty flag, or build time in the response.
- Setting the version via `-ldflags`. Only `debug.ReadBuildInfo()` is used.
- Auth, rate limiting, caching headers.
- Any change to existing routes or the request logger (e.g. silencing health-check logs).

## Test plan
All tests are in `internal/web/web_test.go` (same package, standard library only, table-driven where it fits):
- **Unit, AC2–AC4:** `TestBuildVersion` is table-driven over `*debug.BuildInfo` values: full 40-char revision gives the 7-char prefix; exactly 7 chars stays unchanged; short revision is returned whole; empty revision gives `dev`; no `vcs.revision` setting (other settings present) gives `dev`; `nil, false` gives `dev`.
- **Handler, AC1, AC5, AC6:** `TestHealthz` uses the existing `setup(t)` helper (real router via `httptest.NewServer`) on an empty store. `GET /healthz` gives 200, `application/json` content type, and a body that decodes into a struct with `status == "ok"` and non-empty `version`. Under `go test`, VCS info usually isn't stamped, so don't assert a specific version in this test; AC2/AC3 cover the values. `POST /healthz` gives 405.
- **AC7:** checked by review / QA (README diff).
- **Manual / QA (ticket 'done when'):** `go run ./cmd/khata` then `curl -i http://127.0.0.1:8080/healthz` gives 200 with `{"status":"ok","version":"..."}`. With `go run`, the version may be `dev`. A `go build ./cmd/khata` binary from a clean git checkout should show the 7-char commit.
- No e2e (Playwright) tests: there is no UI.
- Run `go test -race ./...`, `go vet ./...`, `gofmt -l .` before finishing.

## Risks
- Low. A new read-only endpoint with no money, ledger, or store involvement, so the domain harness rates it low risk.
- Testing pitfall: `debug.ReadBuildInfo()` inside `go test` has no `vcs.revision`, so the version logic has to be tested through the pure function, not the live handler.
- `/healthz` shows the build commit to anyone who can reach the server. The ticket accepts this, and the server binds to 127.0.0.1 by default.

</details>

## Stages

| Stage | Try | Result | Time | Cost | What happened |
|---|---|---|---|---|---|
| Intake | 1 | ✅ pass | 10 s | $0.15 | intake: KAN-2 asks for a read-only GET /healthz endpoint that returns {"status":"ok","version":<7-char vcs.revision or "dev">}. It needs no… |
| Worktree | 1 | ✅ pass | 0 s | $0.00 | worktree .factory/worktrees/jira-kan-2 on factory/jira-kan-2 from main |
| Spec | 1 | ✅ pass | 41 s | $0.38 | spec-writer: Wrote the spec for KAN-2: a new GET /healthz endpoint that returns 200 with {"status":"ok","version":"<7-char vcs.revision or … |
| Build | 1 | ✅ pass | 1.0 min | $0.50 | backend-builder: Added GET /healthz to internal/web. It returns 200 application/json {"status":"ok","version":"<7-char commit>"} using the … |
| Tests | 1 | ✅ pass | 23 s | $0.19 | unit-test-engineer: Reviewed the builder's tests against AC1-AC7. TestBuildVersion (8 table cases) covers AC2-AC4 and TestHealthz covers AC… |
| Security | 1 | ✅ pass | 12 s | $0.17 | security-engineer: Reviewed the diff vs main for KAN-2 (GET /healthz). The endpoint is read-only, takes no input and returns only a startup… |
| Gate (checks.sh) | 1 | ✅ pass | 3 s | $0.00 | checks.sh green on 181ee5670e |
| Open PR | 1 | ✅ pass | 8 s | $0.00 | PR ready: https://github.com/Nabwinsaud/khata/pull/1 |
| Review | 1 | ✅ pass | 30 s | $0.72 | code-reviewer: Reviewed the diff of factory/jira-kan-2 against main (commit 181ee56). Every acceptance criterion is met. AC1/AC5/AC6: GET /… |
| Approve | 1 | ✅ pass | 28 s | $0.38 | approver: Approved: all seven acceptance criteria are met; the PR is ready to merge. The diff (README.md, internal/web/web.go, internal/web… |
| Merge | 1 | ✅ pass | 6 s | $0.00 | merged at add6cf3acf (auto-merge allowed (risk low <= low)) |
| Deploy | 1 | ✅ pass | 0 s | $0.00 | no deploy target configured; QA will run locally |
| QA | 1 | ✅ pass | 2.5 min | $0.20 | qa-validator: I ran the app locally on 127.0.0.1 (the only environment the harness defines) from the job worktree. I checked each acceptanc… |
| Close | 1 | ✅ pass | 1 s | $0.00 | ticket closed |

## What each agent said

### Intake #1: intake ✅ `pass`

KAN-2 asks for a read-only GET /healthz endpoint that returns {"status":"ok","version":<7-char vcs.revision or "dev">}. It needs no auth, store access or money handling, and it stays out of internal/ledger/. It adds one route next to the existing mux routes in internal/web/web.go, a handler test in internal/web/web_test.go, and a row in the README API table. Reverting it is trivial. The domain harness lists new read-only endpoints as low risk. The ticket is clear enough to spec and build. One note for the spec: tests run without VCS stamping, so the version lookup should be injectable or a pure helper so both the "dev" fallback and the 7-character shortening can be tested. The standard library only (runtime/debug) is needed.

### Spec #1: spec-writer ✅ `pass`

Wrote the spec for KAN-2: a new GET /healthz endpoint that returns 200 with {"status":"ok","version":"<7-char vcs.revision or dev>"}. The version is worked out once when the server is built, by a small pure function in internal/web that reads debug.ReadBuildInfo(). That function gets table-driven unit tests, and the handler is tested through the real router with the existing setup() helper. The README API table gets a new row. Backend only, no store or ledger work, low risk.

### Build #1: backend-builder ✅ `pass`

Added GET /healthz to internal/web. It returns 200 application/json {"status":"ok","version":"<7-char commit>"} using the existing writeJSON helper. The version comes from a pure buildVersion(info, ok) function: it takes the first 7 chars of vcs.revision, keeps a shorter value whole, and falls back to "dev" when there is no info, nil info, no setting, or an empty value. web.New works it out once from debug.ReadBuildInfo() and stores it on Server, so the handler has no I/O and no failure path and never touches the store. Added a README API table row. Wrote the tests first and saw them fail (undefined buildVersion), then made them pass. Smoke test: a go build binary answered curl /healthz with {"status":"ok","version":"e432d32"}.

### Tests #1: unit-test-engineer ✅ `pass`

Reviewed the builder's tests against AC1-AC7. TestBuildVersion (8 table cases) covers AC2-AC4 and TestHealthz covers AC1, AC5 and AC6 through the real router with an empty store. AC7 is satisfied by the README row at line 35. No gaps found, so I added no tests. go test -race -count=1 ./..., go vet and gofmt -l all pass. buildVersion and healthz are at 100% coverage. The working tree is clean. The results file could not be written because a Forgeline hook blocked the shell write to .factory/, so this JSON is returned inline.

### Security #1: security-engineer ✅ `pass`

Reviewed the diff vs main for KAN-2 (GET /healthz). The endpoint is read-only, takes no input and returns only a startup-computed static status plus the 7-char vcs.revision (or 'dev'). There is no injection, authz, SSRF, XSS or secret-handling surface, and the handler never calls the store. buildVersion is bounds-safe. No new dependencies (stdlib runtime/debug only). The only note is a low-severity, ticket-accepted disclosure of the build commit to anyone who can reach the server; the default bind is 127.0.0.1. No scanners (gosec, govulncheck, gitleaks, semgrep) are installed, so the review was manual.

| Severity | File | Issue | Fix |
|---|---|---|---|
| low | internal/web/web.go | Unauthenticated /healthz discloses the build commit (version) to anyone who can reach the server. Accepted in the ticket and spec, and the default bind is 127.0.0.1. | No change needed now. If the server is ever exposed publicly, restrict /healthz to the monitoring network or drop the version field. |

### Review #1: code-reviewer ✅ `pass`

Reviewed the diff of factory/jira-kan-2 against main (commit 181ee56). Every acceptance criterion is met. AC1/AC5/AC6: GET /healthz is registered in Routes() and goes through logRequests. It writes {status, version} with writeJSON from a version worked out once in web.New, so it never touches the store and has no failure path. POST gets 405 from the Go 1.22 mux. AC2-AC4: the pure function buildVersion handles not ok, nil info, a missing or empty vcs.revision, a 40-char revision cut to 7, and a revision of 7 or fewer chars kept whole, using named constants. AC7: the README API table has the /healthz row. Tests: TestBuildVersion is table-driven over all of these cases. TestHealthz uses the real router via setup(t) on an empty store and checks the 200, application/json, exactly two fields, status == ok, a non-empty version, and the POST 405. Both would fail if the behaviour were wrong. No spec drift, no new dependencies, and no domain-rule issues (low-risk read-only endpoint). go test -race -count=1 ./..., go vet ./... and gofmt -l . all came back clean when the reviewer ran them. One non-blocking nit about magic strings.

| Severity | File | Issue | Fix |
|---|---|---|---|
| nit | internal/web/web.go | The status value "ok" and the setting key "vcs.revision" (line 63) are written inline, while the other values in this change (shortRevisionLen, devVersion) use named constants. The repo's common codi… | Add healthStatusOK = "ok" and vcsRevisionKey = "vcs.revision" to the existing const block and use them in healthz and buildVersion. |

### Review #1: money-rules (domain reviewer) ✅ `pass`

Reviewed the KAN-2 diff (README row, buildVersion + GET /healthz in internal/web/web.go, tests in web_test.go). The change adds a read-only ops endpoint that returns two fixed strings. It does not touch internal/ledger, internal/store, amount parsing, storage or display, and it adds no floats or new dependencies. The route has no group or member lookups, and no expenses are edited or deleted. No money invariant is at risk, and the change does not need property-style money tests.

### Review #1: security-reviewer ✅ `pass`

Reviewed the full diff vs main (README row, internal/web/web.go, web_test.go). The only new entry point is the unauthenticated, read-only GET /healthz, which returns a fixed struct {status:"ok", version:<7-char vcs.revision or "dev">} computed once at startup. It takes no request input, does no I/O, and does not touch the store, SQL, shell, filesystem or outbound HTTP, so there are no injection, XSS or authz concerns. The mux returns 405 for non-GET methods. The request logger records only method and path. There are no new dependencies (stdlib runtime/debug only), no secrets, and no CORS/CSP/cookie changes. The only note is a low-severity exposure of the short build commit to anyone who can reach the server, which the spec accepts and which is mitigated by the default 127.0.0.1 bind. No ledger or money code is touched. I did not run gosec or govulncheck.

| Severity | File | Issue | Fix |
|---|---|---|---|
| low | internal/web/web.go | Unauthenticated endpoint discloses the 7-char git commit of the running build. Accepted in the spec; the default bind is 127.0.0.1. | No change needed now. If the server is ever exposed publicly, consider dropping the version from public responses or restricting the endpoint. |

### Approve #1: approver ✅ `pass`

Approved: all seven acceptance criteria are met; the PR is ready to merge. The diff (README.md, internal/web/web.go, internal/web/web_test.go) matches the spec. AC1/AC5/AC6: GET /healthz is registered in Routes() behind logRequests and writes {status: ok, version} with writeJSON from a version worked out once in web.New; it never touches the store. TestHealthz runs through the real router on an empty store and checks the 200, application/json, exactly two fields, status == ok, a non-empty version, and that POST gets a 405. AC2-AC4: buildVersion is a pure function with named constants for the length and dev; TestBuildVersion covers a 40-char revision, exactly 7 chars, a shorter revision, an empty one, a missing one, nil/!ok, and !ok with info present. AC7: the README API table has the /healthz row. I checked that HEAD is 181ee56, the gate commit, with a clean tree, and ran go test -race -count=1 ./..., go vet ./... and gofmt -l . myself: all clean. No review finding was blocking; the only ones were a magic-string nit and a low-severity build-commit disclosure that the spec accepts. Final risk stays low: no ledger, store or money handling, and no new dependencies.

### QA #1: qa-validator ✅ `pass`

I ran the app locally on 127.0.0.1 (the only environment the harness defines) from the job worktree. I checked each acceptance criterion with curl, the Go tests and a README grep. `go vet`, `gofmt -l` and `go test -race -count=1 ./...` were all clean and all packages passed. No regressions found. One environment quirk, not a code defect: a built binary reports the parent checkout's commit (e432d32), not the worktree HEAD (181ee56). The worktree sits inside the main repo directory, so Go's VCS stamping appears to pick up the outer repo.

---
Generated by `scripts/factory-report.py` from Forgeline's run state.
