# 05 — 回归测试资产现状（RQ5）

结论先行：OpenCode 插件今天**只有文本断言**（`plugin_contract_test.go`，7 个测试），
没有行为测试设施；pi 侧有完整 e2e harness（24 断言下限，Windows/Node<22.6 跳过）。
「子代理会话注入」用例在 OpenCode 侧最自然的家是**仿 pi 模式新建插件 harness**；
文本断言只能钉「代码在不在」，钉不住 PRD AC1 要求的「首轮注入含口径矛盾」行为。

## 1. plugin_contract_test.go 现状（RQ5-1）

`core/internal/trellis/ocplatform/plugin_contract_test.go`——全部是**插件源码文本
断言**（该文件 `:10-12` 自述理由：插件由 Bun 在宿主里加载，Go 侧没有能驱动它的
运行时；先例是 `env_contract_test.go` 与 `pi_extension_bridge_test.go`）：

| 测试 | 钉什么 |
|---|---|
| `TestPluginDoesNotCallContextCompile`（:21） | 逐轮注入不再调 `context.compile`（§23） |
| `TestPluginInjectsPerTurnViaSessionContext`（:33） | `"session.context"` / `"workflow.state"` / `mode: "split"` 在场（§23.2） |
| `TestPluginHasNoBudgetConstants`（:54） | TS 侧不得出现预算常数（§26.2 单一来源） |
| `TestPluginSpawnsPerCallHookServe`（:71） | per-call stdio 桥：`"hook-serve"` 在场、无 daemon/套接字/token/detached（§26.1） |
| `TestPluginHasNoResidentBridgeState`（:102） | 常驻桥结构禁令 + per-call 收束动作 + 熔断在场（§26.1/26.3/26.5） |
| `TestPluginTicketRegexAcceptsWindowsPaths`（:150） | 票据正则认 Windows 路径/.exe（§24；自注：Go RE2 无 \b，只能文本断言，真行为靠 e2e） |
| `TestPluginPushesVolatileViaContentNotParts`（:167） | Message 用 `content` 不用 `parts`（§23.2 静默失效模式） |

「现在怎么锁注入行为」的直答：**锁的是注入方法的接线形状，不是注入内容的行为**——
没有任何测试断言过「某个会话在某轮会收到什么块」。

## 2. pi 侧 e2e 回归资产（RQ5-2 的「24 断言」出处）

`core/internal/trellis/piplatform/extension_e2e_test.go`：

- `minE2EChecks = 24`（`:44`）——§30.6 所述回归资产的**现行下限**（规格文本写
  「23 条断言」是落地时点数字；后补 21 号「进程已退出但读不出成败词」成 24，
  下限常量同时上抬，防「删用例变绿」）。
- 驱动方式：`node --experimental-strip-types` 直接加载 `testdata/e2e/harness.mjs`
  （`:58`），假宿主/假事件总线/假 CLI/假 NB；Node ≥ 22.6 版本闸门（`:77-95`，
  闸门纯函数另有表测 `:119-141`）；Windows 跳过（假 CLI 是 POSIX sh，`:50-52`）。
- 防野副本：`assertSameExtension`（`:264-290`）核对 harness 加载的扩展源与 embed
  资产同源同内容——「测的不是线上那份」这类静默失效被钉死。
- PATH 只留假 CLI 目录（`:59-68`）：扩展退回裸名 `specrune` 会直接 ENOENT 爆掉，
  不给「恰好调到真二进制」的假绿留门。

## 3. 与子代理相关的现有覆盖与缺口

- 已覆盖：**递归闸门的工具面**——harness 用例 16（`harness.mjs:626-633`）
  `childHeader = "parent-xyz"` 触发 session_start，断言 `specrune_subagent` 被摘除。
- 缺口 1（pi）：`before_agent_start` 在子会话返回 `undefined`（`extension.ts:1297`）
  **无断言**——删掉那行，现有 24 条不会红。补一条「子会话不产生注入消息/sections」
  的断言即可（假宿主已具备全部前提，成本极低）。
- 缺口 2（OpenCode）：零行为覆盖。PRD AC1 要求「复现用例能断言子代理首轮注入含
  口径矛盾」——文本断言对「注入内容」无能为力。

## 4. 「子代理会话注入」用例的生长路径（RQ5-2 续）

| 路径 | 能锁什么 | 成本/限制 |
|---|---|---|
| A. 文本断言（plugin_contract_test.go 追加） | `ctx.session.get` / parentID 缓存 / role 参数传递的**代码存在性** | 最低；按该文件标准每条须对应真实失效模式；锁不住行为 |
| B. 新建 OpenCode 插件 e2e harness（仿 pi 模式） | **行为**：假 `ctx`（mock `session.hook`/`session.get`）+ 假 specrune CLI（HookBridge 说 Content-Length 帧，sh/脚本 `printf` 一帧即可伪造；`SPECRUNE_BIN` 指过去，PATH 隔离同 pi）；断言「子会话轮次收到 delegated 块且无 no_task 引导」「主会话仍收 no_task 引导（R5）」 | 中；node ≥22.6 的 type-stripping 同样能加载 `plugin.ts`（只用类型标注）；Windows 跳过条件同款；是 AC1 回归资产的推荐形态 |
| C. 手动 e2e（§23.4 既有流程） | `SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs` 已打印 stable 字节数与面包屑状态；扩展场景「主会话 task start 后派发子代理」观测子会话日志 | 零新设施但不可进 CI，只配做验收辅助 |

备注：pi 的 harness 不能直接宿主 `plugin.ts`——两份 TS 的宿主 API 完全不同
（`pi.on`/`registerTool` vs `ctx.session.hook`/Effect schema 加载形状），「一个
harness 两头用」不成立，别在这条路上省。

## 5. 验收标准映射（PRD AC ↔ 资产）

- AC1（复现用例）：路径 B（或 C 辅助）——需要 harness 能构造「主会话已 start、
  当前轮是子代理会话」的场景，断言注入含矛盾口径；修复前红、修复后绿。
- AC2（修复后无矛盾/无毒性引导）：同 B，正向断言。
- AC3（主会话 no_task 不回归，含 `--slug` 示例）：B 里加主会话用例；`--slug` 示例
  在场的文本断言可顺手钉在 no_task 模板源上（`scaffold.go:256` 等，防 R5 回归）。
- AC4（go build/test + tsc 对照）：既有流程；`plugin.ts` 若动类型面，
  `npx tsc --noEmit` 对照检查照 §13.4 教训执行。
