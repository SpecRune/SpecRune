---
status: VERIFIED
sources:
  - path: core/internal/cli/context.go
    lines: 301-343
  - path: core/internal/cli/context.go
    lines: 347-430
  - path: core/internal/cli/hookserve.go
    lines: 105-140
  - path: core/internal/ipc/methods.go
    lines: 171-179
  - path: core/internal/specrune/context.go
    lines: 19-78
  - path: core/internal/specrune/context.go
    lines: 133-166
  - path: core/internal/specrune/context.go
    lines: 238-245
  - path: core/internal/specrune/context.go
    lines: 251-517
  - path: core/internal/specrune/context.go
    lines: 520-604
  - path: core/internal/specrune/context.go
    lines: 608-643
  - path: core/internal/specrune/context.go
    lines: 694-802
  - path: core/internal/specrune/context.go
    lines: 804-944
  - path: core/internal/specrune/context.go
    lines: 946-986
  - path: core/internal/specrune/research_navigation.go
    lines: 12-96
  - path: core/internal/specrune/research_navigation.go
    lines: 97-190
  - path: core/internal/specrune/snapshot.go
    lines: 40-77
  - path: core/internal/specrune/snapshot.go
    lines: 117-131
  - path: core/internal/specrune/snapshot.go
    lines: 246-316
  - path: core/internal/specrune/dispatch.go
    lines: 23-57
  - path: core/internal/specrune/dispatch.go
    lines: 72-155
  - path: core/internal/specrune/dispatch.go
    lines: 249-259
  - path: core/internal/specrune/config.go
    lines: 16-23
  - path: core/internal/specrune/config.go
    lines: 178-197
  - path: core/internal/specrune/sessionctx.go
    lines: 264-320
  - path: core/internal/specrune/ops.go
    lines: 303-325
  - path: core/internal/specrune/speccheck_gate_test.go
    lines: 187-235
  - path: plugins/pi/src/extension.ts
    lines: 619-632
  - path: plugins/pi/src/extension.ts
    lines: 880-952
  - path: .specrune/spec/injection-chain.md
    lines: 11-12
  - path: .specrune/spec/injection-chain.md
    lines: 65-99
  - path: .specrune/spec/backend/injection-chain-impl.md
    lines: 93-131
  - path: .specrune/config.yaml
    lines: 62-74
revision: 3d1df20
---

# spec 正文注入链路：装配、预算、账本与段落级改造面

## 结论（先给要点）

1. **spec 正文只有一条入口**：子代理自己执行 `specrune context compile --role <r> --task <ref> --json`
   （`.specrune/spec/injection-chain.md:91-99`；派发提示在 `plugins/pi/src/extension.ts:890`）。
   主会话的逐轮注入（`session.context`）**完全不含 spec 正文**，连子会话都直接跳过注入
   （`core/internal/specrune/sessionctx.go:264-320`；`plugins/pi/src/extension.ts:918-922`）。
2. `context.compile` 不是 hook-serve 桥方法：桥的方法表只有 `session.context` / `workflow.state`
   （`core/internal/cli/hookserve.go:111-112`），所以编译是「毫秒级进程内直调」而非逐轮 stdio 往返。
3. **装配粒度是整文件**：`materializeFile` 一次 `readContained` 读全文，超限用 `TruncateUTF8`
   在字节边界截断并追加 `truncateNotice`（`core/internal/specrune/context.go:804-887`）。
   没有「按段取舍」，也没有按标题/段落的预算。
4. **唯一比文件更细的交付是 research 导航**：只交 `path: title`，不交正文
   （`core/internal/specrune/research_navigation.go:27-96`）。但为了取标题它仍整文件读入内存
   （`research_navigation.go:35-51`），因此「读全文」不等于「交付全文」。
5. 现有的 section 解析器 `scanMarkdownSections`（`core/internal/specrune/ops.go:303-326`，且只认 `## ` 前缀（`sectionHeading` `:283-293`））
   只服务 design.md 备选章节闸门与任务拆分（`ops.go:368`、`decompose.go:61`），**不在注入路径上**。
   `firstHeading` 只用于导航标题与 `specs` 列表（`core/internal/specrune/spec.go:168`）。
6. 条目去留由四层决定，顺序固定：**来源选择**（manifest / artifact / 导航）→ **路径去重**（保首条）
   → **单文件或单产物字节上限**（截断而非淘汰）→ **总预算**（放不下正文则降级成索引行，仍记 Dropped）。
   前三层不丢条目，只有总预算会真正让条目「不含正文」。
