# 内部工具函数收敛：路径判定与配置解析

## Goal

消掉 `internal/trellis` 里两处「同一概念多套实现」的重复：路径包含判定 5 套、
`config.yaml` 解析器 4 套。

两处都不是纯风格问题——**同名不同行为**（路径）与**互不相识**（配置解析）
各自埋着正确性隐患。

## 背景 1：路径包含判定 5 套实现，其中 3 个是同一概念的三个名字

| 函数 | 位置 | 归一方式 | 符号链接 |
|---|---|---|---|
| `within` | `paths.go:343` | `normForCompare`（`worktree.go:14`） | **不解析** |
| `withinPath` | `managedremoval.go:106` | `filepath.Abs` + `Rel` | **解析** |
| `pathWithin` | `active.go:642` | `EvalSymlinks` + `within` | 解析 |
| `relWithin` | `active.go:780` | `EvalSymlinks` + `within` | 解析 |
| `IsManagedPath` | `managedpaths.go:203` | POSIX 前缀匹配 | — |

前三个是**同一概念的三个名字**，行为却不同。消融侧用 `withinPath`，
任务侧用 `within`——**同一个概念，两个判定标准**。

这正是本仓自己的 `code-reuse-thinking-guide.md`（`spectemplates.go:1326`）
警告的「同一个规则的两份副本」。

**同类散落**（一并记录，不一定本任务全做）：

- POSIX 路径归一 4+ 处：`templatehash.go:111` `toPosixPath`、
  `packages.go:298` `normalizePkgPath`，另在 `updater.go:274`、`store.go:281`、
  `context.go:591`、`active.go:280` 各内联一份 `strings.ReplaceAll(x,"\\","/")`。
  `updater.go:273` 的注释明说归一化是必需的（Windows 上不归一一个都不命中），
  **但它没复用已存在的 `toPosixPath`**，而是内联了无条件替换版。
- journal 编号正则 3 份：`session.go:94`、`:95`，`paths.go:247` 又内联一遍
  `regexp.MustCompile("(\\d+)$")`——**且在函数体内每次调用重新编译**。
- `.trellis/tasks/` 字面拼接 12 处（`session.go:1307,1311,1326,1330,1407` 等），
  没有 `TasksRelDir()` 这类 helper。
- `[FileImplementJL, FileCheckJL]` 5 处，其中 `rename.go:18` **已有** `jsonlNames`
  变量，前几处却没用它。

## 背景 2：`config.yaml` 四套解析器，其中两套互不相识

| 实现 | 位置 | 手段 |
|---|---|---|
| `ParseYAMLSubset` | `yaml.go:19`（329 行） | 完整子集解析器 |
| `LoadUpdateSkipPaths` | `updater.go:178-212` | 手写行扫描 + 3 个正则 |
| `ExtractUserConfigBlocks` / `topLevelKeys` | `updater.go:910-970` | 手写行扫描 + 1 个正则 |
| `packagesLineRe` | `packages.go:261` | 单条正则 |

`updater.go` 里那两套**读同一个文件、走同一套缩进与注释规则，却各写了一遍状态机**：

- `LoadUpdateSkipPaths` 用 `updateSectionRe`/`skipKeyRe`/`skipItemRe`（`:214-218`）
- `ExtractUserConfigBlocks` 用 `topLevelKeyRe`（`:907`）

**为什么不用 `ParseYAMLSubset`**：`updater.go:174-177` 注释解释了——
模板里大量注释掉的示例会被当配置读进来。这是真实约束，
但它意味着 `ParseYAMLSubset` 对 `config.yaml` 的实际能力有限
（唯一调用方只有 `config.go:52`）。

## Requirements

- **R1**：收敛路径包含判定。**先逐个确认调用点依赖哪个语义**（尤其是
  「是否解析符号链接」），再决定保留几个实现。归并后的行为必须与现有调用点的
  实际行为**逐一等价**——不是与某个「正确」定义等价。
- **R2**：收敛 `config.yaml` 解析器。共享「逐行 + trim + 跳过空行」的迭代器，
  但**必须保住 `updater.go:174-177` 的语义**：模板里注释掉的示例不算启用配置。
  这是最易在归并时丢掉的一条。
- **R3**：R2 完成后更新对应注释——说明为什么仍需要「注释块不算启用」，
  以及它与 `ParseYAMLSubset` 的分工。
- **R4**：本任务内**至少**顺手修 `paths.go:247` 的内联正则
  （改用 `session.go:94` 的 `journalTrailingRe`）——1 行，零风险，
  且消除「函数体内每次调用重新编译正则」。

## 明确不做

- **不动 `IsManagedPath`**（`managedpaths.go:203`）。它是 POSIX 前缀匹配，
  与其余四个不是同一语义族，且被受管文件判定依赖。
- **不动消融的指纹体系**（`ComputeHash` CRLF 归一 vs `PathFingerprint` 四形态）。
  `ablationstore.go:60-64` 的注释已论证过四种形态必须区分的理由。
- 不动 `.trellis/agents/` 相关的清单逻辑（属 `manifest-orphan-detection`）。
- 不做 12 处 `.trellis/tasks/` 拼接的全面收敛——量大面广，
  可在 R4 之后另开任务；本任务只在其余两项完成后评估是否顺手做。

## Acceptance Criteria

- [ ] 路径包含判定的调用点全部确认过语义依赖，**没有调用点行为变化**（须逐点说明）
- [ ] `config.yaml` 解析合并，且「注释块里的示例不算启用」这条语义有测试锁定
- [ ] `updater.go:174-177` 的注释已更新，说明与 `ParseYAMLSubset` 的分工
- [ ] `paths.go:247` 不再内联编译正则
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空
- [ ] 若 R1 合并了多个实现，说清每个原调用点归到了哪个语义

## Notes

- **R1 不是「删到只剩一个」。** 三套实现行为不同，
  合并前必须逐个确认调用点依赖哪个语义——这是本任务最容易出错的地方。
  `code-reuse-thinking-guide.md` 自己警告的场景，动手前值得读一遍。
- 有测试覆盖：`lifecycle_test.go:674,693` 覆盖配置解析。
  但「注释块不算启用」这条语义是否被**显式**断言过需自行核实——
  若是隐式覆盖，归并时很容易丢。
- 本任务的价值主要是**降低正确性隐患**，不是减行数。
  合并后行数可能只少 30 行，但「同一概念两个判定标准」这个隐患消除了。