# SpecRune 仓库约定（给 Agent）

- **需求规格**：行为与范围的权威是 `.specrune/spec/requirements/`（按主题分文件）。契约块标题带 `{#slug}` 锚点，引用写作 `req:<file>#<slug>`（跨层 `req:backend/<file>#<slug>`）；新增契约 = 新增块，**不再有全局 §N 计数器，也不依赖「往文末追加」**。改行为先改规格。
- **Go 代码**：只在 `core/`（独立 module），所有 go 命令在 `core/` 下执行。上游 Trellis 的代码与模板禁止 import、禁止复制（clean-room，这是许可证要求，不是风格偏好）。
- **生成物**：`.pi/`、`.opencode/`、`.codex/` 与 `.specrune/.version`、`.template-hashes.json` 由 `specrune update` 从 `core/` 的 embed 源重建；要改就改源，禁止手改实例。
- **收尾顺序**：先 `specrune session record`，再 `specrune task archive`；反过来会让归档提交里缺当轮记录。
