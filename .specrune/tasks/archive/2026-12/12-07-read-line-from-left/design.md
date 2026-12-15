# 设计：资源读线从卡片左边出

## 一、改动

`src/client/model/route.ts` 的 `routeFileLink`：

```ts
if (kind === 'read') {
  const fileRight = file.x > step.x + step.w
  return { step: below ? 'read' : 'readTop', file: fileRight ? 'outLeft' : 'out' }
}
```

- `file: 'outLeft'` = 卡片**左侧的出点**（`FILE_SPOTS.outLeft` = `{side:'left', at:0.3}`，**source 型**）；
- 资源在左（`file.x + file.w <= step.x`）时仍 `out`（右边缘，朝步骤方向）——原行为不变。

## 二、为什么不是「改布局」或「改线路绕行」

- 布局由用户/自动布局决定，不该为线路妥协；两侧列本来就该用中间的 250px 空当连线。
- 改 `orthoRoute` 的走廊选择风险大（影响写线与流程线）。

## 三、兼容与回滚

- 只有「读 + 资源在右」这一种组合变化；写线、资源在左的读线、总线都不受影响。
- 回滚：`file: fileRight ? 'outLeft' : 'out'` 改回 `'out'`。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 读线从卡片左边出 | 一行改动、线路短且直观 |
| B | 改 orthoRoute 寻路 | 影响面大、风险高 |
| C | 布局把资源摆到步骤上方（走总线） | 改变用户布局习惯 |

选 **A**。

## 四、决策摘要

- **选择**：方案 A。
- **原因**：读线的自然方向就是「卡片 → 步骤」，卡片在右时左边离步骤最近。
- **代价/权衡**：卡片左侧新增一个 source 型出点（`outLeft`），与写线的终点 `in`（target 型）分开，read 30% / write 50% 不重叠。
- **影响范围**：`client/model/route.ts`、`tests/client/route.spec.ts`。
- **重新评估条件**：资源卡改成竖排布局时再看。
