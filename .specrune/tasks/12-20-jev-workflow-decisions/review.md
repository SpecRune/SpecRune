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
