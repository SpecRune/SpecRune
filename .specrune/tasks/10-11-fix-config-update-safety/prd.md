# 修复 update/init 覆盖用户配置与基线污染

## 目标

消除两条静默数据丢失路径，并修复一个恒假的迁移分支：

1. `specrune update` 用出厂模板覆盖混合所有权文件（`.claude/settings.json` / `.pi/settings.json`）里的用户键；
2. 重跑 init 时，跳过分支把用户改动后的磁盘内容记成哈希基线，让后续 update 把它判为 auto-update 静默覆盖；
3. rename-dir 迁移的「目标已是当前模板」分支因传 `nil` 恒假，永远走「删目标、搬源」。

## 确认事实（2026-10-10 审计，含动态复现）

- `core/internal/trellis/managedpaths.go:103-133` `UpdateTemplateSet`：codex hooks 有 `CodexHooksUpdateTemplate`（`codexplatform_install.go:75`）逐组合并；cc/pi 的 settings.json 直接进 `out`，内容是纯净的 `SettingsJSON()`。
- 后果链路：init 把用户键与我们的键合并后写出（`mergeClaudeSettings` `ccplatform_install.go:111` / `mergePiSettings` `piplatform_install.go:104`），清单基线 = 合并后内容；update 时 `AnalyzeChanges` 里 `existing`≠`newContent`（纯净模板）而 `stored == current` → 判 AutoUpdate → 用户键被冲掉。已在临时工程端到端复现。
- 跳过分支：cc/pi/oc/assets 四个安装器在「文件已存在且非 force」时无条件 `recorder.Record(rel)`（`ccplatform_install.go:38`、`piplatform_install.go:45`、`ocplatform_install.go:41`、`assets_install.go:31`）；`InitializeHashes`（`templatehash.go`，调用点 `scaffold.go:1142-1145`，`Merge: !isFirstInit`）随即对 TrackedPaths 重读磁盘写哈希 → 用户改过的生成文件在重跑 init 后基线被替换成改动版，update 判 auto-update 静默覆盖。已在临时副本复现。
- codex 安装器有 `owned || hash==template` 防护（`codexplatform_install.go:24-30`），但 `owned` 为真且用户改过时仍会重记哈希，同一条污染路径存在。
- `core/internal/trellis/updater.go:848-857` `applyRenameDir`：`dirMatchesCurrentTemplates(cwd, item.To, nil)` 恒 false；`ExecuteMigrations`（`updater.go:766`）手里有 `templates` 但没往下传，注释声称的「目标已持有当前版本内容 → 删源保目标」永不执行。

## 需求

1. **update 目标合并**：`UpdateTemplateSet` 对 `.claude/settings.json` 与 `.pi/settings.json` 计算目标内容时，必须基于**当前磁盘内容**与最新默认做合并（保留用户键、刷新我方键），语义对齐 `CodexHooksUpdateTemplate`：目标 = merge(当前磁盘)。合并结果的字节形态必须与 init 写出的形态一致（`json.MarshalIndent` 两空格 + 结尾换行），否则「无变化」会误判成差量。无法合并（JSON 非法/结构不可控）时不得把该路径放进模板集：update 不写它，磁盘保持原样。
2. **认领/基线门禁**：所有安装器（cc / pi / oc / assets / codex）的跳过分支（含混合所有权文件合并失败后的跳过）只在「磁盘内容与本次模板逐字节一致」时 `recorder.Record`；否则不认领、不刷基线（已有清单条目由 `InitializeHashes` 的 Merge 保留旧基线）。
3. **迁移分支**：`ExecuteMigrations` 把真实 `templates` 传给 `applyRenameDir`，令「目标目录内容 == 当前模板集合 → 删源保目标」路径生效；无模板集可用时仍走保守路径。
4. **测试**：三条各有回归测试；现有套件不回归（按新语义修正锁错误的既有断言）。

## 验收标准（可复核）

- [ ] 新增测试（trellis 包）：settings.json 含用户键时，`UpdateTemplateSet` 产出的目标内容仍含用户键（cc 与 pi 各一例）。
- [ ] 新增测试：init → 用户修改某个生成文件（如 `.claude/agents/specrune-implement.md`）→ 重跑 init → update 判 Conflict，且磁盘内容保持用户的改动；清单基线未被污染（不是改动后的哈希）。
- [ ] 新增测试：rename-dir 迁移在目标目录已是当前模板内容时保留目标、删除源（与 `lifecycle_test.go:836` 现有 ExecuteMigrations 用例同处）。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue。
- [ ] 端到端复核：临时目录预置用户 settings.json → init → update --yes → 用户键仍在、我方 hooks 仍生效。

## 不在范围

- uninstall/ablate 的所有权清理语义（另见 `10-11-fix-task-lifecycle`）
- 哈希清单文件格式变更
- codex hooks 合并策略本身的再设计（只收敛其认领门禁）

## 开放问题

（无）
