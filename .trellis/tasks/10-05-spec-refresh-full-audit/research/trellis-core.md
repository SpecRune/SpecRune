# internal/trellis 事实清单（注入链 / 上下文编译 / 决策留痕 / 落盘）

> 基线 `96e8726`。每条带 `文件:行号`。

## 1. 注入块组成与预算

### `BuildSessionContext`（`sessionctx.go:172`）

```go
func BuildSessionContext(repoRoot, contextKey string, opts SessionBuildOptions) (*SessionContext, error)
```

`SessionBuildOptions{ SkipGit bool }`（`:155-163`）——`mode=stable` 时 git 采集
发生在构建阶段，白跑约 372ms（`sessionctx.go:156-162`）。

渲染函数：`RenderSessionText`（default，`:266-282`）、`RenderSessionStable`（`:289-301`）、
`RenderSessionVolatile`（`:305-317`）、`RenderRecordModeText`（`:529-572`）。

**Stable / Volatile 为何拆开**（`sessionctx.go:284-288`）：稳定段进宿主 systemPrompt
段（前缀缓存安全），易变段走 append-only 消息（§4.3-1）。上游为此赔过 #533 → #541 →
**#595**（刷新动作打断了 prompt cache 前缀，缓存从 byte 0 失效，症状表现为「成本上升」，
与「内容陈旧」毫无关联，`injection_invariants_test.go:80-89`）。

区块组成（default 序）：`SESSION CONTEXT` header → `## DEVELOPER` → `## GIT STATUS` +
`## RECENT COMMITS`（根 + 每个包一份） → `## CURRENT TASK` → `## ACTIVE TASKS` →
`## MY TASKS` → `## JOURNAL FILE` → `## PACKAGES`（非空才追加） → `## PATHS`。

stable 段独有 `## RECENT SESSIONS`（`:451-463`，无条目时整段省略）：journal 条目
会话中途永不变，符合 stable 定义；放进逐轮面是白付每轮字节。

### 字节预算表（全部代码原文）

| 项 | 值 | 锚点 |
|----|----|------|
| `max_file_bytes` 默认 | **32768** | `config.go:18` |
| `max_artifact_bytes` 默认 | **65536** | `config.go:19` |
| `max_total_bytes` 默认 | **131072** | `config.go:20` |
| 配置键路径 | `context_injection.max_file_bytes` 等 | `config.go:121-140` |
| 目录型条目最多展开 | **20** | `context.go:219-220` |
| 快照索引 / 磁盘文件保留上限 | **50 / 50** | `snapshot.go:33-41` |
| 逐轮注入体量测试闸门 | **15360** | `injection_invariants_test.go:18-27` |
| 注入体量实测（stable+volatile） | 约 **1.8KB** | 同上 `:25-26` |
| git 最近提交条数 | **5** | `sessionctx.go:47,81` |
| journal 近限阈值 | `lines > 1800` | `sessionctx.go:253` |

### 候选构造与裁剪（`context.go`）

候选顺序（`:299-318`）：
1. `agent=="research"` → `.trellis/spec/` 下每个子目录各成一条 `Kind:"directory"`
2. 否则先 `readManifest`（`<taskDir>/<agent>.jsonl`），后 `artifactCandidates`
   （prd → design → implement）
3. `taskDir==""` → Warning
4. `dedupeCandidates` 按规范化 `Rel` 去重、保留首次，但 `IsArtifact` 取**并集**
   （`:506-521`，并集理由：产物身份决定走 64KB 还是 32KB 上限）

裁剪（`:323-358`）**先到先得、无优先级**：
二进制 → 只写索引行；超单文件上限 → `TruncateUTF8` 截断且仍算 `Inlined=true`；
`!budget.HasRoom` → 换索引行、`Inlined=false`、进 `Dropped`。

`DroppedEntry`（`snapshot.go:63-72`）：`File` / `Reason` / `Source`
（manifest|artifact|scope|directory|guide）/ `Bytes`。
**不变式**：不可复用清单里声明的 `reason`（那是「为什么选中它」），`context.go:326-329`。

### 快照与 `stable` 判定

- 子代理：`Hash = sha256(Block)`，与前一次比 → `res.Stable`（`context.go:390-395`），
  **无条件落盘**，失败只加 Warning（`:425-429`）
