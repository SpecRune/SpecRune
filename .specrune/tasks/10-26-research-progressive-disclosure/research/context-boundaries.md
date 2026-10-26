---
status: VERIFIED
sources:
  - path: core/internal/trellis/context.go
    lines: 132-227
  - path: core/internal/trellis/context.go
    lines: 305-488
  - path: core/internal/trellis/context.go
    lines: 612-746
  - path: core/internal/trellis/context.go
    lines: 1017-1038
  - path: core/internal/trellis/snapshot.go
    lines: 53-72
  - path: core/internal/trellis/snapshot.go
    lines: 355-365
  - path: core/internal/trellis/dispatch.go
    lines: 22-51
  - path: core/internal/trellis/dispatch.go
    lines: 90-141
  - path: core/internal/ipc/methods.go
    lines: 78-103
  - path: core/internal/ipc/methods.go
    lines: 161-172
  - path: core/internal/cli/context.go
    lines: 281-336
  - path: core/internal/cli/codex_hook.go
    lines: 109-118
  - path: core/internal/cli/codex_hook.go
    lines: 152-181
  - path: core/internal/trellis/spec.go
    lines: 56-115
  - path: core/internal/trellis/spec.go
    lines: 159-212
  - path: core/internal/trellis/packages.go
    lines: 247-270
  - path: core/internal/trellis/agents_consistency_test.go
    lines: 51-179
  - path: core/internal/trellis/compile_research_interleave_test.go
    lines: 16-76
  - path: core/internal/trellis/compile_research_priority_test.go
    lines: 25-220
  - path: core/internal/cli/dispatch_test.go
    lines: 176-239
revision: aef8089876a3b0fea67d772e6144ba4fed233507
---

# Research 上下文边界与兼容约束

本报告描述当前源码与测试，不包含实施。启动 Hook 的 Role 为 `specrune_research`，Active task 经 realpath 核对与父代理预期目录一致；Context status 为 compiled，13 included、15 dropped、9 warnings。已读取任务 PRD。本次未运行测试、未启动其他宿主，也未验证模型会如何遵循新协议。

## 1. 共享编译和记录语义

- `CompileContext` 在 research 分支只构造 `researchCandidates`，不读取 implement/check manifest，也不追加任务产物；其他两个角色维持 manifest 后接 prd/design/implement 的顺序（`core/internal/trellis/context.go:308-339`）。因此 research 导航策略可在共享 Go 层限定于该分支，任务正文仍须遵循角色提示词另读。
- `researchCandidates` 只枚举 spec 根目录下的子目录，再读取各子目录直接包含的 Markdown；既不收录 spec 根目录 Markdown，也不递归更深目录（`context.go:703-746`；直接目录筛选在 `:616-628`）。没有 index.md 的一级子目录仍能被列入，但 index 提前的规则只识别精确的 `index.md`。因此当前根目录行为契约和嵌套 monorepo 层均未获得完整导航。
- `candidate` 只有来源/原因/文件或目录形态；`materialized.Inlined` 目前表示正文是否存在，`false` 无条件归入 Dropped，`true` 归入 Entries（`context.go:132-164,374-406`）。正常 navigation 不能直接沿用“正文未内联即淘汰”的语义，否则渐进披露仍会被记录为失败。
- `SnapshotEntry` 当前是 `file/reason/source/bytes/truncated`，没有内容形态字段（`snapshot.go:53-61`）。若新增可选 navigation/content discriminator，`source` 仍回答来源，不宜用它同时回答披露层级；旧条目缺 discriminator 的语义需要明确为既有正文行为。此处是待设计的表示约束，并非已有字段。
- Entries/Dropped、Warnings、Limits 都落快照，Meta 的 EntryCount/DroppedCount 是对应数组长度，Hash 直接来自 Block（`context.go:440-479`）。导航如作为已交付条目进入 Entries，计数将代表“已交付条目”，不再能被描述为“已读完规范数”。同一条导航中提到的路径不能自动扩张成已交付全文列表。
- 派发底单从真实 research 编译结果复制 `file/reason/source/bytes`，没有自动结构透传（`dispatch.go:90-124`）。新增可选 kind 必须在 DispatchEntry 和复制处同步，否则只在快照存在、底单丢失。底单不记录按需读取工具日志，也不记录派发 prompt（`dispatch.go:22-51`）。
- 快照 `LoadSnapshot` 使用标准 `json.Unmarshal`，底单优先集恢复也使用标准 unmarshal，未启用未知字段拒绝（`snapshot.go:355-365`；`dispatch.go:181`）。因此可选字段在语法上支持旧 JSON 缺字段和旧 reader 忽略新字段；“缺字段按正文解释”仍须在展示和测试中明确，不应声称仅加 json tag 已完成语义兼容。
- `snapshot diff` 的文件增删集合只按 Entries.file 建立，另有 Block 的逐行 diff（`snapshot.go:537-555`）。同一路径从正文变为导航不会显示为文件新增/删除，仍可在块内容 diff 中看到。CLI `snapshot show` 目前只显示路径、字节、source、reason 和截断标记，没有导航标记（`core/internal/cli/misc.go:454-461`）。

