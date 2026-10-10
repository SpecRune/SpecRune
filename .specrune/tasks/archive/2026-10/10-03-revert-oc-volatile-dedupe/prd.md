# 撤销 OpenCode 易变段去重：去重在不持久消息上等于丢信息

## Goal

撤销 `10-02-injection-confirmed-defects`（W1）在 OpenCode 侧的易变段去重。**那处改动是 bug**：
它把 Pi 的模式照抄到一个持久化语义不同的宿主上，导致「内容未变的那一轮」上下文里**根本没有易变段
与面包屑**——模型会突然失去 git 状态、当前任务与 workflow 引导。

## 缺陷（我引入的）

`core/internal/trellis/ocplatform/plugin.ts` 的 `injectContext`：

```ts
if (text === lastTurn.get(scopedTurnKey(ev.sessionID, repoRoot))) {
  debug("易变段未变化：与上一轮逐字节相同，按 append-only 不重复送达");
} else {
  markTurn(ev.sessionID, repoRoot, text);
  ev.messages.push({ ... content: [{ type: "text", text: `${INJECTION_SENTINEL}\n${text}` }] ... });
}
```

字节相同 → 不投递。**若 `ev.messages` 不跨轮留存，则不投递 = 这一轮没有易变上下文。**

## 取证：三处独立证据一致

| 证据 | 内容 |
|---|---|
| `plugin.ts:543`（原作者注释，`:20` 复述） | 「messages 的改动**只影响当次模型调用，不进持久历史**」 |
| `testdata/e2e/harness.mjs:102` | 每轮构造**全新**的 `ev = { sessionID, system: [], messages: [] }` |
| `archive/2026-09/09-28-opencode/research/opencode-per-turn-wiring.md:9` | `session.hook("context")` = 「**每轮注入**」 |

**原实现的无条件 `ev.messages.push` 是正确的**，不是疏漏。它是「不进历史」这一语义的必然结果。

## 与 Pi 的语义差异（本 bug 的根因）

| | Pi `before_agent_start` | OpenCode `session/context` |
|---|---|---|
| 注入载体 | `return { message }`，**append-only 消息** | `ev.messages.push(...)`，**当轮有效** |
| 是否跨轮留存 | **是**（进 transcript） | **否** |
| 字节去重 | **正确**（不重复送达，历史里已有一份） | **错误**（跳过 = 本轮丢失） |

**同一段代码在两个宿主上的语义相反。** 我照抄时只对齐了「写法」，没对齐「语义」。

## 为什么没被当场发现

1. **已安装副本是旧版**：`.opencode/plugins/specrune.ts` 里 `lastTurn` 与 `INJECTION_SENTINEL`
   **都不存在**（本机实测）。我改的是 go:embed 的**源**，OpenCode 加载的是**安装副本**，
   两者靠 `specrune update` / `init` 同步 → **改动在本会话根本没生效**，所以我观察到的是
   「每轮重复投递」，误以为是去重代码有 bug。方向正好搞反了。
2. **AC 写错了**：`10-02-injection-confirmed-defects` 的 AC 写「连续两轮易变段逐字节相同时，
   第二轮不投递」——这条 AC 本身建立在未经核实的持久化假设上。
3. **check 只验结构不验语义**：`TestBothHostsDedupUnchangedVolatileSegment` 只断言「表存在 +
   push 被门控」，**没人问「不投递时这一轮还剩什么」**。

> 教训：「两宿主同构」是**写法**层面的对齐；持久化语义不同则同一写法在一侧是优化、在另一侧是
> 信息丢失。跨宿主改动必须先答「这份内容下一轮还在不在」，再决定能不能去重。

## Requirements

- **R1 撤销 OpenCode 侧去重**：删掉 `lastTurn` / `markTurn` / `scopedTurnKey` 与 `injectContext`
  里的比较门控，恢复无条件 `ev.messages.push`（保留 `content` 而非 `parts`——§23.2 契约测试锁死）。
- **R2 保留 W8**：超时计入熔断 + `noteSuccess()` 成功清零。与持久化语义无关，是桥故障处理。
- **R3 保留 W10 哨兵**：与持久化语义无关（见下方 Open Questions 的保留理由）。
- **R4 反向断言**：新增契约测试，断言 OpenCode 侧**不存在**易变段字节去重门控——
  防止「两宿主要求同构」的直觉再次把它加回来。
- **R5 规格同步**：修正 `docs/需求规格.md` §34.1（它把「两宿主都去重」写成了正确形态）。
- **R6 纠正错误 AC**：在归档的 `10-02-injection-confirmed-defects/prd.md` 就地加纠正注记
  （该 AC 是错误来源，留着会误导后续会话）。**只增注记，不改写其历史结论。**

## Acceptance Criteria

- [ ] `plugin.ts` 中 `lastTurn` / `markTurn` / `scopedTurnKey` 全部移除，`ev.messages.push`
      恢复无条件投递
- [ ] W8（超时熔断 + `noteSuccess`）与 W10（哨兵）仍在，测试不回归
- [ ] 新增反向契约测试：若有人重新加回去重门控，测试变红（需做变异验证确认它真能红）
- [ ] `docs/需求规格.md` §34.1 已修正，不再声称两宿主都对易变段去重
- [ ] 归档 PRD 就地留下纠正注记，指向本任务
- [ ] `task lint` 0 issues、`gofmt` 干净、`go vet` 干净、`go test ./...` 全绿
- [ ] TypeScript 侧语法可被 node 类型剥离加载（`--experimental-strip-types` import 成功）

## Out of Scope

- **安装副本同步**：`.opencode/plugins/specrune.ts` 与 `.pi/extensions/specrune/index.ts` 是
  生成副本，靠 `specrune update` 刷新，本任务**不手工同步**。但该不同步盲区要单独记一笔
  （见 Risks）。
- Pi 侧去重的正确性复核——Pi 的 `lastTurn` 语义正确，本任务不动。
- 任何新的注入机制（上游对齐任务已裁决四项全不做）。

## Risks / Deferred

- **⚠️ 安装副本与源不同步的盲区**（本次事故的直接成因）：我改的是 go:embed 的源，
  宿主加载的是 `.opencode/` / `.pi/` 下的生成副本，且**副本不在 git 追踪内**。
  后果：「代码已修」与「实际生效」之间存在无提示的差距——我据此得出了**方向相反**的结论。
  **建议单开任务**处理（要么把副本纳入追踪并加一致性测试，要么在提交后自动 `update`）。
- **W10 哨兵在 OpenCode 侧价值有限**：哨兵的作用是标记「持久化的注入块」以便去重/识别，
  而 `ev.messages` 不持久 → 无对象可标记。本任务按最小改动**保留**它（与 Pi 侧形状一致、
  无害、便于将来 `ev.messages` 语义变化时无需再改）。若将来确认无价值可单独清理。
- **W1 的原始诊断本身没错**：OpenCode 此前**确实**无去重——只是「无去重」在该宿主上是**正确**
  而非缺陷。§34.1 里「两宿主不对称」的描述要一并修正。

## Notes

- 本任务是 `10-02-injection-confirmed-defects` 的**缺陷修复**，不是新功能。
- 上一轮总结里我写过「这类缺陷自己查几乎必然漏」——它就发生在**我自己的改动**上，且 check
  环节也没抓到。两次都是「结构对了、语义错了」。
