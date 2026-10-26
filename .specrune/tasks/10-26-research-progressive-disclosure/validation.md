# 验证记录

## 环境与交付边界

- 工作位置：`<worktree-root>`，分支 `feat/research-progressive-disclosure`；原主检出为 master，迁移后工作区干净。
- 按用户要求将 38 个任务所属文件迁入独立 worktree，迁移前后逐项 SHA-256 相同。迁移备份：`<migration-backup>`。
- 五宿主 research 源模板同步；本仓已有安装副本仅 Codex、OpenCode、Pi 三份发生变化，使用本次构建 CLI 的 update 三向合并机制同步，未手改哈希。原同步备份：主检出的 `.specrune/.backup-2026-10-26T15-45-34/`；这些结果随工作区改动迁入独立 worktree，原检出已恢复。
- `.specrune/.template-hashes.json` 仅上述三份 research 模板的哈希改变；安装版本戳保持 `v0.6.6-26-g98948c1`。未替换全局 CLI、全局宿主安装或用户配置。
- 独立 worktree 内已构建 `bin/specrune`（CGO_ENABLED=0、trimpath，开发版本）；可直接调用，未安装到全局路径。

## 自动检查

以下命令均在 worktree 的 `core/` 执行，使用 `env -u SPECRUNE_REPO`，Go 缓存为 `<go-cache>`。

- `go test -run '^TestSpecCheckGate' -count=1 ./internal/trellis/`：通过；规格闸门真实非缓存执行。
- `go test ./...`：最终工作树全量通过，包括 CLI、IPC、mem、trellis、Pi/OpenCode 子进程 harness 与 UI 包。
- `GOLANGCI_LINT_CACHE=<lint-cache> golangci-lint run --allow-serial-runners ./...`：通过，0 issues。串行锁用于避免与其它 worktree 的 lint 进程冲突。
- 定向研究/预算/目录上限/优先包/派发/上下文编译/Codex/旧 JSON 展示/模板一致性回归均通过。
- 新研究行为用例先在旧实现上因行为断言失败，再在新实现通过；未用编译失败充当红灯证据。
- `git diff --check` 与 `specrune task validate`：通过。

最初主检出内的全量测试因沙箱禁止 httptest 监听端口和子进程通信失败；权限环境解除并迁入 worktree 后重新全量执行通过。最初 lint 虽为 0 issues，但默认缓存目录只读；最终使用可写任务缓存干净执行通过。

## 独立质量检查

check 代理只读审查预算预留、递归覆盖、导航 kind 透传、旧记录、五宿主模板和 implement/check 分支，发现并复现一个 P2：悬空 spec 根链接被当成不存在，导致假 empty 声明。

已在 `research_navigation.go` 根 ENOENT 分支增加 Lstat 区分，新用例 `TestResearchNavigationDanglingRootIsUnavailable` 先红后绿，锁定真正缺失仍为空树、悬空根则产生 unavailable/诊断。check 代理在独立 worktree 非缓存复跑并复核源码后确认无剩余问题。最终全量测试及 lint 均在该修复后执行。

## CLI 实测与边界

本次构建的 CLI 对实际规范树连续编译两次：50 个 navigation 条目，4482 B，预算 131072 B，0 Dropped、0 warnings，根 index.md 首位，两次 hash 相同且第二次 Stable=true。dispatch 输出单行 `导航 50 条 | 无裁剪`。普通规范正文不进入启动块。

悬空根修复后的 worktree `bin/specrune` 已重复上述实测，输出与稳定性不变；元数据保存在 `validation-smoke.json`，派发底单为 `.dispatch/progressive-smoke.json`，repoRoot 为该独立 worktree。

以上是启动交付字节与 CLI 行为，不能等价为 token/延迟收益。真实五宿主应用中的模型阅读选择未逐一运行验证；模板检查和 Hook/bridge harness 不代替该项。后续按需读取同样消耗模型上下文，报告证据卡才列结论实际依据，底单不声称审计了所有工具读取。

## 可移植性

提交的验证 JSON 已脱敏：repoRoot 使用 `<repo-root>`，任务使用仓库相对引用；归档元数据不保留本机 worktree_path。
