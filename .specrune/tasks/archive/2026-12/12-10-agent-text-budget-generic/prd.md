# agent 文本审核能力并入 spec 技能并下发

## 目标

把 12-08-agent-text-audit 沉淀的「agent 文本审核」能力做成 specrune 技能的一部分，分发给下游仓库：
能由测试 / lint / 类型强制的规则先落检查、散文只留判断；存量文本按「重复 / 可强制 / 判断」三类盘点与处置。
同时完成两件配套事：`specrune-meta/references/agent-text-budget.md` 去本仓库化（它点名的路径下游读不到），
以及这条规则的实证凭据（预注册与最终评分卡）入库。
另修验收中暴露的升级缺口：额外落点上以复制回退落下的技能副本，在未被用户改动时要随共享根一起刷新。

## Confirmed Facts

- 范围经用户澄清：不是整体搬运四步方法，而是把其中的审核内容作为 specrune 技能能力的一部分下发。
- 仓库 `SpecRune/SpecRune` 为 PRIVATE：技能文本不能靠指向本仓库的链接自证，必须自足。
- `core/internal/specrune/assets/skills/specrune-meta/references/agent-text-budget.md`（1357 B）第 3、9 行点名
  `core/internal/specrune/agenttext_gate_test.go`、`skilldocs_gate_test.go`、`specenforcement_test.go`
  与 `.specrune/tasks/12-08-agent-text-audit/eval/scorecard-final.md`——这些路径在下游项目都不存在；
  它是嵌入技能 .md 里唯一含源仓库路径的文件
  （baseline 模式 `core/internal/|_test\.go|cmd/specrune|\.specrune-ablation` 仅命中第 9 行）。
- `specrune-update-spec/SKILL.md`（9155 B）讲「写规则和路径，不抄源码事实」，
  但没有「能被测试 / lint / 类型判定的规则先落检查」这条写入闸门。
- `specrune-spec-health/SKILL.md`（3252 B）是「按需体检、逐项报告、不改文件」的技能，无 references 目录；
  其 description 不含「冒号+空格」（含了会被 DSH 宿主静默丢弃整个技能，req:guides/skill-docs-package）。
- `TestSkillReferencesResolve` 要求 SKILL.md 点名的 reference 属于同一技能的嵌入源——不能跨技能引用文件。
- CLI（`specrune --help`、`specrune specs --help`）没有任何文本盘点 / 审核子命令。
- `.specrune/.gitignore:42-43` 忽略 `tasks/**/eval/`；12-08 的 `preregistration.md`（7986 B）与
  `scorecard-final.md`（8414 B）因此只在本机磁盘。两文件无密钥，含本机绝对路径（私有仓库，可接受）。
- `.specrune/spec/` 里没有任何页面登记这三条规则或 `agenttext_gate_test.go` 的 4 个守护测试。
- 落点容量：`guides/skill-docs-package.md` 10346 B / 24576 B；`guides/quality-guidelines.md`
  23092 B / 24576 B（贴近上限，不往里加）。技能组预算 101555 B / 112640 B（余 11085 B）。
- 术语：SpecRune 里「消融 / ablate」指 `specrune ablate` 命令（req:core/storage-guidelines#ablation-lock）；
  下发给下游的文本用「盲评对照实验」指实验方法。
- `guides/skill-docs-package.md` 已声明「故意不做真模型 eval」。
- 技能清单（`core/internal/specrune/skillsinstall.go` 的 `SkillsManifest`）只给共享根文件逐文件记哈希；
  额外落点（`extras`）只记 `adapter` / `root` / `mode`，没有内容基线。于是复制形态的副本只能和**当前**共享根比，
  版本落后与用户手改被当成同一种状态（`skillslink.go` 的 `InstallSkillExtra`：不等即「已改动的副本，保留；--force 才重建」）。
- `specrune update` 只刷共享根，全程不读不写 `extras`（`core/internal/cli/lifecycle.go` 的 `cmdUpdate`）；
  `CreateBackup` 只收 `.specrune/` 与 `.agents/`，不含额外落点。
- `ComputeHash` 先把 `\r\n` 归一成 `\n` 再算 SHA-256，对 CRLF 不敏感；BOM、行尾空白、文件集合的变化会使哈希不同。
- `LoadSkillsManifest` 对不认识的 `version` 直接报错，`update` 遇到读不懂的技能清单会中止；
  `normalizeSkillsExtras` 按 `Adapter` / `Root` / `Mode` 三字段重建结构体，新增字段不在这里带上就会在读写一轮后丢失。
