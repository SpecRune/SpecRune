# CLI 命令面与运维

### 已退役：控制台与 repo prune（v0.4.0） {#console-detail-view} {#console-full-clickable-truncation} {#console-visual-system} {#stale-repo-prune} {#repo-prune-contract-retired}

控制台、浏览器侧代码与用户级仓库登记已整体删除，本仓库回归零网络服务面。现行 CLI 面见 req:upgrade-contract#upgrade-behavior-contract；磁盘格式以 req:core/disk-format 为锚点。保留的教训：只增不减的名单必然沉淀死条目；凡「内存副本 + 磁盘文件」的双真相结构，先问清理路径是否对称。

验证：人工审阅（退役记录）。

---

## `workflow` 子命令：读取定义、模板切换与块补齐 {#workflow-command-contract}

`specrune workflow describe --json` 只读项目实际的工作流。下游工具按文档顺序取步骤，每步指南沿用单步读取的边界。多个步骤同号时无法可靠对应，须报错。修订标识随文档内容变化，不能用于推断任务进度或授权。预览不依赖活跃任务，也不写入项目。兼容旧版的调用方须校验响应格式，旧 CLI 可能忽略新动作并成功打印模板列表。来源为 `12-31-workflow-definition`。

步骤清单与单步查询都把新步骤标题作为上一条指南的结束边界，井号后用空格或制表符都不会重复展示下一步。读取步骤时仅忽略文件开头的一个 UTF-8 BOM，以免漏掉首行标题。正文中的字符保持原样，修订仍按文件原始字节计算。来源为 `01-01-workflow-headings-help`。

组帮助并列展示 `describe` 和 `sync`，便于区分只读查询与可能修改项目的同步操作。首个参数为 `describe` 或 `sync` 时分别读取定义或补齐状态块。其他调用保留模板命令对位置参数的兼容行为。`--template` 的 id 由模板解析函数决定，未知 id 报错并列出可用模板。`--create-new` 写 `<原名>.new`，不碰当前文件和哈希清单。`sync` 是补齐缺失块的唯一命令入口。

验证：go test ./internal/cli ./internal/specrune（`TestWorkflowDescribeJSON`、`TestWorkflowDescribeErrors`、`TestWorkflowDescribeUsage`、`TestWorkflowDescribeGroupHelp`、`TestWorkflowStepBoundaries`、`TestWorkflowStepHeadings`、`TestWorkflowSyncAppendsAndIsIdempotent`）。

### sync 契约 {#workflow-sync-contract}

- 输入工作区 `workflow.md` 与内置模板（native / tdd）；模板选择按块正文逐字命中数投票，标题作平票兜底，都改过回到 native。
- 只把所选模板中缺失的 `[workflow-state:*]` 块追加到文件末尾；已有块（含用户改过的正文）一个字不动；追加段带标记注释；幂等（块已齐则计划为空不写盘）；追加段跟随原文件行尾不产生混合行尾。
- `--check` 只报告缺失块，缺块退出码 1；`--dry-run` 打印将追加内容不写盘。
- `update` 自动调用同一函数；`--skip-all` / `--create-new` / `update.skip` 命中时不落盘；`--force` 或模板整份覆盖时不追加。
- tdd 项目只补 tdd 自己的块，不注入 native 的 inline / mixed 块。
- 错误矩阵：`workflow.md` 不存在提示先 init 或选模板（退 1）；`--check` 缺块退 1、无缺报已齐退 0；`--dry-run` 退 0；正常 sync 有缺追加并报块名退 0、无缺报已齐退 0。

验证：go test ./internal/cli ./internal/specrune（`TestWorkflowSyncCheckReportsWithoutWriting`、`TestWorkflowSyncDryRunPrintsWithoutWriting`、`TestApplyWorkflowSyncHandlesMissingTrailingNewline`、`TestWorkflowSyncRefreshesCleanHash`、`TestUpdateRunsWorkflowSync`、`TestUpdateRespectsUpdateSkipForWorkflowSync`、`TestUpdateDoesNotInjectNativeBlocksIntoTDDWorkflow`、`TestWorkflowSyncTemplateUsesTitleWhenBodiesAreEdited`）。

### `dispatch` 配置与 Phase 3 边界 {#dispatch-config-boundaries}

`dispatch` 下只读 `mode` / `research` / `implement` / `check` 四个键。Phase 3（收尾 / commit / archive）没有派发行为，不存在 `finish` 键；未知键被忽略，`doctor` 逐条告警且仅警告不拦退出码（0）。tdd 模板只有 check 侧的两个 inline 变体，见 req:consistency#breadcrumb-routing R1b。

验证：go test ./internal/specrune ./internal/cli（dispatch 配置键与 doctor 告警断言）。

---

> 技能安装、scope 与禁用契约已拆到 req:skills-commands#skills-install-modes。

---

