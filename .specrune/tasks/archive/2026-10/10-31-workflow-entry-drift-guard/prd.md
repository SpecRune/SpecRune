# 移除入口流程副本并建立漂移检查

## Goal

移除宿主资产、skill、command 中的项目流程正文和固定步骤路由，让入口通过当前项目 workflow 获取路由，并建立跨入口漂移检查

## Confirmed Facts

- `.specrune/workflow.md` 是项目级流程真值；入口资产只能提供通用操作说明，不能保存项目特有步骤正文或固定步骤路由。
- 当前 `.opencode/commands/specrune/start.md`、`next.md` 与 `.agents/skills/specrune-next/SKILL.md` 已主要指向项目 workflow，且明确步骤编号由当前 breadcrumb 或 workflow 提供。
- `core/internal/trellis/workflow_consistency_test.go` 已对 native/tdd 模板和共享入口做部分一致性检查，但检查面仍以本仓库安装资产为中心。
- `core/internal/trellis/scaffold.go`、`workflowtemplates.go` 和 `.specrune/workflow.md` 仍存在模板/安装副本，这是 init 和模板选择的必要输入，但不能成为运行时项目流程替代来源。
- 外部项目可以修改 `.specrune/workflow.md`，因此不能用本仓库的固定步骤编号、状态集合或完整模板正文作为通用工具契约。

## Requirements

- 删除或改写入口资产中复制的项目流程正文、固定步骤编号和模板专属路由。
- 保留通用入口职责：加载项目 workflow、查询当前阶段、读取当前步骤、调用相应 skill。
- 对内置模板和安装资产建立跨入口漂移检查，区分“模板初始化副本”与“运行时项目真值”。
- 检查用户修改项目 workflow 后，入口不会继续携带旧的本仓库流程正文。

## Acceptance Criteria

- [x] 共享 start/next 入口不再硬编码 native 或 tdd 的项目步骤编号和完整流程正文。
- [x] 宿主/技能入口明确指向当前项目 `.specrune/workflow.md`，并不把内置模板当作运行时回退来源。
- [x] native、tdd 和安装副本的必要模板一致性仍有机械检查，且检查能报告真实漂移反例。
- [x] 至少有一个测试用自定义项目 workflow 验证入口路由不依赖本仓库固定步骤。
- [x] `init`/`update` 的模板管理仍保留用户 workflow 优先和可审计合并边界。

## Out of Scope

- 不改变 Go 核心读取项目 workflow 的行为；该行为已由前一切片验证。
- 不删除 init 所需的 native/tdd 模板源文件。
- 不改变任务状态机、breadcrumb 输出协议或宿主事件协议。
- 不精简现行规范正文；契约瘦身属于后续子任务。
- 不要求外部项目采用本仓库的 native/tdd 模板或步骤编号。

## Open Questions

- 无。切片范围已确定；实施时只需根据代码核查决定哪些入口副本可删除、哪些必须改为通用指引。
