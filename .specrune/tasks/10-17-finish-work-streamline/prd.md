# finish-work + review 收尾流程文案修订（六件套收敛终案）

## Goal

把经四轮校验（最新源码、upstream 对比、业界对标、三仓实况调研）收敛的收尾流程改造，落成两个 skill 的纯文案修订：验收核对前移到 specrune-review（新增 Acceptance coverage 维，核对+补勾），finish-work 降为报数+轻引导（暴露漏核对）。全程不改一行 Go，出问题删分叉即回滚。

**唯一权威底稿**：[skill-revision-draft.md](skill-revision-draft.md)（v3，含两份 skill 的修订全文与逐项依据）。执行时以该文件的 ⟦新增⟧⟦改写⟧ 标记版为准逐字落地，本 PRD 不重复全文，防止两处真相漂移。

## Confirmed Facts

- 三仓勾选率实测：SpecRune 191 归档 31%（754 未勾中 98.7% 为实质条目）、wallpaper 63 归档 9%、Agents-Anywhere 4 归档 0%。根因：流程中无验收核对环节，原 verify 散文模型不执行。
- 机器数框能力已存在：CountChecklist（task.go:420）在数 implement.md（implDone/implTotal，面板消费），task start 拆分闸门在数 prd 验收框。二期硬化路径已打开。
- 收尾面与 upstream 零分叉（store.go/task.go/session.go/skills 全一致）；本次改动开两条纯文本分叉，需登记 fork-sync-sop。
- 自动提交窄 pathspec 已核实（store.go:1343 引 #579 判例、session.go:549）——改动 3 安心句的事实依据。
- 三仓 7 个月零脏文件收尾痕迹、零分支拦截痕迹、零不相关提交——改动 1/3/6/7 维持防御定位。
- 留空出口有真实需求：AA 用过自创格式 "(No commits - planning session)"。
- 用户裁决记录：验收核对前移 review（2026-10-31）；报数后路由选轻引导（b）；文案先行、Go 计数列为二期；一期实现依赖「细化指令+产物外化」提高执行率，机械报数兜底。

## Requirements

1. finish-work 模板源 `core/internal/trellis/assets/skills/specrune-finish-work/SKILL.md` 按 draft v3 落六处修改（Step 2 三处：判定客观化、回环、安心句；Step 3 两处：验收报数+轻引导、漂移重跑+归属留空；Step 4 一处：默认分支提示）。未标记段落一字不动。
2. specrune-review 模板源 `core/internal/trellis/assets/skills/specrune-review/SKILL.md` 在 Step 4 四维之首新增 Acceptance coverage 维（draft v3 review 修订版全文）。其余段落一字不动。
3. 跑同步分发，`.agents/skills/` 与 `.claude/skills/` 对应文件与模板源一致。
4. fork-sync-sop 已知分叉清单登记两条（finish-work、review），各注明：纯文本新增、同步冲突解法（保留 fork 增量段）、关联本任务。
5. 二期升级路径随案存档（见 Open Questions），不实施。

## 验收标准

- [ ] 两个模板源 SKILL.md 与 draft v3 修订全文逐条一致：finish-work 六处（判定客观化删 Unsure 条目、回环半句、安心句、报数+轻引导、漂移重跑+留空两句、--skip 提示），review 一处（Acceptance coverage 置于 Code quality 之前）
- [ ] 同步分发后 `.agents/skills/specrune-finish-work/SKILL.md`、`.agents/skills/specrune-review/SKILL.md` 及 `.claude/` 对应文件与模板源逐字节一致（diff 为空）
- [ ] fork-sync-sop 登记两条分叉，注明改动性质与同步注意事项
- [ ] 走查无自相矛盾：新文案不引用具体 workflow 步骤号（兼容 wallpaper 旧版 3.4/3.5 分裂）；Step 2 新判定规则与白名单目录不冲突；报数与 R1 的分工表述互指清晰（review 核对、收尾报数）
- [ ] prd.md Open Questions 含二期触发条件与升级路径完整表述

## 交付物

- 修订后的 `core/internal/trellis/assets/skills/specrune-finish-work/SKILL.md`
- 修订后的 `core/internal/trellis/assets/skills/specrune-review/SKILL.md`
- fork-sync-sop 两条分叉登记

## Out of Scope

- 一切 Go 层改动：prdDone/prdTotal 计数键、check 落盘 HEAD、机器断言（二期，见 Open Questions）
- 硬 STOP 门、验收框只读（三仓数据推翻，已撤回）
- ①session record 静默存根、②finish+archive 合并（上游方向相反/价值已由上游交付）
- 外来文件预提交分离（Aider 派）、归档只读+restore（Backlog 派）
- workflow.md 的 3.4/3.5 版本分裂治理（上游资产，不越界）

## Open Questions

**二期机器计数触发条件**（文案先行决策的对冲条款）：上线后观察期内（2 周或 20 次归档，先到为准），若出现以下任一占比超 30%：① 归档任务的 prd 验收框仍全未勾且收尾会话无 N 报告痕迹（报数没执行）；② review 会话报告无逐条验收核对痕迹（R1 没执行）——则启动 Go 硬化：TaskSummary 加 prdDone/prdTotal 两键（复用 CountChecklist），record 模式输出带验收计数行，报数变机器输出。观察数据从会话记录与归档 prd 勾选率抽样统计。

## 拆分判定

decompose_reason：两个 skill 的修订共享同一条落地链（模板源 → 同步分发 → 分叉登记），一次改完一次验收，拆开无独立交付价值；二期 Go 硬化是条件触发的后续任务，不属本次范围。
