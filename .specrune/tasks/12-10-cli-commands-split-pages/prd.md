# cli-commands.md 按主题拆页，恢复注入预算余量

## Goal

把 `.specrune/spec/cli-commands.md` 的「技能安装模式与 `skills` 子命令」整节（6 个锚点）**纯搬运**到新页
`.specrune/spec/skills-commands.md`，原位置只留一句指向；所有指向这些锚点的 `req:` 引用改指新页，索引登记新页。
结果：cli-commands.md 的注入正文从贴顶（余 899 B）回到约 15.5 KB（余约 9 KB），规范读者拿到的是同一份契约——
判据一字未改，只是换了文件。

## Confirmed Facts

以下行号与字节以 master `64b1cb15`（2026-12-11）为准。

### 预算与现状

- 上限 `DefaultContextInjectionMaxFileBytes = 24576`（`core/internal/specrune/config.go:19`），算的是**注入正文**：
  末段 `## 附录` 及以后不计（`core/internal/specrune/appendix.go` 的 `splitAppendix`，只认最后一个二级附录标题，
  且其后不得再有一/二级标题）。
- cli-commands.md 实测：文件 28138 B，正文 23677 B（`## 附录` 在第 351 行），**余量 899 B**，低于
  `req:guides/quality-guidelines#spec-file-budget` 的 1 KB 贴顶线。任务描述里的「正文 24332 B / 余 244 B / 一节约 7.5 KB」
  是 12-10 立项时的数字，#153（`5458be5c`）合入后已变，以本条为准。
- 三道闸门当前全绿：`specrune specs --check`、`TestSpecCheckGateSpecFilesFitMaxFileBytes`、
  `TestSpecCheckGateActiveManifestsFitBudget`（`core/internal/specrune/speccheck_gate_test.go:213`、`:332`）。
  这是贴顶信号驱动的预防性拆页，不是救火。
- 规范的处置顺序是「搬附录 → 修重复 → 拆主题」（同上节）。skills 节（`cli-commands.md:74-188`，8364 B）通篇是
  模式表、命令面、判定表、触发点、迁移步骤——没有可搬进附录的史料；去重已在 #153 做过
  （`core/directory-structure.md#skills-landing` 只留一句指向）。所以走第三步「按主题拆」。

### 待搬的节

- `cli-commands.md:74-188`（节正文；其后 189–190 行的 `---` 与空行是与下一节共用的分隔线，留在原位）：`## 技能安装模式与 skills 子命令 {#skills-install-modes}`（74）→
  `### 两种模式 {#skills-two-modes}`（76）→ `### 命令契约 {#skills-command-contract}`（100）→
  `#### 复制形态副本的逐文件刷新 {#skills-copy-refresh}`（122）→ `### migrate 的先写后删 {#skills-migrate-contract}`（163）→
  `### 禁用、旧副本与 setup {#skills-disabled-legacy-setup}`（176）。
- 与文件里其余三块（workflow 子命令、safe-file-delete、选项登记）没有共享判据；节内唯一跨节引用是
  `req:upgrade-contract#auto-update-contract`，搬家不影响。
- 节内没有 ```assert 围栏、没有 `## 附录`，不影响断言与退役块口径。

### 引用面（全部要改）

- 规范 3 处（产品 `specs --check` 的 anchor-ref 校验把关）：`.specrune/spec/core/directory-structure.md:123`、`:131`，
  `.specrune/spec/upgrade-contract.md:134`，均为 `req:cli-commands#skills-copy-refresh`。
- Go 注释 8 处（`TestSpecCheckGateRepoGoCommentsAreGreen` 扫 `core/**/*.go` 把关，`speccheck_gate_test.go:535`）：
  `core/internal/cli/lifecycle.go:288`（command-contract）、`:466`、`:656`（copy-refresh）；
  `core/internal/cli/skills_copy_refresh_test.go:16`（copy-refresh）；`core/internal/specrune/skillsinstall.go:108`、`:872`（command-contract）；
  `core/internal/specrune/skillslink.go:250`（command-contract）；`core/internal/specrune/skillsextra_test.go:16-17`（command-contract）。
- `skillsextra_test.go:16-17` 把 `req:cli-commands#` 与 `skills-command-contract` 断成两行；`reqMarkerRe` 是单行正则
  （`core/internal/specrune/speccheck.go:148`），锚点段实际没被校验——搬家后它会「绿着指错页」。
