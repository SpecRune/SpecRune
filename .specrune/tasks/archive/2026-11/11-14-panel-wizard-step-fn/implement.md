# 实施：向导链装配修复

## 前置检查

- [x] 分支 `fix/panel-wizard-step-fn`，工作区干净。
- [x] `npm --prefix plugins/dsh test` 基线全绿（168 条）→ 现 180 条（含新增 12 条）。
- [x] `grep -rn 'cloneProject\|createProject' plugins/dsh/panel/lib` 确认只有向导（api 定义 client.js:81-82，调用点 client.js:2238/2246）用这两个 API。
- [ ] 手工复现：面板 → 添加项目 → Clone URL → 填 URL 与父目录 → 点「Clone 并初始化」，确认控制台 `step.fn is not a function`。**（未做：本会话无浏览器控制；用户已于 2026-11-14 在真实 GUI 复现仍报此错——见下「部署」问题）**

## 实施清单

- [x] **归一 steps 调用形态**：`client.js:2238`（clone）、`client.js:2246`（create）改成 `steps(首步骤对象, [中间步骤, reg()])`，与 `steps(init, extra)` 签名一致。
- [x] **让误用立刻暴露**：`buildSteps` 首参若 `Array.isArray(init)` 就 `throw` 明确错误（未静默展平）。
- [x] **统一落点契约**：`chain` 推进改为 `advanceDir(step, r, d)`（`step.dir()` > `r.dir` > 保持 `d`）；clone 步骤的 `nextDir` 已删除。
- [x] **clone 路由返回真实落点**：clone 成功后 readdir 前后差集 + `git rev-parse --show-toplevel`，多头/零可判定 → 500 错误（不猜）。
- [x] **create 路由核对**：`POST /specrune/project/create` 已返回 `{ok:true, dir: target}`，与 clone 同形状。
- [x] **抽纯函数**：`buildSteps`、`advanceDir` 抽成 `#region wizard-chain-pure`，测试用区间提取求值，不引入 jsdom。
- [x] **补测试**：`plugins/dsh/test/wizard-chain.test.mjs`（12 条，全绿）
  - 数组误传 → 抛明确错误（挡住回归）；
  - `steps(single, extra)` 的展开顺序正确（init → hostSteps → extra）；
  - 落点推进：`step.dir()` 优先于 `r.dir`，两者都无则保持原 `d`；
  - clone 落点与 URL 尾段不一致时以 `dir()`/`r.dir` 为准。
- [ ] **手工验证**：面板里 clone 真实小仓库确认全链、再验 create tab。**（未做：无浏览器；且修复尚未部署到 `~/.dsh/specrune/` 的运行时副本，见下）**
- [x] **回归核对**：local tab 三个按钮行为不变（`steps(localInit(),[reg()])` 单对象形态保留，180 测试全绿）。

## 验证命令

```bash
npm --prefix plugins/dsh test
node --test plugins/dsh/test/wizard-chain.test.mjs
node --check plugins/dsh/panel/lib/client.js
specrune specs --check
```

## 风险文件 / 回滚点

- `plugins/dsh/panel/lib/client.js`：`chain`（:2045-2080）、`steps`（:2150）、clone/create 两个 tab（:2204-2216）。
- `plugins/dsh/panel/lib/index.js`：clone 路由（:1205-1216），如需补 `dir` 还涉及 create 路由（:1217 起）。
- 回滚：`git revert`；改动只在这两个文件 + 新测试。

## 完成判据

面板 clone/create 两条链都能跑通且落到真实目录；`npm --prefix plugins/dsh test` 全绿（含新测试）；`grep nextDir plugins/dsh/panel/lib/client.js` 无死契约残留。
