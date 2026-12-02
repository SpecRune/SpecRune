# 评审台账走 issue/PR 评论

## Goal

在线模式（issue 是正文权威）下，任务的评审台账目前只能落在本地 `review.md`，云端 issue 与 PR 里看不到任何评审痕迹。补上评论通道：

- 评审台账按「一轮一条评论」推到云端，与 `review.md` 的 append-only 结构同构。
- 有 PR/MR 就发在 PR 上，否则发在 issue 上。
- 只留言，不提交 review 状态（不以用户 token 冒充批准，也不在 PR 上留「先拒后批」的噪声轨迹）。
- `review.md` 仍是唯一权威：评审轮只写本地文件，联网推送是主会话的独立动作，不破坏 review skill 的绿灯规则。

## Confirmed Facts

- `core/internal/specrune/taskdoc.go:18-24` 只有 `DocPRD` / `DocDesign` / `DocImplement` 三个分节，`DocNames` 同时是注入候选表——把评审台账塞进 body 分节会污染 implement/check 子代理的上下文。
- `.specrune/tasks/archive/2026-12/11-30-external-task-tracker/design.md:86` 明确否决过「改用评论 API」：三个平台语义不一。本次只做「加一条评论 / 列评论」这一最小交集，不需要对齐三套评论模型。
- `core/internal/tracker/tracker.go` 的 `Platform` 接口只有 `Name/Probe/Get/Create/Update`，无评论能力。
- `meta.tracker` 形如 `github:owner/repo#123`（`Reference.String()`），`pr_url` 在在线模式记 issue URL，不再是 PR 专用（`.specrune/spec/` 已记）。
- 平台差异（已核实官方文档）：GitHub issue 与 PR 共用 comments 端点 `POST /repos/{owner}/{repo}/issues/{number}/comments`（PR 就是 issue）；GitLab 分别走 `/projects/:id/issues/:iid/notes` 与 `/merge_requests/:iid/notes`；Azure DevOps work item 评论走 `POST /{org}/{project}/_apis/wit/workItems/{id}/comments?api-version=7.0-preview.3`，PR 无评论端点（只有 reviewers/votes 与 threads）。
- review skill（`.agents/skills/specrune-review/SKILL.md:117`）规定每轮唯一允许的写操作是 `review.md`；联网推送必须由主会话发起。

## Requirements

1. **评论能力**：`tracker.Platform` 增加「加评论」与「列评论」；GitHub（issue/PR 同一端点）、GitLab（issue 与 MR 两个端点）、Azure DevOps（work item comments）各自实现。
2. **PR 优先**：任务 meta 记了 PR 号就发 PR 评论，否则发 issue 评论；PR 记录方式与 `meta.tracker` 同形（`platform:owner/project#number` + 单独键区分类型）。
3. **CLI**：`specrune task tracker comment <任务> [<文件>] [--pr <号码>|--issue] [--list] [--json]`；正文从文件或 stdin 读；`--list` 打印已有评论（作者/时间/正文）。
4. **只留言**：不实现 `REQUEST_CHANGES` / `APPROVE` 等 review 状态提交。
5. **本地权威**：推送不改 `review.md`，也不把评论内容写回任何本地文件。
6. **规格与技能同步**：`external-tracker.md` 补评论语义（PR 优先、只留言、append-only），review skill 补「收尾时把本轮结论推到云端」的一步。

## 交付物

| 文件 | 内容 |
| --- | --- |
| `core/internal/tracker/tracker.go` | `Platform.AddComment` / `ListComments`、`CommentRef` / `CommentInput` / `Comment` |
| `core/internal/tracker/github.go` | `POST/GET /repos/{o}/{r}/issues/{n}/comments`（issue 与 PR 同路径） |
| `core/internal/tracker/gitlab.go` | issue `notes` 与 merge_request `notes` 两条路径 |
| `core/internal/tracker/azure.go` | work item comments（`api-version=7.0-preview.3`） |
| `core/internal/cli/tracker.go` | `comment` 子命令、`link-pr` 子命令、`meta.pr_ref` 读写 |
| `.specrune/spec/external-tracker.md` | 评论语义（PR 优先、只留言、append-only） |
| `.agents/skills/specrune-review/SKILL.md` | 收尾时把本轮结论推到云端的一步 |

## 验收标准

- [x] `task tracker comment <任务> --list` 在三个平台上都能列出评论（httptest 覆盖）。
- [x] 给了 `--pr 12` 时请求打到 PR 端点；没给时打到 issue 端点（httptest 断言路径）。
- [x] GitHub 的 issue 与 PR 走同一路径，测试显式断言这一点。
- [x] 空正文是 UsageError，不发请求。
- [x] 未配置 tracker 时 `comment` 报明确错误，不静默成功。
- [x] `golangci-lint run ./...`、`go test ./internal/...` 全绿，`specrune specs --check` 通过。

## Open Questions

- 无。落点与 review 状态已定（PR 优先、只留言）。

## Out of Scope

- 不实现 review 状态提交（REQUEST_CHANGES / APPROVE）。
- 不把评论内容拉回本地（不做 pull）。
- 不支持 Azure DevOps PR 评论（平台无此端点）。
- 不改 `review.md` 的生成与校验规则。
