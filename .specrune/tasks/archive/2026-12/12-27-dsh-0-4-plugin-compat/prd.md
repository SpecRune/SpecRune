# 适配 DSH 0.4.0 插件契约

## Goal

让 `specrune-dsh-host` 在 DSH 0.4.0（本机 0.4.0-rc.1）上正常安装、激活并保留现有能力：更新 `engines.dsh` 的兼容范围，移除 DSH 0.4 已废弃的 subagent `outputSchema` 能力声明，同步测试与规范，并在隔离的 DSH profile 中实测验证。

## Confirmed Facts

- 本机 DSH 桌面端为 `0.4.0-rc.1`；`~/.dsh/profiles/desktop` 以 link 方式安装本仓库的 `plugins/dsh`。插件管理器日志明确报 `Plugin specrune-dsh-host@0.4.0 is incompatible with dsh 0.4.0-rc.1: requirements {"engines.dsh":"^0.3.0-rc.3"}`，启动前会拒绝该插件。
- DSH 文档 `references/dsh-version.md` 要求 `engines.dsh` 以运行版本为下界并逐字保留 prerelease 后缀：`^0.4.0-rc.1` 接受 `0.4.0-rc.1`、`0.4.0`、`0.4.x`，拒绝 `0.3.x`；存在 `engines.dsh` 时只由它判定兼容性。
- 在隔离 `DSH_HOME` 的 headless profile 里做临时副本实测：只把 `engines.dsh` 改成 `^0.4.0-rc.1`，插件就能在 `0.4.0-rc.1` 上激活；session 日志确认稳定段与易变段均注入（含 `<!-- specrune-hook-injected -->`），且注册了 `specrune_implement` / `specrune_check` / `specrune_research` 与 `specrune-goal`。
- DSH 0.4 升级指南 `v0.3.0-rc.4/subagent-results` 移除了 `SubagentStartRequest.outputSchema`、`SubagentCapabilities.outputSchema` 与 `SubagentResult.structured`；`dsh-subagent@0.4.0-rc.1` 的 `SubagentCapabilities` 只有 `agentOptions` / `agentPreset` / `depthLimit`。`assertCapabilities` 忽略多余的 `outputSchema` 字段，因此旧声明不会崩，但已属废弃契约。
- 插件用到的其余 0.4 表面仍兼容：`systemPrompt.section/context/getSectionOrder`、`system-prompt/assemble` waterfall、`agent/inbox/claimed`（payload 仍带 `agent`）、`subagent/start`（payload 仍带 `id`/`provider`）、`skills.register`、`commands.register` + `invocation.agent.followup`、`session.header.cwd/origin/delegationDepth`。
- 需要同步的既有断言：`plugins/dsh/package.json` 的 `version: "0.4.0"` 与 `engines.dsh: "^0.3.0-rc.3"`；`plugins/dsh/test/package.test.mjs` 钉住版本、引擎范围、0.3 provider 形状与 `outputSchema: true`；`.specrune/spec/subagents.md` 的 `#dsh-dispatch-contract` 仍写 provider 声明 `outputSchema`。
- 发布产物由 `npm/stage.mjs` 用发布 tag 重写包版本；源 `package.json` 版本用于本地 `specrune-dsh --version` 与测试断言。

## Requirements

1. `plugins/dsh/package.json`：`engines.dsh` 改为 `^0.4.0-rc.1`；源包版本升到 `0.5.0`（不再兼容 DSH 0.3）。
2. `plugins/dsh/plugin.js`：三个 role provider 的 `capabilities` 改为 `{ agentOptions: true, agentPreset: false, depthLimit: true }`，删除 `outputSchema` 与相关过时注释；保持 `continuable: true`、`inheritsParentContext: false`、不实现 `start`。
3. 更新 `plugins/dsh/test/package.test.mjs`：断言新版本、新引擎范围与新 capability 形状；测试名与注释改为 DSH 0.4 契约；不放松现有注入、技能、命令与禁用回归断言。
4. 更新 `.specrune/spec/subagents.md` 的 DSH 派发契约：去掉 `outputSchema`，写明 `engines.dsh` 与 DSH 0.4 能力形状，保证规范句子不因本次改动变错。
5. 用隔离 `DSH_HOME` 的 headless profile 实测：`dsh plugin --profile headless add <本地插件目录>` 不报不兼容，执行一次 headless 任务后 session 日志包含稳定段/易变段注入且无插件激活错误；验证后清理临时目录，不改用户真实 profile。

## 交付物

