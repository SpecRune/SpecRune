# design：归档回写决策到 `decisions/` 分区（兑现 #597）

> 本文件自身是活跃任务的 design.md，因此**必须**含 `## 备选方案` 章节——否则本任务
> 落地后的 `specrune task start` 会把自己的门拒掉。自证自洽，不是形式主义。

## 1. 边界

| 做 | 不做 |
|---|---|
| `design.md` 备选章节的**别名约定 + 激活门**（B） | 不做 spec 正文禁历史叙事检查（A，另议） |
| 归档时从 `design.md` **提取**决策段与备选段，回写 spec 树（C） | 不生成决策内容——`archive` 是无 LLM 的 CLI 命令，只能提取 |
| 让 `decisions/` 免于 `path-ref` 校验 | 不放宽 `path-ref` 的判定规则本身（会影响全部规范文件） |
| 修 `task validate` 裸 slug 恒绿 | 不修 `LoadSpecFile` 的 off-by-one（遗留项，见 §7） |

**核心不变式**：`decisions/` 是从既有工件**提取**的投影，不是第二个真相源。它不新增
任何判断——任务目录存判断，规范树存投影，两者单向。

## 2. B 侧：备选章节的别名与门

### 2.1 别名与判据

```go
// AlternativesHeadings 是 design.md 里「备选方案」章节的合法标题。
//
// 只认两个别名是刻意的：本仓 12 篇 design.md 里 8 篇有取舍内容，标题却各写各的
// （「权衡记录」「取舍」「权威约束 / 取舍」「关键决策与权衡」…）。立两个共同锚点
// 而不是放宽匹配——再多认一种写法就回到「标题各写各的」原点，而一个认不出的门
// 会让人立刻学会绕过它。
var AlternativesHeadings = []string{"备选方案", "Alternatives considered"}
```

判据（`hasAlternativesSection`）：

1. ATX 标题，`##` 起（2 级）——`###` 更深层不算，避免把子节误判成顶层章节；
2. 剥掉开头章节编号前缀（`## 6. 备选方案` 认）；
3. 标题正文与别名**相等**（非包含）——`## 备选方案与风险` 不认，否则又变成模糊匹配；
4. 英文别名大小写不敏感。

**放宽只有编号前缀与大小写两处。** 本仓 design.md 一律带章节编号，硬要求
`## 备选方案` 会把自家写法判红；那是会让人立刻学会绕过的误报，而一个能被绕过的门
等于没有门。

**不做代码围栏状态机。** `speccheck.go` 里有现成一份（子任务 A 的产物），复制一份
等于制造「两份实现都没有明显错误」的那类分歧。方向上安全：围栏内的标题只会让门
**放过**一节，不会拦下一次合法启动。

### 2.2 校验挂载点

`ValidateProject`（`core/internal/trellis/ops.go`，约 `:256-323`）——它是「校验单个
任务工件」的既有收敛点，已检查清单非空、title/description 齐备。加一条：

```
design.md 存在 && !hasAlternativesSection → append problem
```

`designAlternativesProblem` 单独成函数，因为 `ValidateProject` 与 `StartTask` 要用
**同一句**文案——两处措辞漂移会让用户以为是两个问题。

调用点：`ValidateProject` 全仓只有 `cli/task.go:942`（`taskValidate`）一个，另有
§2.3 新增的 `StartTask`。**没有别处会被意外触发**——这是选 `ValidateProject` 而非
`IterActiveTasks` 的理由。

### 2.3 激活门与零副作用

插在 `StartTask`（`core/internal/trellis/store.go:690`）内，与既有上下文清单闸门
（`:707-722`，`if !allowEmptyContext`）**并列**。

零副作用由位置保证，不靠额外检查：`StartTask` 在 `:722` 之前的动作全是只读或纯内存
——`ResolveTaskDir`（`:691`）、`os.Stat`（`:695`）、`CanonicalTaskRefOrRaw`（`:698`）、
`&StartResult{}`（`:701`）；第一个写动作是 `recordStartState`（`:733`/`:750`），
其后是 `RunTaskHooks`（`:736`/`:754`）与 `SetActiveTask`（`:743`）。新门插在 `:722`
之后即**继承**这一性质。CLI 层测试直接断言 `status` 仍为 `planning`、`branch` 仍为
`null`、`SessionsDir` 为空。

`archive/` 豁免**零代码**——`IsWithinTasksDir`（`store.go:255-268`）已内建两道判定：
父目录必须等于 `TasksDir`，且 `Base != DirArchive`。`tasks/archive/2026-10/foo` 两道
都过不了。

