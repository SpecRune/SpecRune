# 判定表 — backend 无限定裸 `§N` 归属审计（子任务④）

基线 `feat/req-backend-pointers`（子③，叠在 #19 之上）。判定方法见 `design.md` §1：
归属四类 (a) 行为规格 / (b) 本文件第 N 节 / (c) 其它 backend 规范第 N 节 / (d) 其它文档；
判据 = **上下文名词 ↔ 目标节标题** 的对应，逐条留证。旧 §N→锚点对照由
`db769b4:.specrune/spec/requirements/anchors.json`（子② 已删）提供，用于确认 (a) 类。

## 0. 集合规模勘误（需主会话知悉）

`implement.md` §0 的枚举命令
`git diff db769b4 84fd3f8 -U0 -- .specrune/spec/backend | rg '^-[^-]' | rg '\x{A7}\d' | rg -v '需求规格'`
在**本机 pwsh 管道**下因编码往返（git UTF-8 字节 → cp936 解码 → 回编码）使部分行的 `§` 不再匹配
`\x{A7}`，得 **35 条**（子②/设计写下的数）。把控制台强制 UTF-8 后同一条命令得 **59 条**——这才是
「backend 里被改写的无限定裸 §N」的真集合。下表按 **59 条** 逐条判定（35 条是其子集；被编码吞掉的 24 条
同样包含 prd 已确证的类型）。改动面只落在真误映射上，未点名的引用一律不动。

## 1. 判定表（59 条 + Go 侧 1 条）

「现状」列 = 子② 改写后的形态（复核对象）；「归属」= 本次判定；(b)/(c) 即改写，其余保留。

