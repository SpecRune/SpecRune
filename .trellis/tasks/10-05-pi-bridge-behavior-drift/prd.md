# Pi 注入桥两处行为漂移 + 跨平台一致性测试

## Goal

让 Pi 平台注入桥的两处行为与 OpenCode 侧对齐。这两处都不是「代码风格不同」，
是**已经错了的行为**：一个让用户配置的能力静默失效，一个让告警文案与事实相反。

## 背景：两处漂移都是复制粘贴后单侧修改的结果

两侧桥接层 `plugin.ts:39-295` 与 `extension.ts:122-295` 是同一套实现的两个副本。
复制之后 OpenCode 侧改进了两处，Pi 侧没跟上。

### 漂移 1：skip-keyword 逃生口在 Pi 侧恒失效

配置项存在（`.trellis/config.yaml:71-74` 定义 `prompt_injection.skip_keyword: no-trellis`），
Go 侧匹配逻辑存在（`trellis.ShouldSkipBreadcrumb`，唯一调用方 `cli/context.go:357`），
**只有 Pi 侧不传 prompt**：

```
core/internal/trellis/piplatform/extension.ts:1072-1076
  async function fetchBreadcrumb(root: string, key: string) {
    const res = await bridge.call<{ block?: string }>(
      "workflow.state",
      { repoRoot: root, contextKey: key },     ← 没有 prompt
      root,
    );

对照 core/internal/trellis/ocplatform/plugin.ts:558
      prompt: lastPrompt.get(ev.sessionID) ?? "",
```

`ShouldSkipBreadcrumb("", "no-trellis")` → `strings.Index("", "no-trellis")` = -1
→ 恒返回 false。**用户在 Pi 侧写 `no-trellis` 不会关掉面包屑，且无任何报错。**

Pi 侧还缺 `lastPrompt` 这条数据链（`plugin.ts` 靠 `user.message` 事件缓存），
所以这不是「加个参数」就完——要把 prompt 从事件流一路传到 `fetchBreadcrumb`。

### 漂移 2：熔断计数只增不减，告警文案说反话

| 行为 | OpenCode | Pi |
|---|---|---|
| 超时计入熔断 | `plugin.ts:189` | `extension.ts:231` |
| **成功后清零** | `plugin.ts:218` → `noteSuccess()` @276 | **全文件无 `noteSuccess`** |
| 告警文案 | 覆盖「启动失败或超时未回」 | 仅「无法启动」 |

Pi 侧 `failures` 字段（`extension.ts:173`）只被 `noteFailure` 累加（`:283`），
从不清零。后果：**偶发超时攒够 3 次就把一条健康桥打进 30 秒冷却**，
而告警写着「连续 3 次」——与事实相反。

`plugin.ts:249-253` 有一段注释专门说要消灭这种「说反话的降级」。Pi 侧仍在犯。

## Requirements

- **R1**：Pi 侧把当前 prompt 传到 `workflow.state` 的 params，
  使 `skip_keyword` 在 Pi 侧与 OpenCode 侧行为一致。
  若 Pi 侧无等价的事件缓存，需说明取值来源（不得传空串充数）。
- **R2**：Pi 侧补 `noteSuccess()`，在一次成功往返后清零 `failures`，
  语义与 `plugin.ts:276` 对齐。
- **R3**：修正 Pi 侧熔断告警文案，使其覆盖「启动失败**或超时未回**」两类故障。
- **R4**：**加测试钉住两侧桥接的关键行为一致**——这是本任务的核心判据。
  至少覆盖：熔断计数在成功后归零、连续失败达阈值进入冷却、
  超时算失败。断言点必须是**行为**，不是「代码里有这个函数」。
- **R5**：R4 的测试须能捕捉本次这类漂移：即「一侧有、一侧无」时红。
  若两侧 TS 无法在同一测试进程内加载，须说明如何达成等效覆盖
  （例：断言两侧源码的契约性字符串一致），并写明该手段的局限。

## 明确不做

- **不做两平台 TS 的结构合并**。`plugin.ts` 与 `extension.ts` 的桥接层有
  ~130 行重复，但合并需改资产布局（`.opencode/plugins/` 是单文件加载、
  `.pi/extensions/specrune/` 是目录式），成本与风险远高于本任务。
  重复的代价是「以后改要动两处」，**不是「行为会错」**——R4 的测试就是为这个代价兜底。
- 不改 Go 侧 `ShouldSkipBreadcrumb` 的匹配语义。
- 不动 Pi 侧独有的 ~940 行 subagent 运输层（`extension.ts:299-822`），
  OpenCode 侧无对应实现，不在漂移范围内。

## Acceptance Criteria

- [ ] Pi 侧 `skip_keyword` 实测生效：prompt 含关键字时不注入面包屑
- [ ] Pi 侧熔断计数在一次成功往返后归零（断言计数本身，非「有函数」）
- [ ] 连续 3 次失败进入冷却、且告警文案覆盖超时这一类
- [ ] R4 的测试覆盖熔断三态（成功归零 / 未达阈值 / 达阈值冷却）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空
- [ ] 未改动两平台 TS 的文件布局（未新增/移动 `.opencode/` 或 `.pi/` 下的文件）

## Notes

- 证据行号以本任务创建时的工作区为准，动手前重新 `rg` 核一遍——
  `spec/index.md` 第一节要求「从前一轮继承的引用假定已陈旧」。
- 相关 spec：`ipc-protocol.md` §7（微缓存上限分侧写、熔断参数）、
  `injection-chain.md`（`[workflow-state:*]` 推导与渲染）、
  `logging-guidelines.md`（降级必须可观测）。
- 相关疑似缺陷已记在 `spec/backend/index.md` 的降级契约条目里，
  修复后应更新该表的指向。