**不提供旁路 flag。** workflow.md 的纪律是「Add `design.md` when there is a real
technical decision to make」——没有技术决策的任务根本不该有 design.md，所以
「有 design.md 却缺备选段」不存在需要旁路的合法状态。加 flag 等于承认这个状态合法。

### 2.4 `task validate` 裸 slug 恒绿

`ValidateProject` 走 `ResolveTaskRef`，裸名只是 `.trellis/tasks/<name>` 字面拼接，
不走 `ResolveTaskDir`/`FindTaskByName` 的后缀匹配。传 `my-task` 会去校验一个不存在
的路径，`LoadTask` 返回 `(nil, nil)` 被当成「没问题」。

**纳入范围的理由**：§2.3 的拒绝文案明确把用户导向 `specrune task validate <ref>`。
一个对拼错名字恒绿的校验器不是校验器——留着这个洞，新门的报错指给用户一条死路。

修法：解析不出任务目录时报错而非静默通过。**不合并两套解析**——`ResolveTaskRef` 的
字面拼接是 `task.json` 读取路径的既有契约，改它会波及所有按裸名读 task.json 的调用点，
那是独立任务。

## 3. C 侧：归档回写

### 3.1 提取器

新建 `core/internal/trellis/decisionrecord.go`。

```go
// extractDecision 从任务的 design.md 抽取决策段与备选段。
// 找不到备选段时 ok=false——调用方据此跳过回写并记 Warnings，不阻断归档。
func extractDecision(taskDir string) (decision, alternatives string, ok bool)
```

- 章节识别**复用 §2.1 的同一套判据与 `AlternativesHeadings`**，不重定义。原契约里
  「直接复用，不要重定义」是硬要求：两份实现都没有明显错误时，人会去改错的那份。
- 决策段：取第一个 `## Decision`（中文 `## 决策` 亦可）。**找不到决策段不阻断**——
  只要备选段在就仍有价值；两者皆无才返回 `ok=false`。
- 只抽这两个段，不抽整篇——`## 1. 背景` / `## 2. 实现` 这类章节对「决策留痕」无用，
  搬进规范树只会污染它。

### 3.2 层推断

```go
// inferLayer 从 implement.jsonl + check.jsonl 推断该任务改的是哪一层规范。
func inferLayer(repoRoot, taskDir string) (layer string, ok bool)
```

- 用既有 `ReadContextFile`（`task.go:396`）+ `RealEntries`（`task.go:436`）。
- **只筛 `.trellis/spec/` 前缀的条目**。实测 `file` 字段有四类异质取值：spec 文件、
  `docs/需求规格.md`、任务内 `research/*.md`、任务自身 `prd.md`。不筛会把
  `docs/需求规格.md` 算成 spec 引用。
- **两侧都 `TrimSpace`**——注意 `ContainsContextEntry`（`ops.go:57-71`）的归一化是
  **不对称**的：入参 `filepath.ToSlash(strings.TrimSpace(file))`，清单侧只有
  `filepath.ToSlash(r.File)`。`ReadContextFile` 只对整行 `TrimSpace`，不裁 `file`
  字段内部的空白，照抄那个不对称形态会漏配带尾随空白的条目。这里两侧都裁：我们做的是
  **按层计数**而非精确成员判定，裁剪严格更对且零成本。
- 取计数最多的层；**并列时取字典序首**——保证两次运行产出一致，diff 干净。
- 零命中 → 落点降级 + `Warnings`，**不静默猜一个层**。
- **不用 `task.json` 的 `package` 键**：实测 46 个 task.json 无一有该键。

### 3.3 落点与层推导不失真

落点 `.trellis/spec/<layer>/decisions/<task-slug>-<YYYY-MM-DD>.md`。

`decisions/` 是**普通子目录**——`ListSpecs`（`packages.go:227-251`）的 `WalkDir`
递归不限层数，遇到目录 `return nil` 继续下潜。**不需要任何注册或白名单。**

层推导：`LoadSpecFile`（`spec.go:58-65`）按 `len(parts)` 分档。decisions 文件是
**5 段**，走 `else` 分支 → `Layer = parts[2]` = `"backend"`、`Package = ""`，
与同层兄弟文件**完全一致**。`decisions` 那一段被整体吞掉，不进任何字段——正是我们要的
（它是分区，不是层）。

