---
status: VERIFIED
sources:
  - path: core/internal/specrune/context.go
    lines: 329-373, 392-415, 442-457, 463-472, 477-516, 535-573, 588-608, 612-647, 666-684, 797-817, 940-994, 1049-1075
  - path: core/internal/specrune/snapshot.go
    lines: 54-67, 83-91, 92-113, 130-141
  - path: core/internal/specrune/dispatch.go
    lines: 36-57, 66-70, 111-125
  - path: core/internal/ipc/methods.go
    lines: 83-84, 88-106, 171-179
  - path: core/internal/cli/context.go
    lines: 301-340, 366-381, 387-431
  - path: core/internal/cli/codex_hook.go
    lines: 186-204
  - path: core/internal/cli/misc.go
    lines: 425-427
  - path: core/internal/specrune/ops.go
    lines: 412-513
  - path: core/internal/specrune/task.go
    lines: 458-513
  - path: core/internal/specrune/packages.go
    lines: 247-271
  - path: core/internal/specrune/speccheck.go
    lines: 236-260
  - path: core/internal/specrune/compile_admission_test.go
    lines: 20-67, 69-96, 122-150, 233-278
  - path: core/internal/cli/context_compile_test.go
    lines: 17-73, 129-138, 201-299
  - path: core/internal/cli/lifecycle_test.go
    lines: 18-25
  - path: core/internal/cli/codex_hook_test.go
    lines: 272-274
  - path: core/internal/specrune/context_budget_test.go
    lines: 63-66
  - path: .specrune/spec/injection-chain.md
    lines: 65-74, 229
  - path: .specrune/spec/injection-runtime.md
    lines: 272-289
  - path: .specrune/spec/backend/injection-chain-impl.md
    lines: 120-145, 294-301, 355-374
  - path: .specrune/spec/backend/disk-format.md
    lines: 288-295
  - path: .specrune/spec/backend/agent-plugin-contract.md
    lines: 168-176
  - path: .specrune/spec/backend/package-symmetry.md
    lines: 42
  - path: .specrune/spec/guides/cli-command-inventory.md
    lines: 124-131
  - path: .specrune/.state/snapshots/20261123T094150Z-62fd4c.json
  - path: .specrune/tasks/11-23-compile-missing-file-ledger/prd.md
    lines: 3
revision: c16db40a167f49aff2440cb04f38f59b9c771e3c
---

# context compile：清单指向不存在文件时在哪丢、怎么补账

研究问题：清单（implement.jsonl / check.jsonl 的 `file`）指向磁盘上不存在的路径时，`context compile` 在哪一步把它丢掉；让这次丢弃同时出现在快照 `dropped`（带原因）与 stdout `warnings` 的最小改动是什么，且不改变已存在文件的行为。

## 0. 结论先行

| 结论 | 证据 |
|---|---|
| **格式正确的 `{"file": …}` 条目指向不存在的文件，HEAD 已经进快照 `dropped`**，原因文本 `"（路径不存在——清单里写的路径可能错了）"`。它缺的只是 stdout `warnings`（以及注入块、stderr 里的任何提及）。 | `core/internal/specrune/context.go:392-401`；受控实验 L2/L10；既有测试 `compile_admission_test.go:122-150` 已锁住 dropped 半边 |
| 丢弃点只有一处：`materializeFile` 读不到就 `return nil`（:814-816）→ `materializeCandidate` 返回 nil（:802-803）→ `CompileContext` 的 `len(items)==0` 分支记 `DroppedEntry` 后 `continue`（:392-401）。**该分支没有 `res.Warnings = append`**，所以 `warnings` 键（`omitempty`）不出现。 | `context.go:392-401`、`ipc/methods.go:178` |
| **最小改动 = 在 :395 的 `res.Dropped = append` 旁加一行 `res.Warnings = append(...)`**，复用同一个 `materializeFailureReason` 结果。不碰 `readManifest`、不碰已存在文件的任何分支。 | 见 §7 |
| **PRD 的前提只对了一半。** prd.md:3 说「快照 entries/dropped 与 stdout warnings 都零提及」——对格式正确的条目不成立（dropped 已有）。真正「三处零提及」的是另一层：`readManifest` 对**坏 JSON 行**（:552-554）和**无 file/path 键的行**（:560-562）静默 `continue`。复现快照 `20261123T094150Z-62fd4c.json` 的 `droppedCount: 0` 只能由这一层解释。 | §1.2、§1.4 |
| `task validate` **不检查** `file` 是否存在，也**看不到**坏行（`ReadContextFile` 同样静默跳过）。`specs --check` 只扫 `.specrune/spec/**` 正文引用，不读清单。 | `ops.go:455-468`、`task.go:480-490`、`speccheck.go:237`、`packages.go:247` |
| 规范里**没有**「每次跳过有原因」这句；它只出现在 prd.md:3。最接近的契约是 injection-runtime.md:274「回答为什么某条规范没被注入」与 injection-chain-impl.md:300-301「丢了的记进 Dropped 并在 stderr 说明」。 | §5 |

