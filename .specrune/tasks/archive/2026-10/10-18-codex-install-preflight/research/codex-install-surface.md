---
status: VERIFIED
sources:
  - path: core/internal/trellis/doctor.go
  - path: core/internal/cli/doctor.go
  - path: core/internal/trellis/managedpaths.go
  - path: core/internal/trellis/templatehash.go
  - path: core/internal/trellis/codexplatform_install.go
  - path: core/internal/trellis/codexplatform/hooks.json
revision: 6c03ad77245ef1a68edaab7afa584533b97f34a8
---

# Codex 安装预检接口调查

由 specrune_research 子代理只读调查，协调会话汇总落盘。未执行测试；宿主 Hook 交付无任务概览，按父代理明确任务路径继续，不推测绑定。

## 已核实事实

- DoctorResult 仅 Errors/Warnings/Fixed；OK 只看 errors。Doctor 先读 tasks，缺目录立即成功返回，之后才跑共享技能检查（doctor.go:17-52）。CLI 文本/JSON 同码，错误 1、仅警告 0（cli/doctor.go:22-39）。
- ConfiguredPlatforms 按有效清单中的当前 PlatformTemplates 键识别，不看目录或磁盘文件是否还存在（managedpaths.go:184-216）。Codex 的 hooks 或任一代理模板清单键均能标记 codex（codexplatform_install.go:266-272）。
- LoadHashes 对清单缺失、不可读、非法 JSON、旧 schema 返回空表，所以清单无 codex 不能证明没有资产（templatehash.go:53-83）。
- hasSpecRuneCodexHook 遍历所有事件，只判断存在自有命令；isSpecRuneCodexCommand 去首尾空白后精确匹配 specrune codex-hook，不检查 type。绝对路径、wrapper、参数不是当前所有权范围（codexplatform_install.go:118-133,205-219）。
- 模板三事件 SessionStart、UserPromptSubmit 无 matcher，SubagentStart 为 ^specrune_(implement|check|research)$；都是 command 类型（codexplatform/hooks.json:4-35）。安装器按 reflect.DeepEqual 比较 matcher，不解释正则等价性（codexplatform_install.go:164-185）。
- 更新/卸载保留同组用户命令及组属性；安装器保留无法解析的用户 JSON，未装自有命令时不认领（codexplatform_install.go:43-60,150-169,222-240）。
- 安装只提示 PATH 与 /hooks 信任，无 LookPath 或运行探测（codexplatform_install.go:254-263）。
- 现有 doctor_test.go 的夹具只造 tasks，无 Codex 配置；codexplatform_test.go 已覆盖混合用户命令、坏 JSON、matcher 修复和清单恢复；CLI doctor_skills_test.go 覆盖文本/JSON 错误同码。

## 外部依据（协调会话核对）

[Codex 官方 Hooks 文档](https://learn.chatgpt.com/docs/hooks)，2026-10-18：项目层和 Hook 当前定义各有信任门禁；/hooks 供用户审阅与启用。UserPromptSubmit 不使用 matcher，SubagentStart 以角色类型匹配。本项只告警与模板的差异，不能据此宣称任意正则无效。静态检查也无法确认真实宿主 PATH、信任或执行。