7. 顺序基本由人写：implement/check 的顺序 = `<agent>.jsonl` 书写顺序 + 固定产物序
   （`context.go:531-577`、`:694-721`）；research 的顺序 = 根目录规范优先 + 包组加权轮转
   （`context.go:749-791`、`research_navigation.go:163-187`）。
8. **账本存在，但分成三处**：快照（每次都写，含 Entries/Dropped/Warnings/Limits）、
   派发底单（只有 `specrune dispatch` 写）、stderr 汇总（只有字节数与丢条数）。
   stdout 的 JSON 只有 `role/task/context/snapshotId(+warnings)`（`core/internal/ipc/methods.go:171-179`），
   **子代理看不到「跳过了什么」**，必须自己去读快照文件。
9. 稳定/易变拆分**不参与 spec 取舍**：它只决定会话上下文放 systemPrompt 还是逐轮消息；
   对 spec 编译唯一的痕迹是 `CompileResult.Stable`（本次块与上份快照 hash 相同）
   （`core/internal/specrune/context.go:477-481`），不裁任何条目。
10. 文档与代码有一处不一致：`.specrune/config.yaml:71` 的示例注释写 `max_file_bytes: 32768`，
    代码默认是 **24576**（`core/internal/specrune/config.go:18`），且闸门测试用 24576
    （`core/internal/specrune/speccheck_gate_test.go:207`）。

## 装配链路（按调用顺序）

1. **CLI 入口**：`core/internal/cli/context.go:301` `cmdContextCompile` → 校验 role（`:303-309`）
   → `parseByteBudgetFlag`（`:347-364`）→ `a.compileContext`（`:387-399`）→
   `localContextCompile`（`:402`）→ `specrune.CompileContext`。
2. **预算读入**：`core/internal/specrune/context.go:278` `cfg.ContextInjectionLimits()`；
   `:279-281` `if p.Budget > 0 { maxTotal = p.Budget }`。
3. **任务解析**：`:283-289` 显式 `TaskRef` 优先，否则 `ResolveActiveTask`；
   `:290-293` 无任务且非 research → 直接报错（不返回空块）。
4. **来源构造（唯一分支点）**：`:322-370`
   - research：`:327-358`，`compileResearchNavigation(repoRoot, priority, maxTotal)`；
     优先包来自 `--package`、slug 提升或最近底单继承（`:328-349`）。
   - implement/check：`:359-365`，`readManifest` 读 `<taskDir>/<agent>.jsonl`，
     再 `artifactCandidates` 追加 prd→design→implement。
   - 无任务目录：`:366-368` 只留一条 Warning。
5. **去重**：`:370` `dedupeCandidates`，按规范化 `Rel` 保留首次出现，`IsArtifact` 取并集
   （`:584-604`）。清单顺序即人的编排意图，产物只是兜底。
6. **物化 + 裁剪（逐条）**：`:384-444`
   - `:384` `budget := &Budget{MaxTotal: maxTotal}`；`:245` `blockSep = 2`（每块计
     `len(block)+2`）。
   - `:793` `materializeCandidate` → 目录走 `:889 materializeDirectory`（`:238`
     `maxDirectoryFiles = 20`，超限先写一条「前 20 个」裁决块，再截断列表），
     文件走 `:804 materializeFile`。
   - `:804-887` 清洗与截断：`readContained`（`:806`）整文件读；`IsBinaryContent`（`:80`）
     的走 `binaryNotice` 索引行（`:811-834`）；`:838-841` `cap = maxFile`（产物用
     `maxArtifact`）；`:842` `TruncateUTF8(data, cap)` 在完整 UTF-8 序列边界回退；
     `:845-847` 截断则追加 `truncateNotice`（`:120`，文案 `[SpecRune: truncated at N bytes — read <path> for the full content]`）。
   - `:849` 每块前缀 `=== <HeaderLabel> ===`；`:850-884` 总预算放不下正文 →
     改交 `indexNotice`（`:128`）索引行，条目进 `Dropped` 且 `BudgetDrop=true`；
     索引行也放不下 → 无块，事实降级到 Warnings（不顶穿预算）。
7. **过期标注**：`:415-429` research 报告落后 HEAD 时 `researchStaleNotice`（`:955`）
   插到首行之后（`insertAfterHeader`，`:981`）；插入本身也要过预算，放不下就只告警。
8. **块内前置说明**：`:447-467` 清单读不到 / 清单零条目时，把说明插到 `parts` 最前
   （stderr 的告警子代理看不见，所以必须进 prompt 本身）。
