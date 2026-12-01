---
status: VERIFIED
sources:
  - path: https://github.com/mattpocock/skills/blob/main/skills/in-progress/software-factory/SKILL.md
  - path: https://github.com/mattpocock/skills/blob/main/skills/in-progress/software-factory/TICKET-TRACKERS.md
  - path: https://github.com/mattpocock/skills/blob/main/skills/in-progress/software-factory/GIT-HOSTS.md
  - path: https://docs.github.com/en/rest/issues/issues
  - path: https://docs.gitlab.com/ee/api/issues.html
  - path: https://learn.microsoft.com/en-us/rest/api/azure/devops/wit/work-items/create?view=azure-devops-rest-7.1
  - path: https://learn.microsoft.com/en-us/rest/api/azure/devops/wit/work-items/update?view=azure-devops-rest-7.1
  - path: core/internal/specrune/task.go
    lines: 28-83, 150-200
  - path: core/internal/specrune/ops.go
    lines: 160-176
  - path: core/internal/specrune/paths.go
    lines: 52-58
  - path: core/internal/cli/upgrade.go
    lines: 1-60
  - path: core/internal/cli/task.go
    lines: 40-84, 1660-1676
  - path: .specrune/config.yaml
    lines: 1-200
revision: 1a7dd2eb48c27b69bdac685210f68278fd025727
---

# 外部任务追踪平台集成 —— 调研

## 1. mattpocock/skills 的机制（软件工厂的 ticket-tracker 槽位）

`skills/in-progress/software-factory/SKILL.md` 把软件工厂定义为「转机 ticket / PR / 日程为 merged code 的 agent 系统」。工厂由三个要素组成：

- **Task / Run / Runner**：Task 是工厂要做的东西（一个 issue/ticket），Run 是一次把 task 做完的尝试，Runner 是执行 Run 的执行体。
- **Services（服务）**：`ticket tracker`、`git host`、`orchestrator`、`observability platform` —— 工厂的其余部分。
- 软件工厂**不绑定**任何一种服务；换服务 = 换工厂。

`TICKET-TRACKERS.md` 是槽位的 survey，共 6 种类型：

| # | 类型 | 代表 | 关键点 |
|---|------|------|--------|
| 1 | Repo-native tracker（仓内文件） | Beads / Backlog.md | 票据就是仓内文件；SpecRune 当前模型 |
| 2 | Git-host tracker（默认） | GitHub Issues / GitLab Issues / Forgejo | 标签是可靠路由；按 assignee 指派 agent；仓内工作流天然集成 |
| 3 | Agent-native dev tracker | Linear / Jira / Shortcut / YouTrack | 状态/流程一等公民；agent 是 app 用户；可在 ticket 里执行、留痕 |
| 4 | OSS dev tracker | Plane / Huly / OpenProject | 自建、自托管、可审计 |
| 5 | General work tool | Notion / Asana / ClickUp / Trello | 任务是表单；质量/流程弱 |
| 6 | Build-your-own | Airtable 等 | 自建库 |

`TICKET-TRACKERS.md` 给出的调研问题：**触发**（什么让 agent 去做？）、**路由**（谁/什么来做？）、**线程**（ticket 里的对话能被 agent 读写吗？）、**身份**（agent 是一等用户吗？）、**原生 agent**（tracker 能自带 agent 吗？）、**出站**（agent 能给外部工具发信吗？）、**托管**（谁来运维？）。

gotchas：GitHub `GITHUB_TOKEN` 触发不了新的 workflow run（要用 GitHub App token）；agent 常只在被指派时读票据；agent webhook 期待快速 ack；general work tool 会批量/延迟 webhook。

`GIT-HOSTS.md` 给出 git host 的分类（GitHub/GitLab 是 all-in-one；Bitbucket/Azure DevOps/AWS CodeCommit 是 suite —— tracker 是兄弟产品，用链接/webhook 串联；Forgejo/Gitea/GHES 是 self-hosted）。对 SpecRune 的关键推论：**Azure DevOps 不提供 issues 面板作为 git host 的一部分** —— 它的 tracker 是独立的 Boards 产品；GitHub/GitLab 是 tracker 嵌在 git host 内。这决定了 Azure DevOps 需要「两个 event stream + 链接」。

**对 SpecRune 的直接含义**：本地 md 任务 = 第 1 类（repo-native）；要加的能力 = 第 2 类（git-host tracker）+ 第 3 类（agent-native dev tracker）的子集 —— GitHub Issues、GitLab Issues、Azure DevOps Boards。这三者都是「issue/work item」+「状态」+「标题/正文」的 REST 资源，适合用同一套 trait 抽象。

