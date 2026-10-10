# 需求规格拆分为稳定锚点规范层

> 本任务是**父任务**：只记进度与总账；三个子任务各一个 PR（见 D5）。
> 规划产物：`prd.md`（本文）+ `design.md` + `implement.md`。

## Goal

把 `docs/需求规格.md`（359 KB / 4491 行，§1–§56 + 附录）从「单体文件 + 顶部修订记录 +
全局只追加 §N」的形态，重构为**按主题拆分、锚点与文件布局解耦**的规范层，并**同批切干净
指向它的全部引用**。解决的三个问题：

1. **多 worktree 合并冲突**——任何两个改行为的任务都编辑同一个文件（文末追加 §N、顶部插入
   修订记录，两处都是必冲突的同一 hunk）。
2. **行为权威注入不进子代理**——359 KB 远超 32 KB 单文件注入预算；子代理只拿到
   `.specrune/spec/` 的实现约定，从未见过行为权威。
3. **锚点已静默漂移**——`specrune dispatch` / `--package` 主题优先装配被 ~15 个 Go 文件与测试
   引用为「需求规格 §57」，但文档里**不存在 §57**；`dispatch` 另引用 §50，而 §50 是 `mem search`。
   漂移静默的根因：`speccheck` 只扫 `.specrune/spec/**`，**Go 注释里的 §N 不校验**。

## Confirmed facts（证据）

| 事实 | 证据 |
|---|---|
| 文档规模 | 359 KB / 4491 行；`## 1.`–`## 56.` + `## 附录：已废弃的 §N` |
| 顶部修订记录 | 第 10–24 行，v0.1.1–v0.4.0 逐版段落 |
| §N 校验锚点写死 | `core/internal/trellis/speccheck.go:19` `RequirementDocRel = "docs/需求规格.md"`；只解析 `## 12. 标题` 顶层节 |
| 校验只覆盖 spec 文件 | `speccheck` 扫 `.specrune/spec/**`；Go 注释里的 §N 不校验 |
| CI 已恒真跑该闸门 | `Taskfile.yml:66` `go test -run '^TestSpecCheckGate' -count=1`；它读 module 外的 `.specrune/spec/` 与 `docs/需求规格.md` |
| 已承认超预算 | `speccheck_gate_test.go:336` 自陈「docs/需求规格.md 328KB 不应在活跃清单中」；预算 `max_file_bytes: 32768` |
| 违反本仓自己的 spec 治理 | `backend/index.md:58-63`：「正文只写当前契约……不写否决过的方案」 |

## Reference surface（必须同批切换的引用面）

| # | 面 | 规模 | 归属 | 处置 |
|---|---|---|---|---|
| 1 | `core/**/*.go` 注释 | 398 非测试 / 427 测试 / 52+ 文件 | 我们的代码 | 子②脚本重写 |
| 2 | **go:embed 模板源**：`core/internal/trellis/assets/**`、`{pi,oc,cc,codex}platform/**`（`.ts`/`.md`/`.toml`） | `extension.ts` 45、`plugin.ts` 37、agents 若干 | **模板源** | 子②改**源** |
| 3 | 生成实例：`.pi/**`、`.opencode/**`、`.codex/**`、`.agents/skills/**` | 同 2 | 模板生成 | 改源后重生成 + 提交元数据 |
| 4 | `.specrune/spec/**`（含 `backend/decisions/**`） | 169 | 活规范 | 子② |
| 5 | `AGENTS.md`（仓库根） | 1 段约定 | 用户文件 | 子①改约定 |
| 6 | `Taskfile.yml` | 2 处 | 用户文件 | 子② |
| 7 | `docs/功能对比-与上游Trellis.md` | 14 + 120，含**指向需求规格标题的 markdown 链接** | 用户文件 | 子②（链接会因删除而断） |
| 8 | `core/internal/trellis/speccheck*.go` + 测试 | 29 + 14 | 我们的代码 | 子①改造 |
| 9 | `docs/需求规格.md` | 455 | 权威文档 | 子①拆完后删除（D6） |
| 10 | `.specrune/tasks/**` 历史任务记录 | 148 文件 / **1062 处 §** | **冻结历史** | **不重写**；闸门显式排除 |
| 11 | `.specrune/sessions/**` 会话记录 | **201 处 §** | **冻结历史** | **不重写**；闸门显式排除 |
| 12 | 外部 fork（github.com/52mzd/SpecRune） | 未知 | 外部 | 跨仓影响，仅知会；不阻塞 |

