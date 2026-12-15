# 设计：bash 的 cd 前缀

## 一、改动（`stepSignals.ts`）

```ts
export function effectiveCwd(command: string | null, base: string | undefined): string | undefined {
  if (command === null || base === undefined || base === '') return base
  let dir = base
  for (const raw of command.split(/&&|;|\n/u)) {
    const part = raw.trim()
    const m = /^cd\s+(?:"([^"]+)"|'([^']+)'|([^\s;|&]+))/u.exec(part)
    if (m === null) break                    // 草一段不是 cd：后续都在这个 dir 下执行
    dir = isAbsolute(target) ? target : resolve(dir, target)
  }
  return dir
}
```

调用处（`collectStepSignals` 的 bash 分支）：
```ts
const cmdCwd = effectiveCwd(commandText(event.data), log.cwd)
const step = fileStepOf(path, taskDir, cmdCwd)
... else if (!isTaskDoc(path, cmdCwd)) hadWork = true
```

## 二、为什么只认开头的连续 `cd`

实际会话的形态是 `cd <目录>` 换行或 `&&`，后面跟一串都在这目录里跑的命令。
中途 `cd` 的情况极少，且要完整模拟 shell 状态机（子 shell、括号）不划算。开头连续的 `cd` 已经覆盖绝大多数。

## 三、兼容与回滚

- `write`/`edit` 的绝对 `file_path` 不受影响（`effectiveCwd` 不改变绝对路径的解析）。
- 没有 `cd` 的命令 → 等于 `log.cwd`，行为不变。
- 回滚：调用处改回 `log.cwd`。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 开头连续 `cd` 求有效目录 | 覆盖主流写法、实现小 |
| B | 完整 shell 解析 | 过度工程 |
| C | 要求 Agent 一律用绝对路径 | 改不了历史会话，也管不住写命令的人 |

选 **A**。

## 四、决策摘要

- **选择**：方案 A。
- **原因**：`cd <任务目录> + cat > prd.md` 是会话里的主流写法，不处理就永久丢 1.1。
- **代价/权衡**：中段 `cd` 不认（已知边界，写进 Out of Scope）。
- **影响范围**：`stepSignals.ts`、`workflowSteps.ts`（再导出）、测试。
- **重新评估条件**：出现大量中段 `cd` 的会话时再考虑完整解析。
