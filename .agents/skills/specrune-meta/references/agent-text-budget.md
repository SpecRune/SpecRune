# agent 文本预算（实证结论）

本仓库对「面向 agent 的散文」做过一次盲法消融（`.specrune/tasks/12-08-agent-text-audit/eval/scorecard-final.md`）。结论只有三条，写入新文本前先对照：

1. **能写成测试的，不写进散文。** 可机械判定的规则（目录结构、单 module、副本来一致、YAML 子集边界、配置合并语义）必须由测试或 lint 钉住；散文只留测试表达不了的东西。改坏时测试要变红，否则等于没写。
2. **按需查阅的 skill 不进默认注入。** 三个真实任务里 8 份 `specrune-*` SKILL 只有 `specrune-meta` 被 agent 打开过；skill 是「用时读」，不是「先读一遍」。新增 skill 前先想它会在哪一步被谁打开。
3. **删明显冗余，别为「更短」重写一遍。** 消融里文本加倍的收益不到 +2 分（T1 +0.50、T2 −0.20，p≥0.5），而精简版在两个任务上都不劣于完整版；删冗余的收益在「模型更愿意去查文件」，不在「省 token」——A′ 的 token 反而更高。

配套的守护测试：`core/internal/specrune/agenttext_gate_test.go`（新散文不得含已被测试接管的可机械判定句）、`skilldocs_gate_test.go`（skill 文档与嵌入源一致）、`specenforcement_test.go`（每个 spec 页至少有一条机器强制）。
