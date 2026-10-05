# 构建 / CI / spec 引用有效性审计

> 基线 commit `96e8726`，分支 `feat/decision-writeback`，2026-10-05。
> 本文只记录**结论与验证命令**，细节已直接写进 `.trellis/spec/backend/`。

## 1. 构建与 CI 事实

| 事实 | 锚点 | spec 原状态 |
|------|------|------------|
| 5 个 Go task 的 `dir: core` 全写在 **task 级**，无 cmd 级 `dir` | `Taskfile.yml:30,37,49,59,65` | ✅ 已记（quality-guidelines.md:17-18） |
| `release` 用 `{{if eq .ITEM.GOOS "windows"}}` 而非 `{{exeExt}}` | `Taskfile.yml:43-45` | ❌ 未记（`{{exeExt}}` 反映宿主 OS，会给 linux/darwin 产物也加 `.exe`） |
| `core/.golangci.yml` 有**两个**上限键：`max-same-issues: 0` 与 `max-issues-per-linter: 0` | `.golangci.yml:17-18` | ❌ 只记了前者（quality-guidelines.md:54） |
| `ci.yml` 只在 `pull_request` 触发，**无 push / 无 schedule** | `.github/workflows/ci.yml:13-14` | ❌ 未记 —— master 直推不被门禁拦，与「分支纪律」构成真实缺口 |
| `golangci-lint` 在 CI 钉死 **v2.14.0**，本地靠 scoop/go install 可能装别的 v2 | `ci.yml:45-52`、`release.yml:42-49` | ❌ 未记版本 |
| Go 工具链单一来源是 `core/go.mod`（`go 1.27` + `toolchain go1.27.1`），CI 用 `go-version-file` | `core/go.mod:3-5`、`ci.yml:31` | ❌ 未记（quality-guidelines.md 只记版本号来源是 git tag） |
| `release.yml` 必须 `fetch-depth: 0`（`git describe` 必需） | `release.yml:23-25` | ❌ 未记 |
| `.gitattributes` 全仓只有一条规则：`.trellis/workspace/*/journal-*.md merge=union` | `.gitattributes:8` | ❌ spec 从未提及此文件 |
| `.trellis/.gitignore` 有 10 条（不止「两条」） | `.trellis/.gitignore` | ❌ directory-structure.md:76-77 的「写两条」表述与产物不符 |
| `core/.gitignore` 不存在 | — | — |

## 2. 退役纪律核查：19 项退役物逐条 grep

daemon / console / platform 包 / web/ / `RepoStatus` / `ErrUnauthorized` /
`ErrNotInitialized` / `ErrUnsafeName` / `ErrNoBrowser` / `call()` /
`SPECRUNE_NO_DAEMON_SPAWN` / `repos.json` / `fsnotify` / `ipc/jsonrpc.go` /
`platform/dirs.go` / `daemon.log` / `TestSpawnDaemonRefusedUnderGoTest` ——
**全部只出现在 `~~删除~~` 或退役注语境中，零活跃引用**。

**唯一例外**：`logging-guidelines.md:21-23` 对已删的 `console/console.go:47,62-64`
（`Options.Logger io.Writer`）的引用**写在生效正文里、未标退役**。
验证：`Test-Path core/internal/console` → `False`；`rg "Logger io.Writer" core/internal` → 零命中。
**已在本轮修正。**

## 3. 计数类断言陈旧（已实测修正）

| spec 位置 | 声称 | 实测 | 验证命令 |
|---------|------|------|---------|
| `error-handling.md:114` | `%w` 现有 48 处 | **68** | `rg -o "%w" core/internal --no-filename \| Measure-Object` |
| `quality-guidelines.md:153` | `strings.ToLower\|EqualFold` 命中 30+ 处 | 生产代码 **30** 行、含测试 **35** 行 | 同上，去掉 `-g '!*_test.go'` 对比 |

## 4. 行号漂移（已逐条核实并修正）