| # | 文件:行 | 原文（裸 §N 片段） | 现状 | 归属 | 目标（本次） | 证据（上下文名词 ↔ 目标节标题） |
|---|---|---|---|---|---|---|
| 1 | cli-command-inventory.md:162 | `bools[name]=true（§6）` | req:scope#v01-feature-scope | **(c)** | req:backend/cli-command-surface#parse-args | 「parseArgs 兜底分支把未知 flag 记成 bools」↔ cli-command-surface §4「契约：parseArgs」判定顺序第 8 条「兜底 bools[name]=true」；`scope#v01-feature-scope`（v0.1 功能范围）不含此语义。号 §6≠§4（原号陈旧） |
| 2 | cli-command-inventory.md:174 | `§16.2 反对的「谎报成功」` | req:cli-contract#ipc-payload-contract | (a) | 不变 | anchors.json §16.2→ipc-payload-contract；上下文「谎报成功」↔ 该契约「如实报告」 |
| 3 | cli-command-inventory.md:189 | `§26.1 / §26.3 的终态` | req:architecture#injection-bridge-process-shape / #bridge-no-cache | (a) | 不变 | anchors.json §26.1/§26.3；上下文「每次调用现开子进程」↔ 进程形态/无缓存 |
| 4 | cli-command-surface.md:29 | `查 §3 退出码全表` | req:architecture#architecture | **(b)** | req:backend/cli-command-surface#exit-code-table | 「退出码全表」↔ 本文件 §3「退出码映射全表」；architecture#architecture 是「系统架构」 |
| 5 | cli-command-surface.md:30 | `先读 §2 的「纪律不是机制」` | req:scope#confirmed-decisions | **(b)** | req:backend/cli-command-surface#json-bypass-discipline | 「纪律不是机制」↔ 本文件 §2「契约：--json 绕过 ui 是纪律不是机制」 |
| 6 | cli-command-surface.md:59 | `§2 的降级矩阵给 styled=false` | req:scope#confirmed-decisions | **(c)** | req:backend/ui-guidelines#degradation-matrix | 「降级矩阵 / styled=false」↔ ui-guidelines §3「契约：降级矩阵」（唯一 降级矩阵 定义处）；本文件 §2 无矩阵。号 §2≠§3（原号陈旧）**← 需裁决** |
| 7 | cli-command-surface.md:87 | `未知 flag（§4）` | req:injection-chain#injection-core-mechanisms | **(b)** | req:backend/cli-command-surface#parse-args | 「parseArgs 从不拒绝未知 flag」↔ 本文件 §4「契约：parseArgs」 |
| 8 | cli-command-surface.md:110 | `uiErr().ERR（§20 格式：符号 + 消息 + 操作建议）` | req:cli-contract#cli-interaction-style | (a) | 不变 | anchors.json §20→cli-interaction-style；上下文「符号+消息+操作建议」= ERR 格式 |
| 9 | cli-command-surface.md:234 | `会落到 §3 第 8 条` | req:architecture#architecture | **(b)** | req:backend/cli-command-surface#exit-code-table | 「第 8 条」是退出码映射全表末行 ↔ 本文件 §3 |
| 10 | cli-command-surface.md:241 | `（§3 判定 7）` | req:architecture#architecture | **(b)** | req:backend/cli-command-surface#exit-code-table | 「判定 7」= silentExit 行 ↔ 本文件 §3 |
| 11 | cli-command-surface.md:292 | `见 §2 该表末行` | req:scope#confirmed-decisions | **(b)** | req:backend/cli-command-surface#json-bypass-discipline | 「该表」= 33 处检查点表 ↔ 本文件 §2 |
| 12 | cli-command-surface.md:293 | `见 §2` | req:scope#confirmed-decisions | **(b)** | req:backend/cli-command-surface#json-bypass-discipline | 同上 |
| 13 | cli-command-surface.md:339 | `（§2：30 处出口检查点，纪律不是机制）` | req:scope#confirmed-decisions | **(b)** | req:backend/cli-command-surface#json-bypass-discipline | 「30 处出口检查点/纪律不是机制」↔ 本文件 §2 |
| 14 | cli-command-surface.md:359 | `§3 的 8 条判定` | req:architecture#architecture | **(b)** | req:backend/cli-command-surface#exit-code-table | 「8 条判定」↔ 本文件 §3 表 |
| 15 | cli-command-surface.md:399 | `/ §2` | req:scope#confirmed-decisions | **(b)** | req:backend/cli-command-surface#json-bypass-discipline | 同上 |
| 16 | decision-writeback.md:29 | `读 §8 的豁免契约` | req:engineering#risk-and-open-items | **(a) 改锚** | req:task-workflow#writeback-decisions-exempt | 「豁免契约」↔ #writeback-decisions-exempt「decisions/ 免于 path-ref 与 anchor-ref 校验」；原锚（风险与未决项）撑不住。号 §8 陈旧，且本文件 §8 是「四种 Warnings」 |
| 17 | decision-writeback.md:30 | `读 §7 的 extraPaths 联动` | req:engineering#upstream-defect-fixes | **(a) 改锚** | req:task-workflow#writeback-autocommit-files | 「extraPaths 联动」↔ #writeback-autocommit-files「自动提交必须带上新文件」；原锚撑不住 |
| 18 | decision-writeback.md:404 | `会破坏 §3 的不变式` | req:architecture#architecture | **(b)** | req:backend/decision-writeback#projection-not-source-of-truth | 「不变式」↔ 本文件 §3「契约：投影不是真相源」首行「核心不变式」 |
| 19 | directory-structure.md:37 | `主题（§20）` | req:cli-contract#cli-interaction-style | (a) | 不变 | anchors.json §20；「主题」↔ UI 样式体系 |
| 20 | disk-format.md:35 | `决策留痕（§44）` | req:task-workflow#decision-writeback | (a) | 不变 | anchors.json §44；「归档时自动提取的决策留痕」↔ 决策回写契约 |
| 21 | disk-format.md:48 | `迁移为记录 §54` | req:sessions-memory#journal-to-session-conversion | (a) | 不变 | anchors.json §54；「journal→记录」↔ 转换契约 |
| 22 | disk-format.md:50 | `快照等，见 §5` | req:architecture#data-contract | **(b)** | req:backend/disk-format#snapshot | 「快照」↔ 本文件 §5「快照（.specrune/.state/snapshots/）」 |
| 23 | disk-format.md:85 | `由下方 §55 注记取代` | req:sessions-memory#read-side-single-generation | (a) | 不变 | anchors.json §55；「下方注记」= 本文件 88 行「读侧收敛为单代（§55）」 |
| 24 | disk-format.md:86 | `磁盘契约见 §1.1` | req:scope#upstream-status | **(b)** | req:backend/disk-format#directory-layout | 「fork 直读记录时的磁盘契约」↔ 本文件 §1.1「逐会话记录文件 .specrune/sessions/<id>.md」（子节，按设计只锚顶层 §1） |
| 25 | disk-format.md:92 | `journal→记录转换（§55.2）` | req:sessions-memory#specrune-repo-conversion | (a) | 不变 | anchors.json §55.2→specrune-repo-conversion；「journal→记录转换」 |
| 26 | disk-format.md:93 | `（§55.3 / 本节…）` | req:sessions-memory#sessions-protection-manifest-exclusion | (a) | 不变 | anchors.json §55.3；「sessions/ 保护与清单排除」 |
| 27 | disk-format.md:96 | `已废弃（…§55）…已被 §55 取代` | req:sessions-memory#read-side-single-generation | (a) | 不变 | anchors.json §55 |
| 28 | disk-format.md:97 | `改由 §54 一次性迁移为记录` | req:sessions-memory#journal-to-session-conversion | (a) | 不变 | anchors.json §54 |
| 29 | disk-format.md:156 | `§4.2 允许任意字符串作 status` | req:injection-chain#task-state-machine-binding | (a) | 不变 | anchors.json §4.2；该契约「status 保留任意字符串」 |
| 30 | disk-format.md:159 | `§35 曾用 !IsUnboundStatus` | req:task-lifecycle#task-cancel-and-setmeta | (a) | 不变 | anchors.json §35 |
| 31 | disk-format.md:160 | `§36 把该谓词收窄` | req:task-lifecycle#terminal-state-done-merge | (a) | 不变 | anchors.json §36 |
| 32 | disk-format.md:168 | `（§36）` | req:task-lifecycle#terminal-state-done-merge | (a) | 不变 | anchors.json §36 |
| 33 | disk-format.md:198 | `（§15.2）…§36…§36…§35` | task-lifecycle 锚点 | (a) | 不变 | anchors.json §15.2/§36/§35 |
| 34 | disk-format.md:221 | `§35 之前解绑挂在` | req:task-lifecycle#task-cancel-and-setmeta | (a) | 不变 | anchors.json §35 |
| 35 | disk-format.md:226 | `§36 又拆出第三个` | req:task-lifecycle#terminal-state-done-merge | (a) | 不变 | anchors.json §36 |
| 36 | disk-format.md:229 | `正是 §35 修过的旧坑` | req:task-lifecycle#task-cancel-and-setmeta | (a) | 不变 | anchors.json §35 |
| 37 | error-handling.md:173 | `是 §26.1 之前的写法` | req:architecture#injection-bridge-process-shape | (a) | 不变 | anchors.json §26.1 |
| 38 | error-handling.md:175 | `（§26.3 / §26.4）` | req:architecture#bridge-no-cache / #bridge-no-resident-state | (a) | 不变 | anchors.json §26.3/§26.4 |
| 39 | error-handling.md:200 | `（§10.7 实测）` | req:engineering#m0-prevalidation | (a) | 不变 | anchors.json §10.7 |
| 40 | index.md:143 | `（§16.2 反对的谎报成功）` + `injection-chain.md §3` | ipc-payload-contract；`injection-chain.md §3` 未动 | (a) + (d) | 不变 | §16.2 → anchors.json；`injection-chain.md §3` 带文档名限定 → (d) 不动 |
| 41 | injection-chain.md:111 | `正是 §16.2 反对的谎报成功` | req:cli-contract#ipc-payload-contract | (a) | 不变 | anchors.json §16.2 |
| 42 | injection-chain.md:136 | `单代，§55` | req:sessions-memory#read-side-single-generation | (a) | 不变 | anchors.json §55 |
| 43 | ipc-protocol.md:151 | `正是 §26.2 要防的事` | req:architecture#bridge-budget-tiers | (a) | 不变 | anchors.json §26.2 |
| 44 | ipc-protocol.md:311 | `正是 §26.2 要防的` | req:architecture#bridge-budget-tiers | (a) | 不变 | anchors.json §26.2 |
| 45 | jscompat-primitives.md:55 | `见 §5` | req:architecture#data-contract | **(b)** | req:backend/jscompat-primitives#duplicate-implementations | 「IsSpace / 调用点」↔ 本文件 §5「仓内重复实现清单」 |
| 46 | jscompat-primitives.md:57 | `见 §4` | req:injection-chain#injection-core-mechanisms | **(b)** | req:backend/jscompat-primitives#utf8-lossy-decode | 「DecodeUTF8Lossy」↔ 本文件 §4「UTF-8 有损解码」 |
| 47 | jscompat-primitives.md:191 | `见 §3` | req:architecture#architecture | **(b)** | req:backend/jscompat-primitives#timezone-fork | 「ParseISOMillis 时区」↔ 本文件 §3「时区分叉」（prd 已确证） |
| 48 | jscompat-primitives.md:192 | `见 §3` | req:architecture#architecture | **(b)** | req:backend/jscompat-primitives#timezone-fork | 同上 |
| 49 | jscompat-primitives.md:294 | `见 §5` | req:architecture#data-contract | **(b)** | req:backend/jscompat-primitives#duplicate-implementations | 「mem 三份逐字符等价副本/已收敛」↔ 本文件 §5 |
| 50 | memory-guidelines.md:27 | `改 5 个文件，见 §6` | req:scope#v01-feature-scope | **(b)** | req:backend/memory-guidelines#adding-a-host | 「加一个新宿主 / 改 5 个文件」↔ 本文件 §6「新增一个宿主要改哪几个文件」 |
| 51 | memory-guidelines.md:31 | `对照 §3 的必需列` | req:architecture#architecture | **(b)** | req:backend/memory-guidelines#adapter-matrix | 「必需列」↔ 本文件 §3「七宿主适配器矩阵」（prd 已确证） |
| 52 | memory-guidelines.md:131 | `### 命中统计与排序（§50）` | req:sessions-memory#mem-search-scoring | (a) | 不变 | anchors.json §50；标题内容与 mem-search-scoring 同源 |
| 53 | storage-guidelines.md:117 | `§46.4 的 uninstall 安全边界` | req:scope#manifest-diff-report-only | (a) | 不变 | anchors.json §46.4 |
| 54 | testing-guidelines.md:16 | `（规格 §22 墓碑）` | req:cli-commands#stale-repo-prune | (a) | 不变 | anchors.json §22；「用户级注册表残留已失效」↔ repo prune |
| 55 | testing-guidelines.md:17 | `（规格 §26.3）` | req:architecture#bridge-no-cache | (a) | 不变 | anchors.json §26.3 |
| 56 | testing-guidelines.md:114 | `捡回语义时（§41）` | req:task-workflow#task-start-revives-canceled | (a) | 不变 | anchors.json §41 |
| 57 | ui-guidelines.md:3 | `覆盖 §20 体系` | req:cli-contract#cli-interaction-style | (a) | 不变 | anchors.json §20 |
| 58 | ui-guidelines.md:175 | `（§14 逐字不变）` | req:cli-contract#cli-self-discovery-contract | (a) | 不变 | anchors.json §14；「帮助页逐字不变」↔ 用法自发现契约 |
| 59 | ui-guidelines.md:207 | `§3 的矩阵给非 TTY 出口` | req:architecture#architecture | **(b)** | req:backend/ui-guidelines#degradation-matrix | 「矩阵 / styled=false / 非 TTY」↔ 本文件 §3「契约：降级矩阵」（prd 已确证） |
| G | core/internal/cli/context.go:228 | `req:architecture#architecture 退出码表` | req:architecture#architecture | **(c)** | req:backend/cli-command-surface#exit-code-table | 「退出码表」↔ cli-command-surface §3「退出码映射全表」 |

## 2. 改动汇总

- (b) 自引用改写：**21 处**（cli-command-surface ×10、jscompat ×5、disk-format ×2、memory-guidelines ×2、ui-guidelines ×1、decision-writeback ×1）。
- (c) 其它 backend 节改写：**3 处**（cli-command-inventory:162、cli-command-surface:59、Go context.go:228）。
- (a) 改锚（原锚撑不住）：**2 处**（decision-writeback:29/30）。
- (a) 保留：**33 处**（逐条复核 anchors.json 目标与上下文相符；另 index.md:143 一条兼含 (d) 类文档名限定引用，未动）。
- (d)/未点名不动：`index.md:143` 的 `injection-chain.md §3`，以及 78 条含「需求规格」限定者、其余跨文档带文档名者，一律未动。
- 新增 backend 顶层节锚点：**134 个**（16 个文件，逐文件唯一；`testing-guidelines.md` 无 `## ` 顶层节，故 0）。
