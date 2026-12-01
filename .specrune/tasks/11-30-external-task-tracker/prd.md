# 外部任务追踪平台集成

## Goal

让 SpecRune 可以把任务管理交给常见外部平台（GitHub Issues / GitLab Issues / Azure DevOps Boards 等）：本地任务与平台 issue/work item 关联并同步状态，配置驱动。

## Confirmed Facts

- mattpocock/skills 的 software-factory 把 ticket tracker 分成 6 类（repo-native / git-host / agent-native dev / OSS dev / general work tool / build-your-own）；SpecRune 当前是 repo-native（第 1 类）。要加的能力是 git-host tracker（第 2 类）+ agent-native 子集（第 3 类）。
- GitHub Issues / GitLab Issues / Azure DevOps Boards 都是 REST 资源，可用 stdlib net/http 实现；Azure DevOps 的 tracker 是独立的 Boards 产品（与 git host 分离），需链接串联。
- 三个平台的状态语义都不完整：GitHub 只有 open/closed（status preview 且 enrolled-only）；GitLab 只有 opened/closed；Azure 是自由字符串（依赖 process）。SpecRune 的 planning/in_progress/completed/canceled 不能一对一映射，第一版只做 link + push/pull 的状态最简映射。
- SpecRune 任务模型：task.json 含 status（planning/in_progress/completed/canceled）、meta（字符串键值槽位）、pr_url；meta 是 tracker 链接的自然存储位。CLI 用手写 switch 分发；upgrade.go 是 stdlib net/http + Deps 模式的参考。
- 现有 .specrune/config.yaml 顶层键结构：hooks（fail-open）、dispatch、context_injection、spec_check 等；external_tracker 可挂在顶层键下。

## Requirements

- R1：新增 `external_tracker:` 配置段（config.yaml）：`type: github|gitlab|azure-devops`、`owner`/`project`、`token_env: <env var name>`。token 只从 env 读，绝不写入 config。
- R2：新增 `specrune task tracker` 子命令族：`init` / `link <task> <url>` / `push <task>` / `pull <task>`。
  - `init`：读配置 + 探测平台可达性，写 meta.tracker 记录。
  - `link`：把已存在的本地任务关联到已存在的外部 issue（写 meta.tracker = platform:owner/repo#number，写 pr_url = web URL）。
  - `push`：把本地 task 状态推到外部平台（create 或 update issue；completed → closed / canceled → closed+not_planned；planning/in_progress → open）。
  - `pull`：从外部平台读回 issue 状态，更新本地 meta.tracker 里的远端状态（只读，不改本地 status）。
- R3：GitHub 和 GitLab 走 state open/closed 映射；Azure DevOps 第一版只做 link + push title/body（不做状态同步，System.State 依赖 process）。
- R4：所有平台用 stdlib net/http；测试用 httptest 注入替身（沿用 upgrade.go 的 Deps 模式）。
- R5：`meta.tracker` 存复合标识 `platform:owner/repo#number`；`pr_url` 存 web URL。
- R6：不做 bidirectional sync、不做子任务自动创建、不做状态转移校验 —— 显式命令，不自动跑。

## Acceptance Criteria

- [ ] `specrune task tracker init` 能读配置、探测平台、写 meta.tracker（mock 或真实 API 可验证）
- [ ] `specrune task tracker link <task> <url>` 能把本地任务关联到已存在的外部 issue
- [ ] `specrune task tracker push <task>` 能把本地状态推到外部平台（completed → closed；canceled → closed + not_planned；planning/in_progress → open）
- [ ] `specrune task tracker pull <task>` 能读回外部 issue 状态并写入 meta.tracker
- [ ] GitHub / GitLab / Azure DevOps 三个平台的代码路径都有 httptest 测试
- [ ] token 只从 env 读取，config 文件里不出现 token 值
- [ ] `meta.tracker` 存 `platform:owner/repo#number` 复合标识；`pr_url` 存 web URL
- [ ] 现有 task 子命令行为不变（不回归）

## Out of Scope

- Bidirectional sync（自动同步）
- 子任务自动创建 / 拆解
- 状态转移图校验
- Azure DevOps 的状态同步（依赖 process，需单独处理）
- GitHub issue status preview 状态（enrolled-only，不用作同步信号）
- MCP / 插件层集成（第一版只做 CLI）
- 多平台并行配置（只支持一个 type 一次）

## Open Questions

已决（2026-11-30 用户确认）：
- Q1：Azure DevOps 第一版不做状态同步（用户确认）；System.State 依赖 process，第一版只做 link + push title/body。
- Q2：meta.tracker 存 `platform:owner/repo#number`（GitHub/GitLab）或 `platform:org/project#id`（Azure）。
- Q3：`push` 创建新 issue 时，body = task description + PRD 路径链接（Markdown）。
- Q4：`pull` 读回远端状态后，写 `meta.tracker.remote_state` = 远端 state（open/closed），不改本地 status。
- Q5：不做独立 `tracker doctor` 子命令；`init` 内 probe + 写 meta.tracker，probe 失败则报错。
