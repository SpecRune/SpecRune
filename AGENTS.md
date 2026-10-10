# SpecRune 仓库约定（给 Agent）

- **需求规格**：行为与范围的权威是 `.specrune/spec/requirements/`（按主题分文件）。契约块标题带 `{#slug}` 锚点，引用写作 `req:<file>#<slug>`（跨层 `req:backend/<file>#<slug>`）；新增契约 = 新增块，**不再有全局 §N 计数器，也不依赖「往文末追加」**。过渡期旧 `§N` 引用经同目录 `anchors.json` 解析，切锚完成后（子②）连同别名表移除。改行为先改规格。
- **Go 代码**：只在 `core/`（独立 module），所有 go 命令在 `core/` 下执行。上游 Trellis 代码禁止 import 与复制（clean-room；本地对照克隆已移除）。
