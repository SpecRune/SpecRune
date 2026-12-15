# Review ledger

## Findings

（无）

## Rounds

### Round 1 — 2026-12-15
Diff: working tree vs HEAD
Reviewer: inline self-review（inline: weaker freshness）
Candidate: green
Verdict: green
New: none
Verified: none
Notes:
- 验收标准逐条核对：glab 来源（PAT/OAuth）与 `token_source` 为 `glab:<host>` 有假 `run` 覆盖；OAuth 过期触发 `glab api --hostname <host> user` 后重读令牌；GitLab OAuth 发 `Authorization: Bearer`、PAT 发 `PRIVATE-TOKEN`，`tracker.New` 拒绝非 GitLab 的 oauth；`--token-source glab` 平台校验、帮助文案、错误消息不含令牌均有测试。
- 验证命令：`go test ./internal/tracker/ -count=1`、`go test ./internal/cli/ -count=1`（261s 全绿）、`go vet`、`go build ./...`、`specrune specs --check`、`git diff --check`。
- Promote: none（凭据来源与鉴权头契约已直接写入 `.specrune/spec/external-tracker.md`）。
