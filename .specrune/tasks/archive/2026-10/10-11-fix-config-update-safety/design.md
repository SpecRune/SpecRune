# 设计：合并目标、认领门禁与迁移分支

（prd.md 是需求与验收依据；本文件是技术决策依据。）

## D1 update 对混合所有权文件的目标内容

- 目标函数形态（对齐 codex 的 `CodexHooksUpdateTemplate(current string) (string, bool)`）：
  - `ClaudeSettingsUpdateTemplate(current string) (string, bool)`
  - `PiSettingsUpdateTemplate(current string) (string, bool)`
  - `bool=false` 表示不可合并（非法 JSON / 结构不可控），调用方不得写出该路径。
- 语义：从 `current` 出发（`json.Unmarshal` 到 `map[string]any`），确保我方键：
  - cc：`hooks.SessionStart` 每个 `claudeSessionMatchers` 分组各含一条 `HookCommand`；`hooks.UserPromptSubmit` 含一条；`env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR` 仅在缺失时补。
  - pi：`extensions` 数组含 `ExtensionMount`（缺失时前插）；`ensurePromptsMount` 的挂载项缺失时补。
- 与 init 侧同源：把合并内核抽成共享函数（文档级 `doc` 进、`changed/ok` 出），`mergeClaudeSettings` / `mergePiSettings`（写盘包装）与 `UpdateTemplate*`（纯函数）都调用它，防止两处漂移。
- 序列化：`json.MarshalIndent(doc, "", "  ")` + 结尾 `"\n"`，与 init 写出字节一致（否则「无变化」会被判成差量）。
- `UpdateTemplateSet`（`managedpaths.go:103-133`）中：
  - `os.ReadFile` 成功 → 用 UpdateTemplate 合并；`ok=false` → `continue`（不进模板集，update 不写不删该路径）。
  - 读不到（文件不存在）→ 保持默认模板（update 侧按 New 处理，等价 init 的 created）。
- 分类行为推演（写成测试断言）：
  - 用户什么都没做、无需合并 → 目标 == 磁盘 → Unchanged（零写入）。
  - 我方模板升级 → 目标 != 磁盘且 stored==current → AutoUpdate（合并后写出，用户键保留）。
  - 用户改了自己的键（合并无需改动我方键）→ 目标 == 磁盘 → Unchanged。
  - 用户改坏了我方键所在结构（如 hooks 不是对象）→ 不可合并 → 该路径不进模板集。

## D2 认领门禁（跳过分支）

- 判据：`ComputeHash(磁盘内容) == ComputeHash(本次模板内容)` 才 `recorder.Record(rel)`；否则不认领、不刷基线。
- 覆盖范围：
  - `ccplatform_install.go` / `piplatform_install.go` / `ocplatform_install.go` / `assets_install.go` 的 writeGenerated 跳过分支；
  - `codexplatform_install.go:24-30` 的 `owned ||` 分句收敛为同一判据（`owned` 且内容被改动时不得重记哈希）；
  - 混合所有权文件（settings.json）安装路径的认领门禁（`ccplatform_install.go:79-94` / `piplatform_install.go:81-96` 当前为无条件 `recorder.Record`）：`action != "skipped" || note == ""` 才认领——即「我们写了它」（created/updated）或「磁盘已等于合并目标、无需改动」（skipped 且无 note）；结构不可控的跳过（skipped 且 note 非空，含非法 JSON）不得认领。取舍：未被认领的存量文件不参与 uninstall 擦除（本次也未被我方写入）；此前已记录过的旧清单条目由 Merge 保留。
- 不变量（测试锁定）：重跑 init 后 `hashes[rel]` 要么不存在，要么等于「我们上次写出的内容」的哈希；绝不等于用户改动后的内容。
- 机制说明：`InitializeHashes(Merge=true)`（`scaffold.go:1142-1145`）保留未认领路径的既有清单条目，这就是「保留旧基线」；不要绕开它去手工补哈希。
- 注释同步修订：放弃「跳过的也要认领」的绝对表述，写明条件。

## D3 迁移 rename-dir

- `applyRenameDir(cwd string, item MigrationItem, templates map[string]string) error`；`ExecuteMigrations`（`updater.go:766`）把已有 `templates` 透传。
- 语义保持：`dirMatchesCurrentTemplates(cwd, item.To, templates)` 为真 → `os.RemoveAll(oldPath)` 并清理旧前缀哈希（目标已是当前模板内容，删源保目标）；否则先 `os.RemoveAll(newPath)` 再 `os.Rename(oldPath, newPath)`。
- 空 / nil 模板集 → 判定 false，走保守路径（现状）；现有调用点的期望不变。

## 测试落点

- `ccplatform_install_test.go`、`piplatform_install_test.go`：跳过门禁（改过不认领 / 未改认领）与 UpdateTemplate 合并用例。
- `lifecycle_test.go`（或 updater 相邻测试）：re-init 后 update 对用户改动文件的分类与磁盘内容不变断言。
- 迁移测试：rename-dir 目标为当前模板时删源保目标（与现有 `TestExecuteMigrations*` 同处）。
- 全量：`cd core && go test ./...`；`golangci-lint run ./...`。

## 备选方案

（否决了哪些做法 + 为什么）

1. **update 把混合所有权文件整体跳过（不进模板集）** —— 否决：我方 hooks/env 的升级（新增 matcher、调超时等）就永远不会传播，用户得手工对比；codex hooks 已用「合并目标」解决同类问题，复用保持一致性。
2. **在 `AnalyzeChanges` 里对 settings.json 特判（不看哈希、永远冲突）** —— 否决：把策略散落进分类器，且用户未动过文件时每次更新都会看到假冲突；合并目标在源头消除差量，Unchanged / AutoUpdate / Conflict 三态自然成立。
3. **重跑 init 对所有跳过文件都不认领** —— 否决：无主但逐字节等于模板的存量文件（清单丢失场景）会失去所有权，uninstall 与 update 都看不见它；「内容匹配才认领」同时覆盖该场景。
4. **codex 保留 `owned ||` 分句、其余安装器只加 `hash==template`** —— 否决：`owned && 用户改过` 仍会刷新基线（同一条污染路径），门禁必须只看「磁盘 == 本次模板」。
5. **rename-dir 删除分支改为无条件删源保目标** —— 否决：目标可能只是与本版本无关的旧文件，无条件删源会把迁移方向做反；只有「目标与当前模板集合逐文件一致」才安全。