## 2. 三个平台的 REST 能力（2026-11-30 查证）

### GitHub Issues（`GET/POST/PATCH /repos/{owner}/{repo}/issues`）

- `GET /repos/{owner}/{repo}/issues`：列表；支持 `state`（open/closed/all）、`labels`、`sort`（created/updated/comments/reactions）。PR 也是 issue（`pull_request` 键）。
- `POST /repos/{owner}/{repo}/issues`：创建；`title` 必填；可设 `body`、`status`（Backlog/Todo/In progress/In review —— preview 状态，仅 enrolled 账号）、`milestone`、`labels`、`assignees`、`type`、`parent_issue_id`。
- `GET /repos/{owner}/{repo}/issues/{issue_number}`：读取。
- `PATCH /repos/{owner}/{repo}/issues/{issue_number}`：更新；`state`（open/closed）、`state_reason`（completed/not_planned/duplicate/reopened）、`status`（Done/Not planned/Duplicate —— preview）、`title`、`body`、`labels`、`assignees`、`milestone`、`type`。
- Auth：`Authorization: Bearer <token>` + `Accept: application/vnd.github+json` + `X-GitHub-Api-Version: 2026-03-10`。
- Rate limit：per-identity（GITHUB_TOKEN 1,000/h；GitHub App 5,000/h）。
- **状态语义**：`state` 只有 open/closed（completed = state closed + state_reason completed）；`status` 是 preview 且只在 enrolled 账号可用 —— **不要把 status 作为核心同步信号**。

### GitLab Issues（`GET/POST/PUT /issues`、`/groups/:id/issues`、`/projects/:id/issues`）

- `GET /issues`：列表；支持 `labels`、`state`（opened/closed）、`milestone`、`priority`、`issue_type`（issue/incident/test_case/task）、`health_status`（Ultimate）、`weight`/`epic`/`iteration`（Premium+）。默认 20/page；keyset 或 offset pagination。
- `POST /issues`：创建；`title` 必填；可设 `description`、`labels`、`milestone_id`、`priority`、`assignee_id`、`state_event`（close/reopen —— 只用于动作，不用于创建）、`issue_type`。
- `PUT /issues/:iid`：更新（full update，非 PATCH）。
- Auth：`PRIVATE-TOKEN` header（personal access token）。
- **状态语义**：只有 opened/closed —— 没有一等公民的 in-progress。

### Azure DevOps Boards（work items）

- Create：`POST https://dev.azure.com/{organization}/{project}/_apis/wit/workitems/${type}?api-version=7.1`，body 是 **JSON Patch Document**（`application/json-patch+json`），ops 如 `{op:"add", path:"/fields/System.Title", value:"..."}`。`${type}` 是 work item type（Task/Bug/User Story/Epic/Feature 等）。
- Get：`GET .../_apis/wit/workitems/{id}?api-version=7.1`。
- Update：`PATCH .../_apis/wit/workitems/{id}?api-version=7.1`，body 同样是 JSON Patch（`replace` / `add` / `remove` / `move` / `copy` / `test`），例如 `{op:"replace", path:"/fields/System.State", value:"In Progress"}`。可设 `bypassRules`、`suppressNotifications`、`validateOnly`、`$expand`。
- Auth：PAT（`vso.work_write` scope）或 OAuth2（`accessCode` flow）。
- WorkItem shape：`id`、`rev`、`fields`（`System.Title`、`System.State`、`System.AreaPath`、`System.IterationPath`、`System.AssignedTo`、`System.CreatedDate/By` 等）、`_links.html.href`（web URL）、`url`。
- **状态语义**：`System.State` 是自由字符串，值依赖 process（Agile/Scrum/CMMI 等）—— 不是一等枚举。**状态映射必须按 process 配置**（或退化为「state 只在平台侧维护，本地不强制同步」）。

### 三平台共性的设计约束

1. **状态映射不可通用**：GitHub 只有 open/closed（status preview）；GitLab 只有 opened/closed；Azure 是自由字符串。SpecRune 的 `planning / in_progress / completed / canceled` 无法在不丢信息的情况下映射。
2. **所有平台都用 REST + 标准 HTTP**：`net/http` 即可，无需新依赖（与 upgrade.go 的 stdlib 风格一致）。
3. **所有平台的「web URL」都在响应里**（GitHub `html_url`、GitLab `web_url`、Azure `_links.html.href`）—— 可写入 `meta` 做一行展示。
4. **Token 通过 env 或配置读取**，绝不入库。

## 3. SpecRune 现状（本次任务的代码事实）

