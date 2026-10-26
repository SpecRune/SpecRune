# Research 渐进式披露规范上下文

## Goal

Research 启动时交付覆盖根目录及嵌套规范的精简索引，按需读取正文，保持预算、派发记录与证据语义一致

## Confirmed Facts

以下为规划阶段基线 `aef8089` 的事实；实现后的交付与验证见 `validation.md`。

- `core/internal/trellis/context.go:308`：research 不消费任务 manifest，改走 researchCandidates。
- `core/internal/trellis/context.go:703`：现有 research 候选仅扫描 spec 子目录的文件，遗漏根目录行为契约，并逐份尝试内联正文。
- `core/internal/trellis/config.go:17`：默认文件/产物/整体预算分别为 32768/65536/131072 字节。
- `core/internal/trellis/dispatch.go:88`：派发底单与真实 research 编译同源。
- `research/context-boundaries.md`：静态调研已确认根目录与深层遗漏、五宿主交付差异、kind 透传点、安全读取与现有测试边界；报告证据卡含源码路径和 revision。

## Requirements

- Research 初始交付精简规范地图，覆盖根目录及嵌套目录；用现有 index.md、路径、标题描述主题，不预加载普通规范正文。
- 必需身份、任务校验、写入边界和证据规则保持可见；代理依据问题自主读取相关规范、源码和测试。
- 正常按需加载不算预算淘汰；启动交付内容与报告依据分开记账，维持预算硬顶、稳定性与失败可见性。
- implement/check 的清单注入保持现有行为；同步相关宿主模板、规格和回归测试。

## Acceptance Criteria

- [x] 根目录、嵌套目录和无 index.md 的规范均可定位，排序稳定；常规 research 启动块不包含普通规范正文。
- [x] 大规模正文不再导致 research 逐文件预算警告；极小预算、空树、入口不可读和越界路径有明确且受预算约束的结果。
- [x] research 角色说明明确先导航再按需阅读，补齐 Claude Code/OpenCode 的导航自取步骤，保留任务一致性、证据与写入限制；跨宿主交付保持一致。
- [x] 快照/底单准确描述启动交付，未预加载正文不误记为被淘汰或已读；旧记录可读。
- [x] 编译/派发/Hook 相关回归及项目规定检查通过，implement/check 行为未回归，并列明真实宿主验证边界。

## Deliverables

- 共享 Go research 索引装配与可观测记录调整。
- research 角色/相关模板及现行规格更新。
- 回归测试与验证记录。

## Out of Scope

- 检索服务、向量库、自动相关性模型、新网络依赖。
- 改造 implement/check 的清单选择策略，或提高默认总预算。
- 自动审计每一次宿主文件读取；报告证据卡仍是结论来源记录。
- 推送，以及未授权的全局安装或真实宿主配置更新。

## Open Questions

- 无。用户已确认实施，并纠正旧记忆：检查通过后按项目流程提交、归档，不另设人工验收前置条件。

## Planning Review

### Coverage taxonomy

| 类别 | 状态 | 落点 |
|---|---|---|
| Goal & scope | covered | 仅 research 渐进披露；不改 implement/check 的选择策略 |
| Domain & data | covered | 导航与正文条目、启动快照、派发底单、报告证据分别定义 |
| Interaction & states | covered | 启动导航→自主读取→来源报告；身份和任务检查不变 |
| Non-functional quality | covered | 硬预算、确定性、无新依赖、路径沙箱 |
| Integration & dependencies | covered | 共享编译、IPC/Hook、五宿主模板与旧记录兼容 |
| Edge cases & failure handling | covered | 空树、深层、无索引、大树、极小预算、不可读与 symlink |
| Constraints & trade-offs | covered | 少预加载换取按需工具调用；不承诺模型必读或 token 实测收益 |
| Completion signals | covered | 五条行为验收、项目检查和真实宿主验证边界 |

### Implicit requirements sweep

| 条目 | 判定 | 处理 |
|---|---|---|
| 崩溃数据存续/去重 | applied | 沿用快照和底单写入机制，不改历史记录；新增元数据旧格式可读 |
| 敏感/个人数据 | not-applying | 不采集新宿主日志、不上传数据；只处理仓库规范与交付元数据 |
| 权限边界 | applied | 现有 contained-read、任务身份和研究报告写入边界保持 |
| 审计轨迹 | applied | 初始交付与证据来源明确分开，不伪称完整读取审计 |
| 用户可见失败 | applied | 导航真实故障和预算遗漏汇总，正常未预加载不报警 |
| 下游兼容 | applied | 旧记录读取、可选字段、主题排序、五宿主模板与 implement/check 回归 |
| 无障碍/本地化/合规 | not-applying | 不增加交互界面或新的合规行为；诊断沿用项目中文与模板语言约定 |
