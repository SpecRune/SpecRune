# 修 pi 扩展的会话身份桥

## Goal

pi 扩展的 `getKey` 拿不到宿主会话 id，恒退化为 `pi_process_<pid>`，任务绑定按进程记、重启即丢。

## Confirmed Facts

- pi 1.6.1 的 `ExtensionContext` 没有 `sessionId` 字段（`docs/extensions.md` 全文无该字段）；会话 id 的唯一入口是 `ctx.sessionManager.getSessionId()`（`docs/extensions.md:1205`）。
- 扩展 `PiContext.sessionManager` 只声明了 `getHeader`，`getKey` 的 `lookup(ctx)` 依赖 `sessionId` / `session_id` 等字段名，在真宿主上全部落空。
- 实录：本仓库 `.specrune/.runtime/sessions/` 只有一条 `opencode_*` 文件；`.specrune/sessions/*.md` 里的 pi 记录 `session:` 全是 `pi_process_<pid>`。
- 退化的连锁：重启 pi 后会话文件换名 → `task current` 返回 `(无)` → `/specrune-next` 判成 `no_task` → 收尾技能不被唤起 → 已完成任务留在 `.specrune/tasks/` 未归档（11-25-trim-noise-comments 即此形态）。
- Go 侧 `platformFromContextKey`（`core/internal/specrune/platform.go:162`）靠 `<platform>_` 前缀反推平台；`knownPlatforms` 已含 `pi`。故键必须是 `pi_<sessionId>` 形态，裸 uuid 会让 platform 退化成 `session`。
- `task finish` 只标 completed 并保留绑定，`task archive` 是 `specrune-finish-work` 的显式步骤——「没自动归档」是该技能未被唤起的结果，不是归档机制缺失。
- 两个安装副本必须逐字一致：`.pi/extensions/specrune/index.ts` 与 `plugins/pi/src/extension.ts`（`core/internal/specrune/agents_consistency_test.go:452` 钉住）。
- 现有行为级 harness 的假宿主 `piHost` 自带 `sessionId: "s1"`（`core/internal/cli/testdata/e2e/bridge_parity.mjs:220`），掩盖了真宿主缺该字段这一事实。

## Requirements

- `getKey` 增加宿主权威通道：`ctx.sessionManager.getSessionId()`，取到的值加 `pi_` 前缀后返回。
- 宿主权威通道排在 event / ctx 字段查找之前——宿主直接给的身份比字段名猜测可靠，且不能再被事件载荷里的同名字段悄悄绕过。
- 读会话 id 抛错时按无身份继续（不阻断本轮），并留下警告：与 `isChildSession` 的「宁漏不误」同一取向。
- 无身份时仍显式退化为 `pi_process_<pid>`，不猜、不扫会话目录。
- 行为级 harness 的假宿主去掉 `sessionId` 字段，改由 `sessionManager.getSessionId()` 提供；新增帧级断言：桥收到的 `contextKey` 是 `pi_<sessionId>` 而不是 `pi_process_<pid>`。
- 文本守护断言钉住 `getSessionId` 与 `pi_` 前缀，防止将来误删。

## Acceptance Criteria

- [ ] `cd core && go test ./internal/cli/ -run 'TestPiExtension' -v` 全绿（含新增断言）
- [ ] `cd core && go test ./internal/cli/ -run 'TestInjectionBridgeParityE2E' -v` 全绿（含新增 sessionkey 场景）
- [ ] `go test ./...` 全绿（含 `TestAgentInstallCopiesMatchPluginSources`，即两份安装副本一致）
- [ ] `plugins/pi` 下 `node --test` 全绿
- [ ] 新会话里 `specrune task current` 能在 pi 重启后仍指向同一任务（手工验证：会话文件名从 `pi_process_*` 变为 `pi_<uuid>`）

## Out of Scope

- 自动归档：`task finish` 后的 `task archive` 仍是显式步骤，本次不改归档时机。
- Go 侧 `envSessionKeys` 新增 pi 条目：`PI_SESSION_ID` 只在 pi 的 shell 工具子进程里存在，扩展进程侧读不到，加了也不生效。
- `pi_process_<pid>` legacy 会话文件的迁移（一次性、无害残留）。

## Open Questions

- 无
