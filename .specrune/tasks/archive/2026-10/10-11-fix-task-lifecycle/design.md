# 设计：引用收敛、父指针保护、归档失败回滚

## D1 FinishTask 引用收敛

- `ResolveTaskDir(active.TaskRef, repoRoot)` 作为唯一收敛点（与 start/archive 同款）；失败时返回带指引的错误（保留「指针仍指向它、未做改动」的语义）。
- 解析后的 `taskDir` 用于 `taskJSON` 拼装与后续读写；不再直接用 `filepath.Join(repoRoot, FromSlash(ref))`。
- 实现时对照 start 的用法：若 `ResolveTaskDir` 对「目录不存在」返回错误，错误文案必须仍是「指针陈旧」语义（现有 finish 分支 :899-905 的措辞保持）。

## D2 LinkSubtask 拒绝静默换父

- `existing := str(childData["parent"])`；`link && existing != "" && existing != parentName` → 返回错误：子任务 %s 已属于 %s；先 `specrune task remove-subtask %s %s`，再挂到 %s。
- 同父（existing == parentName）→ 幂等成功（照旧写入）。
- 不自动清旧父 children：拒绝后不存在「静默换父」路径；存量残留由 D3a 兜底。

## D3 ArchiveTask 的三处修正

- a. 子任务解除：`if str(childData["parent"]) == dirName { childData["parent"] = nil; 记录进 unlinked }`；不匹配则跳过（保留指针，也不进回滚表）。
- b. 失败回滚：`MkdirAll` 与 `moveDir` 的失败分支都调用 `restoreChildLinks(unlinked)` 后再返回错误（现只覆盖子任务写入失败）。错误文案保持「未归档：…」语义。
- c. 指针清理后置：`ClearTaskFromSessions` 移到 `moveDir` 成功之后。引用归一 `CanonicalTaskRefOrRaw(taskDir, repoRoot)` 保持——实现前先读 `store.go:1349` 确认 `OrRaw` 在路径已不存在时回退到词法 ref；若依赖目录存在，则在移动前预计算 ref 字符串、移动后用预计算值清理。
- 附带：`validateBranchMetadata` 签名增加 warnings 返回值（或等价通道），调用点 `store.go:1003` 收集进 `res.Warnings`。

## D4 卸载闸门补齐

- targets 增补 `trellis.DirWorkflow + "/" + trellis.DirSessions`；`lifecycle.go:813` 文案与 :809 注释同步（「spec/tasks/workspace」→ 含 sessions）。
- 闸门判据与覆盖开关（`TRELLIS_ALLOW_DIRTY_UNINSTALL`）不变。

## 测试落点

- finish/archive 现有测试所在文件（`store.go`/`active.go` 相邻 `_test.go`）：越界、换父拒绝、归档指针保护、移动失败回滚、branch 警告。
- `cli` 卸载测试（现有 uninstall 闸门测试旁）：sessions 脏数据失败关闭 + 覆盖开关。
- 全量：`cd core && go test ./...`；`golangci-lint run ./...`。

## 备选方案

（否决了哪些做法 + 为什么）

1. **LinkSubtask 自动换父（清旧父、写新父）** —— 否决：跨两个父任务的多步写入与回滚，失败即产生新的悬空引用（正是本缺陷的形态）；拒绝 + 明确指引是单一写路径。
2. **归档保持「先清指针」但加回滚** —— 否决：清指针是跨文件批量写，回滚自身可能失败；把不可逆动作（移动）排到最前、成功后再做可重复的清理，失败语义更简单。
3. **finish 只做 `..` 字符串检查** —— 否决：绕过方式多（符号链接、混合分隔符）；`ResolveTaskDir` 是既有唯一收敛点，一致性优先。
4. **卸载闸门把 `.specrune/.runtime` 也算脏数据** —— 否决：运行时指针是可再生本地状态、不是用户数据；纳入会让闸门过度告警。