- 更新后的 `plugins/dsh/package.json` 与 `plugins/dsh/plugin.js`
- 更新后的 `plugins/dsh/test/package.test.mjs`（及其他受影响测试）
- 更新后的 `.specrune/spec/subagents.md` 与隔离 DSH 0.4 验证记录（写入会话/评审记录，不新建文档文件）

## 验收标准

- [ ] `plugins/dsh/package.json` 声明 `version: "0.5.0"` 与 `engines.dsh: "^0.4.0-rc.1"`，且隔离 DSH 0.4.0-rc.1 profile 安装/启动不再报 `incompatible-version`。
- [ ] 三个 subagent provider 的 capabilities 精确为 `{ agentOptions: true, agentPreset: false, depthLimit: true }`，无 `outputSchema`，并保持 `continuable: true`、`inheritsParentContext: false`、无 `start`。
- [ ] `node --test plugins/dsh/test/*.mjs` 全过，且测试断言新版本、新引擎范围与新 capability 形状。
- [ ] 隔离 DSH 0.4.0-rc.1 headless 会话的 session 日志含 `<!-- specrune-hook-injected -->` 稳定段与易变段，注册 `specrune_implement` / `specrune_check` / `specrune_research` 与 `specrune-goal`，无插件激活错误。
- [ ] `.specrune/spec/subagents.md` 的 DSH 派发契约不再提 `outputSchema` 并反映 0.4 契约；`specrune specs --check` 通过。

## Out of Scope

- 不为 DSH 0.3 保留兼容范围，也不使用版本豁免。
- 不改 SpecRune Go CLI、`hook-serve` 协议、桥接逻辑、斜杠命令与技能正文行为，不改独立 SpecRune App。
- 不发布 npm、不提交市场条目、不改用户真实 `~/.dsh/profiles/desktop`（本地 link 在重启 DSH 后自动生效）。
- 不新增 DSH 功能或 provider；只做 0.4 契约适配与清理。

## Open Questions

（无）用户已明确按最新版 DSH 修改；0.3 兼容不在目标内。

---

## Coverage taxonomy

| # | 类 | 状态 |
|---|---|---|
| 1 | Goal & scope | covered（Goal / Out of Scope：只做 DSH 0.4 契约适配） |
| 2 | Domain & data | covered（manifest 版本/引擎字段、provider capabilities 形状） |
| 3 | Interaction & states | covered（安装拒绝 → 兼容接受 → 激活/注入/工具注册） |
| 4 | Non-functional quality | covered（无新增运行时依赖；不改变桥超时与降级） |
| 5 | Integration & dependencies | covered（DSH 0.4.0-rc.1 插件管理器与 subagent/systemPrompt/skills/commands 接口） |
| 6 | Edge cases & failure handling | covered（0.4.0-rc.1 与 0.4.0 stable 均在 `^0.4.0-rc.1` 内；0.3 明确拒绝） |
| 7 | Constraints & trade-offs | covered（放弃 0.3 支持换取与 0.4 契约一致，避免虚假兼容声明） |
| 8 | Completion signals | covered（单测 + 隔离 profile 真实激活/注入验证 + specs 检查） |

## Implicit requirements sweep

| 行 | 判定 |
|---|---|
| 崩溃不丢数据 | not-applying —— 只改版本声明与能力字段，不碰持久化数据 |
| 敏感 / 个人数据 | not-applying —— 不新增网络或凭据处理；验证用隔离 `DSH_HOME` 临时目录 |
| 权限 | not-applying —— 不新增权限面；不使用版本豁免绕过插件管理器 |
| 审计 —— 谁改了什么 | applied —— 任务、规范与提交记录保留改动理由与验证证据 |
| 失败时用户看到什么 | applied —— 兼容范围正确后不再出现不兼容拒绝；失败由现有日志与测试暴露 |
| 兼容性承诺 | applied —— 明确声明并仅支持 DSH `^0.4.0-rc.1`，移除已废弃能力声明 |
| 无障碍 / 本地化 | not-applying —— 不改界面与文案 |

## Anti-goals（即使能跑，任一条命中即判交付失败）

1. 靠版本豁免或删除版本检查让旧声明“装得上”，而 `engines.dsh` 仍与实际支持的 DSH 版本不符。
2. 为了通过测试保留 `outputSchema` 或把能力断言放松成子集匹配，掩盖 DSH 0.4 契约变化。
3. 在真实 `~/.dsh` profile 里留下测试用链接、临时插件或临时会话。
4. 改动桥接协议、注入逻辑或 Go CLI，把兼容性升级扩成行为改造。
