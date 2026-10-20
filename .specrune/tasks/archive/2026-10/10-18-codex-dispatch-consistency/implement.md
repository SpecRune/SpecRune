# 执行计划

- [x] 用户选择方案二；备份方案一草稿，更新需求/设计/规格/清单。
- [x] 激活既有任务，派发实现代理：仅 CLI 严格校验、help 与必要 Go 回归。
- [x] 协调会话同步 Codex research/brainstorm 模板与对应契约守卫。
- [x] 当前构建 CLI 矩阵与真实 Codex 正常/切换竞态验收，记录报告和绑定。
- [x] 独立检查，修复后跑聚焦/全量测试、非缓存规格门禁、lint、go fix -diff。
- [x] 对照 PRD 验收，独立提交，先记录会话后 finish/archive；不推送/PR。

变更边界：core/internal/cli/dispatch.go + CLI tests + 必需帮助声明；core/internal/trellis/codexplatform/agents/specrune_research.toml 与 assets/skills/specrune-brainstorm/SKILL.md 及安装副本；任务权威规格和本任务文档。没有局部重构、无 context compile 新入口。现有 .agents finish-work、Pi/OpenCode 插件、.version/.template-hashes 修改须保留且不暂存。所有 go 命令在 core/；测试清理宿主身份，仅对测试进程生效。