| spec | 声称 | 实测 |
|------|------|------|
| `error-handling.md:36` | `taskSetField` 在 `task.go:1000-1031` | `1078` 起是 `case "branch", "base_branch", "scope"` → **修正为 1031/1078-1082** |
| `error-handling.md:36` | `taskSetStatus` 在 `task.go:1081-1100` | 实际声明 **1111** → 修正 |
| `error-handling.md:76` | set-branch/scope 取值校验在 `task.go:1003-1004` | 实际 **1078-1082** |
| `quality-guidelines.md:162` | `cli.go:365` 折叠 flag | 实际 **366** |
| `quality-guidelines.md:162` | `task.go:857` 折叠 flag | 实际 **895** |
| `logging-guidelines.md:41-43, 56` | TS 侧 DEBUG/熔断行号 | 实际 `extension.ts:101/103-104/274-291`、`plugin.ts:315/260-262` |
| `quality-guidelines.md:281-283` | 已安装 workflow.md 里 `<task>` 5 处 | 实测 **7 行命中**，其中 5 处在 `{task}` 块内、2 处在别处 → 已改为精确表述 |
| `quality-guidelines.md:305-307` | `TestArchiveTaskDegradesWhenNoSpecEntries` 带 `NoCommit: true` | **已被代码反转**：`decisionrecord_test.go:296-297` 注释明说「刻意**不**设 NoCommit，曾经这里是 `NoCommit: true`」→ 叙事须改为「已修复」 |
| `quality-guidelines.md:268` | commands 资产有 `start,continue` 两个 | 实际**三个**（另有 `finish-work.md`） |

## 5. spec 缺口（本轮新增文件覆盖的）

| 缺口 | 落点 |
|------|------|
| `internal/ipc` 帧协议 + DTO 表 + hook-serve 桥（`MaxMessageSize=64MiB` 完全未记录） | 新增 `ipc-protocol.md` |
| `internal/trellis` 注入链 / 上下文编译 / 预算表 / 面包屑分支 | 新增 `injection-chain.md` |
| `internal/mem` 全部（22 文件，第二大子系统），spec 只覆盖了 `sqlite.go` 一个文件 | 新增 `memory-guidelines.md` |
| `internal/jscompat` 原语清单（铁律立了但没列函数） | 新增 `jscompat-primitives.md` |
| `internal/cli` 命令表 / 参数解析契约 / 退出码全表 | 新增 `cli-command-surface.md` |
| §43/§44 决策留痕机制（10-05 刚实现，spec 零描述） | 新增 `decision-writeback.md` |
| `ValidateWorkflow` / timeline / monorepo / upgrade 换二进制 | 并入上列各文件 |

## 6. 待裁决项（本轮按「记录现状 + 标注」处理，未改代码）

1. **`task validate --json` 退出码与文本路径不一致**：文本路径有 problems → `silentExit{1}`
   （`task.go:984-993`），json 路径直接 return（`task.go:981-983`）→ 退出码 0。
   对照 `specs --check` 两侧都返回 `silentExit`（`context.go:277-285` / `:293-297`）。
   → 已写入 `cli-command-surface.md` 并标为**疑似缺陷**。
2. **微缓存容量两侧不一致**：pi 侧 `CACHE_LIMIT=16` + LRU（`extension.ts:1042-1051`）；
   OC 侧 `SUBAGENT_CACHE_LIMIT=64` 且**不做 LRU**（`plugin.ts:386-389`）。
   `需求规格.md:1574` 与 `error-handling.md:135` 的「16 条 LRU」只覆盖 pi 侧。
   → 已改为分两侧写。
3. **`--json` 声明但从未读取**：`taskSetField`（`task.go:1032`）、`cmdUpdate`
   （`lifecycle.go:104`）、`cmdUninstall`（`lifecycle.go:574`）。帮助文本未宣传，自洽，
   但 `argSet` 里白解析。→ 已记为「这三个命令不支持 `--json`」。