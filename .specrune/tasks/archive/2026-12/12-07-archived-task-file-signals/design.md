# 设计：归档任务的步骤信号按目录名兜底

## 一、改动（`stepSignals.ts` 的 `fileStepOf`）

```ts
const task = resolve(taskDir)
const taskName = basename(task)
/** 同一任务归档后路径变了（活跃 → archive/<月>/）：按目录名兜底认。 */
const underTasks = (file: string): boolean =>
  full.endsWith(`${sep}${taskName}${sep}${file}`) &&
  full.split(sep).includes('.specrune') &&
  full.split(sep).includes('tasks')
```

判断顺序：
1. 精确匹配（原有）；
2. `byName('prd.md')` → 1.1；`byName('implement.jsonl'|'check.jsonl')` → 1.3；`byName('review.md')` → 2.2；
3. 其余逻辑不变（spec 根、源码 → 2.1）。

**防误判**：要求路径里同时有 `.specrune` 与 `tasks` 两个段，且文件名精确等于那四个之一——
别的项目的 `prd.md`（路径里没有 `.specrune/tasks/`）不会被误判。

## 二、为什么不用「改 taskDir」解决

`taskDir` 已经是归档路径（正确，读文件要用它）。问题在**会话里记录的写入路径是旧的**，
只能靠名字对应，不能靠改 taskDir。

## 三、兼容与回滚

- 活跃任务：精确匹配先命中，行为不变。
- 回滚：删 `byName` 兜底。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 精确优先 + 目录名兜底 | 修归档、不误伤活跃 |
| B | 统一按 basename 匹配 | 同名任务会串（不同月同名） |
| C | 归档时重写会话路径（不可能） | 会话是只读记录 |

选 **A**。

## 四、决策摘要

- **选择**：方案 A。
- **原因**：归档只是移动目录，文件身份没变；名字兜底是唯一可行方式，加 `.specrune`+`tasks` 双段约束防误判。
- **代价/权衡**：同名任务（跨月）理论上会混淆，但要求路径同时含 `.specrune`/`tasks` 已很窄。
- **影响范围**：`stepSignals.ts`、测试。
- **重新评估条件**：SpecRune 改变归档目录结构时同步。