## 废弃资产自愈：`safe-file-delete` 首次投入使用 {#safe-file-delete}

机制（分类、展示、执行）早已完整接线，缺的只是**迁移条目**——2026-10 之前从未被使用过。审计发现与否决记录见 req:cli-commands#delete-background 与 req:cli-commands#delete-decision-record。

### 契约 {#delete-contract}

**当前共 27 条 `MigrationSafeFileDelete` 条目：channel 18 条 + 退役技能 9 条**

- channel 条目：两个技能根（`.agents/skills/`、`.pi/skills/`）下各 6 个文件（同一批白名单哈希），共 12 条。退役技能：`specrune-start` 1 个文件 + `specrune-session-insight` 2 个文件，两个根下共 6 条；由退役登记簿与当前资产表现算，技能回到资产即自动失效。
- 版本：channel 条目记移除该特性的版本，退役技能条目记登记簿版本；分类用全量迁移而非按版本过滤——safe-file-delete 幂等且哈希受控，每次 update 都重新判定一遍才对。
- 白名单哈希**必须**由 Go 的 `ComputeHash` 产出：手工复算会因换行与 BOM 差异失配，后果是文件永远不被清理（静默失效不报错）。

**删除是哈希受控的，不是路径匹配**

- 内容逐字节命中白名单才删；用户改动过的文件哈希必然不同 → `skip-modified` 自动留下。安全靠内容本身，不靠用户记得加开关。
- 受保护路径（`.specrune/{workspace,tasks,spec}` 等）一律不删；当前模板仍拥有的路径不删（后续版本可能恢复）；命中 `update.skip` 的不删。
- 存量交代补账：旧修订只提旧根目录，漏了三个技能目录，跑一次 `update` 即自愈。

验证：go test ./internal/specrune（`TestChannelSkillDeleteEntriesAreWellFormed`、`TestRetiredSkillDeletesKeepPublishedShape`）。

### 退役技能自动登记 {#retired-skill-sweep}

判据只有一个：资产表里没有同名技能即视为退役残留（磁盘内容无法区分「退役残留」与「用户自装的同名技能」，只有资产表能回答）。登记簿存正文不存哈希（哈希现算，避免手抄错）；`Version` 是人写字面量、只用于诊断；同批退役的更名条目按 `From` 精确匹配剔除，不做前缀匹配；守护测试双向（登记簿有而资产无 → 红；资产消失但登记簿没写 → 红）；演练落字节用 `git cat-file blob`，不要用会加 BOM 的写入方式。

验证：go test ./internal/specrune（退役登记簿与资产双向断言）。

### 守护机制 {#delete-guard}

守护断言 channel 12 条（6 文件 × 2 根）两个根齐全且版本正确；退役 6 条及字面量版本；脚手架版本未被本节改动。**反向断言（最关键）**：把某个 channel 文件改一个字后必须给出 `skip-modified` 而非删除，执行后该文件仍在——只测「能删」的白名单是废的。缺失路径给 `skip-missing`；受保护路径给 `skip-protected`；当前模板重新拥有的路径不产生条目。`.specrune/.template-hashes.json` 里不再有 channel 键（本仓库实跑 update 后验证）。

验证：go test ./internal/specrune（`TestChannelSkillDeleteEntriesAreWellFormed` 与反向断言）。

---

## 选项登记补全与未文档别名清除 {#option-registration-cleanup}

### 背景 {#option-registration-background}

一批选项已实现、有读点，但帮助与规格两侧都没登记。判据只有一条：**帮助查不到的选项等于不存在**（req:cli-contract#cli-self-discovery-contract），而读点让它真生效——两侧不一致就是盲区。

验证：人工审阅（背景说明）。

### 登记一：init 选项写进帮助 {#init-options-documented}

`init` 只建 `.specrune/`，共享技能由 `skills install` 管理，平台旗标已删。三个选项写进帮助且断言按条目行锚定：`--dir <路径>`（目标目录显式覆盖，缺省当前目录、不向上寻找）、`--json`（结果以 JSON 输出，给了就不进一屏预览）、`--verbose`（打印全部写入清单与四条下一步，缺省只给一行结果加一条下一步）。一屏预览只在交互终端且无 `--json` / `--force` / 任意显式旗标时出现；`--json` 键与顺序不变；`json_style_test.go` 检查点表登记 `cmdInit` 这处读法。守护：`TestInitHelpListsImplementedFlags` 断言三项各给出条目行且关键语义落在条目行上（`--dir`↔缺省当前目录、`--json`↔不进预览屏、`--verbose`↔全部写入清单）。

验证：go test ./internal/cli（`TestInitHelpListsImplementedFlags`）。

### 登记二：规格侧原缺登记的已实现选项 {#spec-side-options-registered}

