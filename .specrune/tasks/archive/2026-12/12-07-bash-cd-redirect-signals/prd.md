# bash 的 cd 前缀让重定向相对路径丢失步骤信号

## Goal

会话里常见的 `cd <任务目录>` + `cat > prd.md`（换行或 `&&`/`;` 分隔）能被正确识别为任务文件写入——`1.1` 不再丢。

## Confirmed Facts

- 用户质疑「`specrune task create` 不就是在 1.0 时产生 prd？」，追问后查实：
  `12-05-console-bind-host` 的会话里**确实写了 prd.md**：
  ```
  cd .../.specrune/tasks/12-05-console-bind-host
  cat > prd.md <<'EOF'
  # 控制台 server 跟随 oMLX 的监听地址
  ...
  ```
- 但 `readTriggeredSteps` 只返回 `1.0,1.4,2.1,2.2`，**缺 1.1**。
- 根因：`writtenPaths` 从 bash 命令里取到重定向目标 `prd.md`（相对路径），
  调用处用**会话 cwd**（`解锁deepseek/`）归一 → `解锁deepseek/prd.md`，与 `taskDir/prd.md` 不等 → 1.1 丢失。
  命令开头的 `cd <任务目录>` 没有被跟踪。
- 对照：同一会话里 `review.md` 是用**相对会话根**的路径写的（`cat > .specrune/tasks/12-05-…/review.md`），所以 2.2 能认出。

## Requirements

1. 新增 `effectiveCwd(command, baseCwd)`：按命令**开头**连续的 `cd <dir>`（`&&` / `;` / 换行分隔）求写入时的工作目录。
2. `collectStepSignals` 里 bash 重定向的路径用 `effectiveCwd` 归一（`fileStepOf` 与 `isTaskDoc` 都用它）。
3. `write/edit` 的 `file_path` 是绝对路径，不受影响。

## Acceptance Criteria

- [ ] `cd /abs/task && cat > prd.md`、`cd /abs/task\ncat > prd.md`、`cd rel; cat > prd.md` 三种都解析到 `<task>/prd.md`。
- [ ] 没有 `cd` 时仍用会话 cwd（不回归）。
- [ ] `collectStepSignals` 对 `cd <任务目录>\ncat > prd.md` 产出 `1.1`。
- [ ] 真实数据：`12-05-console-bind-host` 的 `readTriggeredSteps` 含 `1.1`。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `stepSignals.ts` 的 `effectiveCwd` + 调用处
- 测试

## Out of Scope

- `cd` 出现在命令**中段**（`echo x && cd y && cat > f`）的复杂情况：只处理开头的连续 `cd`（覆盖实际会话里 `cd <目标> && 后续命令` 的常见写法）。
