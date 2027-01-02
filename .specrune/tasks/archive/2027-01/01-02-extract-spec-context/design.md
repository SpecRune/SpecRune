# 设计：抽出 internal/spec

## 关键决策

### 1. 包成员与边界

`core/internal/spec` = `spec.go`、`speccheck.go`、`specfix.go`、`specassert.go`、`specverify.go`、`specimpact.go`、`spectemplates.go`、`terms.go`、`appendix.go` + `ListSpecs`（从 `packages.go` 迁出）+ `SnapshotAppendix` 类型（从 `snapshot.go` 迁出）。依赖 `{config, disk}`，不依赖任何上下文包。

### 2. `ListSpecs` 下沉到 spec，而不是留在 project

`ListSpecs` 只依赖 `disk.SpecDir` 与 `LoadSpecFile`（spec 自身），语义就是「列出规范树」。留在 `packages.go`（后续 project 上下文）会让 spec → project 反向依赖。

### 3. `SnapshotAppendix` 类型归 spec

类型由 `appendix.go` 的 `splitAppendix` 产出，描述「被切出的附录段」。归 spec 后 `snapshot.go`（task）与 `context.go`（session）向上 import spec，方向自然；反过来把 appendix.go 归 session 会把规范检查（`speccheck.go` 要用附录切分判据）拖进 session。

### 4. `repoRelative`、`fileExists` 下沉 disk

两者都是路径/文件判断的通用助手，被多个上下文引用（`fileExists` 44 处、`repoRelative` 5 处），留在 session/task 会让 spec 反向依赖上下文。导出为 `disk.RepoRelative`、`disk.FileExists`。

### 5. `templatehash.go` 不迁入 spec

实测它只依赖 `disk`，被 updater/manifestprune/skillsinstall/scaffold/assets_install 等 30 个文件 125 处引用，与规范校验无调用关系；归 install/project 子任务。

### 6. `speccheck.go` 不拆

实测 1100 行，低于 1200 门禁；原 prd 的「超 1200 需拆」不成立。拆文件纯属噪音。

### 7. 测试拆分策略

- 10 个规范自身测试迁入 `package spec`；`spectemplates_test.go` 拆分：5 个纯模板测试进 spec，6 个依赖 `InitProject`/`EnsureMonorepoConfig` 的 init 集成测试留 `specrune`。
- `speccheck_gate_test.go`（依赖 `specrune/assets`，且锁住 Taskfile 的 `TestSpecCheckGate` 运行路径）、`compile_appendix_test.go` 与 5 个跨切面门禁留在 `specrune`，改调 `spec.*`；需要给它们用的内部函数导出最小集合（`FenceState`/`FenceLine`/`IsGateExcluded`/`SpecRefCandidates`/`FileHasAnchor`/`ReqAnyRe` 等），不改 Taskfile 闸门契约。
- 迁走测试依赖的 `writeSpecFile` 等夹具在 spec 包测试内自备副本（约 10 行）而非新建 testutil 包——上一个子任务刚否决过度抽象，真实重复只有这一个。

### 8. 分支与 PR 叠加

依赖 `refactor/extract-base-packages`（PR #247 未合并），从它切出 `refactor/extract-spec-context`，PR 先以 `refactor/extract-base-packages` 为 base；#247 合并后再改基。

## 备选方案

- **`ListSpecs` 留在 `packages.go` 并让 spec 依赖它**：否决，会在 spec → project 形成上行边，方向表直接拒绝（`spec: {config, disk}`）。
- **把 `appendix.go` 划给 session，而不是把 `SnapshotAppendix` 下沉 spec**：否决，`speccheck.go` 的判据要用附录切分，会把规范检查绑到 session 上下文，并制造 session ↔ spec 环。
- **新建 `internal/testutil` 放 `writeSpecFile` 等夹具**：否决，跨包重复只有单个函数，复制 10 行比新增一个包便宜；等真出现成规模的重复再抽。
- **顺手把 `templatehash.go` 一起迁进 spec**：否决，它服务的是安装/更新清单，30 个引用文件都在 install/project 一侧；迁入会让 install 上下文整体依赖 spec，制造假依赖。
- **拆 `speccheck.go` 到 1200 行以下**：否决，实测 1100 行已在上限内，拆只会破坏 `git blame` 连续性。
- **为 spec 保留 `specrune.ListSpecs` 转发函数**：否决，模块内 `internal/` 无外部消费者，转发只会留两份事实来源；全量改限定符由编译器兜底。

## 提交序列

1. `disk` 增 `RepoRelative`/`FileExists`；`spec` 包建立并迁入 9 文件 + `ListSpecs` + `SnapshotAppendix`；方向表加 `specrune → spec`、`cli → spec`；非测试源与 cli 调用点改 `spec.*`、`disk.*`。
2. spec 测试迁入 `package spec`（10 文件 + 自备夹具，含 `spectemplates_test.go` 的 5 个纯模板用例），留在 `specrune` 的门禁/集成测试改调导出 API；全仓测试函数数不减少。
3. 规格文档中与本任务直接相关的包描述/测试位置锚点同步（最终收口仍归 retire 子任务）。

## 风险与回滚

- 风险点：`speccheck_test.go`（2188 行）与 `specfix_test.go`（1152 行）大量使用未导出细节，迁移后需逐符号确认同包可见；`spectemplates_test.go` 与 `packages.go` 的 `EnsureMonorepoConfig` 调用要分开处理。
- 回滚：每步一次提交，`git revert` 回到上一绿状态；纯移动提交与测试迁移分开。
- 不触碰：校验语义、JSON tag、磁盘格式、CLI 输出与退出码。