## 2. CLI、IPC 与宿主消费

- CLI `context compile` 必须仍为单行 JSON。外部四键 `role/task/context/snapshotId` 恒在，warnings 可选（`ipc/methods.go:161-172`；`cli/context.go:281-307`）。导航无需增加新的运输命令。
- 较丰富的 `ipc.CompileResult` 带 Entries/Dropped，二者是 trellis 类型别名；新增 SnapshotEntry 可选字段在这里无需抄新类型，但本地映射仍需核对（`ipc/methods.go:78-103`；`cli/context.go:312-336`）。
- Codex 的 SubagentStart 直接调用共享 CompileContext，随后渲染角色、任务、included/truncated/dropped/warnings 及 Block（`cli/codex_hook.go:109-118,152-181`）。当前通用说明要求读 truncation/drop notices 和 required source files，截断条目明确要求读原文件；没有逐字要求“把全部 Dropped 正文都读完”，但缺少正常导航与内容缺失的区别。`included` 文案不能让导航条目被理解为全文已提供。
- 当前五份正式 research 模板：`codexplatform/agents/specrune_research.toml`，以及 `ccplatform`、`piplatform`、`ocplatform`、`dshplatform` 各自的 `agents/specrune-research.md`。五份来源和已存在安装副本的一致性受 `agents_consistency_test.go:51-129` 约束。
- Codex research 模板第 9-12 行要求读完整 Hook 文件、核对身份、读 warning/truncated/dropped notices，另读已确认任务的 prd/design/implement；第 57-63 行限定写报告、不改代码规格配置。渐进披露说明必须与这些身份及写入限制并存，不能用“按需读取”削掉严格任务一致性核对。
- Claude Code research 当前不带 `context compile --role research` 指令，仅要求 `task current` 后调查相关 code/spec/docs（`ccplatform/agents/specrune-research.md:17-26`）。`ccplatform/embed_test.go:40-45` 明确豁免 research 的 implement/check 自取编译块测试。因此共享编译器一改并不会让 Claude research 自动拿到新导航；模板的 research 入口需要明确消费方式。四份 Markdown research 模板目前相似，但并非五宿主共用同一完整模板。
- Pi 在 `piplatform/extension.ts:1532-1571` 运行 CLI，消费 context 字符串，并拒绝空块；其类型和实际代码没有消费 warnings。DSH 在 `dshplatform/plugin.js:662-672` 同样跑 CLI、拒绝空 context 后把角色正文与块一起组成 seed。由此可确认：仅把“导航不可用”放在 warnings 数组不足以保证这些宿主中的子代理知道故障；需要兼顾 Block 的显式说明和极小预算下的上层失败政策。OpenCode 原生 agent 定义在 `ocplatform/agents/`，插件明确不负责子代理 context.compile（`ocplatform/plugin_contract_test.go:18-25`）。