9. **拼接与度量**：`:469` `strings.Join(parts, "\n\n")`；`:470` `Bytes = len(Block)`；
   `:473` sha256；`:477-481` 与同任务同角色的上一份快照比 hash 得 `Stable`。
10. **落快照**：`:483-514` 构造 `SnapshotRecord`（含 `Limits{maxFileBytes,maxArtifactBytes,maxTotalBytes}`）
    并 `SaveSnapshot`；失败只加 Warning，不影响返回。
11. **输出**：`core/internal/cli/context.go:326-343` 序列化 `ipc.ContextCompileOut`
    （`core/internal/ipc/methods.go:171-179`）；预算诊断写 stderr
    （`core/internal/cli/context.go:365-385`，research 文案为「规范导航 N 字节 / 预算 M 字节…」）。
12. **消费侧**：Pi 子会话被递归闸门跳过注入（`plugins/pi/src/extension.ts:918-922`），
    只从 JSON 的 `context` 取内容；`snapshotId` 由子代理在报告里回指。

排序规则汇总（都在构造阶段完成，物化阶段不再重排）：
- research：`roots`（spec 根目录下的文件，`index.md` 先行）整体在前 → `groups` 按包名字典序 → `interleaveGroups` 加权轮转（`research_navigation.go:163-187`；`context.go:749-791`）。
- implement/check：清单书写顺序，产物按 prd → design → implement 追加（`context.go:694-721`）。
- 目录候选：`directoryMarkdown` 字典序（`context.go:645-660`），与 `--check` 侧同一份筛选规则。

清洗 / 截断 / 排序分别发生在哪一步：

| 阶段 | 动作 | 位置 |
|---|---|---|
| 清洗（清单） | 逐行 `TrimSpace`、跳过空行、跳过带 `_example` 的行、`file`/`path` 双写法、路径规范化（`./` 前缀、反斜杠转 `/`、绝对路径转相对、裸名再回退 `.specrune/`） | `core/internal/specrune/context.go:543-566`、`:662-691` |
| 清洗（导航） | 标题去控制字符 + 折叠空白 + `TruncateUTF8(title,160)`；路径经 `resolveContained` 沙箱 | `core/internal/specrune/research_navigation.go:35-51` |
| 清洗（去重） | 按规范化 `Rel` 保留首条，`IsArtifact` 取并集 | `core/internal/specrune/context.go:584-604` |
| 清洗（二进制/越界） | `IsBinaryContent` 为真则不交正文只交索引行；`readContained`/`resolveContained` 拒绝仓库与 workflow 之外的真实路径 | `core/internal/specrune/context.go:811-834`、`:998-1023` |
| 截断（单文件） | `TruncateUTF8` 到 `max_file_bytes` / `max_artifact_bytes`，追加 `truncateNotice` | `core/internal/specrune/context.go:838-847` |
| 截断（目录） | 只取排序后的前 20 个，其余写入一条裁决块并记 Dropped | `core/internal/specrune/context.go:895-925` |
| 截断（总预算） | 正文放不下 → 索引行；索引行也放不下 → 无块 + Warning；记账 `Dropped` / `BudgetDrop` | `core/internal/specrune/context.go:850-884`、`:392-403` |
| 排序 | 三种来源各自的顺序（见上） | `research_navigation.go:163-187`、`context.go:694-721`、`:749-791` |

## 预算与取舍参数