- 规范没有规定 `update` 是否刷新额外落点副本（`cli-commands.md#skills-command-contract` 只要求记录形态）；
  `core/directory-structure.md#skills-landing` 写明 `update` 只在项目技能清单存在且 `scope=project` 时纳入技能，全局技能 `update` 不动。
- 细节、行号、现有测试夹具与两个候选修法的对比见 `research/skills-copy-refresh.md`。

## Requirements

- **R1 审核流程落在 `specrune-spec-health`**
  - description 增加审核信号（prose a test or linter could hold）与中英触发词
    （保留现有全部触发词；不含「冒号+空格」；≤1024 B）。
  - 「What to look for」增加一行 `Unguarded rule`。
  - Process 增加一步：要删减或审核 agent 文本时走 `references/prose-audit.md`。
  - 新 reference `references/prose-audit.md` 承载全文：范围（spec 页、项目自有 skill 及其 reference、宿主根规则文件）
    → 盘点（文件与字节）→ 逐条主张三类（重复 / 可强制 / 判断）与各自处置 → 先强制后删除
    （新检查须用反例证明会红）→ 报告（每文件字节与分类计数、从未被打开的文件、有益 / 有害）
    → 反复失败转检查 → 何时值得做实验（预注册、只变被测文本、每条件 ≥3 次隔离重复、盲评 + 探测、泄漏审计）。
  - 保持「只报告不改」的纪律；语言与宿主无关。
- **R2 `specrune-update-spec` 增加写入闸门**：规则能由测试 / lint / 类型判定时先落检查并证明会红，
  spec 块只留检查带不走的判断与一行指向；写在 SKILL.md 正文（触发即要用），不新建 reference。
- **R3 `agent-text-budget.md` 通用化**：三条规则只留定性表述；不出现源仓库路径、测试文件名、实验计数；
  不使用「消融」一词；审核存量与写 spec 分别用技能名指路。
- **R4 新契约 K12 与守护**：嵌入技能的 .md 不得点名仅存在于 SpecRune 源仓库的路径片段；
  测试放 `agenttext_gate_test.go`，判定逻辑可单测且测试内含反例样例（证明会抓到）；
  报错点名文件、片段与修法；片段清单以 baseline 零误报为准。
- **R5 证据入库**：`.specrune/.gitignore` 改成只放行每个任务的 `eval/preregistration.md`
  与 `eval/scorecard-final.md`（对今后任务同样适用）；装置、中间数据、README 仍忽略。
- **R6 规范登记**：`guides/skill-docs-package.md` 登记 K12（契约行 + 错误矩阵行 + 守护表行），
  判据来源指向入库的预注册与评分卡；来历与实测数字进附录，并带一句 `agenttext_gate_test.go` 其余门禁的出处。
  规范页与技能正文里的规格校验命令一律写 `specrune specs --check`（`specs check` 只是列表、恒退出 0）；同类写错一并订正并同步副本。
