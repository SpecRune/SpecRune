# 易变上下文与 system prompt 前缀缓存：源码审查

审查对象：`core/`（`tauri-revive/` 是 git ignore 的废弃目录，不含权威实现）
审查日期：2026-12-18
关联：GitHub issue #199

## 一、背景：缓存为什么按前缀失效

宿主（oMLX / Anthropic / OpenAI 等）的 prompt cache 从序列开头逐块比对，
遇到第一个不同的块就截断，之后的全部重算。缓存顺序固定为：

```
tools → system → messages
```

所以 **system prompt 里的任何位置发生变化，它之后的一切都要重算**。

Anthropic 官方文档（Prompt caching, "Structuring your prompt"）：

> Place static content (tool definitions, system instructions, context, examples)
> at the beginning of your prompt.

specrune 的核心设计已经对齐这条原则：`RenderSessionStable` 与
`RenderSessionVolatile` 分工明确，注释写着「易变内容禁入稳定段是前缀稳定的
前提（req:injection-chain#injection-pipeline-hard-constraints）」。

但本次审查发现三处实际违背该原则的地方。

## 二、问题清单

### 问题 1：`RenderSessionStable` 含会变的会话时间线（核心源码）

`core/internal/specrune/sessionctx.go:356`

```go
func RenderSessionStable(ctx *SessionContext, cfg *Config) string {
    lines := sessionHeader("SESSION CONTEXT (STABLE)")
    lines, ok := appendDeveloperSection(lines, ctx)   // 稳定
    if !ok {
        return strings.Join(lines, "\n")
    }
    if section := RenderPackagesSection(...); section != "" {
        lines = append(lines, section, "")            // 稳定
    }
    lines = appendTimelineSection(lines, ctx)         // ← 会变
    lines = appendPathsSection(lines, ctx)            // 稳定
    return strings.Join(lines, "\n")
}
```

`appendTimelineSection`（`sessionctx.go:434`）输出 `## RECENT SESSIONS`，
数据源是 `RecentTimeline(repoRoot, TimelineDefaultLimit)`（`sessionctx.go:244`）。

**它每执行一次 `specrune session record` 就会变。**

`injection_invariants_test.go` 的注释也印证了它的定位与增长方式：

> 时间线（stable，数据源为逐会话记录单代，req:sessions-memory#read-side-single-generation）
> 是随会话线性增长的部分

**影响**：会话记录完成后，下一次请求的 system prompt 与上一次不同，前缀缓存
从 `## RECENT SESSIONS` 处断裂，其后全部重算。

### 问题 2：DSH 插件把 VOLATILE 段注入到 system prompt 中间（插件）

`plugins/dsh/plugin.js:622-627`

```javascript
const disposeVolatile = ctx.systemPrompt.context({
    name: VOLATILE_CONTEXT,
    order: ctx.systemPrompt.getContextOrder("SUBAGENT_DELEGATION"),  // ← 中间
    interpolate: false,
    text: (c) => volatileCache.get(contextKeyFor(c?.agent?.session?.id)) ?? "",
});
```

`SESSION CONTEXT (VOLATILE)` 的内容（`sessionctx.go:361`）：

- `## GIT STATUS`（branch / 未提交改动 / 最近提交）
- `## CURRENT TASK`
- `## ACTIVE TASKS`
- `## MY TASKS`

**其中 `GIT STATUS` 每次 git 操作都会变。**

`getContextOrder` 可用的位置名（来自 DSH 二进制）：

```
APPROVAL_POLICY / HARNESS_SOURCE / SANDBOX_POLICY
SUBAGENT_DELEGATION / WEB_SURFACE / WORKING_DIRECTORY
```

`SUBAGENT_DELEGATION` 位于中间，不是末尾。

### 问题 3：其他宿主的对照（现状是好的）

| 宿主 | 注入方式 | 会不会废 system 前缀 |
|---|---|---|
| **codex** | `hooks.json` 的 `UserPromptSubmit` | **否**（走 user 消息） |
| **opencode** | 走 messages，注释明确「绝不进 system」 | **否** |
| **dsh** | `systemPrompt.context()` | **是** |
| claude / pi | 未在本轮确认 | 待查 |

`opencode/src/plugin.ts:902` 的注释是这套原则的正面样板：

> 自动升级提示是易变内容：与 volatile / 面包屑同走 messages，绝不进 system。

**DSH 是唯一把易变内容放进 system prompt 的宿主。**

