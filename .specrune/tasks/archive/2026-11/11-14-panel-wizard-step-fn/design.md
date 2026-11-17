# 设计：向导链装配修复

## 架构与边界

`plugins/dsh/panel/lib/client.js` 是 DSH 面板的浏览器半侧，向导是一个局部 `Wizard` 组件：

- `steps(init, extra)` 拼步骤数组（`init` 单对象 + 勾选平台产生的 `hostSteps()` + `extra`）
- `chain(steps)` 顺序执行：`step.fn(d)` → 失败即停 → 成功则用 `r.dir` 推进落点 `d` → 全 `aux` 链只重新检测，否则进完成态

崩溃来自「步骤数组的形状」而不是任何一步步动作，所以修复点应落在**装配边界**，不要在每个步骤函数内部加防御（那会把类型错误摊进业务逻辑）。

## 数据流与契约

现契约（需要统一成一种）：

| 位置 | 现状 | 问题 |
|---|---|---|
| `steps(init, extra)` | 首参单个对象 | clone/create 传数组 |
| 步骤落点 | `chain` 读 `r.dir`（路由返回值） | 步骤对象写的是 `nextDir()`，无人消费 |
| clone 路由返回 | `{exitCode, out, err}` | 无 `dir`，前端只能猜目录名 |
| create 路由返回 | 需核查是否带 `dir` | 未核，实施时确认 |

目标契约（推荐）：

```
步骤对象 = { name, fn(d) -> routeJSON, dir?() -> string|undefined, aux? }
chain 推进落点 = step.dir?.() ?? r.dir
路由返回 = { ok?, dir?, out?, err?, ... }
```

理由：`dir()` 让「落点由前端算」的步骤（create 用 `join(parent, projName)`、clone 用真实结果）各自表达，`r.dir` 让「落点由后端知道」的步骤直接返回，两者不冲突且有明确优先级（步骤自报 > 路由返回）。

## 兼容与迁移

- local tab 的 `steps(localInit(), [reg()])` 保持可用：改 `steps` 内部归一化（`Array.isArray(init) ? init : [init]`）会让两种调用都成立，但**这会把 bug 藏起来**。所以推荐改调用点 + 让 `steps` 对数组入参**显式报错**（`throw new Error("steps() 首参必须是单个步骤对象")`），一次性地把错误暴露在开发期。
- 落点契约两种形态并存期间，删掉 `nextDir` 或改名为被消费的 `dir()`，仓库里不留半截契约。
- 不改 local/import 两条链的既有形态。

## 备选方案

- **A. 只改两个调用点（最小改动）**：一行 `steps([...], [reg()])` → `steps({...}, [...init2, reg()])`。修掉崩溃，但 `nextDir` 仍是死契约、clone 落点仍然猜。→ 只能算半个修复。
- **B. 改调用点 + 统一落点契约 + clone 路由返回真实 dir（采用）**：一次把「崩」和「落错目录」都解决；代价是动一行后端路由。
- **C. 只改 `steps` 让它自动展平数组**：崩溃立刻消失，但把「首参到底该传什么」彻底模糊化，下次还会有人传错别的形状。→ 否决。
- **D. 重构整个向导为声明式状态机**：治本但这处 bug 不值一次重构，且 panel 无测试网，风险大于收益。→ 否决，留作将来。

## 风险与回滚

- 风险 1：`clone` 路由加 `dir` 字段可能影响其它调用方（先 `grep cloneProject` 确认只有向导用）。
- 风险 2：`rev-parse --show-toplevel` 在 clone 到已存在目录、bare 仓库、子目录 clone 时行为不同，需按实际结果兜底（失败时回退 `readdir` 差集或直接报错）。
- 风险 3：panel 无测试基建，新测试要做成**从 client.js 抽纯函数**再测，避免引入 jsdom。
- 回滚：`git revert` 本任务提交；改动集中在 client.js 的 chain/steps 与 index.js 的 clone 路由。