以下选项收进本节：`init --json`；`snapshot show --full`（缺省只列元数据与注入条目/被裁清单不打印正文，`--full` 追加打印完整注入块正文，条目上的「已截断」标记反映的是注入时的预算截断）；`inject --quiet`（非项目/workflow 出错时静默返回，全局钩子不污染终端）；`mem --include-children`（search/context 把子会话合并进父会话，list 不读）；`session record` 的 `--content-file <路径>`、`--stdin`、`--idempotency-key <键>`；`context --mode` 取值清单以代码表为唯一来源（本节不抄值集），`--step` 仅 `phase` 用。

验证：go test ./internal/cli（各选项帮助与行为断言）。

### 裁决：五个未文档别名删除 {#undocumented-aliases-removed}

删除的未文档别名：`--dev` / `--assignee` → `--developer`；`--desc` → `--description`；`--root` → `--repo`；`--contextKey` → `--context-key`。理由：别名是隐藏面——用了不报错、帮助规格都不提，读代码要维护两份真相；登记又徒增噪音。删除前全仓核实零使用，每处删除点留一句代码注释引用本节。

验证：go test ./internal/cli（正名帮助与别名不复存在断言）。

### 边界影响与自我纠错 {#option-registration-boundary}

`parseArgs` 不拒未知 flag 是既有契约：删除后旧别名写法静默失效，不会报「未知选项」。自我纠错闭环仍成立——误用别名的典型形态会让正名侧既有报错接住（如 `task create --desc` 因标题为空触发 usagef 并列出正名 `--description`）。给 `parseArgs` 加未知 flag 拒绝是独立任务，不在本节范围。

验证：人工审阅（边界说明）。

### 登记三：任务拆分的命令面 {#decomposition-command-surface}

| 形态 | 语义 |
|---|---|
| `task next [<父任务>] [--json]` | 列可开工子任务；无参数取活跃任务的父任务（本身是父任务则取自己），推不出则用法错 2；纯读 |
| `task set-decompose <任务> "<理由>"` | 写拆分理由；空理由用法错 2 且在仓库定位之前判 |
| `task create --depends-on <T>` | 可重复或逗号分隔；只能指向同一父任务下已存在的兄弟任务，无父任务时拒绝；解析全部在任何写入之前 |
| `task finish --force` | 越过「子任务未全部完成」的父任务闸门；绕闸标记在文本与 `--json` 两条路径都输出 |

`task next` 与 `set-decompose` 已登记进任务子命令表与两级帮助；本节不记数——清单只有一张（纪律见 req:guides/cli-command-inventory#subcommand-dispatch）。

验证：go test ./internal/cli（分解命令面行为与帮助断言）。

### 登记四：外部任务追踪命令面

已拆到 req:external-tracker#tracker-command-surface，本文件不重复。

### 不做 {#option-registration-not-done}

不给 `parseArgs` 加未知 flag 拒绝；根帮助不逐条列 init 选项（细项在 `init help`）；不动已登记选项。

验证：人工审阅（边界声明，不可机械判定）。

## 附录

> 来历、取舍与实测记录；判据与契约在正文，锚点位置未变。

### 背景 {#delete-background}

2026-10-05 闭环审计查出：一个早被删除特性的技能仍留在 `.agents/skills/` 下且可被模型加载——其 description 精准命中高频意图，宿主会据它加载一份教模型运行不存在命令的文档。根因：该特性删除时没清本仓库自己的安装副本。机制其实完整接线，缺的只是一条迁移条目。

验证：人工审阅（历史记录）。

### 裁决记录 {#delete-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 怎么清 | **加 safe-file-delete 迁移条目** | 手删只修本仓库，存量仓库继续带毒 |
| 2 | 覆盖几个根 | **三个技能根** | 少做一个会让未改动的旧副本永久残留 |
| 3 | 是否提升脚手架版本 | **不提升** | 抬高会触发「安装版本高于工具」的降级闸门；安全性由哈希保证 |
| 4 | 反向验证 | **必须**：改过内容的文件不被删 | 只测能删，白名单失效也不报错 |

验证：人工审阅（裁决记录）。

### 已知边界 {#delete-known-limits}

多数仓库上旧 `.pi/skills/` 的 6 条（含 channel 与退役条目）会命中 `skip-missing`（文件已被迁移搬走，保留条目只为覆盖从未迁移的存量仓库）。本节无法验证「别的仓库」是否真被覆盖：单元测试只能证明分类逻辑正确，真实存量仓库自愈需要外部样本。

验证：人工审阅（边界声明，不可机械判定）。

### 非目标 {#delete-non-goals}

不改删除逻辑本身；不给差集加报告（上一轮判断有误，孤儿键剪除已覆盖该差集）；不动其它技能，不做全仓孤儿扫描；不为被用户改过的 channel 文件提供迁移路径（那是用户数据，保留即可）。

验证：人工审阅（边界声明，不可机械判定）。
