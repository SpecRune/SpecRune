# 归档任务的步骤信号按目录名兜底

## Goal

归档任务的派生图不再缺步骤、资源卡不再孤立：`fileStepOf` 在精确路径对不上时，按**任务目录名**兜底识别（活跃路径 ↔ 归档路径）。

## Confirmed Facts

- 用户截图「移除独立 server，改为纯看板」：步骤只有 `1.0 / 1.4 / 2.1`，**缺 1.1 需求探索、2.2 审查**；
  `任务 PRD`、`设计文档` 卡只有读边（2.1 读），`审查报告` 卡**完全孤立**（没有一条线）。
- 实测：该任务已归档 —— `taskDir = …/.specrune/tasks/archive/2026-12/12-06-remove-own-server`，
  而 `prd.md` / `review.md` 都在那个归档目录里**存在**（文件没丢）。
- 但投影里 `steps` 只有 `1.0,1.4,2.1`，且 `readTriggeredSteps` 现在重算**也只返回这三个**。
- 根因：`fileStepOf(path, taskDir)` 用 `full === resolve(taskDir, 'review.md')` **精确比较**。
  会话里记录的写入路径是**归档前**的 `.specrune/tasks/12-06-remove-own-server/review.md`，
  与归档后的 `taskDir` 拼出来的路径**不相等** → 2.2 / 1.1 / 1.3 / 3.2 这些**文件类信号全部丢**。
- 直接验证：`fileStepOf('…/tasks/12-06-remove-own-server/review.md', '…/tasks/archive/2026-12/12-06-remove-own-server')` → **null**。

## Requirements

1. `fileStepOf` 在精确比较失败后，按**任务目录名**兜底：路径以 `<sep><taskDir 的 basename><sep><文件名>` 结尾
   且落在 `.specrune/tasks/` 下 → 认作该任务的文件。
2. 覆盖 4 个文件信号：`prd.md`(1.1)、`implement.jsonl`/`check.jsonl`(1.3)、`review.md`(2.2)、spec 根(3.2 不变)。
3. 测试：归档 taskDir + 活跃路径写入 → 正确识别；不相关目录的同名文件不误判。

## Acceptance Criteria

- [ ] 归档任务（活跃路径写入 + 归档 taskDir）能识别出 `prd.md→1.1`、`review.md→2.2`、`implement.jsonl→1.3`。
- [ ] 非任务目录（别的项目、随机目录）下的 `prd.md` 不误判成步骤信号。
- [ ] 同一任务的活跃路径（taskDir 就是活跃目录）行为不变。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `stepSignals.ts` 的 `fileStepOf`
- 测试

## Out of Scope

- 已经丢失的历史投影（其 steps 已固化；重算能补回来是因为信号修好了，但 `version: 2` 的投影不会自动重算——
  用户重新打开图或任务被 ensure 时会用新逻辑）
- `taskDir` 本身怎么来（follow 扫描已正确处理归档回退）