- 页内自引 1 处：`cli-commands.md:115`。`#skills-install-modes`、`#skills-two-modes` 没有任何外部引用。
- 非 Go、非规范文件（`.pi/extensions`、`plugins/`、`.agents/skills/` 等）没有 `req:cli-commands#skills*` 引用。

### 索引与解析

- `index.md:61` 的 cli-commands.md 行从未列出任何 skills 锚点——这节此前没进索引。孤儿判定是文件级
  （`req:consistency#index-orphan`），新页必须在「行为契约（本目录）」表有一行；`index.md:101`「何时读」可顺手补。
- 锚点要求**文件内**唯一（`req:consistency#anchor-duplicate`）；`req:<file>#<slug>` 按文件名解析。旧位置若保留
  `{#skills-*}` 不会报错，但会让同名锚点跨文件二义——不留。
- 页名定为 `skills-commands`，与同目录 `cli-commands.md`、`upgrade-contract.md` 同一命名法；全仓没有第二个同名 stem。
  **不用 `skills-contract`**：`cli-contract.md:172` 已有同名锚点 `{#skills-contract}`（「技能安装、scope 与禁用契约」），
  且讲的是同一主题——文件 stem 与另一文件的节锚点同词，正是 `index.md` 开头点名的「同词同域两义」。
- 顺带发现，不在本任务改（纯搬运，只记不改）：`cli-contract.md:172` `{#skills-contract}` 一节与新页
  `### 命令契约 {#skills-command-contract}` 内容重叠（四个子命令、`--adapter`、`--scope` 默认、`--json` 字段），
  属处置顺序里的「修重复」，且该锚点目前没有任何引用方。留待后续任务。
- `.specrune/spec/` 不在模板集合（`.template-hashes.json` 无 `spec/` 条目），代码里也没有对 `cli-commands.md`
  路径的硬编码或 embed：拆页只动本仓库规范，下游项目无迁移。
- 树体积基线与退役块预算是报告 / 警告级（`req:spec-health#spec-tree-baseline`、`req:spec-health#retired-budget`），
  新增文件、行数占比变化不会打红。

### 先例

- `36753147`「cli-commands.md 拆出 upgrade 与自动跟随升级契约」：新页 + 原位置一句指向 + 引用全量改
  `req:<新页>#…`（22 个文件）+ index 增行；`specs --check` 与 specrune / cli 包测试验证。
- 纯搬运页的固定形状（`mem-search-scoring.md`、`task-set-status-pathway.md`、`spec-health.md` 等）：
  `# 标题` → 一句 `> 从 [X](./X) 拆出的**纯搬运**（…触达注入预算上限），判据与语义一字未改；…见 req:…` →
  `## 同名标题 {#原锚点}`，子节层级原样。
- 原位置指向句的既有写法（`consistency.md:190`、`sessions-memory.md:177`）：
  `> 本节已拆到 req:<file>#<slug>——本文件触达注入预算上限后的**纯搬运**，判据与语义一字未改。`
- 另有「指路段保留同名锚点」的做法（`consistency.md:190-193`），用于引用面改不全的情况。本任务引用面可全改
  （11 处，各有闸门），所以不留旧锚点。

### 分支与工作区

- `req:guides/quality-guidelines#branch-discipline`：禁止在 master 直接提交；`feature/<主题>` 分支 + PR。
- 工作区有 3 个与本任务无关的改动：`.specrune/.version`、`.specrune/.template-hashes.json`（自动升级到
  `v0.13.0-28-g32bdff2d` 写入：版本号 + 补登记 5 个已随 #153 提交的 skill 文件哈希）和未跟踪的本任务目录。
  近三个任务分支（`32bdff2d`、`5458be5c`、`1b586c3`）都不带这两个文件；历史上它们只走单独的
  `chore: 同步 vX 项目骨架` 提交（`3f907e17`、`c2878615` 等 8 次）。

## Requirements

1. 新建 `.specrune/spec/skills-commands.md`：H1「技能安装模式与 `skills` 子命令」+ 一句来源说明（按先例形状）+
   `cli-commands.md:74-188` 原文，标题层级与 6 个锚点原样保留。
2. `cli-commands.md:74-188` 替换为一句指向（`req:skills-commands#skills-install-modes`，引用块、不带锚点），
   前后 `---` 与其余内容（含附录）一字不动。