- **R7 副本一致**：改嵌入源后同步 `.agents/skills` 与 `plugins/claude/skills`，三副本逐字节一致。
- **R8 复制回退的技能副本随共享根刷新**
  - 对象：额外落点上以真实副本落下的受管技能里**未被用户改动**的文件。按磁盘形态判断（目录即副本、
    链接即链接），不依赖清单的 `mode`：`copy` 与 `mixed` 落点里的副本技能同样刷新。
  - 证据：技能清单为复制形态的落点逐文件记录写入时的内容哈希。清单没有记录时，只允许用「本次覆盖共享根之前
    读到的共享根内容」作一次性证据，并在刷新后写入记录。覆盖共享根之前先把这份证据固化进清单
    （只记副本当前内容等于共享根内容的文件），首次刷新中断后重跑才收敛；固化失败只告警，退回一次性证据。
  - 逐文件处置，刷新内容取磁盘上共享根的当前内容：

    | 副本文件 | 处置 |
    |---|---|
    | 等于记录值 | 刷新为共享根当前内容，更新记录 |
    | 等于共享根当前内容 | 只补记录 |
    | 不存在，共享根有、记录里没有 | 补进，记入记录 |
    | 不存在，记录里有 | 用户删的：不补回；告警 |
    | 有，共享根与记录里都没有（用户新增） | 不动 |
    | 有，记录里有，共享根已不再包含 | 不删，保留并告警 |
    | 其它（被改动、非普通文件，或拿不到证据） | 保留，告警点名该文件；`skills install --force` 才重建 |

    没有记录的旧清单按「记录里什么都没有」读这张表：存在的文件只凭一次性证据判定，缺失的文件按
    「共享根有、记录里没有」补进——旧副本落后共享根是常态，缺失的文件几乎都是这期间新增的，
    一次性证据只覆盖覆盖共享根之前的那一刻，分不出「用户新删」与「早已新增」。
  - 落点级判定先于逐文件判定：

    | 落点状态 | 处置 |
    |---|---|
    | 落点根目录已不存在 | `update` 不重建，告警点名该落点并提示运行 `specrune skills install`；`skills install` 照常新建，其下技能都算新增 |
    | 落点在，某技能目录不存在，且是本次新增的技能（共享根里它的 `SKILL.md` 是本次新建） | 新建 |
    | 落点在，某技能目录不存在，不是本次新增 | 同上表「不存在，记录里有」：不补回，告警；`skills install --force` 才重建 |

    `update` 不重建落点：目录被删多半是有意卸载，自动升级不该把它装回来；`skills install` 是用户主动要装。
    链接形态不记逐文件基线，只凭记录分不出「被删」与「新技能」，所以技能目录缺失时新增与否看共享根（Round 4 的 R4-1）。

  - 触发点：`skills install`（两个 scope）与 `specrune update`（仅 `scope=project`，含「已是最新」出口，便于续跑）。
  - 可重复、可续跑：逐文件原子写，中断后重跑收敛到同一结果；不用「整目录删除后重拷」来刷新。
  - `--dry-run` 只报计划；非交互路径（`update --yes`、自动升级）同样只在有证据时刷新，否则保留并告警。
  - 清单兼容：不升 `version`；没有新字段的旧清单照常可读；旧 CLI 读新清单不报错。`--json` 稳定字段只加不改，提示走 `warnings[]`。

## 交付物

1. 技能文本：`specrune-spec-health`（SKILL 增量 + 新 `references/prose-audit.md`）、
   `specrune-update-spec`（SKILL 写入闸门）、`specrune-meta`（`agent-text-budget.md` 通用化）及其两处安装副本。
2. 契约 K12：`agenttext_gate_test.go` 守护测试 + `guides/skill-docs-package.md` 登记（含附录）。
3. 证据入库：`.specrune/.gitignore` 例外 + 12-08 的 `preregistration.md`、`scorecard-final.md` 进入版本控制。
4. 副本刷新：技能清单为复制形态的落点记录逐文件基线，`skills install` 与 `specrune update` 据此刷新未改动的副本；
   规则登记进 `cli-commands.md#skills-command-contract`，`core/directory-structure.md#skills-landing` 留一句指向。

## 验收标准

- [ ] 在 `core/` 下 `go test ./internal/specrune -run 'TestSkill|TestAgentText|TestSpecCheckGate|TestSpecDocsNameLiveTests|TestSpecPagesHaveMachineEnforcement'` 全过；
      K12 测试对改前的 `agent-text-budget.md` 报红（错误信息点名该文件与片段），改后转绿。
- [ ] 三副本 SHA256 逐文件一致；`assets/skills` 的 .md 对 `core/internal/|_test\.go|cmd/specrune|\.specrune-ablation` 零命中；
      SKILL.md 份数仍为 11（不新增技能）；技能组总量不超 112640 B。
- [ ] 下游冒烟（临时目录，本仓库构建的 CLI）：新装（`init` + `skills install --adapter claude --scope project`）
      与升级（先装发行版技能再 `specrune update`）两条路径下 `specrune-spec-health/references/prose-audit.md` 都落盘，
      三份新文本点名的路径在下游存在，`specrune doctor` 不报技能问题。
      升级路径必须在复制回退形态下验证（额外落点 `mode=copy`；Windows 普通用户即为此形态，或测试内注入建链失败），
      且不借助 `--force`。
- [ ] 两份证据未被忽略：`git ls-files --others --exclude-standard` 列出它们；`git check-ignore`（不带 `-v`）无输出、退出码 1，
      带 `-v` 时命中的是 `.specrune/.gitignore` 的 `!` 取反规则；对 `eval/README.md` 仍命中（退出码 0）。`git status` 显示两份证据为待提交。
