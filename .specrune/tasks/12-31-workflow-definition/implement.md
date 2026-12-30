# 实施顺序

1. 核对基线和本任务分支。用临时下游及现有 Step 作对照，先写失败用例，确认缺少结构化出口。
2. 复用核心段落边界，接入只读动作和帮助。保持单步接口、同步和模板兼容。同步命令契约和 JSON 检查点。
3. 在 core 中运行 `go test ./internal/specrune ./internal/cli -run 'Workflow|JSONCheckpoint|ShortCircuitsHelp'`。使用临时项目和新编译的 CLI 检查长指南、自定义顺序、错误、项目选择与磁盘无变化。
4. 独立复审，按结果定向修复并复验。提交前检查 `git diff --check` 及仓库 `task pr`，记录验证并归档。出现旧单步行为变化时撤回解析改动，保留现有对照测试。
