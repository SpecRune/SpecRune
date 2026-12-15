# 资源读线从卡片左边出

## Goal

资源卡摆在步骤右边时，读线不再绕到整列卡片外面、贴着卡缝走：从卡片**左边**出去，直接穿两列之间的空当到步骤左边——一眼看得出哪张卡连到哪一步。

## Confirmed Facts

- 用户截图（`oMLX-Steering 控制台 app`，4 步全完成）：`任务 PRD` / `设计文档` / `实施计划` 三张卡**看起来没有连线**，
  只有 `审查报告`（写在 2.2 右边、直接横连）有线。
- 数据层完全正常：4 条资源边都在（prd/design/implement → 2.1 读，2.2 → review 写），
  `takenEdges` 里读边**都是 taken**（不是淡出/聚光问题）。
- 根因在**路由**：`routeFileLink` 对 `read` 固定返回 `file: 'out'`（卡片**右边**）。
  资源在右、步骤在左时，线必须从卡片右边出发绕到整列外面（实测 x=824）再折回左侧，
  横段紧贴卡片之间的窄缝（y 在卡片间隙），三条读线还在右侧竖段重叠 → 看起来像「没连上」。
- 实测折点（修复前）：`prd→2.1: [[810,190],[824,190],[824,330],[94,330],[94,344]]`（绕整列外侧）。

## Requirements

1. `routeFileLink` 的 `read`：资源在步骤**右边**（`file.x > step.x + step.w`）时，`file` 句柄用 **`outLeft`**（卡片左侧的 source 句柄）；
   其余情况仍是 `out`。
2. 修复后读线起点在卡片左边缘（x=520），直接向左穿两列之间的空当，不再绕外侧。
3. 测试：`routeFileLink` 的「资源在右」用例断言 `file: 'outLeft'`；「资源在左」仍是 `out`。

## Acceptance Criteria

- [ ] 资源在步骤右边时，`routeFileLink('read', …)` 返回 `file: 'outLeft'`。
- [ ] 资源在步骤左边时仍是 `file: 'out'`（不回归）。
- [ ] 真实投影（`12-04-omlx-steer-console`）的 3 条读线折点起点在卡片左边缘、横段落在两列空当里（不再 x>卡片右边）。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `client/model/route.ts` 的 `routeFileLink`
- 测试

## Out of Scope

- 写线（步骤 → 资源）本来就是从步骤右边进卡片左边，没问题
- 总线（资源在步骤上方）另有一套走法，不受影响
