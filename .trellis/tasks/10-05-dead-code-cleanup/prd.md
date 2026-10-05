# 死代码清理：零调用方符号与无测试文件

## Goal

删除经 grep 确认全仓零调用方的符号（约 130 行），并补 `ablationstore.go`
（1063 行，当前零直接测试）的测试。

两件事性质不同：删除是**零风险机械操作**，补测试是**纯新增**。
合在一个任务里是因为它们都属「已经确认无语义包袱」的代码。

## 背景 1：零调用方的导出符号

**trellis 侧**（grep 全仓确认只有定义处）：

| 符号 | 位置 | 备注 |
|---|---|---|
| `WriteJSONAtomic` | `io.go:103` | 真正的死代码，7 处内联的 `MarshalIndent+'\n'+WriteFileAtomic` 里没有调用它 |
| `MatchesOriginalTemplate` | `templatehash.go:184` | 与 `ComputeHash` 语义重叠 |
| `GetModificationStatus` | `templatehash.go:194` | — |
| `JournalHeaderForPart` | `scaffold.go:689` | 内部已有 `journalHeaderForPartAt` |
| `ScrubManagedMarkdownBlock` | `managedremoval.go:222` | **仅测试调用**（`lifecycle_test.go:317,332`） |
| `TrellisBlockStart` / `End` | `managedpaths.go:24-25` | 只被上面那个测试使用 |
| 常量 `FileRecord = "record.md"` | `paths.go:52` | — |
| 常量 `DirContext = "context"` | `paths.go:65` | — |

**⚠️ `ScrubManagedMarkdownBlock` + `TrellisBlockStart/End` 是一整条预留能力，
不是随手写歪的死代码。** `managedremoval.go:218-221` 的注释描述了它的目标场景
（混合所有权的 markdown 块），但配套的 `BuildStructuredFileSpecs`（`:268`）
只注册了 `.pi/settings.json` 一个条目——**markdown 擦除器没有任何生产调用方**。

处置需二选一，见 R2。

**jscompat 侧**（73 行，全 `core/` 无任何限定调用）：

`String`（18 行）/ `Number`（21 行）/ `Truthy`（4 行）/ `TrimEnd`（6 行）/
`TrimLines`（8 行）/ `NowISO`（1 行）——合计约 58 行真正无主。

另有 3 个是**重复而非无用**：`ParseDate`（7 行）/ `ISOFromTime`（1 行）/
`ISODatePrefix`（7 行）在 `mem/mem.go:419-440` 被**逐字符等价地重写了一遍**。
处置是让 mem 改调 jscompat（并入 `mem-adapter-dedup` 的 R3），不是删除。

## 背景 2：`ablationstore.go` 是最大的测试空洞

**1063 行，零直接测试。** 含：

| 能力 | 位置 |
|---|---|
| 项目锁（含 stale 锁回收） | `WithAblationProjectLock` |
| 跨平台进程存活判定 | `pidAlive` |
| 指纹比对（四种形态 + 权限位 + 符号链接目标） | `PathFingerprint` `:65-125` |
| 「零次项目写入」保证 | `CollectRestoreConflicts` `:710` |
| 事务回滚协议 | `RollbackAblationTransaction` `:979` |

唯一间接覆盖是 `lifecycle_test.go:1163`——而那里**重新实现了一遍
`ExpectedFileFingerprint` 的逻辑**而不是调用它。所以那不是真覆盖。

另外 7 个源码文件无测试文件：`task.go`(450)、`yaml.go`(329)、`paths.go`(324)、
`io.go`(183)、`config.go`、`git.go`、`hooks.go`。

## Requirements

- **R1**：删除确认真无主的符号：trellis 侧 8 个 + jscompat 侧 6 个。
  每个都须在删除前重新 grep 一次（行号从本任务继承，假定已陈旧）。
- **R2**：对 `ScrubManagedMarkdownBlock` + `TrellisBlockStart/End` **定性**：
  (a) 判定为不打算实现的预留 → 连同其测试一并删除；
  (b) 判定为要实现的能力 → 接入 `BuildStructuredFileSpecs`，并补场景测试。
  默认倾向 (a)：`managedremoval.go:218-221` 描述的场景从未有对应配置项。
- **R3**：`jscompat` 的 `ParseDate`/`ISOFromTime`/`ISODatePrefix` **不删**，
  保留作为 `mem` 改调的对象（`mem` 侧的重复清理属 `mem-adapter-dedup` R3）。
- **R4**：为 `ablationstore.go` 补直接测试，至少覆盖四项高风险能力：
  项目锁的获取与 stale 回收、`pidAlive` 的存活判定、
  `PathFingerprint` 的四种形态区分、`RollbackAblationTransaction` 的回滚后状态。
- **R5**：R4 的测试须让 `lifecycle_test.go:1163` 那段**重实现**改为调用
  `ExpectedFileFingerprint`——否则会留下两份指纹逻辑。

## 明确不做

- **不动 `within` 三套路径判定、`ablationstore.go` 的指纹体系、
  `workflow.md` 三份 breadcrumb 副本**（含 `workflow.go:428` 那份 Go 常量——
  它必须独立存在以覆盖改过 workflow.md 的存量用户）。
  这些有明确的设计理由，理由写在各自注释里。
- 不补 `task.go`/`yaml.go`/`paths.go`/`io.go` 的测试（量大面广，另开任务）。
  本任务只补 1063 行的消融存储。
- 不动 `jscompat` 的实现本身（`index.md:72` 明确「该包不做顺手优化」）。
- 不删 `mem` 侧的重复实现（属 `mem-adapter-dedup`，且那些不是死代码）。

## Acceptance Criteria

- [ ] R1 列出的 14 个符号确认删除，`cd core && go build ./...` 与
      `go vet ./...` 无残留引用
- [ ] R2 有书面结论与依据；选 (a) 则连同 `lifecycle_test.go:317,332` 一并删除
- [ ] `jscompat` 的 `ParseDate`/`ISOFromTime`/`ISODatePrefix` **仍在**（R3）
- [ ] `ablationstore.go` 有直接测试，覆盖 R4 的四项能力
- [ ] `lifecycle_test.go:1163` 改为调用 `ExpectedFileFingerprint`，不再重实现（R5）
- [ ] 删除后净减行数 ≥ 100 行（量化验收，便于复核）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空

## Notes

- **R1 是全任务里最便宜的部分**：编译器可验证，零行为风险。
  如果时间紧，R1 单独做完就已有明确价值，R4 可以留到下个任务。
- R2 的定性**需要判断，不能默认删**。`managedremoval.go:218-221` 认真描述了
  一个场景，说明写的时候是想做的——只是没做完。删还是补，是产品判断。
- R4 的价值：1063 行含项目锁与事务回滚的代码目前**零直接测试**，
  而消融是唯一会**批量移动/删除用户文件**的操作。这是本任务真正的风险所在。
- `ablationstore.go:60-64` 与 `:174-177` 这类注释是设计论证，
  补测试时不要「顺手修正」它们说的东西。