- [ ] `specrune specs --check` 通过；`guides/skill-docs-package.md` 点名的测试与证据路径全部存在。
- [ ] 副本刷新（在 `core/` 下 `go test ./internal/specrune ./internal/cli -run 'Skill'`）：共享根升级后，
      `skills install` 与 `specrune update` 都把复制形态副本里未改动的文件刷新到与共享根一致并更新基线；
      被改动的文件保留并在告警里点名，用户新增的文件不动；没有基线的旧清单经一次性证据刷新后写入基线；
      中断后重跑收敛；`--dry-run` 不写盘且两个触发点对同一状态报同样的刷新计划；`scope=global` 时 `update` 不碰额外落点；
      清单读写往返不丢新字段；`doctor` 把只是落后共享根的副本与被改动的副本分开报；
      链接守卫命中时不记新基线；落点根目录被删时 `update` 不重建、`skills install` 重建；链接形态下被删的技能目录不被 `update` 重建；本次新增的技能落进额外落点，并在计划与汇总里报告。

## Out of Scope

- CLI 化的盘点 / 审核子命令：盘点部分可做，分类是语义判断做不了；收益小，属新增功能，另开任务。
- 四步方法的完整搬运：强制执行的完整协议、实验装置（harness、`*.mjs`、中间数据）不进技能也不入库。
- 用盲评对照实验验证新文本本身：新增的是按需读取的 reference 与两段短规则，默认注入只多 description 几十字节；
  `guides/skill-docs-package.md` 已声明故意不做真模型 eval。新规则的下游效果留作风险，不阻断。
- 发版（随下次常规发布）；其它技能文本的进一步精简。
- 用户改过的副本文件：`update` / `skills install` 仍不覆盖（R8 只刷新未改动的文件）；`skills install --force` 整目录重建的既有行为不变。
- 删除面（`uninstall` / `skills remove` / `skills migrate`）对落后版本副本的识别：现在拿当前内置资产比对，落后副本会被当成用户改动保留
  （代码推导，未实测）；有了逐文件基线后可改成「等于记录值即可删」，另开任务。
- 上游移除文件后的副本清理：共享根已不再包含的文件本任务不删。
- 用 Windows 目录联接替代符号链接来避免复制回退（未实验）。

## Open Questions

无。

## Coverage taxonomy

| 类 | 结论 |
|---|---|
| Goal & scope | 目标即 R1–R7；不做的事见 Out of Scope |
| Domain & data | 改动对象是嵌入技能文本、一个测试文件、两份 spec 页、一行 gitignore；技能清单的 `extras` 增加复制形态副本的逐文件基线（机器本地文件，不进版本控制） |
| Interaction & states | 无界面；技能由触发词唤醒，审核产出报告不改文件。副本刷新逐文件判定：未改动 → 刷新，已是新内容 → 补记录，被改动 / 用户新增 → 保留，共享根已不含 → 保留并告警 |
| Non-functional quality | 字节预算（技能组余 11085 B、description ≤1024 B）；语言与宿主无关；不新增技能份数 |
| Integration & dependencies | 依赖技能安装器按嵌入清单落盘（新装与升级两条路径都要验证，升级含复制回退形态）；`specs --check` 校验 spec 内证据路径；刷新后 `doctor` 不再对未改动副本报漂移 |
| Edge cases & failure handling | K12 误报 → 修清单并在测试注释写规则；证据文件被删 → `specs --check` 因引用失效变红（期望的信号）；副本没有基线且拿不到覆盖前快照 → 保留并提示 `skills install --force`；写盘中断 → 重跑收敛 |
| Constraints & trade-offs | 不跨技能引用文件（`TestSkillReferencesResolve`）；不用「消融」；来历进附录 |
| Completion signals | 验收标准 5 条；`task pr` 全绿 |

## Implicit requirements sweep

| 行 | 结论 |
|---|---|
| 崩溃 / 重跑不丢不重 | `skills install` 与 `specrune update` 可重复执行；副本刷新逐文件原子写、中断后重跑收敛；gitignore 改动幂等 |
| 敏感数据 | 入库前扫过：两份证据无密钥；含本机绝对路径，私有仓库接受 |
| 权限 | 无需提权；只写仓库内文件 |
| 审计轨迹 | K12 测试名、spec 契约行、归档任务目录与入库的证据文件 |
| 失败时用户所见 | K12 红的报错点名文件、片段与修法；证据缺失时 `specs --check` 报引用不存在 |
| 依赖现有行为者的兼容 | 已安装项目经 `specrune update` 拿到新文本；技能份数与命令薄指针不变 |
| 无障碍 / 本地化 / 合规 | 沿用现状：技能正文英文 + 中文触发词；不适用 |