- 会话：`contextKey==""` 不记（`snapshot.go:327-331`）；hash 相同 → 不新建、改调
  `markSnapshotStable`（`context.go:329-341`）；新记录 `Stable` 恒 false
- `index.json`：`Latest[latestKey]=id`；**既有 ID 就地更新而不顶到最前**
  （否则连续 stable 轮次会把时序冲成一串标记轮次，`snapshot.go:197-214`）；
  超 50 → 删文件 + `pruneLatestKeys` 清掉指向已淘汰文件的键
- Latest 键命名空间：session = `"session|"+contextKey`；子代理 = `taskRef+"|"+agent`
  （`snapshot.go:157-169`）

## 2. `[workflow-state:*]` 面包屑

取值链（`cli/context.go:348-391`）：`ResolveActiveTask` →
`DeriveWorkflowStatusForRole` → 跳过逃生口（`PromptInjectionSkipKeyword()`，
默认关键字 `no-trellis`，`config.go:22,144-151`） → `BuildBreadcrumb`。

状态推导（`workflow.go:354-396`）：

| 条件 | 状态 |
|------|------|
| 无指针 | `no_task` |
| 指针存在但目录不在 | `stale_<source>` |
| `StatusHint` 为空（记录坏了） | `task_error` |
| 其余 | 直接采用 task.json 的 status（不折进固定枚举） |
| `role=="subagent"` × `no_task` | `delegated` |

渲染（`workflow.go:472-533`）：`ResolveBreadcrumbKey`（**只有 Codex** 在
`dispatch_mode:inline` 时落 `<status>-inline`）→ 空且 key≠status 则退回基础状态块 →
仍空则 `delegated` 兜底 / 通用提示 → `FilterPlatform` → **填 `{task}`**
（TaskID 为空时**保留槽位**，填空串会产出 `Active task: ` 尾随空格）→ header →
`<workflow-state>…</workflow-state>` 包裹。

**刻意不加哨兵注释** `<!-- trellis-hook-injected -->`（`workflow.go:469-471`）：
那是子代理上下文注入的约定，面包屑另加一份会让两处的存在性判定互相干扰。

跳过关键字匹配大小写不敏感，且两侧必须不是词字符（含连字符，`workflow.go:542-588`）。

## 3. workflow 模板与 `ValidateWorkflow`

`DefaultWorkflowMD()`（`scaffold.go:144`，8 个状态块含 2 个 `*-inline`）vs
`tddWorkflowMD()`（`workflowtemplates.go:71`，6 块无 `*-inline`，全文件 `~~~` 不含
反引号字符因此是干净的 Go 原始字符串）。

**模板切换契约**（`workflowtemplates.go:9-13`）：native 写入后必须刷新哈希；
非 native 写入后必须移除哈希条目，否则 update 会静默把用户选定变体覆盖回 native。

### 占位符（已逐处核实）

`{task}`（会被填值，`workflow.go:516-518`）：native 6（`scaffold.go:283/296/312/325/341/351`）
+ tdd 4（`workflowtemplates.go:145/162/178/189`）+ 安装副本 6
（`.trellis/workflow.md:139/152/168/181/197/207`）= **16 处**。

`<task>`（**不填**，命令示例读法）：已安装副本实测**命中 6 行、共 7 处**
（`rg --count-matches '<task>' .trellis/workflow.md` → 7）：
`:202`（completed，1）、`:209`（canceled，**一行 2 处**）、`:210`（canceled，1）、
`:212`（canceled，1）、`:322`（1）、`:392`（1）。
**其中 5 处在 `{task}` 块内，另 2 处在步骤体里**。

> 口径陷阱：`rg -c`（行数）与 `rg --count-matches`（出现次数）在 `:209` 分叉。
> 数**处**必须用 `--count-matches`。
模板侧另有 `scaffold.go:346,353,354,356,466,536` 与
`workflowtemplates.go:184,191,192,194,230,271`。

**契约 R2**（`workflow.go:512-515`）：模板一个字都不动，**填值而非删行**。

### `ValidateWorkflow`（`workflow.go:636`，唯一消费方 `ValidateProject` `ops.go:429-433`）

结果**原样打印给人看，不驱动任何自动修复**。

结构自检 4 项：`## Phase Index` / 至少一个状态块 / `#### 1.0` / 每个状态块非空。