| key / 常量 | 默认值 | 声明位置 | 影响 |
|---|---|---|---|
| `context_injection.max_file_bytes` | 24576 | `core/internal/specrune/config.go:18`（读：`:181-185`） | 单个规范/研究文件的正文字节上限，超出截断并加 notice；也用作仓库闸门上限（`core/internal/specrune/speccheck_gate_test.go:207`） |
| `context_injection.max_artifact_bytes` | 65536 | `config.go:19`（读：`:186-190`） | 任务产物（prd/design/implement.md，`IsArtifact=true`）的单文件上限 |
| `context_injection.max_total_bytes` | 131072 | `config.go:20`（读：`:191-195`） | 整块预算；正文放不下降级索引行，索引行也放不下则记 Warning 并 `BudgetDrop` |
| `--budget <bytes>` | 0（沿用配置） | `core/internal/cli/context.go:347-364`；应用在 `context.go:279-281` | 单次编译覆盖总预算；裸 `--budget` 报用法错，不静默退回默认 |
| `--package <pkg,...>` | 未传 | `core/internal/cli/context.go:326`；`splitPackageFlag`（`cli/dispatch.go:141-152`） | 仅 research：优先包在轮转中吞吐 ×2 |
| 底单继承优先包 | 仅当 `PriorityPkgs == nil` | `core/internal/specrune/context.go:328-337` | 裸 compile 会用最近一份 `.dispatch/<slug>.json` 的优先包并告警；`dispatch` 显式置空集合以阻断继承（`dispatch.go:85-90`） |
| slug 提升包 | 按 `[-_.]` 切段取包名 | `core/internal/specrune/dispatch.go:205-216` | dispatch 时自动把 slug 里出现的包名并入优先集 |
| 目录展开上限 | 20 | `core/internal/specrune/context.go:238`（用：`:889-925`） | 目录候选最多展开 20 个 `.md`，超出写一条截断裁决块并记 Dropped |
| 块分隔开销 | 2 字节/块 | `core/internal/specrune/context.go:245` | 预算记账单位：`len(block)+blockSep` |
| research 导航标题上限 | 160 字节 | `core/internal/specrune/research_navigation.go:51` | 标题 `TruncateUTF8`，避免单行吃掉导航预算 |
| 快照保留 | 50 份 | `core/internal/specrune/snapshot.go:40-42` | 账本保留窗口；`index.json` 与被裁文件同步删 |
| `dispatch.mode` / `dispatch.<phase>` | `auto` | `core/internal/specrune/config.go:16`；读：`DispatchMode` `:96-110`、`DispatchPhase` `:118-135` | 决定该阶段是否真的开子代理，从而决定有没有 `context compile` 这一步 |
| `prompt_injection.skip_keyword` | `no-specrune` | `config.go:22`（读：`:210-217`） | 只管逐轮面包屑逃生口，**不影响** spec 注入 |
| `spec_scope` | 未设 | `config.go:282-290` | 只影响 `packages` 列表，**不影响**注入 |

文档位置：
- 语义与不变量：`.specrune/spec/injection-chain.md:11-12`（research 导航只交定位、不预加载正文）、
  `:65-79`（快照内容与保留）、`:91-99`（三步派发与 compile 契约）。
- 预算与候选口径：`.specrune/spec/backend/injection-chain-impl.md:93-131`
  （`{#byte-budget-table}`、`{#candidate-selection}`，含「正常未预加载正文不记 Dropped」）。
- 配置示例：`.specrune/config.yaml:62-74`（其中 `:71` 的 32768 已与代码默认 24576 不一致）。
- CLI 机器契约：`.specrune/spec/guides/cli-command-inventory.md:125-133`（单行 JSON、`--budget` 覆盖、诊断走 stderr）。

## 现有账本结构

| 账本 | 落点 | 写入时机 | 内容 |
|---|---|---|---|
| 编译快照 | `.specrune/.state/snapshots/<id>.json` + `index.json`（`core/internal/specrune/paths.go:72-73,206`；`.specrune/.gitignore:34` 忽略 `.state/`） | 每次 `context.compile` 成功都写（`core/internal/specrune/context.go:511-514` → `snapshot.go:246-316`） | `SnapshotRecord`（`snapshot.go:117-131`）：`Block` 全文、`Entries`（被选中，`Reason` = 为何选中）、`Dropped`（被裁，`Reason` = 为何没注入）、`Warnings`、`Limits`（三个上限，事后可复算） |
| 派发底单 | `.specrune/tasks/<task>/.dispatch/<slug>.json`（`core/internal/specrune/paths.go:48`；`dispatch.go:149`） | 只有 `specrune dispatch`（`dispatch.go:72-155`） | `DispatchRecord`（`dispatch.go:23-34`）：slug/task/agent/revision/created_at/`priorityPkgs` + `context{hash,bytes,entries,dropped}`；`DispatchEntry`（`:45-51`）无 `truncated`，`DispatchDrop`（`:53-57`）**没有 `bytes`** |
| CLI stdout | 单行 JSON（`ipc.methods.go:171-179`） | 每次 compile | 只有 `role` / `task` / `context` / `snapshotId`，`warnings` 可选；**无条目清单、无跳过原因** |
| CLI stderr | 不落盘 | 触顶或有预算丢条时（`cli/context.go:365-385`） | 一行汇总额：块字节 / 预算 / 丢条数（research 版给「导航」措辞） |
| 派发 stdout | 一行人类摘要（`core/internal/cli/dispatch.go:70-73`） | 每次 dispatch | 「底单已落: <path>（导航 N 条 \| 无裁剪或按包聚合的裁剪摘要）」，聚合逻辑 `dropSummary`（`:158-195`） |

