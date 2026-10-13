# 修复 session record 元数据接线与收尾顺序

## Goal

修三个空 frontmatter 字段的根因：platform 接线断开（CLI 已解析却丢弃）、task 因 archive 早于 record 而失联、OpenCode 下 session 身份读不到票据。每项一个失败测试，验收=新记录三字段非空。

## Confirmed Facts

### platform：接线断了，不是缺数据

- `cmdSessionRecord`（`core/internal/cli/session.go:279`）解析出 platform 后用 `_` 丢弃：
  `_, contextKey, err := a.session(flags)`。
- `ipc.SessionRecordParams`（`core/internal/ipc/methods.go:32`）**没有 `Platform` 字段**，
  平台信息在 CLI 边界就被截断。
- `AddSession` 于是自己重算 `Platform: DetectPlatform()`（`core/internal/trellis/session.go:770`），
  而 `DetectPlatform()`（`platform.go:46`）只认 `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM` /
  `*_PROJECT_DIR` / 可执行文件路径。在 OpenCode bash 里三者皆无 → 返回空串。
- 平台信息**本来就在手上**：`ResolveSessionFor`（`platform.go:108`）会调
  `platformFromContextKey()`（`platform.go:165`）把 `opencode_ses_…` 前缀反推成 `opencode`，
  算出来后被 `_` 丢掉。
- 磁盘证据：`.specrune/sessions/20261011T150244-f0aa.md` 里
  `session: opencode_ses_ed9ea9a30ffe8tl8cxChG69v0f` 有值而 `platform:` 为空——
  contextKey 在手，platform 却没写。
- 66/66 条记录的 `platform` 全空，含有 contextKey 的最新那条。

### task：archive 抢在 record 前面

- finish-work 顺序是 Step 3 `task finish` + `task archive` → Step 4 `session record`
  （`core/internal/trellis/assets/commands/finish-work.md:62,77`）。
- archive 的语义包含**清掉指向该任务的会话指针**（`core/internal/trellis/store.go:891`、
  finish-work.md:68「clears session pointers aimed at it」）。
- `AddSession` 用 `ResolveActiveTaskFull` 解析活跃任务（`session.go:728`）；跑到时指针
  已被 archive 清掉 → `task:` 空。
- 时间线吻合：带 `legacy_source` 的迁移记录 `task` 全有值（迁移时从 journal 抄的）；
  2026-10-08 之后自己写的 8 条**全空**。切换点正是新收尾顺序落地那天。

### session：真·缺数据 + 次级结构缺口

- `sessionRecordIdentity()`（`sessionrecord.go:296`）只认 `--context-key` 与
  `TRELLIS_CONTEXT_ID` 环境变量。
- Pi 扩展会往 bash 命令注入 `TRELLIS_CONTEXT_ID`
  （`core/internal/trellis/piplatform/extension.ts:1449`），故 Pi 上通。
- OpenCode 插件不注入该变量，走 shell-tickets 机制；但票据通道要求 `TicketCommand`
  非空且在白名单内（`active.go:546`），白名单 `TaskSessionCommands` 只有
  `start/current/finish`（`active.go:76`）。
- `cmdSessionRecord` 用的是 `a.session(flags)`（不带票据参数），**结构上读不到票据**。
- 65/66 条 `session` 为空；最新那条有值说明显式传了 `--context-key`。

## Requirements

1. **platform 走已解析值**：把 CLI 边界解析出的 platform 顺着
   `SessionRecordParams` 传进 `AddSession`，`AddSession` 不再自行 `DetectPlatform()`。
   保留 `DetectPlatform()` 作为解析不出时的兜底（`ResolveSessionFor` 已经内建
   `platformFromContextKey` 兜底，落到 `AddSession` 侧时仍需能独立工作）。
2. **task 在 record 时仍可解析**：finish-work 把 `session record` 提到 `task archive`
   **之前**，让记录写入时活跃任务指针尚在。
3. **OpenCode 下 session 可解析**：`session record` 能读到 shell 票据。

## Acceptance Criteria

- [ ] `session record` 写出的记录 `platform` 非空，且值等于已解析的平台
      （给定 `--context-key opencode_ses_x`，`platform: opencode`）
- [ ] `AddSession` 不再无条件覆盖调用方传入的 platform
- [ ] finish-work 模板顺序为 record → archive，且 `.pi` / `.opencode` 落位同步
- [ ] 按 finish-work 新顺序走一遍，新记录 `task` 非空
- [ ] `session record` 在存在有效票据时能解析出 contextKey（票据白名单含该命令）
- [ ] `go build ./...` / `go test ./...` 全过
- [ ] 改动模板后模板指纹已刷新（`specrune` 自带校验过）
- [ ] 未回填历史记录（record-contract 明确「无回填」）

## Out of Scope

- 历史记录回填：`req:sessions-memory#journal-to-session-conversion` 的迁移语义是逐字
  保留既有数据，不改既有记录。
- `status` 在 2 条迁移记录里为空：journal 迁移的历史遗留，不影响新写入。
- `developer` / `branch` / `created` / `schema` 已正常，不动。
- 猜测式平台兜底（`DetectPlatform` 明示「认不出来就返回空串」，猜错代价高于承认不知道）。

## Open Questions

- 无。三个成因已逐一在代码与磁盘数据上定位，改法均为源头修复。