`requiredStepReachability`（`:662`）—— §40.3 R1「必做步可达性」：
- `[required]` 识别判据是**前缀** `[required` 而非整个字面量（native 包在反引号里、tdd 裸写，`:27`）
- 豁免 1（**判据是内容不是编号**）：正文含 `specrune task create` 的步骤跳过 —— 它结构上
  不可能出现在自己阶段的块里；写死 `1.0` 同样错（§39 R2 刚重编过 Phase 3 编号）（`:622-627,666-670`）
- 豁免 2：阶段不在 `phaseStatuses` 表里 → 无判据，`continue`（方向是漏报，可接受；
  硬报假阳性会让用户学会忽略整条检查）（`:671-677`）
- 引用识别三种写法都认：单点 / 并列（`, & and then`）/ 区间（`- – — to through`）（`:46-53`）
- `rangeCites`：端点按**字面**计入，**插值只在同阶段**做（跨阶段 `2.1-3.1` 会造出
  没人写过的 `3.0`）（`:757-784`）

## 4. 决策留痕（`decisionrecord.go`，§43/§44）

**核心不变式**（`:10-12`）：`decisions/` 是从既有工件提取的**投影，不是第二个真相源**。

| 环节 | 规则 | 锚点 |
|------|------|------|
| 分区名 | `specDecisionsDir = "decisions"`，`ListSpecs` 的 WalkDir 递归不限层数 → **不需注册或白名单** | `:25-29` |
| 源文件 | **只有** `<taskDir>/design.md` | `:48-51` |
| 抽两段 | 决策段 + 备选段，**不抽整篇** | `:40-66` |
| 决策段标题 | `{"决策", "Decision"}` | `:31-35` |
| 备选段标题 | 复用 `ops.go` 的 `AlternativesHeadings`，**不重定义** | `:14-15` |
| ok 判据 | `alternatives != ""`。缺决策段**不阻断** | `:65` |
| 层推断 | 只筛 `.trellis/spec/` 条目、读两份 jsonl、**计数最多的层、并列取字典序首**、零命中 → `ok=false` **不猜层** | `inferLayer` `:83-115` |
| 不用 `package` 键 | 实测 46 个 task.json 无一有该键 | `:82` |
| 落点 | layer 空 → `.trellis/spec/decisions/`；否则 `.trellis/spec/<layer>/decisions/` | `:130-135` |
| 文件名 | `<任务目录名>-<Today()>.md`，同日重跑**覆盖** | `:185-187` |
| **绝不创建 `decisions/index.md`** | `IsIndex` 判据是 `Base=="index.md"` | `:178-179` |
| **无 frontmatter** | frontmatter 的 scope/globs 会把文件接入 glob 自动注入，机器投影不该以「权威规范」身份注入每个会话 | `:200-204` |

**两段式：抽取（纯读）→ 落盘（有副作用）**（`store.go:984-996`）：
- 抽取**刻意放在 `if fileExists(taskJSON)` 之外**（`store.go:997` 早于它）——
  task.json 缺失/坏掉的任务仍应被归档，把抽取关在 else 里会让这类任务静默零留痕、
  且连一条告警都没有
- 落盘**排在 `moveDir` 成功之后**（`store.go:1097-1103`）—— 绝不留下指向未归档任务的孤儿
- 落盘失败只进 Warnings，归档继续

`Warnings` 四种：design.md 无备选段 / 清单零 spec 条目（**仍落盘**）/ 写盘失败 /
已写入但算不出仓库相对路径。

联动：decisions 文件通过 `autoCommitArchive` 的 `extraPaths` 进提交
（单独参数而非并进 `modifiedChildren`，后者被强制加 `.trellis/tasks/` 前缀），
**不进** `.template-hashes.json`（`.trellis/spec/` 已在 `hashExcludePatterns` 里），
`speccheck` 对 `/decisions/` 段级豁免 path-ref 与 section-ref（`speccheck.go:109-121`）。

## 5. 四个状态谓词（`task.go`）

```go
IsTerminalStatus(status)  → status == StatusCompleted || status == StatusDone   // :63
IsUnboundStatus(status)   → status == StatusCanceled                            // :81
IsActiveTask(status)      → !IsTerminalStatus && !IsUnboundStatus                // :109
completionDateMissing(m)  → StripBlank(str(m["completedAt"])) == ""             // :93
```

白名单 `{planning, in_progress, completed, canceled}`（`:26-38`）——`done` 已移除但
**读侧仍认**（老仓库兼容）。