排序位置：按 `Path` 字典序（`packages.go:249`），`decisions/` 会插在 `backend/` 分组
首位（`e` < `i`）。可接受。

**禁止创建 `decisions/index.md`**：`IsIndex` 判据是 `Base == "index.md"`
（`spec.go:91`），一旦创建就会被解析 Guidelines Index 表（`spec.go:94-96`），
凭空多出一堆 `index-ref`。

### 3.4 接入 `ArchiveTask`

插入点：`validateBranchMetadata` 通过之后（`store.go:941`）、`data["status"] = ...`
之前（`:951`）。该处注释已标明是「在任何变更之前」的关口，其前的拒绝都是零副作用的。
**回写是有副作用的写盘动作**，必须排在所有硬校验之后，否则一次被拒绝的归档会留下孤儿文件。

失败只进 `res.Warnings`（`store.go:888-895` 的 `Warnings []string`），归档继续。
既有 3 处同款写法：`:937-938`、`:977-979`、`:1025`。

### 3.5 自动提交必须带上新文件

`autoCommitArchive`（`store.go:1107`）用显式 pathspec 提交（上游 #579：裸 `git commit`
会把开发者归档前已暂存的无关条目卷进来）。新文件不在 `addPaths` 里就只留在工作区。

**要改的是 `paths` 初值（`:1120-1127`），不是 `addPaths`。** `addPaths`（`:1133`）
只是 `paths` 的存在性过滤结果。`paths` 是普通 `[]string`，`.trellis/tasks/` 前缀只
存在于 `modifiedChildren` 那个循环内（`:1125`），因此**直接 append 即可**承载
`.trellis/spec/...` 路径。

改法：函数签名加一个 `extraPaths []string` 参数，在 `archiveDestRel` 之后
（`:1127`）append 进 `paths`。唯一调用点 `store.go:1023`，无外部调用者。

存在性过滤（`:1134-1138`）对新路径同样生效——生成失败时不会把不存在的路径塞进
pathspec（git 对 add/commit 的 pathspec 只要有一个不匹配就整体 fatal，exit 128）。

## 4. `decisions/` 免于 `path-ref` 与 `section-ref` 校验

`speccheck.go`：反引号包的不存在路径会被记一条 `path-ref`，正文里的 `§N` 会被记
`section-ref`。而抽取源 `design.md` **从不被 `speccheck` 扫描**（`CheckSpecRefs` 只走
`ListSpecs`，即 `.trellis/spec/` 树），所以这些引用从未被校验过。

搬进规范树 = 它们**第一次**被校验。本仓 design.md 大量引用已删除代码
（`internal/daemon/`、`platform/dirs.go`、`ipc/jsonrpc.go`——即当前那 25 条基线悬空的
同一批）。不豁免的结果是**每归档一个任务就往 `speccheck` 里永久加几条红**，
功能自己制造自己最该消灭的东西。

**决定**：`path-ref` **与 `section-ref`** 对含 `/decisions/` 的路径整体豁免，一行
目录级判断，与未来叙事检查的豁免同形。理由与叙事豁免一致——决策记录是**历史文档**，
它引用当时的文件名、提到当时的 §N，都是事实陈述，不是对当下的断言。校验它只会产生
噪声，不会产生信号。

**两条都豁免而不是只豁免 `path-ref`**：抽取源 design.md 通篇 `§N`，而 §N 只追加不
重排、要新写的那一节往往在**归档之后**才落笔。只豁免 `path-ref` 会让每条提到未来 §N
的决策记录变成永久红条。

**豁免条件必须段级**——`/decisions/` 子串；`decisions.md`（无尾斜杠）与
`mydecisions/`（前是 `-` 不是 `/`）都不命中。

**代价**：`decisions/` 内的路径与 §N 引用不再被校验。接受——这些文件是机器提取的
产物，不是手写散文，笔误不会误导读者。

生成器侧**不做**净化（剥反引号、改代码跨度）：那会把用户写的内容改形，且等于把
`path-ref` 的判定逻辑复制一份进写入侧。

## 5. 数据流

```
task archive <ref>
  ├─ validateBranchMetadata          ← 硬校验，失败即零副作用退出
  ├─ extractDecision(taskDir)        ← 读 design.md 的 ## Decision / ## 备选方案
  │    └─ 无备选段 → Warnings + 跳过回写，继续归档
  ├─ inferLayer(repoRoot, taskDir)   ← jsonl 里 .trellis/spec/ 条目按层计数
  │    └─ 零命中 → 降级落点 + Warnings
  ├─ 写 .trellis/spec/<layer>/decisions/<slug>-<date>.md
  └─ autoCommitArchive(..., extraPaths=[新文件])
```

