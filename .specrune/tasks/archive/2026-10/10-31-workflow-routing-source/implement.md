# 统一工作流路由来源：实施计划

## 开始前检查

1. 阅读 `.specrune/workflow.md`、native/tdd 模板构造函数和现有 workflow/breadcrumb 测试。
2. 列出所有仍携带项目流程正文或硬编码 step 编号的宿主、skill、command 和测试资产。
3. 确认 `init`、`update` 对已有 `.specrune/workflow.md` 的实际写入与保护行为。

## 实施步骤

1. 抽取或复用 Go 侧项目 workflow 读取、解析和阶段路由能力，确保输入始终来自当前项目文件。
2. 将宿主 breadcrumb 需要的项目级状态改为通过通用桥接结果获得，删除宿主资产中的项目流程正文和固定 step 路由。
3. 将共享 skill/command 改成职责级指引；项目特有编号由当前 workflow/breadcrumb 提供。
4. 保留 native/tdd 初始化模板差异，并增加用户自定义 workflow 的夹具。
5. 增加用户修改 workflow 后 CLI、phase 查询和 breadcrumb 都随之变化的行为测试。
6. 增加 `init`/`update` 不覆盖已有用户 workflow 的回归测试。
7. 更新产品规格、命令/技能说明和本任务清单，标明项目级真值与模板边界。

## 验证命令

- `cd core; go test ./internal/trellis/... ./internal/cli/...`
- `cd core; go test ./...`
- `specrune specs --check --verbose`
- 针对 Pi、OpenCode、DSH 的桥接 e2e 或可运行环境下 smoke 测试。

## 风险与回滚点

- 风险：宿主资产仍残留固定编号，导致自定义 workflow 与 breadcrumb 不一致。
- 风险：`update` 或模板哈希逻辑把用户 workflow 当成未修改资产覆盖。
- 风险：自定义 workflow 的合法差异被过严校验误报。
- 回滚点：先保留解析器和现有测试，逐个平台切换动态路由；失败时只回退到明确降级，不恢复旧流程副本。
