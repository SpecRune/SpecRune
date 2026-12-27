# Review ledger

## Findings

（无）

## Rounds

### Round 1 — 2026-12-27

Diff: working tree vs HEAD（`plugins/dsh/package.json`、`plugins/dsh/plugin.js`、`plugins/dsh/test/package.test.mjs`、`.specrune/spec/subagents.md`）
Reviewer: inline fresh check（本会话无子代理派发工具）
Candidate: green
Verdict: green
New: none
Verified: none

核对结果：
- 验收标准 1：`plugins/dsh/package.json` 已是 `version: "0.5.0"` 与 `engines.dsh: "^0.4.0-rc.1"`；隔离 `DSH_HOME` 的 headless profile 用更新后的插件副本安装，`dsh plugin --profile headless add` 退出 0、输出无 `incompatible`，profile 初始化在临时目录内。
- 验收标准 2：`plugins/dsh/plugin.js` 三个 provider 的 capabilities 精确为 `{ agentOptions: true, agentPreset: false, depthLimit: true }`，无 `outputSchema`；`continuable: true`、`inheritsParentContext: false`、无 `start` 均由源码与测试断言。
- 验收标准 3：`node --test plugins/dsh/test/*.mjs` 通过（55 tests，50 pass，5 Windows skip，0 fail）；`package.test.mjs` 断言新版本、新引擎范围与新能力形状。
- 验收标准 4：隔离 DSH 0.4.0-rc.1 headless 会话（临时 `DSH_HOME`，工作目录本仓）的 session 日志解压后确认 `specrune-hook-injected`、`specrune:stable`、`specrune:volatile`、`specrune_implement`、`specrune_check`、`specrune_research`、`specrune-goal` 全部存在；stderr/stdout 无插件激活失败；临时目录已清理。
- 验收标准 5：`.specrune/spec/subagents.md` 的 DSH 派发契约不再出现 `outputSchema`，写明 `engines.dsh` 当前范围与 0.4 能力形状；`specrune specs --check` 通过。
- 规范/上下文核对：`check.jsonl` 列出的 `.specrune/spec/subagents.md` 与 `.specrune/spec/guides/agent-plugin-contract.md` 均与当前实现一致；本次未改 Go CLI 或 `hook-serve` 协议。
- 范围核对：仅改动 4 个文件，无额外重构、无新依赖、无真实 `~/.dsh` profile 改动。
