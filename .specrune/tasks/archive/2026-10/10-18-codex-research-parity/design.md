# 设计：Codex research 任务报告对齐

## 目标与边界

只调整 Codex research 角色契约和防漂移检查。`SubagentStart` 已给角色、父任务和规范上下文，不改 Hook 或 `CompileContext`。任务目录由该交付内容或父代理显式路径确认；research 不从子会话环境推断父任务。

## 数据流

父代理 `specrune dispatch <slug>` 记录底单 → Codex `SubagentStart` 编译并注入角色/任务上下文 → research 调查 → 有任务时写平铺 `research/<slug>.md`（YAML 证据卡）→ 回复文件路径与简短结论。无任务的独立调查只回复有来源的结论。

## 模板与管理

- `core/internal/trellis/codexplatform/agents/specrune_research.toml` 是内嵌源；`.codex/agents/specrune_research.toml` 是本仓受管安装副本。
- 复用四宿主的证据卡正文；保留 Codex 专属的 Hook 溢出恢复、角色核对和父任务身份边界。
- 使用当前源码的安装命令刷新副本和 `.specrune/.template-hashes.json`，不手改哈希。
- 一致性检查覆盖五宿主证据卡与安装副本，同时锁住 Codex 的有任务/无任务分支。

## 备选方案

- 让父代理在收到 Codex research 回复后代写报告：多一次手工转换，证据卡和版本信息容易丢失，与其他宿主的“先写后报”不一致。
- 让 Codex research 无论有无任务都写报告：无任务时没有可信目标目录，会诱导猜测或越界写入。
- 增加 Go 侧自动生成报告器：研究内容和来源仍由代理判断，生成器不能替代证据卡；本次无需新增运行时机制。

## 风险与回退

Codex 子代理获得写任务报告的能力，但权限不扩大到其它文件。若宿主未交付任务或路径不可核实，保持只读结论。回退只需恢复规格、模板、安装副本与校验变更；既有研究报告不迁移。
