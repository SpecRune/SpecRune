# 实施：SpecRune 步骤库分类与示例修正

> 定案见 design.md：方案 A（`PRESET_GROUPS` 按 id 分组、复用通用预设）；1.1 → `explore`。

## 第 0 步：验证前提

- [ ] `PRESETS` 结构、`Library.tsx` 的 `SECTIONS` 与渲染逻辑。
- [ ] `deriveGraph.ts` 的 `SPECRUNE_STEP_PRESETS`（1.1 当前映射 `scan`）。
- [ ] `KIND_LOOK`/`presetAppearance` 与 i18n 预设文案结构。

## 第 1 步：`explore` 预设

- [ ] `PRESETS` 追加 `explore`（label/desc/prompt/rule/output）。
- [ ] `i18n/library.ts` 补中英文案。
- [ ] `KIND_LOOK` 补 `explore: { icon: 'checklist', color: 'blue' }`。

## 第 2 步：分组定义

- [ ] `library.ts` 新增 `PRESET_GROUPS`（common 5 / specrune 14）。
- [ ] `PRESETS` 保持扁平（唯一 id）。

## 第 3 步：步骤库渲染

- [ ] `Library.tsx` 的 `Section` 加 `'specrune'`，顺序 basic → common → specrune → custom。
- [ ] 「常用步骤」节只渲染 `common` 组；新增「SpecRune 步骤」节渲染 `specrune` 组（可折叠、计数）。
- [ ] 折叠状态兼容新增 section。

## 第 4 步：映射与示例同步

- [ ] `deriveGraph.ts` 的 `SPECRUNE_STEP_PRESETS`：1.1 `scan → explore`。
- [ ] SpecRune 示例（`specruneStarterGraph`）14 步用 SpecRune 组预设，1.1 为「需求探索」。

## 第 5 步：i18n

- [ ] 分组标题「SpecRune 步骤」/「SpecRune steps」。
- [ ] `explore` 的 label/desc/prompt/rule 中英文案。

## 第 6 步：测试

- [ ] 分组测试：`PRESET_GROUPS` 两组、id 都存在、specrune 14 项。
- [ ] 步骤库渲染测试（如现有 Library 测试可覆盖）：两组标题与计数。
- [ ] 映射测试：`SPECRUNE_STEP_PRESETS['1.1'] === 'explore'`；SpecRune 示例 1.1 节点 label「需求探索」。
- [ ] 派生图测试：1.1 节点 label 更新。

## 第 7 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。既有失败不计入本任务。

## 回滚

- client/shared 层改动可独立回退；映射回到 `scan`。
