# 统一工作流路由来源

## Goal

让 workflow.md 成为流程步骤与路由的唯一权威来源，并为 skill、command、breadcrumb 与模板副本建立漂移检查

## Confirmed Facts

- `.specrune/workflow.md` 是当前项目实例的本地工作流来源；这不等于它是所有 SpecRune 消费项目的统一模板或全局来源。
- native 工作流至少存在 `core/internal/trellis/scaffold.go` 的构造内容与仓库内 `.specrune/workflow.md` 安装副本；tdd 另有 `core/internal/trellis/workflowtemplates.go` 模板。
- `breadcrumb-routing.md` 要求块内提供相关 skill、step id 和取全文命令，并限制逐轮块体积。
- `consistency.md` 已记录过 native/tdd 面包屑不一致、共享 command 硬编码 step 编号和安装副本漂移等问题。
- 当前已有 `workflow_consistency_test.go`、`breadcrumb_content_test.go` 等事后断言，但没有统一生成或统一路由元数据来源。
- SpecRune 作为工具需要支持不同项目、工作流模板、包布局和宿主组合；本仓库的 native/tdd 差异只能作为一个产品内置模板案例。
- `init` 时生成的模板不是运行时权威；初始化完成后，项目自己的 `.specrune/workflow.md` 必须拥有优先权，用户修改不得被工具资产覆盖。
- 当前多份流程文本的风险是产品级的：外部项目只修改 `workflow.md` 时，skill、command、breadcrumb 或安装副本可能继续携带旧流程。

## Requirements

- 明确“每个项目实例”的 workflow 步骤、阶段和路由职责的权威输入，而不是建立只适用于本仓库的全局真值。
- 使内置 native 与 tdd 保留各自步骤差异，不强行统一不存在的步骤编号，同时允许外部项目使用其他模板。
- 使 skill、command、breadcrumb、模板副本之间的路由信息可生成或可机械校验，并保留项目定制边界。
- 把工具通用协议与本仓库 dogfood 约定分开，避免生成器或校验器依赖本仓库的固定路径、固定步骤和固定宿主。
- 保持已有命令接口、模板选择、任务状态机和面包屑字节预算契约不变。
- 让运行时路由从当前项目 workflow 动态解析步骤和状态，而不是从宿主安装资产复制项目流程正文。
- 保留 `init` 模板、模板版本管理和用户自定义 workflow 的兼容边界；更新工具时不得无提示覆盖项目 workflow。

## Acceptance Criteria

- [ ] 对内置 native 与 tdd 模板分别建立步骤/状态/skill/command 的可追溯路由表示。
- [ ] 共享 command 不再依赖某一模板的硬编码步骤编号。
- [ ] 模板副本或安装资产发生漂移时，测试或生成流程能明确指出来源与目标。
- [ ] 现有流程一致性测试继续通过，并新增至少一个真实缺陷反例。
- [ ] 文档说明项目级权威来源、生成/校验方式、模板差异、定制边界和回滚方式。
- [ ] 测试证明外部项目不需要复用本仓库的固定路径、固定模板或完整宿主组合即可使用该机制。
- [ ] 测试证明用户修改项目 `.specrune/workflow.md` 后，运行时路由、phase 查询和 breadcrumb 使用修改后的内容。
- [ ] 测试证明 `init`/`update` 不会静默覆盖已有的用户 workflow；如需迁移，必须显式报告或走可审计的合并流程。
- [ ] 内置模板只作为初始化输入，运行时不再把模板副本当作项目 workflow 的替代来源。

## Out of Scope

- 不改变任务状态机、`BuildBreadcrumb`、`PhaseIndex()` 输出结构或 `{task}` 占位符语义，除非另有独立产品需求。
- 不把 native 与 tdd 的步骤编号强行对齐。
- 不删除 skill、command 或 breadcrumb；只改变其来源、同步方式或校验方式。
- 不在本任务中精简现行规范正文。
- 不把项目 `workflow.md` 生成为不可编辑的产物；用户仍可直接维护它。
- 不要求外部项目采用本仓库的 native/tdd 两种模板或固定步骤编号。

## Open Questions

- 无。已决定：需要判断阶段、步骤和路由的入口统一通过 Go 核心读取当前项目 `.specrune/workflow.md`；宿主适配层不保存项目流程正文。
