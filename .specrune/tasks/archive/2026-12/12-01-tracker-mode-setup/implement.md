# 实施：追踪平台模式

## 开工前检查

- `git status` 干净；当前分支基于 master。
- `go build ./...` 与 `go test ./internal/tracker/` 在改动前为绿（基线）。
- 已读 `.specrune/spec/cli-commands.md#tracker-command-surface` 与 `.specrune/spec/core/disk-format.md` 的 meta 段（本次要改的既有契约）。

## 顺序清单

1. **配置层**：`core/internal/specrune/config.go` 加 `external_tracker.mode`（`local|online`，缺省 `local`）读写与校验；导出 `ModeFor(root) Mode`。校验未知值报错，不静默降级。
2. **模式化 `CreateTask`**：`core/internal/specrune/store.go` 在线模式跳过 `prd.md`（`implement.jsonl`/`check.jsonl` 照旧）；建任务后调 tracker 建 issue，写回 `meta.tracker`。建 issue 失败不静默：输出提示并保留任务（可 `tracker link` 补认领）。
3. **正文缓存层**：新建 `core/internal/specrune/taskdoc.go`：`CachePath(root, slug)`、`ReadCachedBody`、`WriteCachedBody`（首行记来源与时间）、`BodyHash`。只此文件碰 `.specrune/.runtime/tasks/`。
4. **注入**：`core/internal/specrune/context.go` 的 `artifactCandidates` 在线模式追加「缓存正文」候选（`Source: "artifact"`，标签沿用 `prd.md (Requirements)` 语义但 rel 指向缓存）；缓存缺失时留一行提示。
5. **拆分闸门**：`core/internal/specrune/decompose.go` 的 `TaskComplexityFor` 在线模式改读缓存正文；无缓存沿用现有「解析失败计 0」。
6. **`task doc` 命令**：`core/internal/cli/`（建议新文件 `taskdoc.go`）实现 `task doc <task> <prd|design|implement> [--show|--set --stdin|--refresh]`；在线模式 prd→body、design/implement→带 marker 的评论；本地模式读写文件。`--refresh` 比对哈希并打印 drift 摘要。
7. **`tracker adopt`**：`core/internal/cli/tracker.go` 把本地 `prd.md` 推成 issue body，`--remove` 才删文件；不自动调用。
8. **`init` 归属询问**：`core/internal/cli/misc.go` 在既有交互菜单里加归属选择，非交互走 `--tracker` 等旗标；写 `external_tracker` 段时保留已存在的值（与现有「段已存在拒绝覆盖」一致）。
9. **展示**：`specrune task show` 在线模式显示 tracker 引用、远端状态与缓存新鲜度。
10. **skill 文本**：`core/internal/specrune/assets/skills/specrune-{brainstorm,implement,review}/SKILL.md` 改成「在线模式写 issue（`specrune task doc`），本地模式写 md」；同步 `.agents/skills/` 下的项目副本。
11. **spec 更新**：`.specrune/spec/cli-commands.md` 补 `task doc` / `tracker adopt` 与 `--tracker` 旗标；`.specrune/spec/core/disk-format.md` 补 `mode` 键与 `.runtime` 缓存路径；`.specrune/spec/guides/cli-command-inventory.md` 更新子命令计数。
12. **测试**：`config` 模式解析、`CreateTask` 两模式产物集、`taskdoc` 缓存读写与 drift、`task doc` 三种子命令、闸门读缓存、`init` 旗标路径。tracker 用 httptest + `BaseURL` 指向假服务器。

## 验证命令

```bash
go build ./...
go test ./internal/specrune/ ./internal/tracker/ -count=1
go test ./internal/cli/ -run 'Tracker|TaskDoc|Init|Decompose' -count=1
specrune specs --check
```

手工端到端（可选，需真实 token）：临时仓库 `specrune init --tracker github --tracker-owner <o> --tracker-project <p>`，`task create` 后确认本地只有 task.json + 2 jsonl、issue 已建、`task doc prd --show` 读到正文。

## 风险文件与回滚点

- `core/internal/specrune/store.go`：`CreateTask` 是任务创建的唯一入口，改错会让所有新任务缺文件。回滚点：本地模式分支保持原代码路径不动。
- `core/internal/specrune/context.go`：注入是每 prompt 路径，任何 IO 异常都会被放大。回滚点：缓存候选仅在线模式追加，失败即跳过。
- `core/internal/specrune/decompose.go`：闸门误判会挡住 `task start`。回滚点：解析失败计 0 的现有兜底保留。
- `core/internal/cli/misc.go`：`init` 交互改动影响所有新项目。回滚点：非交互路径行为不变，旗标缺省不写 `mode`。

## 完成后

- `specrune review` 通过后提交；提交按「配置+创建」「缓存+注入+闸门」「命令面」「skill+spec」四段，便于回滚。
