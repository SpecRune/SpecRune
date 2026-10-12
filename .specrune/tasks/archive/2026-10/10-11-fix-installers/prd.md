# 修复安装器对畸形配置的崩溃

## 目标

1. 消除两处残留的单值类型断言 panic（uninstall / import 流在畸形数组元素上崩溃）：`scrub_claude.go:43`、`legacycleanup.go:182`；
2. 统一 cc 合并内核对「非数组结构」的处置：当前把用户的畸形值**替换**成我方分组（销毁用户内容），pi/codex 都是**拒绝整文件**——cc 对齐为拒绝并给出可执行指引；
3. 补齐对抗性测试：对装配/擦除入口喂畸形 JSON（非对象数组元素、非数组事件值、null、字符串），不得 panic、不得改写用户结构。

## 确认事实（2026-10-10 审计 + 2026-10-11 复核）

- `core/internal/trellis/scrub_claude.go:43`：`cmd, _ := e.(map[string]any)["command"].(string)` —— `e.(map[string]any)` 是单值断言，数组里出现非对象元素（`[null]`、`["str"]`）时 panic；uninstall 擦除路径可触发。
- `core/internal/trellis/legacycleanup.go:182`：同形（import 的老装配清理 `pruneLegacyClaudeSettings`）。Task 1 的 check 报告点名为同类残留。
- `codexplatform_install.go:175` 的单值断言（`expected[0].(map[string]any)`）由**自身生成**的数据保证安全——复核结论：不动。
- `ScrubPiSettings`（`managedremoval.go:162-215`）、`ScrubCodexHooks`（:218-249）、`isSpecRuneCodexHook` / `isSpecRuneCodexCommand` / `withoutSpecRuneCodexCommands`（`codexplatform_install.go:205-241`）已全量复核：comma-ok / 非我方分组原值返回，安全，不在改动面。
- cc 合并内核（Task 1 抽出）：`ensureHookEntry`（`ccplatform_install.go:270-274`）对「事件值存在但非数组」走 `groups = []any{}` → 用我方分组**替换**用户值；分组内 `hooks` 键存在但非数组（:308-311）同样被替换为空数组。`mergeClaudeSettingsDoc`（:173）的 ok 通道目前只覆盖 hooks/env 非对象。
- 对照语义：pi 的 `mergePiSettingsDoc`（extensions/prompts 非数组 → 拒绝整文件）与 codex 的 `CodexHooksUpdateTemplate`（事件非数组 → 拒绝整文件）已是「拒绝」；三平台判据不一致（Task 1 check 报告 F5）。
- 既有文案模式（统一目标形态）：`mergeClaudeSettingsDoc:176-186`「…不是对象，已保留原文件未改动；请手工…」。

## 需求

1. `ScrubClaudeSettings` 与 `pruneLegacyClaudeSettings` 的内层数组遍历改 comma-ok；非对象元素按「不是我们的条目」**保留**（不摘、不改写）。
2. cc 合并内核统一「结构不可控 → 拒绝整文件」：
   - `ensureHookEntry` 对「存在且非 nil 且非数组」的事件值返回不可合并；
   - 分组内 `hooks` 键「存在且非 nil 且非数组」同样不可合并（缺失/nil 仍按创建处理）；
   - `mergeClaudeSettingsDoc` 传播 ok=false，备注指名事件/键并给出可执行指引；写盘包装与 update 路径保持「原文件逐字节不动」。
3. 对抗性测试（表驱动）：覆盖 `mergeClaudeSettings` / `ClaudeSettingsUpdateTemplate`、`ScrubClaudeSettings`、`ScrubPiSettings`、`ScrubCodexHooks`、`pruneLegacyClaudeSettings`；输入矩阵含 `[null]`、`["str"]`、`[42]`、事件值为字符串/数字/对象、分组 hooks 非数组、我方条目与畸形元素同数组。
4. 现有测试不回归。

## 验收标准（可复核）

- [ ] `ScrubClaudeSettings` 对 `{"hooks":{"SessionStart":[null,"x",{"hooks":[null]}]}}` 不 panic，且 `null`、`"x"`、`{"hooks":[null]}` 原样保留。
- [ ] `pruneLegacyClaudeSettings` 对同形文档不 panic，非老条目元素保留。
- [ ] `ClaudeSettingsUpdateTemplate("{\"hooks\":{\"SessionStart\":\"oops\"}}")` 返回 ok=false 且内容原样；`mergeClaudeSettings` 对同形文件保留原文，备注含事件名与指引。
- [ ] 分组内 hooks 非数组（`[{"matcher":"startup","hooks":"oops"}]`）→ ok=false、文件原样。
- [ ] 良构文档行为不变：我方条目照常补齐/摘除；既有 cc/pi/codex 测试全绿。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue。

## 不在范围

- `codexplatform_install.go:175`（复核安全，不动）
- pi/codex 的拒绝语义本身（保持现状，只把 cc 对齐）
- 卸载计划其它路径

## 开放问题

（无）