> 第 2、3 行是上一轮遗漏的类别：**模板资产不是直接编辑的对象**——它们是 `core/` 里 go:embed
> 源的生成物，改生成物会被 `specrune update` 的三向合并还原。必须先改源。

## Requirements

- **R1 拆分**：行为契约按主题拆成多个文件；任一主题的改动不在其它主题的文件里造成冲突。
- **R2 锚点解耦**：锚点与文件布局、顺序无关；新增契约不依赖「往文末追加」。
- **R3 历史出正文**：修订记录、墓碑、推翻理由移出规范正文。
- **R4 可注入**：拆分后单文件 ≤ 注入预算，能按主题经 jsonl 清单注入。
- **R5 引用可校验**：活引用面的锚点可被机械校验，且**覆盖 Go 源码注释**（漂移根因）。
- **R6 引用同批切干净**：上表 1–9 面全部切换；不留指向已删文档的链接、路径或 §N。
- **R7 模板源同步**：改 go:embed 源，重生成实例并提交元数据；生成实例与源一致。
- **R8 历史冻结**：`.specrune/tasks/**`、`.specrune/sessions/**` 原样保留；闸门显式排除，
  不得为了"全仓归零"去改写历史记录。

## Acceptance Criteria

- [ ] 活引用面（上表 1–9）：锚点全部解析到存在的目标；该检查接进 CI 闸门。
- [ ] `.specrune/tasks/**` 与 `.specrune/sessions/**` **零改动**（`git diff --stat` 证明），
      且闸门显式排除这两棵树。
- [ ] `Taskfile.yml` 的 `TestSpecCheckGate` 改为读新层，恒真跑仍绿。
- [ ] go:embed 源改毕，生成实例经重生成后与源一致（元数据提交）。
- [ ] `docs/需求规格.md` 已删除；全仓无指向其路径或标题锚的死链接。
- [ ] 两个并行改不同主题的分支 rebase 不冲突（至少演示一组）。
- [ ] 行为契约任一新文件 ≤ `max_file_bytes`（32768）。
- [ ] `backend/` 里**纯复述**行为契约的段落已改为指针；含实现锚点（`file:line`/代码/签名/
      落盘键名）的混合段**一律保留**——见子③ `design.md` §1 的准据。原「只剩指针」是过强措辞，
      按字面执行会丢掉子代理用于定位代码的锚点（2026-10-10 订正）

## Key Decisions（已收敛，Q1–Q5）

**D1 落位 = 新增 `.specrune/spec/requirements/` 层**（与 `backend/`、`guides/` 平级）。
`backend/` 管「`core/` 的 Go 编写约定」，`requirements/` 管「产品做什么、契约是什么」。
层由目录推导，新建 `requirements/index.md` 即成为第二层，自动进入注入与 speccheck 体系。

**D2 锚点 = `文件#slug`**。每个契约块带显式 slug 标记（`### 桥预算 {#bridge-budget}`），
引用写作 `injection-chain#bridge-budget`（跨层写 `requirements/injection-chain#bridge-budget`）。
**无中心计数器 → 无撞号冲突**；标题措辞可改、锚点不动；新增契约 = 新增块。

**D3 层边界 = `requirements/` 规范、`backend/` 实现并指向上层**。本仓已有此约定
（`backend/index.md:6`），本次把它从"口头"变成"结构"。

**D4 范围 = 搬运 + 修漂移 + 清 `backend/` 复述**。结构重排与内容修订混在一个 diff，
执行时用"映射表驱动脚本"把机械改动与内容修订分开可辨。

**D5 执行 = 父子任务树、三阶段**。① 建层（含修漂移 + 映射表 + speccheck 临时双认）
② 切锚（脚本重写 + 移除 §N 别名）③ 清 `backend/` 复述。中间态**不含第二真相源**：内容只在
新层一处，映射表是机器可读索引而非散文复述。

**D6 `docs/需求规格.md` 直接删除**。旧 §N 与旧文档内容可从 git 历史取回
（`git show <rev>:docs/需求规格.md`）——历史提交本就带 §N，解码入口在那里。

## Out of scope

- 不重写代码行为；只动注释里的锚点引用。
- 不重写 `.specrune/tasks/**` 与 `.specrune/sessions/**`（冻结历史，R8）。
- 外部 fork 的同步不在本仓范围内（仅知会）。
- `docs/功能对比-与上游Trellis.md` 的**观点内容**不改，只改指向需求规格的引用/死链。

## Open questions

无——Q1–Q5 已收敛为 D1–D6。
