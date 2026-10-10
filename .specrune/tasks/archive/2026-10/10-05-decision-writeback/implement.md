# implement：归档回写决策到 `decisions/` 分区

有序清单。B 必须先于 C——C 的提取器要复用 B 导出的 `AlternativesHeadings`。

## 0. 前置检查

```bash
cd core && go build ./... && go test ./... -count=1    # 基线必须绿
cd .. && task lint                                      # 基线必须零告警
```

- [x] 确认 `AlternativesHeadings` / `decisionrecord.go` 在本仓仍为 0 命中（若已被他人
      补上，停下来说明，不要并行造第二份）
- [x] 确认本任务 `design.md` 含 `## 备选方案`——B3 落地后 `task start` 会验它，
      缺了就是自己拦自己

## 1. B 侧（`core/internal/trellis/ops.go` + `store.go`）

### B1 别名与判据

- [x] `AlternativesHeadings`（`ops.go`）——两个别名，见 design.md §2.1
- [x] `hasAlternativesSection(markdown string) bool`——判据四条：ATX `##` 起 /
      剥章节编号前缀 / 正文**相等** / 英文大小写不敏感
- [x] `designAlternativesProblem(ref string) string`——单一文案来源，`ValidateProject`
      与 `StartTask` 共用（design.md §2.2）

### B2 挂到 `ValidateProject`

- [x] `ValidateProject` 追加一条：`design.md` 存在 && `!hasAlternativesSection` →
      `append(problem, designAlternativesProblem(...))`
- [x] 确认 `archive/` 豁免**无需新增代码**——`IsWithinTasksDir` 已内建（design.md §2.3）

### B3 挂到 `StartTask`（零副作用）

- [x] `store.go` `StartTask` 内，`:722`（`if !allowEmptyContext` 块尾）之后插入新闸门
- [x] 文案：首行问题句 + `\n  ` 缩进的「修复 / 校验」两段，与既有清单闸门同形
- [x] **不引入新 flag**——`cli/task.go:238` 的 `parseArgs` 与 `:256` 的 `allowEmpty`
      都不动
- [x] 自检：`store.go` 中新闸门位置早于 `recordStartState`(`:733`) / `RunTaskHooks`(`:736`)
      / `SetActiveTask`(`:743`) 全部

### B4 修 `task validate` 裸 slug 恒绿

- [x] `ValidateProject` 解析不出任务目录时**报错**，不再让 `LoadTask` 的 `(nil, nil)`
      被当成「没问题」（design.md §2.4）
- [x] 不合并两套解析——`ResolveTaskRef` 的字面拼接是 `task.json` 读取路径的既有契约

### B 测试

- [x] `core/internal/trellis/ops_alternatives_test.go`
      - 命中：`design.md` 无备选段 → 1 条 problem
      - 反例缺一不可：① `## 备选方案` ② `## Alternatives considered` 及大小写变体
        ③ `## 6. 备选方案`（编号前缀）④ **根本没有 design.md** → 零 problem
      - 反例：`## 备选方案与风险`（非相等）→ 仍判红，证明判据不模糊
      - 归档豁免：`archive/` 下的 design.md 两侧均零 problem
- [x] `core/internal/cli/task_start_alternatives_test.go`
      - `task start` 被拒后**零副作用**：`status` 仍 `planning`、`branch` 仍 `null`、
        `SessionsDir` 为空
      - `task validate` 与 `task start` 同进同退
- [x] `task validate <不存在的裸 slug>` → 非零退出 + 明确报错（PRD AC5）

**B 完成后自检**：`go run ./cmd/specrune task validate 10-05-decision-writeback` 应通过
——本任务 design.md 的 `## 备选方案` 是合规锚点，这是端到端自证。

## 2. C 侧（新建 `core/internal/trellis/decisionrecord.go`）

### C1 提取器

- [x] `extractDecision(taskDir) (decision, alternatives string, ok bool)`
- [x] 章节识别**复用 B1 的 `AlternativesHeadings` 与同一套判据**——不重定义
- [x] 决策段取首个 `## Decision` / `## 决策`；缺决策段**不阻断**（只要备选段在）
- [x] 只抽这两个段，不抽整篇（design.md §3.1）

### C2 层推断

- [x] `inferLayer(repoRoot, taskDir) (layer string, ok bool)`
- [x] 用 `ReadContextFile`(`task.go:396`) + `RealEntries`(`task.go:436`)
- [x] 只筛 `.trellis/spec/` 前缀条目；**两侧都 `TrimSpace`**（不照抄
      `ContainsContextEntry` 的不对称归一化，见 design.md §3.2）
- [x] 计数取最大层，并列取字典序首
- [x] 零命中 → `ok=false`；**不猜层**

### C3 接入 `ArchiveTask`

- [x] 插入点：`store.go:941`（`validateBranchMetadata` 通过后）→ `:951`
      （`data["status"] = ...` 前）
- [x] 落点 `.trellis/spec/<layer>/decisions/<task-slug>-<YYYY-MM-DD>.md`
- [x] 失败/跳过一律 `res.Warnings = append(...)`，**归档继续**（D4）
- [x] `mkdirAll` 父目录；**不创建 `decisions/index.md`**（design.md §3.3）

