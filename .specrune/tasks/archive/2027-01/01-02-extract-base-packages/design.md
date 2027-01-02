# 设计：抽底层包与扩门禁

## 关键决策

### 1. 门禁落 `core/internal/archtest`

纯 `_test.go` 包（`package archtest`），无生产代码，迁入 `internalAllowedImports`、`TestInternalImportDirection`、`TestOnlyOneGoModule` 与 `packageImports`。表一次性预登记 9 个目标包名与目标方向，测试只遍历磁盘上已存在的目录，因此未创建的包不报错、创建后立即受表约束。

### 2. 尺寸断言的存量豁免

只统计 `core/` 下非测试 `.go`（测试文件上限另议）。`specrune`（31505 行）、`cli`（16898 行）两个包与 6 个超限文件（`skillsinstall.go`/`store.go`/`updater.go`/`scaffold.go`/`cli/task.go`/`cli/lifecycle.go`）在拆完前无法满足上限，断言采用「限值 + 存量豁免表」，并对豁免表做反向断言：

- 不在豁免表里的文件超 1200 行、包超 7000 行 → 失败；
- 豁免表里的文件行数回到限内 → 失败（提示从豁免表删除），防止豁免长期漂白。

豁免随子任务收敛：`task` 拆 `store.go`、`install/project` 拆 `skillsinstall`/`updater`/`scaffold`，收尾子任务要求豁免表为空。

### 3. 断开 disk↔config 环

- `hooks.go` 归 `config`：它唯一的非标准库依赖是 `Config`/`LoadConfig`，子进程辅助由 `config → disk` 提供（该边本来就有，因为 config 用 `WriteFileAtomic` 与路径常量）。
- `platform.go` 依赖的 env key 辅助（`envKeyTable` 及其派生表、`knownPlatforms`、`contextKeyFor`、`contextKeyPlatformAliases`、`SanitizeKey`）从 `active.go` 抽出，随平台解析进 `disk`；`active.go` 与 `workflow_receipts.go` 改为用 `disk.*`。
- 结果边：`disk → {fslock, jscompat}`、`config → {disk, tracker}`，无环。

### 4. 不留兼容别名

模块内 `internal/` 无外部消费者。迁移后全部调用点改限定符：剩余 `specrune` 文件、`cli` 源与测试、`decisions`/`mem`/`ipc` 及测试。改写用「按符号表批量替换 + 编译报错兜底」，由 `go build ./...` 与 `go test ./...` 验证无残留。

### 5. 不建 testutil 包

实测跨包同名夹具只有 3 个，夹具基本是单文件私有的。为不存在的重复造包只会增加一个无人引用的包，改由后续任务按真实重复再抽。

## 备选方案

- **门禁留在 `specrune` 包内只加新表项**：否决，包本身最后一个子任务要删，门禁寄居在被守护对象里，删除时又得搬一次。
- **`hooks.go` 留 `disk` 并把签名改成收 `[]string` 命令**：否决，唯一调用点（`store.go`）要拆 `cfg.Hooks(event)` 再传，跨包参数面变大；把它归 `config` 只需一条本来存在的 `config → disk` 边，环自然消失。
- **env key 辅助留在 `active.go`，让 `platform.go` 反过来依赖 session 上下文**：否决，`disk` 是底层，依赖 `session` 会违反分层并制造环；辅助本身就是平台解析的知识，下沉到 `disk` 后 `active.go`/`workflow_receipts.go` 只是上层消费。
- **把 `cli` 整包排除在尺寸断言外**：否决，`cli` 只是本轮不拆，不是不受管；排除后新文件超限无声通过，与「把 `cli/task.go` 逐主题拆开」的后续打算相反。
- **尺寸断言延后到收尾子任务**：否决，中间每一步都会继续搬文件、拆文件，没有门禁时新超限文件无声无息长出来；带存量豁免表现在就能生效。
- **先建共享 testutil 包**：否决，实测跨包同名夹具只有 3 个，过渡包会增加一个几乎无人引用的目录；等真出现重复再做。
- **保留类型别名/转发函数给未迁文件过渡**：否决，模块内 `internal/` 无外部消费者，别名只会在后续子任务里制造两份事实来源，机械改写配合编译器兜底足够。

## 提交序列

1. **纯移动**：`internal/specrune/dirstructure_test.go` 拆成 `internal/archtest/{direction,gomodule}_test.go`，表补 9 包骨架；`internalAlloweds` 中 `specrune` 仍按实际 import 登记。跑绿。
2. **纯逻辑**：archtest 加尺寸断言与豁免表。跑绿。
3. **纯移动**：`git mv` 建 `internal/disk` 与 `internal/config`，抽 env key 与 `hooks.go` 归类，非测试源限定符改写。`go build ./...` 通过。
4. **纯移动**：测试源限定符改写（`specrune` 129 + `cli` 87 等）。全量 `task pr` 跑绿。

## 验证

```powershell
cd core; go test ./...; go vet ./...; gofmt -l .
cd ..; task pr
```

外加负例手测（未登记包、未登记边、超限文件各一次），把结果写进提交说明。

## 风险与回滚

- 风险集中在第 3、4 步：148 个导出符号、298 个引用文件，机械但量大；漏改会被编译器直接指出。
- `paths.go` 常量面最广（479 处引用），`SanitizeKey` 等 env key 辅助散在 `active.go` 中段，抽取时保持实现原样只搬位置。
- 回滚：每步一次提交，`git revert` 回到上一绿状态；第 3、4 步纯移动，回滚不影响行为。
- 不触碰：磁盘格式、CLI 输出与退出码、`.specrune/spec` 之外的用户可见文档。
