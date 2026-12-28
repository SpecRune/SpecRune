# 让已有正确文件的 Goal 实施答复带上原因

## Goal

让使用 Codex、DSH、Pi 或 OpenCode 共享前台的下游项目在内容已经正确时减少因缺失解释而暂停。仍由已有证据检查、项目验证和独立复审决定能否继续。

## Confirmed Facts

- `npm/cli/lib/goal-work.mjs:257` 的实施提示只给出抽象占位内容。复审提示在第 259 行单独提供，无法影响更早的实施答复。
- `npm/cli/lib/goal-review.mjs:744` 与 `:757` 要求位置指向存在的非空行，并以空格分隔说明。`npm/cli/lib/goal-work.mjs:421` 只在实施阶段接受带依据的空修改，在第 466 行还要检查实际验证结果。
- `.specrune/tasks/archive/2026-12/12-28-goal-upstream-review/verification.md:49` 记录 Sol、Luna 在正确文件上只给位置的暂停，以及同一输入重试通过的结果。
- `npm/cli/lib/goal-control.mjs:239` 在解析前接收回复。对照中 Luna 的原始 JSON 只有 `order notes.txt:1`。同一输入加入完整示例后，答复给出已有两行的具体内容。两份答复在 Pi 前台用真实 CLI 与伪终端离线重放，验证缺说明暂停、确认后接续以及一次通过，文件及 Git 提交均不变。
- `npm/cli/lib/goal-work.mjs:237` 支持跳过空提交。`npm/cli/lib/goal-runner.mjs:473` 保留未应用答复的检查点。`docs/goal-guard/README.md:57` 说明无需修改仍要验证及独立复审。
- `npm/cli/lib/goal-runner.mjs:471` 调用共用工作步骤。四个入口分别在 `plugins/codex/bin/specrune-codex-goal.mjs:7`、`plugins/dsh/bin/specrune-dsh-goal.mjs:18`、`plugins/pi/bin/specrune-pi-goal.mjs:7` 和 `plugins/opencode/bin/specrune-opencode-goal.mjs:7` 调用同一个驱动。

## Requirements

在共用实施提示中给出完整例子，要求保留可写文件原路径、单个从 1 开始的行号与具体原因。只有全部要求已经满足才能返回空修改。仍需修改时只返回确实需要改动的文件。既有内容符合要求时应保留原样，包括允许的末尾换行。不得替模型编写理由、接受空说明或自动发起额外的模型请求。

## 验收标准

- [x] 使用真实前台产生的实施提示检验格式、完整示例和不得重写正确文件的要求。独立复审、修复和测试提示保持不变。
- [x] 已正确的文件带有效证据时完成验证和独立复审，文件内容及身份不变，无多余提交。只给位置时原步骤暂停，同一次运行能在用户重新确认并补全说明后继续。
- [x] 无效位置、越界、空行、只读材料和失败验证仍不能证明无需修改。需修改、缺失或部分完成的文件照常修改和验证。
- [x] 用隔离的真实模型对照旧、新提示，包含原失败例及有空格的路径。报告首次结果、异常和回归检查，不把脚本回复计入付费样本。

## 交付物

- 共享实施提示与 Node 回归测试
- 可复查的模型对照、验收和独立复审记录

## Out of Scope

不放宽校验，不新增重试、模型调用、依赖或 CLI 参数，不改协议、权限、日志、存储、原生宿主或发布流程。证据的含义仍由独立复审判断，单次模型输出可能不遵循提示。只在隔离下游项目用合成材料测试，不改用户安装。没有新增 UI 或平台，使用现有提示语言并验证非英文内容。

## Open Questions

无。
