# design.md — 需求规格拆分为稳定锚点规范层

配套 `prd.md`（需求与验收）。本文定架构与契约；文件级清单定稿在 `requirements/index.md`。

## 1. 三层职责（结构事实，不再是口头约定）

| 层 | 位置 | 职责 | 读者 |
|---|---|---|---|
| **行为权威** | `.specrune/spec/requirements/` | 产品做什么、契约是什么（normative） | 计划 + 实现 |
| **实现约定** | `.specrune/spec/backend/` | `core/` 里 Go 怎么写（normative） | 实现 + 校验 |
| **来龙去脉** | `.specrune/spec/backend/decisions/`、`.specrune/sessions/` | 为什么这么定、否决过什么（descriptive） | 人 |

`backend/` 复述行为的段落一律改成一行指针，指向 `requirements/`。这条边界本仓已有
（`backend/index.md:6`），本次是把它落到结构上。

## 2. 新层结构与主题映射

```
.specrune/spec/requirements/
  index.md                 层入口：文件清单 + 何时读
  scope.md                 §1 §2 §6 §9 §46
  architecture.md          §3 §5 §26 §28
  injection-chain.md       §4 §25 §42 §57
  injection-runtime.md     §19 §23 §24 §27 §32 §34
  task-lifecycle.md        §15 §31 §35 §36
  task-workflow.md         §40 §41 §43 §44
  sessions-memory.md       §17 §33 §49 §50 §51 §54 §55
  cli-contract.md          §13 §14 §16 §20 §45
  cli-commands.md          §18 §21 §22 §29 §37 §47
  subagents.md             §30 §48
  consistency.md           §12 §38 §39
  engineering.md           §7 §8 §10 §11 §52 §53 §56
```

> **定稿（2026-10-10，子① 执行后）**：初稿的 11 文件分组有 3 组超出 32768 B 体积不变式
> （injection 53.6K、task 45.5K、cli 39.6K），且漏收 §18/§21/§22/§24/§28/§34/§39。按
> `design.md` §1 的「超限即回映射表改」重排为上表 12 个主题文件：新增 `injection-runtime`、
> `consistency`、`task-workflow`、`cli-commands`，`decision-writeback`/`migration-metadata`/
> `checks` 的覆盖并入他处。逐项覆盖范围见 `.specrune/spec/requirements/index.md`。

附录「已废弃的 §N」整节删除；§5（数据契约）并入 `architecture.md`，§7（缺陷清单）并入
`engineering.md`。

## 3. 锚点语法（定稿）

- **契约块标记**：`### 标题 {#slug}`。slug = 小写 ASCII + 连字符，文件内唯一。
  解析正则：`^#{2,4} .*\{#([a-z0-9-]+)\}\s*$`
- **引用规范形**：`req:<file>#<slug>`，例 `req:injection-chain#bridge-budget`；
  跨层写 `req:backend/injection-chain#impl-block`。
  `req:` 前缀是**机器可读标记**，让扫描器不必猜散文里的 `#`。
- **唯一性范围**：文件内（因为引用自带文件名）。
- **新增契约 = 新增块**：不依赖追加位置，不分配全局号。

## 4. 映射表与生命周期

`anchors.json`（子①生成，子②用完后删除）：

```json
{ "§26.1": "injection-chain#bridge-percall",
  "§4.3-1": "injection-chain#compile-stable-prefix" }
```

- 它让 **子①与子②之间** 的 1000 处旧 `§N` 引用仍可解析（`speccheck` 双认）。
- 它是**机器可读索引，不是散文复述** → 中间态不产生第二真相源（内容只在新层一处）。
- 结束于子②：别名支持与 `anchors.json` 一并移除。旧 §N 的解码入口是 git 历史
  （D6）。

## 5. `speccheck` 改造

| 项 | 现在 | 改后 |
|---|---|---|
| 目标文档 | `RequirementDocRel = "docs/需求规格.md"`（`speccheck.go:19`） | 新层根 `.specrune/spec/requirements/` |
| 引用类型 | `index-ref` / `path-ref` / `section-ref`（`§N` 顶层节）/ `path-example` | 保留前三类的 `index-ref`/`path-ref`/`path-example`；`section-ref` → **`anchor-ref`**（`req:file#slug`） |
| 扫描面 | 只扫 `.specrune/spec/**` | **加扫 `core/**/*.go` 注释**（R5 漂移根因） |
| 双认期 | — | 子①起：`§N` 经 `anchors.json` 解析；子②移除 |
| **闸门范围** | 隐含 `.specrune/spec/**` | 显式**排除** `.specrune/tasks/**`、`.specrune/sessions/**`、`.specrune/.state/**`、`.git/**`（R8：历史冻结） |

