# 实现前核查（证据行号已重新 rg 复核）

任务创建时的行号**多处已漂移**，且 prd 的对照表**有一处事实错误**。逐条复核结果。

## 漂移 1：skip-keyword 逃生口在 Pi 侧恒失效 —— 成立

| 事实 | 复核值 | prd 值 |
|---|---|---|
| pi `fetchBreadcrumb` 不传 prompt | `extension.ts:1072-1080`，params 仅 `{repoRoot, contextKey}` | `:1072-1076`（近似） |
| oc 传 prompt | `plugin.ts:558` `prompt: lastPrompt.get(ev.sessionID) ?? ""` | `:558` ✅ |
| pi 侧无 `lastPrompt` | `rg lastPrompt` 在 extension.ts **零命中** ✅ | ✅ |

Pi 侧取值来源（prd R1 要求说明，**不得传空串**）：
`before_agent_start` 事件载荷自带 `prompt` 字段——harness.mjs:820 就是这么驱动的
（`host.sessionHandlers["before_agent_start"]({ prompt: "hi" }, host.ctx)`）。
**所以 Pi 侧根本不需要 `lastPrompt` 那套事件缓存**：注入与 prompt 同在
`before_agent_start` 一个事件里，当场取当场用。这比 oc 的「另开 user.message
钩子缓存」更短，且没有 64 条上限的额外状态。

## 漂移 2：熔断计数只增不减 + 告警说反话 —— 成立

| 事实 | pi | oc |
|---|---|---|
| `failures` 字段 | `:173` | `:127` |
| `noteFailure` 本体 | `:282-294` | `:254-267` |
| `noteSuccess` | **全文件零命中** ✅ | `:276-278` |
| 成功路径调用 | 无 | `:218` |
| 告警文案 | `:289` 「已连续 N 次**无法启动**注入桥」 | `:261` 「已连续 N 次**没能应答（启动失败或超时未回）**」 |

## ⚠️ 漂移 3（prd 未列，且 prd 表格把这条**写错了**）

prd 表格写：

> | 超时计入熔断 | `plugin.ts:189` | `extension.ts:231` |

**`extension.ts:231` 不是超时路径**——它是 `child.on("error")`（spawn 失败），
两侧都有（oc `:196`）。Pi 侧真正的超时处理是 `extension.ts:223-225`：

```ts
const timer = setTimeout(
  () => finish({ ok: false, reason: "timeout" } as CallResult<T>),   // ← 没有 noteFailure()
  BRIDGE_FALLBACK_MS,
);
```

oc 侧 `:188-191` 同样位置**有** `this.noteFailure()`。

后果比「文案说反话」更严重：**卡死的桥（起得来、不回话）在 Pi 侧永不冷却**——
每轮都重试、永不熔断，正是熔断当初要消灭的「注入时灵时不灵且零报错」。
prd 的 R4 要求覆盖「超时算失败」，这条要求在 Pi 侧当前是**不成立**的，
所以它不是「顺手对齐」，是 R4 自身要求的修复面。

## 测试手段：Go 测试进程加载不了 TS，但本仓已有 Node harness 先例

- `core/internal/trellis/piplatform/testdata/e2e/harness.mjs` + `extension_e2e_test.go`
- `core/internal/trellis/ocplatform/testdata/e2e/harness.mjs` + `plugin_e2e_test.go`

两侧都**真加载真跑** TS 资产。现有 e2e 在 Windows 上 skip，原因是**假 CLI 是
POSIX `sh` 脚本**（`fake-specrune-cli.sh` / 内联 sh），不是 TS 加载不了。

**实测验证过**：把假桥写成「无扩展名 CommonJS 文件 `hook-serve`，用
`SPECRUNE_BIN=node.exe` 让 `node hook-serve` 跑起来」，Windows 上帧往返完全正常
（见下 experiment）。于是 R4/R5 可以做到**真行为断言**，不必退化成源码字符串断言。

## 两侧镜像文件

`core/internal/trellis/piplatform/extension.ts` ≡ `.pi/extensions/specrune/index.ts`
`core/internal/trellis/ocplatform/plugin.ts` ≡ `.opencode/plugins/specrune.ts`

四份当前**逐字节相同**（Get-FileHash 已核）。改 Go 侧 embed 源必须同步镜像，
否则装到用户仓库的是旧代码。**这不违反 AC 的「未改动文件布局」**——布局指
增删/移动文件，同步已存在文件的内容不是布局变更。