## 1. Trace：清单加载 → 候选 → 存在性 → 物化 → 快照 → stdout

全部 VERIFIED（读 HEAD `c16db40` 源码 + 受控实验）。

### 1.1 主路径

| 步 | 位置 | 做什么 |
|---|---|---|
| ① 读清单 | `context.go:364` `manifestEntries, warns := readManifest(repoRoot, taskDir, agent)` | 只读 `<taskDir>/<agent>.jsonl`（:536）。research 角色不走这里（:329-361 分支不调 readManifest）。 |
| ② 逐行解析 | `context.go:548-571` | 空行跳过；`json.Unmarshal` 失败 **静默 continue**（:552-554）；`_example` 跳过（:555-558）；`ref := firstNonEmpty(obj["file"], obj["path"])`，`ref==""` **静默 continue**（:559-562）；`rel := normalizeCandidatePath(repoRoot, ref)`（:566）只做路径归一化（`\`→`/`、去 `./`、试 `.specrune/` 前缀），**不判存在性**（:666-684）。产出 `candidate{Rel, Source:"manifest", Reason, Kind: file\|directory}`。 |
| ③ 拼候选 + 去重 | `context.go:373` `cands = dedupeCandidates(cands)` | 按归一化 `Rel` 去重、保留首次出现、`IsArtifact` 取并集（:588-608）。 |
| ④ 物化 | `context.go:391` `items := materializeCandidate(repoRoot, c, budget, maxFile, maxArtifact)` | `materializeCandidate` :797-805：`Kind=="directory"` → `materializeDirectory`；否则 `materializeFile`，`m == nil` → `return nil`（:802-803）。 |
| ④′ **丢弃点** | `context.go:812-816` `materializeFile` | `full := filepath.Join(repoRoot, …)`；`data, err := readContained(repoRoot, full)`；`if err != nil { return nil }`（:814-816）。`readContained` :1049 → `resolveContained` :1058-1059 先 `filepath.EvalSymlinks(full)`，路径不存在时此处报错。 |
| ⑤ 记账 | `context.go:392-401` | `len(items)==0` → `res.Dropped = append(res.Dropped, DroppedEntry{File: c.Rel, Reason: materializeFailureReason(repoRoot, c), Source: c.Source, Bytes: 0})`；`continue`。**没有 Warnings、没有 Block、没有 stderr。** |
| ⑤′ 非空 items 的丢弃 | `context.go:407-415` | `!m.Inlined` → `Dropped{Reason: m.DropReason, Bytes: m.Original}`；`m.Warning != ""` → `res.Warnings`（:442-444）。 |
| ⑥ 块与哈希 | `context.go:454-457`、`:477-484` | `manifestWarnings`（只有 readManifest 返回的告警）加「规范清单**未能读取**」头后前置进 Block；`res.Hash = sha256(res.Block)`；`Stable = prev.Hash == res.Hash`。**Warnings 不参与 Hash/Stable。** |
| ⑦ 快照 | `context.go:491-516` | `SnapshotRecord{Entries: res.Entries, Dropped: res.Dropped, Warnings: res.Warnings}`（:504-507）；`SaveSnapshot` :515。 |
| ⑧ stdout | `cli/context.go:387-399` → `:301-340` | `ContextCompileOut{Role, Task, Context: res.Block, SnapshotID, Warnings: res.Warnings}`（:397）；`json.Marshal` 单行输出；`Warnings` 标 `omitempty`（`ipc/methods.go:178`）→ 空则键消失。stderr 只写 `compileBudgetWarning`（:335；:366-381 仅 `Bytes≥Budget` 或 `BudgetDrops>0` 时非空）。 |

### 1.2 「返回/continue 于不存在」的函数与已有记录

| 函数 | 行为 | 是否已记录 |
|---|---|---|
| `materializeFile`（context.go:812-816） | `readContained` 出错 → `return nil` | 本身不记录；由调用方 ⑤ 记 `Dropped` |
| `materializeCandidate`（:802-803） | `m == nil` → `return nil` | 否 |
| `materializeFailureReason`（:612-647） | 重跑 `os.Stat`：`os.IsNotExist` → `c.Reason + "（路径不存在——清单里写的路径可能错了）"`（:616-617）；其他 stat 错 → `"（无法访问：%v）"`（:619）；目录类四种（:625/:629/:632/:634）；`Kind==file` 却是目录 → `"（该路径是目录，清单却按单文件声明）"`（:637）；`readContained` 错 → `"（读取失败：%v）"`（:639-640）；兜底 `"（未能物化为注入块）"`（:642） | 只产出文本 |
| `readManifest`（:539-541） | 清单文件本身不存在 → 返回 warning `"%s.jsonl 不存在——子代理只会收到任务产物上下文"` | 是：进 `res.Warnings`（:365）、`manifestWarnings`（:366）→ Block（:454-457）→ 快照 `warnings` |
| `readManifest`（:552-554、:560-562） | 坏 JSON 行 / 无 file 键 → `continue` | **否，三处零提及** |

grep 结论（`core/internal/specrune`、`core/internal/ipc`、`core/internal/cli`）：`DroppedEntry` 生产者只有四处——`context.go:395`、`context.go:409`、`research_navigation.go:78`、`research_navigation.go:94`；`res.Warnings` 生产者见 §2.3。没有任何代码在 readManifest 的行级跳过处写账。

### 1.3 受控实验（HEAD 构建，`%TEMP%\sr-exp`）

`implement.jsonl` 10 行，`check.jsonl` 1 行，结果：

| 行 | 形态 | entries | dropped | stdout warnings | 快照 warnings 键 |
|---|---|---|---|---|---|
| L1 | `.specrune/spec/real.md` 存在 | ✓ | — | 无（键省略） | 无 |
| L2 | `{"file":".specrune/spec/ghost.md"}` 合法 JSON | — | `reason: "L2-missing-valid-json（路径不存在——清单里写的路径可能错了）"`, `bytes: 0`, `source: manifest` | **无** | **无** |
| L3 | 尾随逗号（坏 JSON） | — | — | 无 | 无 |
| L4 | `{"reason":"…"}`（无 file/path） | — | — | 无 | 无 |
| L5 | `type: directory`，目录不存在 | — | `"L5-missing-dir（路径不存在…）"` | 无 | 无 |
| L6 | `{"file":".specrune/spec/*.md"}`（glob） | — | `"L6-glob-literal（无法访问：CreateFile C:\…\spec\*.md: The filename, directory name, or volume label syntax is incorrect.）"` | 无 | 无 |
| L7 | `spec/real.md`（归一化后与 L1 同） | 归一化去重，仍 1 条 | — | 无 | 无 |
| L9 | L2 的重复 | — | 单条 dropped | 无 | 无 |
| L10 | 旧键 `path` | — | `"路径不存在"` | 无 | 无 |

快照 `meta.droppedCount: 4`、`entryCount: 2`；stdout 恰好四键 role/task/context/snapshotId；stderr 空；Block 无任何 dropped 提及。`check.jsonl` 的 ghost 单独编译 → 独立 dropped，同样无 warnings。

### 1.4 复现快照 `20261123T094150Z-62fd4c.json` 的解读（INFERRED）

该快照：agent=implement，`entryCount 2`（`sessions-memory.md` 24713 B、`prd.md` 5289 B），`droppedCount 0`、`dropped: null`、无 `warnings`。git 考古：`git log -S materializeFailureReason` 仅命中首个提交；`git show v0.11.2:core/internal/specrune/context.go` 已含该路径（:394/:608/:613）；`git diff v0.11.2..HEAD -- context.go` 只动 Appendix 拆分。所以 **v0.11.2 二进制对合法条目同样会记 dropped**。`droppedCount: 0` 的可行解释只剩：

1. 那一行是坏 JSON 或缺 `file`/`path` 键 → `readManifest` :552-562 静默跳过（最可能）；
2. 那一行带 `_example`（设计内跳过）；
3. 那一行写在 `check.jsonl`，而编译角色是 implement（readManifest 只读 `<agent>.jsonl`，:536）；
4. 当时跑的是比 v0.11.2 更老、尚无 `materializeFailureReason` 的二进制（无法从 git 排除，但与 session 记录「全局 v0.11.2」矛盾）。

归档的 `implement.jsonl`（`ebeef64` 与 `c16db40^` 两个版本）都只有那一行存在的文件，缺失行只存在于 09:41Z 的工作区，无法从 git 复原。

## 2. 既有 `DroppedEntry` 形态与 `warnings` 词汇

### 2.1 结构体（verbatim，`core/internal/specrune/snapshot.go:83-90`）

```go
type DroppedEntry struct {
	Kind   string `json:"kind,omitempty"`
	File   string `json:"file"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Bytes  int `json:"bytes"`
}
```

- `SnapshotRecord`（:130-141）：`Entries []SnapshotEntry json:"entries"`、`Dropped []DroppedEntry json:"dropped"`、`Warnings []string json:"warnings,omitempty"`（注释 :135-140：「清单读不到、快照落盘失败等」；「告警只走 stderr，而 stderr 进不了任何会话」）。
- `SnapshotMeta.EntryCount/DroppedCount`（:104-105）。
- `ipc/methods.go:83-84` 是类型别名 `SnapshotEntry = specrune.SnapshotEntry`、`DroppedEntry = specrune.DroppedEntry`；`ipc.CompileResult.Dropped json:"dropped"`（:100）、`Warnings json:"warnings,omitempty"`（:105）；`ContextCompileOut.Warnings json:"warnings,omitempty"`（:178）。
- 派发底单 `DispatchDrop{Kind omitempty, File, Reason}`（`dispatch.go:51-55`，**无 Bytes**），由 `res.Dropped` 逐条转换（:124-125）。

### 2.2 既有 `Reason` 取值（无枚举常量，全是自由文本）

| 生产者 | 文本形态 | 词汇风格 |
|---|---|---|
| `context.go:397` ← `materializeFailureReason` :617 | `<声明 reason>（路径不存在——清单里写的路径可能错了）` | **声明 reason 前缀 + 全角括号内的真实原因** |
| :619 | `<声明 reason>（无法访问：<err>）` | 同上 |
| :625 / :629 / :632 / :634 | `…（该路径不是目录，无法展开其中的规范文件）` / `（目录读取失败：<err>）` / `（目录下没有 markdown 文件）` / `（目录下 %d 个 markdown 全部未能物化）` | 同上 |
| :637 / :640 / :642 | `（该路径是目录，清单却按单文件声明）` / `（读取失败：<err>）` / `（未能物化为注入块）` | 同上 |
| `context.go:409` ← `materializeFile` :830 / :842 | `…（二进制文件，未内联；预算已耗尽，索引行亦未注入）` / `（二进制文件，未内联）` | 同上 |
| :907 / :921 | `…（总预算已耗尽，索引行亦未注入）` / `（总预算已耗尽，仅保留索引行）` | 同上 |
| `materializeDirectory` :955 → :966 / :976 | `目录 markdown 数量超过上限 %d，%d 个未注入`（逐文件，`Source: "directory"`） | 裸句 |
| `research_navigation.go:78` / `:94` | `导航因总预算不足未交付` / `导航不可读取: %v`（`Kind: "navigation"`, `Source: "scope"`） | 裸句，带 kind |

不变式（`injection-chain-impl.md:143-145`）：`Dropped.reason` 答「为什么没注入」，**不得**等于清单声明的 reason。`materializeFailureReason` 用「声明 reason +（真实原因）」同时保住两段信息。

### 2.3 既有 `res.Warnings` 生产者（`context.go`）

| 行 | 文本 |
|---|---|
| :319 | `活跃任务指针指向的目录不存在或已失效：%s` |
| :337 | `已采用派发底单 %s 的优先包（--package 未显式声明）: %s` |
| :347 | `优先包 %q 不在规范目录里（可用：见 specrune packages），已忽略` |
| :360 | research 导航告警 |
| :365 ← `readManifest` :539-541 | `%s.jsonl 不存在——子代理只会收到任务产物上下文` / `%s.jsonl 读取失败：%v` |
| :370 | `没有可用的任务目录，本次只注入任务无关的规范上下文。` |
| :425 / :428 | `research 报告已过期，注入块内已标注（req:…）: %s` / `…但注入预算已耗尽，块内未能标注…: %s` |
| :443 ← `m.Warning` | `二进制文件索引行因注入预算耗尽未写入块内: %s`、`候选因注入预算耗尽被淘汰，索引行亦未能写入块内: %s`（:908）、附录告警、`目录 %s 的超限截断裁决因注入预算耗尽未写入块内`（:977） |
| :468 | `%s.jsonl 没有未整理的条目（文件为空）` |
| :516 | `快照落盘失败：%v` |

词汇风格：中文陈述句、无句号（:370 除外）、路径用 `%s` 或 `%q`、错误用 `：%v`、必要时带 `——` 破折号。新告警应沿用「对象 + 发生了什么 +（原因）」的形态。

`compileBudgetWarning`（`cli/context.go:366-381`）不是 `res.Warnings` 的一部分：它是 stderr 的人类诊断，只在预算触顶时非空。

## 3. `specs --check` 与 `task validate` 对缺失清单文件的处理

| 命令 | 实现 | 对 `file` 不存在的处理 | 结论 |
|---|---|---|---|
| `task validate` | `ValidateProject`（`ops.go:418-513`） | 清单循环 :455-468：`os.Stat` 失败或是目录 → `continue`（清单缺失合法）；`ReadContextFile` 出错 → `%s 读取失败`；`len(RealEntries(rows)) == 0` → `%s 没有未整理的条目（子代理会拿到零规范上下文）`。**没有对 `rows[].File` 做 `os.Stat`。** | **VERIFIED：validate 不检查存在性。** 用户判断正确 |
| `task validate`（坏行） | `ReadContextFile`（`task.go:464-496`） | `json.Unmarshal` 失败 → `continue`（:480-483，注释「坏行跳过而不是让整个清单失效」）；`file`/`path` 皆空 → `continue`（:488-490） | **validate 也看不到坏行**，与 `readManifest` 同一盲区。函数头注释 :414-416 自述只查「会导致静默失效」的项，坏行恰恰是 |
| `specs --check` | `CheckSpecRefs`（`speccheck.go:237`） | 用 `ListSpecs` 枚举 `.specrune/spec/**/*.md`，扫 **规范正文**里的 index-ref / path-ref / anchor-ref / markdown 链接；不读 `.specrune/tasks/*/implement.jsonl` | VERIFIED：与清单无关 |
| `ListSpecs`（`packages.go:247-271`） | — | `filepath.WalkDir(SpecDir)` 只走磁盘 | VERIFIED：与清单无关 |

补一句：`ops.go:440-451` 的注释说明 validate 曾经「校验一个不存在的任务恒绿」并被修掉——同一类「静默绿」现在在清单行级仍然存在。

## 4. 既有测试与夹具风格

### 4.1 specrune 层（直接调 `CompileContext`）

文件 `core/internal/specrune/compile_admission_test.go`：

| 夹具/测试 | 行 | 内容 |
|---|---|---|
| `compileFixture(t, taskName) (root, taskDir)` | :25-40 | `t.TempDir()` + `TasksDir(root)/taskName` + 只写 `prd.md`；**故意不建 config.yaml**（LoadConfig 容忍缺失，走默认预算） |
| `writeManifest(t, root, taskDir, agent, lines...)` | :42-48 | 把行用 `\n` 拼接写到 `<taskDir>/<agent>.jsonl` |
| `writeSpecFile(t, root, rel, body)` | :50-58 | `MkdirAll` + 写规范文件 |
| `compileFor(t, root, taskDir, agent) *CompileResult` | :60-67 | `CompileContext(CompileParams{RepoRoot, TaskRef: taskDir, Agent})` |
| **`TestDroppedReasonTellsTruthAboutMissingFile`** | :122-150 | W5：ghost 路径 + 声明 reason「精心挑选的路径稳定性规范」→ 断言 `Dropped` 有记录、`Reason` 含「不存在」、`Reason != declared`。**未断言 `res.Warnings`** —— 改动必须在此加 `Warnings` 断言 |
| `TestDroppedReasonDistinguishesDirectoryFailures` | :152-186 | 空目录 → 「没有 markdown」；文件当目录 → 「不是目录」 |
| `TestManifestMissingWarnsInResultBlockAndSnapshot` | :233-278 | W4：清单不存在 → `Warnings`、Block「未能读取」、`Snapshot.Warnings`、磁盘 `warnings` 键四断言——**这是「告警要落快照」的既有锁，新告警应照此补一条** |
| `TestManifestDuplicatePathInjectedOnce` | :75-96 | W6：重复路径只注入一次、只计费一次 |
| `context_budget_test.go:63-66` `findDropped(res, file)` | — | 按 `File` 取 dropped 的 helper，可复用 |

### 4.2 cli 层（跑 `context compile` 命令）

文件 `core/internal/cli/context_compile_test.go`：

| 夹具/测试 | 行 | 内容 |
|---|---|---|
| `initProject(t) (root, *App)`（`lifecycle_test.go:18-25`） | — | `t.TempDir()` + `specrune.InitProject(root, {Developer:"alice"})` + `App{Stdout/Stderr: &strings.Builder{}, Cwd: root}` |
| `runCompile(t, app, args...) (raw, parsed)` | :27-43 | 跑 `app.cmdContext(["compile", args…])`，断言 stdout **恰好一行**且是合法 JSON |
| `requireKeys(t, parsed)` | :45-59 | 断言 role/task/context/snapshotId 四键恒在 |
| `seedSpec(t, root)` | :62-73 | 铺 `.specrune/spec/backend/index.md` |
| `createBudgetTask` / `seedBudgetFixture` | :203-235 | 用 `app.cmdTask(["create", …, "--no-start"])` 建任务、glob 找回目录名、写 3 条 3.6 KB 规范 + 清单 |
| warnings 键断言 | :129-138 | 合法 `--package` → `parsed["warnings"]` **不存在**；拼错包名 → `warnings` 非空 |
| `TestContextCompileBudgetFlag` / `loadCompileSnapshot` | :242-271 | 按 `snapshotId` 用 `specrune.LoadSnapshot` 读回快照，断言 `rec.Dropped` 非空 |
| `TestContextCompileDefaultBudgetUnchanged` | :276-299 | 断言 stdout 不多出 `bytes`/`budget`/`budgetDrops` 键（:294-298）——新告警只能走 `warnings`，不能加新键 |
| `codex_hook_test.go:272-274` | — | 构造带 `Dropped{missing.md}` + `Warnings` 的 `CompileResult`，断言 Codex 头 `dropped=1 warnings=1` 与 `Dropped: missing.md` 行——加告警后同类场景 `warnings` 计数会变，需核对 |

### 4.3 改动应扩展的测试（最小集）

1. `compile_admission_test.go:122-150` 加 `res.Warnings` 非空且含路径与「不存在」的断言（快照半边已锁，补 stdout 半边的源头）。
2. 同文件照 :233-278 的写法补一条：ghost 条目 → `Snapshot.Warnings` 落盘、磁盘 JSON 有 `warnings` 键。
3. `context_compile_test.go` 用 `createBudgetTask` + `writeManifest` 风格加一条端到端：stdout `warnings` 含 ghost 路径，`loadCompileSnapshot(...).Dropped[0].Reason` 含「不存在」；再断言「清单全部存在」时 `warnings` 键仍不存在（锁「不改变已存在文件的行为」）。

## 5. 规范契约原文

| 原文 | 位置 | 对本题的意义 |
|---|---|---|
| 「实际交付的条目清单，逐条附「为何被选中」」/「因字节预算被裁掉的候选，逐条附「被裁原因」」 | `.specrune/spec/injection-chain.md:69-70`（{#injection-snapshot}） | 快照契约只点名**预算**裁剪；物化失败进 Dropped 是实现层约定（下行） |
| 「物化失败 \| **无块**，`Dropped.Reason` 由 `materializeFailureReason` 给出 \| false \| 是（`:363`）」 | `.specrune/spec/backend/injection-chain-impl.md:129` | 明确要求 Dropped；**未要求 Warnings**（对比 :128 预算行「事实进 res.Warnings」）。`:363` 是过期行号（HEAD 为 :395） |
| 「req:injection-chain#injection-snapshot 的差异化承诺是「回答为什么某条规范没被注入」」 | `.specrune/spec/injection-runtime.md:274` | 「有原因」的权威表述 |
| 「**manifest 告警不得丢弃**：`readManifest` 刻意区分「清单不存在」与「读取失败」，丢弃返回值等于把两者一起丢进地板。**告警要进 prompt 正文**——stderr 子代理读不到。」 | `injection-runtime.md:276-278` | ① readManifest 的行级跳过也应遵守「不得丢弃」；② 若要子代理**看到**，warnings 字段之外还应进 Block |
| 「**丢弃原因不得沿用清单声明的 reason**：那是「为什么选中它」，不是「为什么没注入」。」 | `injection-runtime.md:279-281` | 新告警文本同样不得只写声明 reason |
| 「**清单零条目**只进 `Warnings`，`Entries` 仍非空——「没内容」和「没注入」是两个状态。」 | `injection-chain-impl.md:294` | drop 与 warning 的分工先例：**状态性事实 → Warnings；逐条取舍 → Dropped**。缺失文件两者都是：逐条进 Dropped，编译级再汇总一条 warning |
| 「丢了的记进 `Dropped` 并在 stderr 说明」 | `injection-chain-impl.md:299-301` | 语境是预算降级；代码里 stderr 只在预算触顶时写（`cli/context.go:335`）。对缺失文件这条**现状并未满足**——补 warnings 比补 stderr 更符合 :277「stderr 子代理读不到」 |
| 「拼错的包名**告警不静默**……`dispatch` 打 stderr，`context compile` 进单行 JSON 的 `warnings` 键」 | `.specrune/spec/injection-chain.md:229`、`backend/package-symmetry.md:42` | 「compile 的非致命问题 → `warnings` 键」的既有先例 |
| 「`warnings`（本次编译的告警，缺失即无告警）」 | `backend/disk-format.md:290` | 快照 `warnings` 键契约 |
| 「**不把内部字段当契约**：`context compile` 的 `entries` / `dropped` 等诊断字段不在稳定面内」 | `backend/agent-plugin-contract.md:175-176` | 往 `warnings` 数组加一条不改契约形态；加**新键**才需要登记 |
| 「触顶或因此丢条目时，`App.cmdContextCompile` 把诊断写 **stderr**……**不**扩 stdout 的 JSON 键」 | `guides/cli-command-inventory.md:128-131` | 再次确认：不得为缺失文件新增 stdout 键 |
| 「每次跳过有原因」 | **仅** `.specrune/tasks/11-23-compile-missing-file-ledger/prd.md:3` | `.specrune/spec/**`、`workflow.md`、`.agents/skills/**` 全文 grep 无此句。PRD 引用时应改指 injection-runtime.md:274 |

「drop 还是 warning」的裁决规则，规范里只有 :294 这一条先例（状态 vs 逐条）和 :128-129 的表格（预算行双记、物化行单记）。没有明文禁止物化失败也进 Warnings；补上是**扩展**不是**违约**。

## 6. 风险提示

| 场景 | 现状（HEAD） | 加 warnings 后 | 标签 |
|---|---|---|---|
| `type: "directory"` 目录不存在 | `materializeDirectory` :944 `return nil` → :395 dropped「路径不存在」 | 1 条 warning，与单文件同形 | VERIFIED（实验 L5） |
| `directory:` 下超 20 个 md | 逐文件 `DropReason = verdict`（:966/:976），走 :407-415 分支（items 非空） | **不受影响**（改动只在 :392 分支）；这些行已有 :977 的 Block 内 Warning（仅块放不下时） | VERIFIED |
| glob `*.md` | 无 glob 展开；`os.Stat` 在 Windows 返回非 IsNotExist 错误 → dropped 原因「无法访问：CreateFile …syntax is incorrect」；Linux 下 stat `*.md` 得 ENOENT → 「路径不存在」 | 同形 1 条 warning，但**原因文本随 OS 变** | Windows VERIFIED（L6）；Linux INFERRED |
| 同一清单重复路径 | :373 按归一化 `Rel` 去重，保留首条 → 1 条 dropped | 1 条 warning（因为改在去重之后的循环里）；若改在 readManifest 则会双报 | VERIFIED（L7/L9） |
| 缺失文件同时在 implement.jsonl 与 check.jsonl | 每个 compile 只读 `<agent>.jsonl`（:536），两次编译互不可见 → 各自 1 条 dropped | 各自 1 条 warning；无跨清单交互 | VERIFIED（check 单独实验） |
| `spec/x.md` 与 `.specrune/spec/x.md` 同指一文件 | :566 归一化后才去重 | 1 条 | VERIFIED（L7 原理） |
| 条目带 `_example` | :555-558 设计内跳过 | 不变 | VERIFIED |
| 坏 JSON / 无 file 键 | :552-562 静默 | **仍静默**——本题最小改动不覆盖；要覆盖需在 readManifest 返回告警，但那会流入 `manifestWarnings` 并被 :454-457 冠以「规范清单**未能读取**」头（误标），需另开渠道或改头 | VERIFIED |
| `Source: "artifact"` 候选（prd.md 等）缺失 | 若到达 :392 也会被同样记账；`artifactCandidates` :698-724 是否先 stat 未逐行核 | 已存在文件路径不变 | INFERRED |
| `res.Hash` / `Stable` | 只对 `Block` 做 sha256（:477-484） | 不受 warnings 影响 | VERIFIED |
| Codex hook 头 | `included=%d truncated=%d dropped=%d warnings=%d`（`codex_hook.go:186`）+ `Warning:` 行（:194）+ `Dropped:` 行（:202） | `warnings` 计数 +1，多一行 `Warning:`；`codex_hook_test.go:272-274` 的同类断言需核对 | VERIFIED |
| 派发底单 `dispatch` | `Dispatch` 固定 agent=research（`dispatch.go:100-105`），research 分支不读清单 | 不受影响 | VERIFIED |
| `snapshot show`（`cli/misc.go:425-427`） | 打印 dropped 列表 | 不变 | VERIFIED |

## 7. 最小改动建议（不在本研究里实施）

```go
// core/internal/specrune/context.go:392-401，现状
if len(items) == 0 {
	res.Dropped = append(res.Dropped, DroppedEntry{
		File:   c.Rel,
		Reason: materializeFailureReason(repoRoot, c),   // :397
		Source: c.Source,
		Bytes:  0,
	})
	continue
}

// 改为（+2 行，-1 行）
if len(items) == 0 {
	reason := materializeFailureReason(repoRoot, c)
	res.Dropped = append(res.Dropped, DroppedEntry{File: c.Rel, Reason: reason, Source: c.Source, Bytes: 0})
	res.Warnings = append(res.Warnings, fmt.Sprintf("清单条目未注入 %s：%s", c.Rel, reason))
	continue
}
```

- 放在 :392 分支而非 `readManifest`：① 在去重之后（不双报）；② 覆盖 manifest / directory / artifact 三种来源且共用同一份原因文本；③ 不进 `manifestWarnings`，避免被 :454-457 的「未能读取」头误标。
- 文本形态对齐 :908 `候选因注入预算耗尽被淘汰，索引行亦未能写入块内: %s`——「对象 + 发生了什么 +（原因）」。`reason` 已含「声明 reason（路径不存在…）」，警告里不再重复声明 reason。
- 传播链零改动即生效：`res.Warnings` → `ContextCompileOut.Warnings`（`cli/context.go:397`）→ stdout `warnings`；→ `SnapshotRecord.Warnings`（`context.go:507`）→ 磁盘 `warnings`；→ `ipc.CompileResult.Warnings`（:429）→ Codex hook。不新增 stdout 键，不碰 Hash/Stable，不改已存在文件的任何分支。
- 若 PRD 决定把「坏行也零提及」纳入范围，那是第二处改动（`readManifest` :552-562 + `ValidateProject` 用一个能报坏行号号的读取），与本题的一行改动独立；建议在 PRD 里拆成两条 AC，并把 prd.md:3 的前提改为「dropped 已有、warnings 缺；坏行三处皆无」。

## Sources

| # | 来源 | 支撑的断言 | 标签 |
|---|---|---|---|
| 1 | `core/internal/specrune/context.go:364-366` | readManifest 调用、告警分流（res.Warnings 与 manifestWarnings） | VERIFIED |
| 2 | `context.go:373` | 去重在物化之前 | VERIFIED |
| 3 | `context.go:391-401` | `len(items)==0` → Dropped + continue，无 Warnings | VERIFIED |
| 4 | `context.go:407-415`、`:442-444` | 非 Inlined → Dropped；m.Warning → res.Warnings | VERIFIED |
| 5 | `context.go:454-457`、`:463-472` | manifestWarnings 进 Block（「未能读取」头）；空清单告警 | VERIFIED |
| 6 | `context.go:477-484` | Hash 只对 Block；Stable 比 Hash | VERIFIED |
| 7 | `context.go:491-516` | SnapshotRecord 携带 Entries/Dropped/Warnings；SaveSnapshot | VERIFIED |
| 8 | `context.go:535-573` | readManifest：只读 `<agent>.jsonl`；坏行/无键静默 continue；归一化不判存在 | VERIFIED |
| 9 | `context.go:588-608` | dedupeCandidates 保留首条、IsArtifact 并集 | VERIFIED |
| 10 | `context.go:612-647` | materializeFailureReason 全部原因文本 | VERIFIED |
| 11 | `context.go:666-684` | normalizeCandidatePath 行为 | VERIFIED |
| 12 | `context.go:797-816` | materializeCandidate/materializeFile 的 `return nil` | VERIFIED |
| 13 | `context.go:830`、`:842`、`:907-908`、`:921`、`:955-977` | 其余 DropReason/Warning 文本 | VERIFIED |
| 14 | `context.go:1049-1059` | readContained/resolveContained 先 EvalSymlinks | VERIFIED |
| 15 | `core/internal/specrune/snapshot.go:83-90` | DroppedEntry 字段与 JSON 键 | VERIFIED |
| 16 | `snapshot.go:130-141` | SnapshotRecord 键、Warnings omitempty 及注释 | VERIFIED |
| 17 | `core/internal/specrune/dispatch.go:51-55`、`:124-125` | DispatchDrop 无 Bytes；由 res.Dropped 转换 | VERIFIED |
| 18 | `core/internal/ipc/methods.go:83-84`、`:100`、`:105`、`:171-179` | 类型别名；CompileResult/ContextCompileOut 的 warnings omitempty | VERIFIED |
| 19 | `core/internal/cli/context.go:301-340`、`:366-381`、`:387-399` | stdout 单行 JSON；stderr 仅预算告警；Warnings 透传 | VERIFIED |
| 20 | `core/internal/cli/codex_hook.go:186-204` | Codex 头计数与 Warning/Dropped 行 | VERIFIED |
| 21 | `core/internal/specrune/ops.go:418`、`:455-468` | ValidateProject 不查 file 存在性 | VERIFIED |
| 22 | `core/internal/specrune/task.go:464-496` | ReadContextFile 静默跳过坏行 | VERIFIED |
| 23 | `core/internal/specrune/packages.go:247-271` | ListSpecs 只走磁盘 | VERIFIED |
| 24 | `core/internal/specrune/speccheck.go:237` | CheckSpecRefs 只扫规范正文 | VERIFIED |
| 25 | `core/internal/specrune/compile_admission_test.go:25-67`、`:122-150`、`:233-278` | 夹具与既有测试 | VERIFIED |
| 26 | `core/internal/cli/context_compile_test.go:27-73`、`:129-138`、`:203-299`；`lifecycle_test.go:18-25` | cli 层夹具与 warnings 键断言 | VERIFIED |
| 27 | `core/internal/cli/codex_hook_test.go:272-274` | Codex 头 dropped/warnings 计数断言 | VERIFIED |
| 28 | `.specrune/spec/injection-chain.md:65-74`、`:229` | 快照契约；告警不静默 → warnings 键 | VERIFIED |
| 29 | `.specrune/spec/injection-runtime.md:272-289` | 降级必须说真话四条 | VERIFIED |
| 30 | `.specrune/spec/backend/injection-chain-impl.md:120-145`、`:294-301`、`:360-374` | 物化失败表格；状态 vs 逐条；两个 reason | VERIFIED |
| 31 | `.specrune/spec/backend/disk-format.md:290`；`agent-plugin-contract.md:175-176`；`package-symmetry.md:42`；`guides/cli-command-inventory.md:128-131` | warnings 键契约；不扩 stdout 键 | VERIFIED |
| 32 | `.specrune/tasks/11-23-compile-missing-file-ledger/prd.md:3` | 「每次跳过有原因」唯一出处；spec 全文无此句 | VERIFIED（grep） |
| 33 | `.specrune/.state/snapshots/20261123T094150Z-62fd4c.json` | droppedCount 0 / 无 warnings | VERIFIED |
| 34 | 复现快照成因（坏行 / `_example` / 写错清单 / 旧二进制） | 解释 33 的四种可能 | INFERRED |
| 35 | Linux 下 glob 的 stat 返回 ENOENT → 「路径不存在」 | §6 | INFERRED |
| 36 | `artifactCandidates` 对缺失产物的处理 | §6 | INFERRED |
| 37 | 受控实验（HEAD 构建 `%TEMP%\sr-head\specrune-head.exe`，夹具 `%TEMP%\sr-exp`） | §1.3 全表 | VERIFIED |
| 38 | git 考古：`git log -S materializeFailureReason`、`git show v0.11.2:…context.go`、`git diff v0.11.2..HEAD -- context.go` | §1.4 | VERIFIED |
