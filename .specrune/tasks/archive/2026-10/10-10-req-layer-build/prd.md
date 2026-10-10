# requirements 层建立与漂移修复

> 父任务 `10-10-spec-doc-split-stable-anchors` 的子任务①。
> 架构与总验收见父任务 `design.md` / `prd.md`；本文只写本步的切片。

## Goal

把 `docs/需求规格.md` 拆成 `.specrune/spec/requirements/` 层（每个契约块带 `{#slug}` 锚点），
固化成 `§N → file#slug` 的 `anchors.json`，改造 `speccheck` 使其能解析新锚点并覆盖 Go 注释，
然后删除旧文档。

**本步不改任何现有引用**——1000 处旧 `§N` 靠 `anchors.json` 双认继续解析。因此这是三个
子任务里风险最低的一步，也是唯一能"先建好、再切换"的一步。

## Requirements（父任务 R1–R6 在本步的切片）

- 新建 `requirements/` 层 + `index.md`；12 个主题文件按父任务 `design.md` §2
- 每个**被引用**的 §N 落一个 `{#slug}`（未被引用的也一并落，避免二次返工）
- 生成 `anchors.json`（含子节，如 `§4.3-1`）
- 修漂移：补 §57 → `injection-chain#research-package-priority`；纠 `dispatch` 对 §50 的误引
- 删顶部修订记录（第 10–24 行）与附录（「已废弃的 §N」）
- `speccheck`：目标改新层根、`section-ref` → `anchor-ref`、读 `anchors.json` 双认、
  **加扫 `core/**/*.go` 注释里的 `req:`**、闸门范围显式排除 `tasks/`/`sessions/`/`.state/`
- `Taskfile.yml:66` 的恒真跑 gate 步骤同步
- 删 `docs/需求规格.md`；**同批**改 `docs/功能对比-与上游Trellis.md` 里指向它的 markdown 链接
- `AGENTS.md`：改写「需求规格」段落的约定（权威位置 + 锚点形态 + 废除"只追加不重排"）

## Acceptance Criteria

- [ ] `task test` 全绿（含恒真跑的 `TestSpecCheckGate`）
- [ ] `specrune specs` 出现 `requirements` 层；`specs --check` 绿
- [ ] 双认生效：`rg '需求规格 §'` 的每一处引用都能经 `anchors.json` 落到新层锚点
- [ ] `docs/需求规格.md` 不存在，全仓无指向其路径/标题锚的死链
- [ ] `requirements/*.md` 每个 ≤ 32768 B
- [ ] `.specrune/tasks/**` 与 `.specrune/sessions/**` 零改动（`git diff --stat` 证明）

## 迁移方法（要点）

**机械拆分 + 人工映射**：内容不逐字重写。用 §N → 目标文件 的映射表驱动脚本切分，保证
"搬运不丢内容"；映射表（`anchors.json` 的前身）是唯一的人工判断产物，也是 review 对象。

## Out of scope

- 不改任何现有 `§N` 引用（子②）。
- 不清 `backend/` 复述（子③）。
