# 实现项目 workflow 动态读取

## Goal

让 Go 核心从当前项目 .specrune/workflow.md 读取并提供阶段、步骤和路由信息，不回退到内置流程副本

## Confirmed Facts

- `core/internal/trellis.LoadWorkflow` 已从当前项目的 `.specrune/workflow.md` 读取文本；正常运行时不读取 `DefaultWorkflowMD()` 或 `tddWorkflowMD()`。
- `core/internal/cli.localWorkflowState` 已调用 `LoadWorkflow`，并将当前项目文件交给 `BuildBreadcrumb`。
- `context --mode phase` 也已调用 `LoadWorkflow`，步骤和 Phase Index 来自当前项目文件。
- 缺失 workflow 时的 `delegated` 内建文案是通用安全降级，不是 native/tdd 项目流程副本；删除它会破坏子代理保护契约。
- 当前缺少一条明确的行为测试，证明自定义项目 workflow 会覆盖内置模板内容，且运行时不会回退到内置模板。

## Requirements

- 保持 Go 核心运行时以当前项目 `.specrune/workflow.md` 为唯一项目流程输入。
- 用行为测试固定自定义 workflow 的读取、phase 查询和 breadcrumb 结果。
- 明确区分项目流程模板与通用故障降级文案；本切片不删除后者。

## Acceptance Criteria

- [x] 自定义项目 workflow 的 breadcrumb 内容被实际返回，且不出现 native/tdd 模板正文。
- [x] 自定义项目 workflow 的 Phase Index 和步骤查询返回项目文件内容。
- [x] 现有 workflow 缺失时的通用降级行为保持不变，且不读取内置流程模板作为替代。

## Out of Scope

- 不移除通用 `delegated` 安全降级文案。
- 不修改宿主插件、skill、command 或安装资产中的流程副本；这些属于父任务的后续切片。
- 不修改任务状态机、workflow 解析格式和模板初始化逻辑。

## Open Questions

- 无。代码核查已确认主路径存在，本切片只补行为证据。
