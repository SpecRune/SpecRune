# 移除入口流程副本并建立漂移检查：实施计划

## 开始前检查

1. 列出 `.agents/skills/`、`.opencode/`、`.pi/`、`.codex/`、Claude 资产和 Go 内嵌模板中的流程正文、固定步骤编号与模板回退指令。
2. 区分 init 模板源、安装副本、运行时入口和通用 skill，避免误删初始化所需模板。
3. 阅读现有 `workflow_consistency_test.go`、资产安装测试和模板哈希/更新测试。

## 实施步骤

1. 修改共享 start/next/skill 文案，只保留项目 workflow 查询和职责级路由说明。
2. 修改宿主资产中仍复制项目流程正文或固定编号的部分；宿主只传递动态核心结果。
3. 扩展一致性测试，覆盖 native、tdd、安装副本和共享入口的边界。
4. 添加真实缺陷反例：入口出现固定步骤绑定或模板正文时测试必须失败。
5. 添加自定义项目 workflow 夹具，证明入口路由不依赖本仓库固定步骤。
6. 核对 `init`/`update`/模板哈希行为，确保用户 workflow 不被静默覆盖。

## 验证命令

- `cd core; go test ./internal/trellis ./internal/cli`
- `cd core; go vet ./internal/trellis/... ./internal/cli/...`
- `cd core; go test ./...`
- `specrune specs --check --verbose`
- 可用宿主环境下运行 Pi / OpenCode / DSH 的最小注入 smoke。

## 风险与回滚点

- 风险：把 init 模板误删，导致新项目无法初始化。
- 风险：删除了宿主需要的通用操作说明，模型无法发现如何读取项目步骤。
- 风险：静态检查过宽，把合法的“读取 workflow”说明误判为流程副本。
- 回滚点：入口文案和检查规则分开提交；保留模板源文件，先恢复入口说明再调整检查面。
