# 实施：插入示例增加 SpecRune 流程

> 定案见 design.md：方案 A（示例注册表 + 下拉菜单）；SpecRune 示例图 14 步 + 4 资源 + 边。

## 第 0 步：验证前提

- [ ] `starterGraph(t)` 与 `presetData(preset, t)` 的结构（library.ts）。
- [ ] `Canvas.tsx` 的 `wl-starter` 按钮与 `WorkflowView.tsx` 的 `addGraph` 调用。
- [ ] 现有菜单/下拉组件（UI kit）可复用。

## 第 1 步：示例注册表

- [ ] `library.ts` 新增 `StarterExample` 与 `STARTERS`（default + specrune）。
- [ ] `starterGraph` 保留为默认示例，行为不变。

## 第 2 步：SpecRune 示例图

- [ ] 新增 `specruneStarterGraph(t)`：
  - 14 个步骤节点（id 1.0~3.4，预设 label/description/prompt + icon/color）；
  - 4 个资源节点（任务 PRD/设计文档/实施计划/审查报告，相对路径占位 + note）；
  - 步骤链 + 2.2→2.3(fail) + 2.2→3.2(pass) + 2.3→2.1 回环 + 资源读写边；
  - 坐标：步骤 x=80/y=80+index*132，资源 x=520/y=80+index*256。
- [ ] 节点 data 用 `presetData` + `presetAppearance`。

## 第 3 步：入口

- [ ] `Canvas.tsx` 的「插入示例流程」改为下拉菜单（两项），选中回调带示例 id。
- [ ] `WorkflowView.tsx` 按 id 调 `STARTERS.find(...).build(t)` 后 `addGraph`。

## 第 4 步：i18n

- [ ] `i18n/library.ts` 补 `starter.example.default` / `starter.example.specrune` 中英文案。
- [ ] 资源/节点文案复用现有 preset 文案，不新增重复。

## 第 5 步：测试

- [ ] `tests/client/library.spec.ts`：STARTERS 两项；SpecRune 示例 14 步、4 资源、边数量与分支/回环、坐标。
- [ ] 入口测试（如现有 Canvas 测试可覆盖）：选择 SpecRune 后插入对应图。

## 第 6 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。既有失败不计入本任务。

## 回滚

- client 层改动可独立回退；默认示例行为不变。
