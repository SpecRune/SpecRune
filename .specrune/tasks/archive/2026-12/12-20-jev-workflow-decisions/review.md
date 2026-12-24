# Review ledger

## Findings

No findings.

## Rounds

### Round 1 — 2026-12-22
Diff: working tree vs HEAD (a57cb68a) — 14 modified files + 2 new files (`core/internal/specrune/user_config.go`, `core/internal/specrune/user_config_test.go`)
Reviewer: specrune-check
Candidate: green
New: none
Verified: none

Notes:
- Fresh check of the user-global-only `decisions.jev` change against `prd.md`, `design.md`, `implement.md` and every file in `check.jsonl`: all five `decide` entries call `App.decideSettings()` → `specrune.LoadUserConfig()` → `(*UserConfig).JevSettings()`; `specrune.LoadConfig` is no longer called from `core/internal/cli/decide.go`, so the project `.specrune/config.yaml` `decisions.jev` block (enabled, invalid, or overriding) cannot take part. Missing user config yields the disabled defaults; malformed user config reaches `fallback` / `invalid_config`, with no credential read, network call, or audit write.
- Tests cover all five subcommands ignoring project Jev settings (including zero env reads / network calls / audits), global-over-project precedence with a lowered threshold, missing user config defaults, and malformed user config errors. Three `specrune-next` skill copies are byte-identical.
- Verified: `go test ./internal/specrune -run 'TestJevSettings|TestLoadUserConfig' -count=1` ok; `go test ./internal/cli -run 'TestDecide' -count=1` ok; `go test ./internal/jev -count=1` ok; `go vet ./...` exit 0; `golangci-lint run ./...` 0 issues; gofmt -l clean; `git diff --check` exit 0; `go run ./cmd/specrune specs --check` pass.
- This round wrote only this review file; no code, spec, or task-artifact edits.

### Round 2 — 2026-12-22
Diff: `59496ae9..ad19564d` (branch `feat/12-20-jev-workflow-decisions`, HEAD `ad19564d`) — 15 files: API-key config migration in `jev_config.go`/`decide.go`, test updates, specs, and task artifacts.
Reviewer: specrune-check
Candidate: green
New: none
Verified: none

Notes:
- Fresh check of all open/fixed items: previous round had no findings.
- `JevSettings()` initializes `APIKey` empty, reads only user-level `decisions.jev.api_key` when `enabled:true`, requires a string (`JevConfigError` names only the field, no value), and trims with `strings.TrimSpace`. Missing/blank key with default `api_key_required:true` returns `fallback`/`missing_credentials`; explicit `false` allows no Authorization; non-empty key is sent as Bearer. All five `decide` handlers (`request-route`, `review-risk`, `review-finding`, `spec-conflict`, `acceptance-verifiability`) use `settings.APIKey`; no production code, plugins, or specs reference `TYPESAFE_API_KEY`, and its env-contract row is removed. `decideSettings()` reads only `LoadUserConfig()`, so project `.specrune/config.yaml` is ignored. Dot-graph and follow-up tests continue to assert no key/Authorization/Bearer in audits or output, with `TYPESAFE_API_KEY` set only in tests to prove it is ignored.
- Specs (`cli-contract.md`, `core/cli-command-surface.md`), `prd.md`, and `design.md` match the new contract. Earlier checked items in `implement.md` retain historical wording, but the later revision entry records the final config-key behavior.
- Tests are meaningful, not weakened: per-key trim/non-string no-leak/default/disabled tests in `jev_config_test.go`, user-config file loading test, CLI config-key/auth/no-auth/missing-key/invalid-config/project-ignored cases. Verified by inspection against the reported green gates at this HEAD (`go test ./...` 3146 passed / 11 packages; gofmt/vet/golangci/specs check/diff check clean; isolated Magpie smoke config-key accepted and env-only missing_credentials). This round did not re-run the full suite.
- This round appended only this review file; no code, test, spec, or task-artifact edits.

### Round 3 — 2026-12-24
Diff: `git diff origin/main...HEAD` (branch `feat/12-20-jev-workflow-decisions`, HEAD `a6522b3c`, merge-base `f961879f`) — 45 files; production code unchanged since Round 2 (`ad19564d`)
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: none

Notes:
- Fresh check of all open/fixed items: previous rounds recorded no findings, so none to verify.
- Re-read `prd.md`, `design.md`, `implement.md` and every `check.jsonl` spec (`cli-command-surface.md`, `storage-guidelines.md`, `error-handling.md`). All five `decide` subcommands read user-global `~/.specrune/config.yaml` only, validate flags before `requireRepo`, enforce the 16 KiB / 8 KiB per-side / total limits and UTF-8/non-blank rules, and use the correct fixed pack/model/labels and thresholds.
- Verified outcome logic: `probabilities[choice] >= threshold` is the only acceptance gate (`confidence` only recorded); `insufficient_evidence` forces `escalated` even above threshold for E/G and for either question of B/D; multi-question B/D expose `suggestions` only on overall `accepted`, while `answers` remain diagnostic; request-route context conflict and threshold boundary are handled as designed.
- Verified API-key handling: `api_key` is read only from the user-global block after `enabled:true`, trimmed, non-string is `invalid_config` without value echo; empty key with default `api_key_required:true` yields `missing_credentials` with zero network/audit; explicit `false` omits Authorization; non-empty key is sent only as Bearer and never enters output or audit. `TYPESAFE_API_KEY` is ignored.
- Verified failure/audit paths: single POST, no redirects, 64 KiB response cap, timeout/network/HTTP/too-large/invalid-response map to distinct fallback reasons; every actual request writes an atomic `.specrune/.state/decisions/<UTC>-<16hex>.json` before output, with input digests only (or left/right digests for spec-conflict) and no excerpt/key/Authorization; audit write failure returns `fallback/audit_error`, `audited:false`, and clears all suggestions.
- Verified tests: `decide_test.go`, `decide_followup_test.go`, `decide_dg_test.go`, `decide_compat_test.go`, `jev/*_test.go`, `jev_config*_test.go`, `user_config_test.go` cover boundaries, invalid inputs/zero side effects, project-config ignored, global config/key/auth, provider alias, multi-question gating, audit privacy/atomicity/failure, text vs JSON, and exit codes 0/1/2. Three `specrune-next/SKILL.md` copies are byte-identical (SHA-256 28eb702e…).
- Ran at HEAD a6522b3c: `cd core; go test ./... -count=1 -timeout 15m` → 3146 passed in 11 packages; focused `go test ./internal/jev -count=1`, `go test ./internal/cli -run 'TestDecide' -count=1`, `go test ./internal/specrune -run 'TestJev|TestLoadUserConfig|TestUserConfig' -count=1` all ok; `gofmt -l .` empty; `go vet ./...` exit 0; `golangci-lint run ./...` 0 issues; `go run ./cmd/specrune specs --check` pass (57 files / 791.7 KB / 11443 lines / 87 examples); `git diff --check` exit 0.
- Non-blocking nit (no fix required): `decideHelpRequested` (`core/internal/cli/decide.go:123-136`) scans every token for `help`/`-h`/`--help`, so a file literally named `help` passed as `--text-file help` (or a value equal to `-h`/`--help`) prints help and exits 0 instead of reading the file; `cmdTask` (`core/internal/cli/task.go:31-33`) restricts the bare-`help` shortcut to the sole raw argument. Low-impact edge case, not required by PRD/spec; deferred.
- This round appended only this review file; no code, spec, test, or task-artifact edits.