## 三、实测影响（oMLX，M3 Ultra + M5 Max helper）

### 改前：改一个字符，全量重算

```
结构：易变内容在 system 开头
操作：GIT STATUS "3 changes" → "4 changes"
结果：cached=0，重算 164,960 token，111 秒
```

### 改后：只重算尾部

```
结构：易变内容在末尾
操作：同一处改动
结果：cached=163,840，重算 1,113 token，5 秒
```

### 真实 DSH 会话（改 order 之后）

```
12:33:11  重算 4,431 / 共 294,418   reused=289,987   → 98.5%
12:35:17  重算 7,262 / 共 297,249   reused=289,987   → 97.6%
```

**29.4 万 token 的对话，每次 git 操作只重算新增的 4-7K。**

## 四、方案对比

### 方案 A：把 VOLATILE 的 order 推到末尾（当前临时修改）

```javascript
order: Number.MAX_SAFE_INTEGER,
```

| 优点 | 缺点 |
|---|---|
| 一行改动，立即见效（实测 98.5%） | 改的是 `node_modules`，插件升级即丢失 |
| 不动核心源码，风险最低 | **治不了问题 1**（STABLE 里的 Timeline 仍会废缓存） |
| 已验证 | `order` 的语义（升序/降序）依赖 DSH 内部实现，未文档化 |

### 方案 B：把 Timeline 移出 STABLE 段（核心源码）

| 优点 | 缺点 |
|---|---|
| 治本：STABLE 真正只剩身份/包布局/路径 | 需要改 Go 源码并重新编译 |
| 对所有宿主同时生效 | 改的是 `RenderSessionStable`，属公开渲染函数，需要评估其他消费者 |
| 与注释声明的设计意图一致 | Timeline 进 VOLATILE 会让易变段变长（每轮都付） |

**实现选项**：

- B1：`appendTimelineSection` 移到 `RenderSessionVolatile`
- B2：新增第三段 `SESSION CONTEXT (SESSION)`，宿主自己决定位置
- B3：Timeline 完全不注入 system prompt，改走 messages（与 opencode 一致）

### 方案 C：DSH 插件改走 messages（学 opencode）

| 优点 | 缺点 |
|---|---|
| 最彻底：system prompt 完全稳定 | 改动最大，需重写注入路径 |
| 与 opencode/codex/pi 的做法统一 | 需确认 `appendMessage` 的调用时机与幂等性 |

**可行性已确认**：DSH 的 plugin API 暴露了 `appendMessage`（`app.asar` 中可见），
不是只有 `systemPrompt.*`。`pi` 宿主的注释也印证了这条路：

> 自动升级提示是易变内容：只进 append-only 消息，绝不进 systemPromptOptions.sections。

**若采用方案 C，问题 1 与问题 2 一并消失**：易变内容根本不进 system prompt。

### 方案 D：specrune 提供注入位置配置

让宿主通过配置决定 VOLATILE 的位置（末尾 / 跟随某个 section）。

| 优点 | 缺点 |
|---|---|
| 宿主可自选，不硬编码 | 增加 API 面 |
| 升级不丢失 | 需要所有宿主插件配合 |

## 五、建议

**分两步，各自独立可合：**

**第一步（低风险，立即可做）**：`plugins/dsh/plugin.js` 的 order 改为末尾。

- 一行改动
- 已实测 98.5% 复用
- 需确认 DSH 的 order 是升序语义（改后观察 system prompt 顺序即可验证）

**第二步（治本，需要设计决策）**：把 `appendTimelineSection` 移出
`RenderSessionStable`。

- 建议 B1（进 VOLATILE）：改动最小，语义明确
- 若担心 VOLATILE 变长，选 B3（走 messages，与 opencode 对齐）

**不建议**只做第一步：那样 `session record` 之后仍会全废一次缓存。

## 六、验证方法

改后用一个真实长对话验证：

```bash
# 触发一次缓存的请求，观察 reused 比例
grep "re-prefills" <宿主日志> | tail -5
```

**判据**：

- 会话记录后：`reused / total` 应保持在 95% 以上
- git 操作后：同上
- 若 `reused` 掉到 0，说明还有易变内容在稳定前缀里

## 七、现有测试的盲点（关键论据）

`core/internal/specrune/injection_invariants_test.go` 已有两条防回归闸门，
其中 `TestStableSegmentSurvivesVolatileChangesWithoutByteDrift`（第 90 行）
正是为「稳定段不该随易变事实漂移」而设。

