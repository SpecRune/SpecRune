# 04 — (b) delegated 中性块的接缝（RQ4）

结论先行：新状态字符串（如 `delegated`）在用户既有 workflow.md 缺块时**不空、不崩**
——落 `genericBreadcrumbBody` 通用兜底，但那句话对「宣告角色」毫无作用。⇒ (b)
**必须带 Go 内建兜底文案**（按状态特化），模板迁移只覆盖新装/接受还原的安装，
不是可靠到达路径。

## 1. 缺块行为链（RQ4-1 的决定性问答）

面包屑构造链：`localWorkflowState`（`core/internal/cli/context.go:336-372`）→
`DeriveWorkflowStatus`（`workflow.go:320-331`）→ `BuildBreadcrumb`（`workflow.go:384-419`）。

`workflow.md` 里没有 `[workflow-state:delegated]` 块时：

1. `StateBlockText("delegated")` 遍历 `findStateBlocks` 找不到 → 返回 `""`
   （`workflow.go:161-168`）；
2. `BuildBreadcrumb` 里 `strings.TrimSpace(body) == ""` 且 key == status（无 inline
   变体回退可走）→ `body = genericBreadcrumbBody`
   （`workflow.go:390-396`；常量在 `:348-353`："Refer to workflow.md for current step."）；
3. 产出：

```
<workflow-state>
Status: delegated
Refer to workflow.md for current step.
</workflow-state>
```

即：**头部正确、正文无效**。不是空块（`block` 非空，插件不会把它当 skipped 丢弃，
`plugin.ts:444-449`），也不是崩溃——但「Refer to workflow.md」对一个被禁止建任务的
子代理是零信息。另注意 `workflow.md` 文件整体缺失时退化更彻底：纯状态标记
`[workflow-state:delegated]`（`context.go:351-359`）。

⇒ **迁移/兜底结论：(b) 必须内建兜底**。落点建议在 Go 侧加一个 delegated 专用兜底
常量（与 `genericBreadcrumbBody` 同级），缺块时用它替代通用文案；这样不依赖任何
用户文件状态，与「上游刻意让降级可见」的哲学不冲突（delegated 的兜底文案本身就是
角色宣告，不是掩盖）。

## 2. 新块要加的每一处（RQ4-2 清单）

| # | 位置 | 动作 | 锚点 |
|---|---|---|---|
| 1 | Go 状态常量 | `StatusDelegated = "delegated"` 加进 `DerivedStatuses` 常量组 | `workflow.go:291-300` |
| 2 | RPC 参数 | `workflow.state` params 加可选字段（如 `role`/`forceStatus`）；缺省 = 现行为 | `hookserve.go:173-188`、`context.go:336`（`localWorkflowState` 签名） |
| 3 | Go 内建兜底 | delegated 专用正文常量；`BuildBreadcrumb` 或 `localWorkflowState` 在状态为 delegated 且缺块时使用 | `workflow.go:348-353`、`:394-396` |
| 4 | native 模板 | 加 `[workflow-state:delegated]` 块（新装用户直接有） | `scaffold.go` `DefaultWorkflowMD()`，no_task 块在 `:252-259` |
| 5 | tdd 模板 | 同上 | `workflowtemplates.go:118-124` |
| 6 | 安装副本 | 本仓库 `.trellis/workflow.md`（开发自用实例）随模板更新 | `:114-118` 现有 no_task 块 |
| 7 | no_task 文案 | **一字不动**（§31 `--slug` 示例在三处 no_task 块内） | `scaffold.go:256`、`workflowtemplates.go:121`、`.trellis/workflow.md:116` |
| 8 | 插件侧判定 | parentID 判据成立时传 role 参数（见 01 §5） | `plugin.ts:397-468` |

## 3. 机制辨析（design 需要的三个确认点）

- **判定放 TS 侧不违反「单实现」**（§4.3-5「TS 侧不含任何业务逻辑」）：TS 侧只做
  「parentID 有无」的事实判定并**显式传参**，与它今天传 `contextKey` 同构；任务
  生命周期语义（delegated 该写什么）仍在 Go/模板侧。
- **`BuildBreadcrumb` 头部形态天然正确**：delegated 不带 TaskID，header 走
  `Status: delegated` 分支而非 `Task: …`（`workflow.go:406-409`）。
- **平台过滤透传**：delegated 块正文无需平台标记——无标记文本原样通过
  `FilterPlatform`（活体实证：no_task 块同样无标记、原文逐字到达）；
  `ShouldSkipBreadcrumb`（`no-trellis` 关键字）对 delegated 照常生效，属预期。

## 4. 模板到达路径（为什么内建兜底不可省）

`.template-hashes.json` 机制（`workflowtemplates.go:9-13` 头注）：模板写入磁盘后
登记哈希；`update` 只还原**未被用户改动**的文件，用户改过的工作流不动。⇒ 对存量
安装，模板里的新 delegated 块有三条命运：新装（有）、未改过（update/upgrade 后有）、
改过（永远没有）——第三类用户只有 Go 内建兜底能覆盖。tdd 变体写入后哈希条目被
移除（`:12-13`），同样不会被 update 自动补块。

## 5. (b) 的残留设计裁量（不预设，留给 design）

volatile SESSION CONTEXT 块对子会话仍会显示 `CURRENT TASK: (none)` +
`ACTIVE TASKS`（见 01 附录 A）。delegated 面包屑为这组口径提供了「所指」（角色
声明：任务上下文在 curated prompt、生命周期操作不归你管），按 PRD R1 的措辞
（「无所指」才算矛盾）已可自洽；若 design 想更进一步（子会话 volatile 改传父键 /
抑制 CURRENT TASK 段），是增量优化而非 (b) 的前提。