## 3. 已有解析、安全与测试边界

### 可复用能力及其限制

- `firstHeading` 返回第一个 `# ` 标题，可复用作导航标题；不提供章节摘要（`spec.go:159-168`）。`parseIndexRefs` 只在含 index/指南/guidelines/文件清单的二级标题范围内解析以 Markdown 链接开头的表格行，输出排序后的 .md 路径；不提取“覆盖范围”列，也不是任意 Markdown 链接解析器（`spec.go:170-212`）。
- `ListSpecs` 已递归 WalkDir，能找到根目录和深层 .md，按路径稳定排序（`packages.go:247-270`）。但它忽略 walk 错误，并调用 `LoadSpecFile` 直接 `os.ReadFile`；后者读失败返回零值元数据，不返回 error，也不走注入路径沙箱（`spec.go:56-115`）。直接复用整条 ListSpecs→LoadSpecFile 会继承“读失败与空文件难区分”和越界 symlink 读取问题，不能因其已有函数而视为满足本任务失败可见性。
- 现有注入 `readContained` 会 EvalSymlinks，允许 repoReal 或 workflowReal 之内的真实路径后才读取；`.specrune` 自身外置软链是有意支持的第二合法基准（`context.go:1017-1038`）。标题/index 读取若绕开此路径，将改变现有安全边界。递归 WalkDir 本身不跟随目录软链，不能把它的可见文件集与 EvalSymlinks 的合法读取集混为一谈。
- 通用目录型 manifest 的 20 文件上限只属于 materializeDirectory；research 使用文件级候选，现状没有该 20 文件 cap（`context.go:219-220,719-746,915-959`）。不能让递归导航误继承该上限而再漏规范。

### 当前锁定旧 research 行为的测试

| 测试 | 当前断言及与渐进披露的关系 |
|---|---|
| `compile_research_interleave_test.go:16-76` | 6144 B 下四个包的 index.md 全部进 Entries，正文必须有淘汰；“正文必须被裁”假设依赖全文预加载。 |
| `compile_research_priority_test.go:25-103` | 纯轮转逐位序列；优先包吞吐翻倍后的全文 Entries 顺序逐位相等。按导航重定义优先顺序时需同步新契约。 |
| `compile_research_priority_test.go:107-220` | 错包告警、显式优先胜过底单、裸编译继承最近底单有效优先集、无信号不继承旧优先；这些是独立于全文形态的现有兼容约束。 |
| `cli/context_compile_test.go:70-136` | 无任务 research 有非空 context 和真实 snapshotId；--package 影响路径出现顺序，合法包无 warnings，错包有 warnings。 |
| `cli/dispatch_test.go:176-239` | 通过“大量正文”制造 budget dropped，并断言单行“仅索引行”分布；导航策略下该 fixture 不再必然超限，应改为真正的导航超限场景。 |
| `cli/codex_hook_test.go:227-239` | 编译交付状态、truncated/dropped、完整块必须保留。新导航呈现需增加真实区别，不宜删既有正文恢复覆盖。 |
| `agents_consistency_test.go:51-179` | 五份 Evidence card 节同构；已有安装副本与嵌入源字节一致；Codex 写报告和严格同任务核对关键文案不能退化。 |

通用预算测试 `compile_budget_cap_test.go` 使用 implement，不是 research，仍应保留正文/索引/告警硬顶。`TestDirectoryOverflowLeavesVerdict` 在 `compile_admission_test.go:194-227` 同样属于 implement 目录清单，不应因 research 改变而删除。本文仅静态检查这些用例，未声称其在新设计下已运行或已通过。

## 验证边界

本报告证据来自当前工作区源码、现有测试内容及本子代理真实收到的旧 research Hook。未修改产品文件，未运行新实现，未证明节省 token/延迟，也未验证 Claude Code/OpenCode/Pi/DSH 的真实宿主交付。新增可选 kind 的标准 JSON 兼容性为源码可推导结论；具体字段名、条目粒度和导航超限策略属于实施前的设计决定。