## 6. 备选方案

| 方案 | 否决理由 |
|---|---|
| **只做 C 不做 B** | 抽取器无输入。本仓 12 篇 design.md 无一用约定别名，抽取命中率为 0，交付一个永不生效的静默功能，而 #597 会在规格里被标成已兑现——等于把一条假账销掉 |
| **多标题模糊匹配**（`权衡` / `取舍` / `权威约束` 全认） | 启发式会腐烂、静默漏配；「决策段」边界同样变模糊，规范树里混入质量不齐的文件。且它治的是**过去**的写法，而 B 治的是**未来**的产出——后者才是根治 |
| **不改 `speccheck`，让生成器净化反引号** | 把 `path-ref` 判定逻辑复制进写入侧，两份实现在下一次修 `pathLikeToken` 时必然分叉。且净化会改形用户内容 |
| **把 decisions 做成独立顶层目录**（`.trellis/decisions/`） | 脱离 `specrune specs` 的发现范围——那正是本功能的目的（让决策进入被检索的规范树）。等于退回 `.agents/notes/` 的老路：存在但没人读 |
| **复活 `.agents/notes/`**（2026-09 消失的那套） | 第三载体。任务目录 + spec 树已覆盖「决定留痕」，再加一套并行结构等于制造第二真相源。且它当时从未入库，删了就是删了 |
| **`archive` 时顺带把 design.md 全文搬进 spec 树** | 「决策留痕」不需要 `## 1. 背景` / `## 2. 实现`。整篇搬进去污染规范树，且下一个会话仍读不到「为什么不是别的做法」——那才是留痕的目的 |
| **`task start` 给新门加 `--allow-empty-context` 式旁路 flag** | 加 flag 等于承认「有 design.md 却缺备选段」是合法状态。它不是——没有技术决策的任务不该有 design.md |
| **给 §7 加「状态」列并回填 14 行** | 要逐条审计每行的真实实现状态（#511 静默覆盖、#573 零条目门控、#503 探活、#595 幂等等多处需逐条取证），工作量大且是独立任务。改为行内标记（§7 的 #597 行），沿用 §8:374 既有形态 |

## 7. 兼容性 / 迁移 / 回滚

| 面 | 影响 |
|---|---|
| 存量归档任务 | **不回溯**。为一个月前的决策补写「当时否掉了什么」是编造，违反本仓已有的诚实降级纪律 |
| 存量 design.md | 不改。`archive/` 下的 design.md 豁免，活跃任务里标题不合规的**会**被新门拦下——这是预期行为，不是回归 |
| 磁盘格式 | `.trellis/spec/<layer>/decisions/*.md` 是新分区。`WalkDir` 自动收录，`LoadSpecFile` 推导不失真（§3.3），`specrune specs` 正常呈现。**无迁移**：新分区此前不存在 |
| fork 侧（52mzd Rust 直读） | 它直读 `.trellis/`，新分区对它可见。`decisions/` 无 `index.md`，不会被误当 index 解析 |
| **回滚点** | B 的门与 C 的回写是**两个独立开关**：删掉 `StartTask` 里的新闸门块即退回 B 前行为；删掉 `ArchiveTask` 里的回写段即退回 C 前行为。`autoCommitArchive` 的签名变更是唯一的跨切面改动，回滚时同步改回调用点即可 |

## 8. 留给后续任务的约束

1. **`decisions/` 必须同时免于未来的叙事检查。** 子任务 A 若重做，其「spec 正文禁
   历史叙事」检查要给 `decisions/` 加**目录级**豁免——该分区按定义存的就是
   「原来用 X、现在用 Y」这类变更叙事。
2. **`LoadSpecFile` 的 off-by-one 不在本任务修。** `spec.go:58` 的 `len(parts) >= 5`
   使 4 段的既有规范文件 `Package`/`Layer` 全空。修它等于改所有用户可见的
   `SpecEntry` 语义（`context.go:438-443` 的 JSON 输出形状），是独立任务。
   **本功能不受影响**——5 段的 decisions 文件恰好走对分支（§3.3）。
3. **不得创建 `decisions/index.md`**（§3.3）。
4. `ContainsContextEntry` 的归一化不对称（§3.2）是既有形态，本任务只在**自己**的
   计数逻辑里两侧裁剪，不改它——改它会波及所有清单去重判定。