`IsActiveTask` **不能用 `!IsUnboundStatus` 表达**（`:99-105`）：§36 收窄后它只剩
`canceled`，而「已完成」同样不该出现；§35 修过一次这个既有不一致。

`StripBlank` 用 `BlankChars`（Python `str.strip()` 与 ECMAScript `String.trim()` 的**并集**，
含 U+FEFF BOM 与 U+0085/U+001C-1F，`store.go:21-33`）；需与 Python 产物逐字节
比对处用不含 BOM 的 `PyBlankChars`（`:35-48`）。

## 6. 落盘与清单

`io.go` 双写入器：宿主换行（task.json / prd.md / *.jsonl / workspace / session json
/ .developer，`:16-18,29-34`）vs 字面 LF（workflow.md / config.yaml / .gitignore /
spec / 平台目录，`:19-20`）。分界按「谁写的」划 —— 上游自己因换行符产生过 2159 行噪音 diff。

`WriteFileAtomic` 在 Windows 上「原子」打了折（rename 到已存在文件会失败，先 Remove
再 rename，`:90-91`）。

清单 `.trellis/.template-hashes.json`（`templatehash.go:31,53-56`）：
`{"__version": 2, "hashes": {...}}`；键**恒为 POSIX**；值 = sha256 of **LF 归一化后**的内容；
无 `__version` 的旧扁平格式**一律丢弃（静默）**（`:26-28,58-84`）；
语义不是缓存而是**所有权边界**（uninstall 按清单逐条 unlink）。

`hashExcludePatterns`（`:202-220`）：`.template-hashes.json` / `.version` / `.gitignore`
/ `.developer` / `workspace/` / `tasks/` / `.current-task` / `.trellis/spec/` / `.backup-`。

`InitializeHashes` 两段式（`:257-295`）：平台/根级只哈希 `TrackedPaths`（历史盲扫
`.codex/` `.claude/` 递归目录把聊天记录收进清单，uninstall 逐条 unlink 就删掉了
聊天记录）；`.trellis/` 仍递归扫（uninstall 对整个 `.trellis/` 做 rm -rf）。

`ProtectedPaths`（`manifestprune.go:275-281`）：`.trellis/{workspace,tasks,spec}` +
`.trellis/.developer` + `.trellis/.current-task`。

`PruneOrphanManifestKeys` 三条保留规则（`:45-116`）：① `.trellis/` 下条目恒保留
② 迁移 from/to 出现过的路径按**前缀**保留 ③ 其余不在「当前已配置平台的模板并集」里就剪掉。

`AllMigrations()` 19 条（`:166-268`）：rename-dir 1（0.1.1）+ rename 6（0.1.1）+
safe-file-delete 12（0.1.2）。

## 7. 其它关键现状

- `FindRepoRoot`（`paths.go:98`）**绝不返回文件系统根**，**回退目标是起点而非停下的那一层**（上游对齐）
- `ResolveTaskRef`（`paths.go:290`）双包含基准（repoRoot + workflow dir，因 `.trellis` 可能是软链，上游 #567）
- `envSessionKeys`（`active.go:99-141`）顺序有语义：`dsh` 必须第一
- shell 票据 30 秒 TTL（`active.go:40-46`）；票据上的 `platform` 字段**不参与判定**（`:586-588`）
- `git.go`：`gitTimeout = 2s`；`ProbeTimeout = 15s`（`for-each-ref` / `git grep` 多个 ref）；
  强制 `-c i18n.logOutputEncoding=UTF-8`（否则提交主题按 locale 输出会被写进 journal）
- `hooks.go`（config.yaml shell 生命周期钩子，**不是**注入钩子）：**失败开放**；
  超时杀**整个进程树**（`shell=True` 的直接子进程是 shell，只杀它会留下孙进程握着
  继承来的管道导致收集输出永久阻塞）；60s 超时 / 5s kill 宽限 / 2000 字节输出截断
- `session.go` 指纹：`json.dumps(payload, sort_keys=True, ensure_ascii=False)` → sha256
  → 前 16 hex（Python 分隔符与 Go 紧凑输出不同，故需专用序列化器）；标记
  `<!-- trellis-session: v=2 fp=<16hex> -->`；`index.md` 缺 `@@@auto:current-status`
  **直接失败退出**，不是尽力补