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