但它的验证范围有限——测试内的注释写着：

```go
// 只动易变事实：新增一个活跃任务，它只进 ## TASKS（volatile），
// 稳定段里没有任何读者。
```

**它只验证了「新增任务」这一种变化，没有验证「新增会话记录」。**

而 `## RECENT SESSIONS`（Timeline）恰恰在 STABLE 段里，且数据源就是会话记录。
**把同一个测试的变更动作换成 `writeSessionRecord(...)`，稳定段必然漂移。**

这说明：

1. 问题 1 是测试覆盖的空白，不是「已知并接受」的设计
2. 补一条断言即可钉住：「新增会话记录后，`RenderSessionStable` 输出逐字节不变」

## 八、待确认项（本轮已核实大部分）

| # | 事项 | 结论 |
|---|---|---|
| 1 | DSH 的 `order` 语义 | **已核实**：改成 `Number.MAX_SAFE_INTEGER` 后，VOLATILE 确实落到 system prompt 末尾（实测 98.5% 复用） |
| 2 | DSH 能否注入 user 消息 | **可以**：`app.asar` 里有 `appendMessage` → 方案 C 可行 |
| 3 | `RenderSessionStable` 的消费者 | `core/internal/cli/context.go:212`（`res.Text`）与 `:223`（`res.Stable`），都是 CLI `context` 命令，无其他用途 |
| 4 | claude / pi 的注入位置 | **pi 正确**（注释：易变内容只进 append-only 消息）；claude 走 `hook-claude`：SessionStart 注入 stable、UserPromptSubmit 每轮注入 volatile（`core/internal/cli/hookclaude.go`、`plugins/claude/settings.json`），hook 输出是 user 上下文，不废 system 前缀 |
| 5 | 新增一条不变量断言 | **建议**：把 `TestStableSegmentSurvivesVolatileChangesWithoutByteDrift` 的变更动作扩到 `writeSessionRecord`，现在会失败 |

**仍未核实**：`appendMessage` 的调用时机与幂等性（是否每轮都会追加、会不会重复）。

## 九、后续核实修正（2026-12-18，实施前）

实施前重新核对了 DSH NEXT（2026-11-19 构建）的源码与本会话事件，有两处与上文不一致。
**上文的结论方向仍成立，但机制描述需要按这里修正。**

1. **`ctx.systemPrompt.context()` 不是 system prompt 段落，而是 user-role 快照。**
   `@deepseek-ai/dsh-system-prompt` 的 `renderPrompt` 只渲染 sections；contexts 由
   `renderContextSections` 排序后交给 `RuntimeContextProjection.project`，后者把它合成
   一条 `<system-reminder>` **user 消息**，内容与上一次快照相同就不重发
   （`dsh-agent-loop/src/runtime-context.ts`、`agent.ts:440-500`）。
   本会话事件文件证实：`system/message`（seq 14）含 `SESSION CONTEXT (STABLE)` 与
   `## RECENT SESSIONS`，**不含** VOLATILE；VOLATILE 在 `user/message` 快照（seq 18）里。

   → 所以「问题 2：VOLATILE 在 system prompt 中间」在当前版本不成立；**问题 1 是确定的
   破坏源**。order 改动仍保留：作者实测把 order 移到末尾后复用率 98.5%，说明还有一条
   未完全看清的路径（宿主适配层）会把快照并入前缀；而且「最易变的内容排在最后」对任何
   前缀式缓存都只会更好。

2. **opencode 的 stable 也进 system prompt。** `plugins/opencode/src/plugin.ts:857-861`
   把 stable 推进 `ev.system`，「绝不进 system」的注释只针对 volatile（`:902`）。
   所以时间线放 stable 对 opencode 同样有风险，不只是 DSH。

3. 上文「仍未核实：`appendMessage` 的调用时机与幂等性」在本次实施中不必再查：易变段已
   有 user-role 快照通道，方案 C（整体改走 messages）不在本任务范围。

4. **claude 不是「无注入」。** `plugins/claude/settings.json` 注册 `specrune hook-claude`：
   SessionStart 注入 stable、UserPromptSubmit 每轮注入 volatile（`core/internal/cli/hookclaude.go:81`、
   `:86`）。hook 输出在 Claude Code 里是 user 上下文，不废 system 前缀；stable 只在会话开始时
   注入一次，所以时间线即使在 stable 里也不会每轮漂移。结论不变，但「claude 很轻、无命令」不能
   用作「无注入」的依据。
