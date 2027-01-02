# 实施：拆分 internal/specrune 单包

## 开工前检查

- 基线跑通：`cd core && go test ./... && go vet ./... && gofmt -l .`，在仓库根 `task pr`。
- 记录基线数据（写进首个提交说明或子任务记录）：`internal/specrune` 行数、单文件最大行数、二进制体积（`task build` 产物）、根命令清单。
- 确认当前分支不在 master，从 master 拉主题分支（`req:guides/quality-guidelines#branch-discipline`）。
- 核对 `core/internal/specrune/dirstructure_test.go` 里的 `internalAllowedImports` 与 `packageImports`，它是要迁出并扩展的门禁。

## 步骤（按子任务推进）

1. **门禁与底层**：把 `internalAllowedImports` 迁到独立架构测试包并为新包留位；建 `internal/disk`、`internal/config` 与共享测试辅助包；迁移路径/IO/git/平台/进程与 config/yaml。跑全量检查。
2. **spec**：迁 `spec*.go`、`terms.go`、`appendix.go`、`spectemplates.go`、`templatehash.go`；更新 `cli` 与其余调用点。跑全量检查。
3. **task**：迁任务状态机与文档，`store.go` 按「生命周期」与「通用存储」切开，状态机进 `task`、通用读写进 `disk`。跑全量检查。
4. **workflow + session**：迁 `workflow*.go`、`dispatch.go` 与 `active/session*/context.go`。跑全量检查。
5. **install + project + doctor**：迁技能安装与升级、受管路径、清单裁剪；迁 init 脚手架与 legacy/import；迁体检。把超 1200 行的文件按主题拆开。跑全量检查。
6. **退役与同步**：删空并移除 `core/internal/specrune`，同步 `architecture.md` 组件段、`core/directory-structure.md` 方向表与 `quality-guidelines.md` 相关条目，跑最终验证。

## 验证命令

```powershell
cd core; go test ./...; go vet ./...; gofmt -l .
cd ..; task pr
# 六目标交叉编译（按 Taskfile.yml 的发布矩阵）
```
- 包规模与文件行数上限断言（新门禁测试）必须绿。
- `TestOnlyOneGoModule`、`TestInternalImportDirection`、`TestDispatchCoversEveryRootCommand` 必须绿。

## 风险文件与回滚点

- 高风险：`core/internal/specrune/store.go`、`paths.go`、`task.go`（耦合枢纽）、`core/internal/cli/*`（87 个测试文件的限定符改写）。
- 回滚：每个子任务一次提交，出问题整体 `git revert` 回上一绿状态；纯移动提交与逻辑改动分开，便于只回滚逻辑改动。
- 不触碰：磁盘格式、CLI 输出与退出码、`.specrune/spec` 之外的用户可见文档。