结论：**「被注入条目 + 被跳过原因」已有账本，但只有快照是完整的那一份**；
stdout 契约有意不带（四键 + 可选 `warnings` 见 `core/internal/ipc/methods.go:171-179`；
理由写在 `core/internal/cli/context.go:331-333`：stdout 是扩展逐行解析的机器契约，加键等于改契约）。
research 的「正常未预加载正文」不进 Dropped（`.specrune/spec/backend/injection-chain-impl.md:122`），
只有导航行本身没交付才记 Dropped —— 这一点决定了「段落不注入」若照搬现有语义，
必须**新增**一种账本口径，否则「按需未交付」会和「读取失败」混在一起。

## 段落级取舍的候选接入点

### A. `core/internal/specrune/context.go:804` `materializeFile`（正文层，改动最集中）

在此把文件切成 `## ` 段（直接复用 `core/internal/specrune/ops.go:303` `scanMarkdownSections`），
契约段进块、说明/清单段只留锚点索引。选它的理由：它是正文物化的唯一汇聚点，
`Truncated`/`Bytes`/`Dropped` 全在这里定。

代价：
- 记账模型要从「一条候选一行」变成「一条候选多段」，`SnapshotEntry`（`snapshot.go:54-66`）
  与 `DispatchEntry`（`dispatch.go:45-51`）没有段字段，**必须扩 schema**（`kind` 只有在
  navigation 与正文之间二选一，无法表达「同文件部分段」）。
- `max_file_bytes` 语义要从「单文件」变「同文件各段合计」或「单段」，否则上限失效。
- `researchStaleNotice` + `insertAfterHeader`（`context.go:955-986`）假设「首行是块标题、其下是整篇正文」，
  分段后插入位置需要重新定义。
- 现有 `compile_*` / `snapshot` 形状断言会红。

### B. `core/internal/specrune/context.go:531` `readManifest` + `:584` `dedupeCandidates`（清单层）

在 jsonl 条目加 `section` / `selector` 键（如 `{"file": "...", "section": "契约"}`），
由人显式指定只注入哪几段；清单顺序天然表达「契约段在前」。

代价：
- `dedupeCandidates` 现按 `Rel` 去重、保留首条（`:590-604`），同一文件的两段会被合并成一条，
  **必须把 dedupe key 改成 `Rel + selector`**，`IsArtifact` 并集逻辑也要跟着改。
- `candidate`（`:133-146`）要加字段，`normalizeCandidatePath`（`:662-691`）与 `file`/`path` 双写法兼容
  （`:558-560`）都要覆盖新的 shape。
- 所有写 manifest 的模板/技能文案要同步，否则用户永远用不到这个键；
  「零条目」门控（`:458-467`、`countManifestEntries :520`）会因条目数变化而被误触。

### C. `core/internal/specrune/research_navigation.go:27` `compileResearchNavigation` / `:100` `researchNavigationCandidates`（导航层，语义最顺）

导航本来就是「渐进披露」层：让它输出 `path#anchor` 级条目——契约段额外内联（或作为 always 组），
说明/清单段只给锚点。这样「不预加载正文」的既有裁决（`.specrune/spec/injection-chain.md:11`）
不需要被推翻，只是把粒度从文件降到段。

代价：
- 行格式与 footer 计数（`research_navigation.go:56` 的 `delivered=%d/%d; omitted=%d; unavailable=%d`）
  都把「1 行 = 1 文件」写死；`reserved` 预算数学（`:65`）要按段重算。
- `SnapshotEntry.Kind` 只有 `navigation` 一个值可表达「仅入口」，段级需要新 kind；
  `DispatchDrop` 缺 `bytes`/`anchor` 字段（`dispatch.go:53-57`）。
- 该层**只覆盖 research**，implement/check 拿不到段落取舍；若目标是全角色，仍需回到 A 或 B。

### 兜底接缝：`core/internal/specrune/context.go:793` `materializeCandidate`

在分派处加 `Kind == "section"` 分支，是最小改动的挂载点，但候选结构仍需携带选择器，
schema 成本与 B 相同；单独用它只能做「整段替换整文件」，做不了「契约常驻 + 说明按需」。

**推荐顺序**：先 C（不动 schema 权重、语义与既有裁决一致、research 侧收益立刻可见），
再按需要演进到 A（全角色、真正按段复用）。
