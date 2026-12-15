# 实施：派生实例时间契约与不变量测试

> 定案见 design.md：方案 A。

## 第 1 步：spec 契约

- [x] `.specrune/spec/plugins/workflow-lite-bridge.md` 新增「派生实例的时间契约」一节（六字段职责表、来源优先级、四条不变量、唯一裁决点、系统扩展）。

## 第 2 步：不变量测试

- [x] `tests/host/specruneTask.spec.ts`：`expectInvariants(nodes, ids, { label, min, max })` 助手（单调 / 首尾相接 / 区间非负 / 有界 + 不丢时间）。
- [x] 病态输入清单（8 种）：乱序、倒回、首步串错、缺时间、同刻、回环、单步、全空（前 7 走 `it.each`，全空单独用例）。
- [x] 每种输入调一次助手；另加「全空不带 at」专门用例。

## 第 3 步：check guideline

- [x] 变异纪律写进 bridge spec 的时间契约节（quality-guidelines 是 Go 规范，不适用 JS 侧）。

## 第 4 步：验证

```bash
cd /Users/dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

变体验证：删 `own <= nextOwn` 或 `own >= cursor` → 不变量测试必须红。

## 回滚

- 删新增用例与 spec 段落。
