# 设计：步骤事件时间按顺序校验

## 一、改动（`specruneTask.ts` 的 `timesOf`）

**按步骤顺序预计算**（不是每步独立判断——一步的合法性依赖前一步）：

```ts
const times = []
let cursor                       // 前一步的有效时间
for (index of 步骤) {
  const own = steps[index].at
  const nextOwn = nearestAt(index + 1, 1)     // 后面最近有时间的步骤
  const ok = own !== undefined
    && (cursor === undefined || own >= cursor)   // 不倒回
    && (nextOwn === undefined || own <= nextOwn) // 不越过后面
  const at = ok ? own : (cursor ?? nextOwn)      // 无效 → 停在前一步；第一步退到后面最近的
  if (at === undefined) { times.push({}); continue }
  times.push({ at, from: cursor ?? at })
  cursor = at
}
```

- **两个方向都要校验**：只看「不越过后面」会漏掉「后面的步骤时间早于前面」（图 2/4 的 3.3）；
  只靠「前面有效时间」会漏掉「晚于后面」（1.1@07:48 那种串错）。
- 无效步骤退到**前一步的有效时间**（零宽）——不能拿 `nearestAt(-1)`，那会拿到另一个无效步骤的时间
  （2.2 用了 2.1 的错时间，图上顺序还是乱的）。
- 第一步没有 cursor：退到后面最近的（仍零宽，不编区间）。
- 合并原来的 `inferred` 专门分支（推断步骤天然没有 `at`，走「零宽」那条）。

## 二、为什么在客户端（timesOf）而不是在扫描层

- 扫描层（`readTriggeredSteps`）拿不到「步骤顺序」这个信息，它只按事件流收集。
- `timesOf` 有完整步骤序列，单调性在这里判断最直接。
- 扫描层仍保留 `requireScoped`（完全认不出就不扫），单调校验是**第二道防线**。

## 三、兼容与回滚

- 正常顺序的数据完全不受影响（`own <= nextAt` 通过）。
- 回滚：删单调校验，恢复「后面最近」兜底。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | `timesOf` 单调校验 + 无时间零宽 | 简单、通用、直接修用户看到的长条 |
| B | `readTriggeredSteps` 用 `taskEndBoundary` 作上界 | 根因层，但「不带 taskRef 的命令」仍漏 |
| C | 改 `taskEndBoundary` 的识别条件 | 同上，且有误伤风险 |

选 **A**；B/C 可作为后续加固。

## 四、决策摘要

- **选择**：方案 A。
- **原因**：时间乱序是可观测的强信号（一步不可能比它后面还晚）；在 `timesOf` 判断成本最低。
- **代价/权衡**：如果真实工作流有「回环」（2.3 → 2.1 回到前面），2.1 的时间可能晚于 2.3 —— 那种情况下 2.1 会被当成无时间。已知取舍：回环步骤的条会变零宽，但不会画出假的长条。
- **影响范围**：`specruneTask.ts`、测试。
- **重新评估条件**：出现真实回环需要保留区间时，改成「按轮次比较」。