`Taskfile.yml:66` 的 `TestSpecCheckGate -count=1` 恒真跑对应同步改（它读 module 外，
`-count=1` 是文档化的不可缓存旗标，别动这个机制）。

## 6. 内容迁移规则

| 内容 | 处置 |
|---|---|
| 修订记录（第 10–24 行） | 删；理由在 git 历史 + `sessions/` + `decisions/` |
| 附录「已废弃的 §N」 | 整节删；仍有效的决策已落在 `backend/decisions/**` |
| **§57 漂移** | 在 `injection-chain.md` 补 `### 主题优先装配（--package / slug 提升）{#research-package-priority}`——15 处引用得有落点 |
| **§50 误引** | `dispatch` 的引用纠正到真实锚点（§50 = `mem search`，不覆盖 dispatch 底单） |
| `backend/` 复述 | 改成一行 `req:` 指针 |
| `docs/功能对比-与上游Trellis.md` 里指向需求规格标题的 markdown 链接 | 删文档同批改为新锚点（否则死链） |

## 7. 模板源与生成实例（R7）

`.pi/**`、`.opencode/**`、`.codex/**`、`.agents/skills/**` 是 **go:embed 生成物**
（源：`core/internal/trellis/assets/**` 与 `{pi,oc,cc,codex}platform/**`）。改生成物会被
`specrune update` 的三向合并还原。

顺序：**先改源** → 重生成实例 → 提交元数据（`.specrune/.template-hashes.json`、`.version`——
参考 `b6e3d6b` 的做法）→ 校验生成实例与源一致。

## 8. 风险与回滚

| 风险 | 缓解 |
|---|---|
| 半迁移："一半引用切了、一半没切" | 三阶段各自自洽；`anchors.json` 保证中间态可解析；闸门在每步都绿 |
| 内容在搬运中丢失 | 子①只搬不改语义（修漂移除外）；用 §N 清单逐项对账；`git show <rev>:docs/需求规格.md` 可回查原文 |
| 脚本重写误伤散文里的 `§N` | 只重写 `需求规格 §N` 这一已确立的引用句式；改完全仓 `rg '§\d'` 复核 |
| 模板生成漂移 | R7 的源→生成校验；元数据同批提交 |
| 历史被误改 | R8 + 闸门显式排除；验收要求 `git diff --stat` 证明零改动 |

**回滚**：三个子任务各一个 PR，各自独立 revert 即可回到上一稳定态。

## 9. 不做

- 不改代码行为（只动注释引用）。
- 不重写历史记录。
- 不为 `docs/需求规格.md` 保留兼容壳（D6：直接删）。

## 10. 备选方案

以下记录本次否决过的做法与理由。

| 备选 | 为什么否决 |
|---|---|
| **落位**：并入 `backend/` 层 | `backend/` 的定位是「`core/` 的 Go 编写约定」；行为/范围跨前后端，混层会让实现规范变脏 |
| **落位**：留在 `docs/requirements/` 只拆不搬 | 继续在 spec 注入与校验体系之外，拿不到 R4/R5 的收益，与用户初衷相反 |
| **锚点**：全局稳定 ID（`REQ-INJ-12`） | 需要发号机制与唯一性检查——新一轮共享资源；同主题内并发分支仍可能撞号 |
| **锚点**：保留 `§N` 外观、按文件局部编号 | 文件内仍是"往末尾追加"的顺序，同一文件并发的两个分支仍冲突，只把冲突圈缩小 |
| **锚点**：`file#heading`（直接用标题文本当锚） | 标题措辞一改引用就断；显式 `{#slug}` 把身份与措辞解耦 |
| **范围**：纯搬运（漂移另开任务） | §57 的 15 处引用必须有落点——R5 要求全仓锚点可解析，删引用会丢掉注释里记的原因 |
| **策略**：单任务一次性重锚 | 359 KB 拆分 + ~1000 处引用 + speccheck 改写在单个 PR 里无法审查；中间态无法回滚 |
| **旧文档**：留薄指针 + §N 考古附录 | 与"直接删"相比多一个需要维护的档案文件；解码入口在 git 历史里已经存在 |