3. 引用同步：Confirmed Facts 列的 10 处外部引用 + 1 处页内自引全部改为 `req:skills-commands#<原锚点>`；
   `skillsextra_test.go:16-17` 并成单行，让闸门真正校验到锚点。不借机改任何注释措辞或契约文字。
4. `index.md`：行为契约表在 cli-commands.md 行后增一行登记新页（覆盖范围列全 5 个子锚点）；「何时读」的
   CLI 命令面一行补上新页。
5. 验证全绿：`specrune specs --check`；`cd core && go test ./internal/specrune/ ./internal/cli/`；
   `git grep -n -E "req:cli-commands#skills|cli-commands\.md#skills"` 无输出。
6. 全程纯搬运：过程中发现的规范问题只记不改，留给后续任务。

## Acceptance Criteria

- [x] `specrune specs --check` 退出码 0，无 anchor-ref / index-orphan；`specrune specs --verbose` 的文件清单含
      `skills-commands.md`。
- [x] `cd core && go test ./internal/specrune/ ./internal/cli/` 全过（含 `TestSpecCheckGateSpecFilesFitMaxFileBytes`、
      `TestSpecCheckGateActiveManifestsFitBudget`、`TestSpecCheckGateRepoGoCommentsAreGreen`）。
- [x] 预算：cli-commands.md 注入正文 ≤ 20480 B，skills-commands.md 注入正文 ≤ 24576 B（与
      `TestSpecCheckGateSpecFilesFitMaxFileBytes` 同口径：`## 附录` 之前的字节）。
- [x] 引用：`git grep -n -E "req:cli-commands#skills|cli-commands\.md#skills"` 无输出；6 个 `{#skills-*}` 锚点
      各只在 skills-commands.md 出现一次。
- [x] 纯搬运：`git show 64b1cb15:.specrune/spec/cli-commands.md` 的 74–188 行（节正文）与新页正文逐行 diff，唯一差异是
      原 115 行的引用文件名（`req:cli-commands#` → `req:skills-commands#`）；相对 `64b1cb15` 的改动文件只有 10 个：
      新页、cli-commands.md、index.md、directory-structure.md、upgrade-contract.md、lifecycle.go、
      skills_copy_refresh_test.go、skillsinstall.go、skillslink.go、skillsextra_test.go。

## Out of Scope

- cli-commands.md 其余主题成页（workflow 子命令、`safe-file-delete`、选项登记）：各是一次独立的纯搬运，
  预算不逼（本任务后余约 9 KB）；要做另立任务。
- 改动 skills 契约本身的任何判据、措辞、表格；给这节补 `## 附录`。
- 任何代码行为改动（只动注释里的 `req:` 引用）。
- `.specrune/.version`、`.template-hashes.json` 的自动升级产物：开工前在 master 单独提交
  `chore: 同步项目骨架（版本号、模板哈希）`，不进本任务分支。

## Open Questions

无。范围按任务描述；页名、页面形状、指向句写法按先例。

## 覆盖清单（规划自检）

| 类别 | 状态 | 落点 |
|---|---|---|
| 目标与范围 | 覆盖 | Goal / Out of Scope |
| 领域与数据 | 覆盖 | 待搬的节、索引与解析 |
| 交互与状态 | 不适用 | 无运行期状态，只有任务状态的标准流转 |
| 非功能质量 | 覆盖 | 预算数字（验收 3） |
| 集成与依赖 | 覆盖 | `specs --check`、Go 闸门、index；下游无迁移 |
| 边界与失败处理 | 覆盖 | 跨行引用、跨文件同名锚点、附录 / 断言 / 退役块口径 |
| 约束与取舍 | 覆盖 | 纯搬运、不扩大范围 |
| 完成信号 | 覆盖 | Acceptance Criteria |

隐式需求逐行：崩溃不丢数据 / 敏感数据 / 权限 / 可访问性、本地化与合规——不适用（git 管理的中文规范文档，
无运行期数据与用户界面）；审计轨迹——适用（新页来源说明 + 原位置指向句 + 任务归档）；失败时用户看到什么——
适用（漏改引用由 `specs --check` 与 `TestSpecCheckGateRepoGoCommentsAreGreen` 点名文件与行）；谁依赖现有
行为——适用（引用方 11 处全量同步，下游无迁移）。
