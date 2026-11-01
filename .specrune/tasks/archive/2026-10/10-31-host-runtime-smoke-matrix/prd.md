# 建立真实宿主验证矩阵

## Goal

为 Pi、OpenCode、DSH 建立 no-task、active-task、票据与降级场景的真实运行验证矩阵

## Confirmed Facts

- Pi 已有 `piplatform/extension_e2e_test.go` + Node harness，覆盖子代理派发链路；OpenCode 已有 `ocplatform/plugin_e2e_test.go` + Node harness，覆盖逐轮注入链路；CLI 还有 Pi/OpenCode bridge parity harness。
- 现有 Pi/OpenCode harness 在 Windows 因 POSIX 假 CLI 限制跳过，Node 版本低于 22.6 也跳过；跳过原因已被测试文档化，但尚未形成统一场景矩阵报告。
- DSH 已有插件安装、profile、家目录隔离和资产一致性测试，但当前没有与 Pi/OpenCode 同级的真实宿主事件链 smoke。
- 相关测试纪律要求：跨语言宿主代码必须起子进程真跑；假 CLI/假桥必须隔离 PATH 和 `SPECRUNE_BIN`；测试不得污染真实用户数据；删用例或静态文本断言不能冒充行为覆盖。
- 运行场景至少需要区分 no-task、active-task、会话票据/身份、bridge 降级四类；不同宿主能表达的场景不完全相同。

## Requirements

- 为 Pi、OpenCode、DSH 建立统一的宿主运行验证矩阵和场景命名。
- 每个矩阵单元明确测试级别：真实宿主运行、真实宿主适配层 + 假桥、模拟 harness、静态契约或不可表达跳过。
- 优先覆盖 no-task、active-task、票据/会话身份和 bridge 失败降级，并记录可观察结果与失败诊断。
- 保持现有跨平台跳过纪律；Windows/Node/DSH 不可表达时必须报告原因，不得静默绿。
- 将矩阵结果接入测试输出或 CI 可审阅产物，避免只存在于文档表格中。

## Acceptance Criteria

- [x] 三个宿主均有一份统一格式的场景矩阵，列出 no-task、active-task、身份/票据、降级四类结果。
- [x] Pi 和 OpenCode 的现有真实 harness 被纳入矩阵，且不降低现有断言下限或跳过闸门。
- [x] DSH 至少有一条可运行的宿主 smoke；若真实 DSH 在 CI 不可表达，必须有明确的环境闸门、跳过原因和替代验证级别。
- [x] 每个矩阵单元标注验证级别和证据来源，静态文本断言不得标为真实运行通过。
- [x] 失败输出包含宿主、场景、环境前提和可定位诊断；矩阵不会因缺少前提而静默成功。

## Out of Scope

- 不重写 Go 核心业务、hook-serve 协议或宿主插件语义。
- 不把模拟 harness 宣称为真实用户宿主验证。
- 不要求 CI 安装用户未声明的商业/桌面宿主；环境不可得时使用显式 skip。
- 不在本任务中优化注入性能；性能账本属于后续子任务。
- 不删除现有单测、文本契约测试或已有 Pi/OpenCode harness。

## Open Questions

- 无。宿主可用性差异由矩阵的验证级别和环境闸门表达，不改变产品范围。