### C4 `autoCommitArchive` 带路径

- [x] 签名加 `extraPaths []string`，在 `store.go:1127`（`archiveDestRel` 之后）
      append 进 `paths`
- [x] 唯一调用点 `store.go:1023` 同步改
- [x] 存在性过滤（`:1134-1138`）对新路径自动生效——**不放宽**既有 pathspec

### C5 `speccheck.go` 目录级豁免

- [x] `path-ref` 对含 `/decisions/` 的路径整体跳过，一行判断（design.md §4）
- [x] **只加豁免，不动 `pathLikeToken` / `resolveSpecRef` 的判定规则**

### C 测试

- [x] `core/internal/trellis/decisionrecord_test.go`
  - 提取器：有备选段 → 抽出内容；无备选段 → `ok=false`
  - 层推断：正常命中 / 零命中 / 并列取字典序 / **四类异质 `file` 取值不被误判**
    （spec 文件、`docs/需求规格.md`、任务内 `research/*.md`、任务自身 `prd.md`）
  - 层推断：清单条目带尾随空白仍能命中（回归 §3.2 的不对称归一化）
- [x] `ArchiveTask` 级（**本任务改动最重的语义，该分支此前无包级单测**）
  - 归档有 design.md + 备选段的任务 → 生成 decisions 文件、内容来自任务工件、
    **进了 commit pathspec**
  - 反例：归档无备选段的任务 → 零文件 + 一条 `Warnings` + **归档仍然成功**、
    任务确实移入 `archive/`
  - 自动提交路径：新文件随归档一起提交，不留在工作区
- [x] `speccheck` 豁免：decisions 文件内含不存在的反引号路径 → 零 `path-ref`

## 3. 文档

- [x] `docs/需求规格.md` 追加 **§41**（B：两个别名 / 只查活跃任务 / 执法点）
- [x] `docs/需求规格.md` 追加 **§42**（C：归档回写契约）
- [x] `docs/需求规格.md` §7 的 #597 行**单元格内**追加
      `**已兑现（2026-10-05，§42）**`（沿用 §8:374 形态，**不加状态列**）
- [x] `docs/功能对比-与上游Trellis.md:256` 的「#597 未真正闭环」同步改口
- [x] `.trellis/spec/backend/disk-format.md` §1 目录布局列入 `decisions/` 分区
      （该文件已整体换血，**无「尚未落地」声明可改口**）
- [x] `.trellis/workflow.md` Phase 3 + **两份生成模板**
      （`scaffold.go` native / `workflowtemplates.go` tdd）对应段落——三处同步

## 4. 验收门禁

```bash
cd core
gofmt -l .                 # 必须空
go vet ./...               # 必须干净
go test ./... -count=1     # 必须全绿
cd ..
task lint                  # 必须零告警
cd core && go run ./cmd/specrune specs --check; echo "exit=$?"   # 新增悬空 = 0
```

- [x] `specs --check`：**新增悬空数 = 0**。基线实测 **25 条**（HEAD `087ea8f`，
      退出码 1，用 `git stash -u` 对比测得）。退出码 0 在本范围外不可达——不要为了
      让门变绿去动那 25 条。
      计数只随两件事变：`.trellis/spec/` 下 `.md` 的数量（**未提交的 decisions 文件
      就会改它**），以及 `docs/需求规格.md` 在不在（它 gate 掉全部 `section-ref`
      检查）。**别拿「数字变了」当环境噪声放过真实回归——要看的是新增项。**
- [x] 端到端：造一个带 `## 备选方案` 的任务 → `task archive` → 确认
      `.trellis/spec/backend/decisions/<slug>-<date>.md` 生成、`specrune specs` 能列出、
      自动提交含该文件
- [x] 反向端到端：归档本仓某个无备选段的存量任务 → 零文件 + 一条 `Warnings` +
      归档成功

## 5. 风险文件与回滚点

| 文件 | 风险 | 回滚 |
|---|---|---|
| `core/internal/trellis/ops.go` | `ValidateProject` 是唯一收敛点，加错会让 `task validate` 在别处误触发 | 删掉新增的 `append` 条件分支 |
| `core/internal/trellis/store.go` — `StartTask` | 插错位置 → 零副作用失效（拒绝发生在写盘之后） | 删掉新闸门整块 |
| `core/internal/trellis/store.go` — `ArchiveTask` | 插错位置 → 被拒归档留下孤儿文件 | 删掉回写段 |
| `core/internal/trellis/store.go` — `autoCommitArchive` 签名 | 唯一的跨切面改动 | 改回签名 + 调用点 `:1023` |
| `core/internal/trellis/speccheck.go` | 豁免写成路径匹配过宽 → 误豁免其他规范文件 | 豁免条件必须是 `/decisions/` 子串，不得放宽 `pathLikeToken` |
| `core/internal/trellis/scaffold.go` / `workflowtemplates.go` | 模板不同步 → 新项目行为与本仓不一致 | 两份一起回滚 |

**B 与 C 是两个独立开关**：B3 的闸门块与 C3 的回写段可各自单独删除，互不依赖。
唯一真跨切面的是 C4 的签名变更。
