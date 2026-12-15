# 收敛 resolveSteps 单一入口 + 信号版本 + 快照测试

> 来源：`/specrune-break-loop` 复盘（2026-12-07）。六个「图里缺步骤」的 bug 是同一个结构缺陷的六种表现。

## Goal

把「派生图的步骤集合」收敛成**唯一**计算入口，并加上防退化机制，让这类 bug 不可能再重复。

## Confirmed Facts

- `steps` 在**四处**各自计算：`graph/load`、`restoreDerived`、`ensureDerived`、`plan/build`。
- 合并语义曾是「二选一」（有重算就丢投影）→ 实例只剩一步。
- 补步骤曾**追加到数组末尾** → 1.1 排最后、连错相邻链。
- 投影只有格式版本（1/2/3/4），**没有信号版本** → 识别逻辑改了旧缓存不失效。
- 53 个真实投影：28 个曾有缺口，全部靠产物证据补上。

## Requirements

1. **`resolveSteps(task, projection, session)` 单一入口**：四处调用点只传参，不许再各自 `mergeSteps`/`shownSteps`。
2. **并集语义内置**：投影 ∪ 重算 ∪ 产物证据，重算字段优先，结果按 `defs` 顺序。
3. **`signalsRev`**：投影写入时记信号版本；`signalsRev !== 当前` → stale（与格式版本独立）。
4. **快照测试**：对 53 个真实投影断言最终步骤集合 + 顺序（数据从 `~/.dsh/workflow-lite/projections` 读取，缺失时跳过）。
5. **图完整性自检**：`deriveDocument` 后校验步骤顺序单调、非单步图无孤立节点。

## Acceptance Criteria

- [ ] 四个调用点都改为 `resolveSteps`，全仓无第二处 steps 合并逻辑。
- [ ] 投影写 `signalsRev`；改识别逻辑只需提升该常量即可全量失效。
- [ ] 快照测试覆盖 53 个投影，任一退化即红。
- [ ] 自检对乱序/孤立图给出 warn。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `resolveSteps` 单一入口（4 处调用点收敛）
- `signalsRev`
- 快照测试 + 完整性自检