- **Task 模型**（`core/internal/specrune/task.go:28-83`）：状态白名单 `[planning, in_progress, completed, canceled]`；`IsTerminalStatus` = completed/done；`IsUnboundStatus` = canceled（写后解绑会话指针）；`IsActiveTask` = 非 terminal 且非 unbound。`done` 已被废弃（读侧仍兼容）。
- **TaskInfo**（`task.go:150-200`）：`Raw` 保留完整原始 map；`Meta()` 返回 `meta` map（`task.go:172-176`）；`Status`、`Title`、`Assignee`、`Priority`、`Parent`、`Package`、`Children`、`DependsOn`、`DecomposeReason`。
- **Task JSON 结构**（`paths.go:52-58` + `task.json`）：`id`、`name`、`title`、`description`、`status`、`dev_type`、`scope`、`package`、`priority`、`creator`、`assignee`、`createdAt`、`completedAt`、`branch`、`base_branch`、`worktree_path`、`commit`、`pr_url`、`subtasks`、`children`、`parent`、`depends_on`、`decompose_reason`、`relatedFiles`、`notes`、`meta`。
- **`meta` 是自定义键值槽位**（`ops.go:167-176`）：`SetTaskMeta(taskDir, key, value)` 只支持字符串值。这是 tracker 链接的**自然存储位**（如 `meta.tracker` = `github:owner/repo#123`）。
- **CLI 结构**（`core/internal/cli/task.go:40-84`）：`task` 子命令用手写 switch 分发；`set-meta` 已存在（`task.go:1674`）；`set-status` 已存在。新 tracker 命令可挂在 `task.go` 里加 `case "tracker"`。
- **配置**（`.specrune/config.yaml`）：顶层键，注释友好的默认值；`hooks` 是 fail-open 的生命周期钩子（`after_create`/`after_start`/`after_finish`/`after_archive`），`TASK_JSON_PATH` env。tracker 配置可挂在 `external_tracker:` 顶层键下。
- **HTTP 模式**（`core/internal/cli/upgrade.go:1-60`）：`upgradeDeps` 结构体收拢依赖（apiURL、client、token、exePath），生产路径由 `cmdUpgrade` 装配默认值，测试经 httptest 注入替身。这是**要复制**的模式。
- **任务目录约定**：`.specrune/tasks/<MM-DD-slug>/`，含 task.json + prd.md + implement.jsonl/check.jsonl + research/ + .dispatch/。

## 4. 结论与建议方向

**可做的最小切片**（不破坏现有行为）：

1. **新增 `external_tracker:` 配置段**（`.specrune/config.yaml`）：`type: github|gitlab|azure-devops`、`owner`/`project`、`token_env: GITHUB_TOKEN` 等。
2. **新增 `task.go` 里的 `tracker` 子命令族**（如 `specrune task tracker init|link|push|pull`）：
   - `init`：读配置 + 探测平台，写一条 tracker 记录（如 `meta.tracker = github:owner/repo#123`）。
   - `link <task> <url>`：把现有本地任务关联到已存在的外部 issue（写 `meta.tracker`）。
   - `push <task>`：把本地 task 状态推到外部平台（create/update issue，写 `meta.tracker` + `pr_url`）。
   - `pull <task>`：从外部平台读回 issue 状态，更新本地 `meta.tracker` 里的远端状态（只读，不改本地状态）。
3. **不做**：不自动创建子任务、不自动路由、不做 bidirectional sync —— 第一版只做显式 link/push/pull。
4. **状态映射**：GitHub/GitLab 的 `completed` → issue `state=closed`；`canceled` → `state=closed` + `state_reason=not_planned`（GitHub）或 `state=closed`（GitLab）；`planning`/`in_progress` → `open`。Azure DevOps 第一版不做状态同步（System.State 依赖 process），只做 link + push title/body。
5. **HTTP 层**：新建 `core/internal/tracker/` 包（或放 `core/internal/cli/tracker.go`），沿用 upgrade.go 的 `Deps` 模式 + httptest 测试。
6. **权限**：token 只从 env 读，绝不入 config 文件；config 只存 `token_env:` 的键名。

**风险**：
- GitHub issue `status` preview 状态不保证稳定 —— 不用作同步信号。
- Azure DevOps 需要用户自己知道 process 的状态名 —— 文档要写清楚。
- 本地 md 任务的「任务 = 文件」与「外部 issue = 网络资源」的身份不对称：task.json 的 `id` 是本地 slug，外部 issue 有自己的编号。建议 `meta.tracker` 存 `platform:owner/repo#number` 这样的复合标识，`pr_url` 存 web URL。
- 不做 bidirectional sync 是刻意的：任何自动同步都会引入循环（本地写→平台写→读回→本地写…），第一版只做显式命令。
