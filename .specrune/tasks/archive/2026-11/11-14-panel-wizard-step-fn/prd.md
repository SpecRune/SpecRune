# 向导 clone/create 链 `step.fn is not a function`

## Goal

修复「添加项目」向导里 **Clone URL** 与 **新建项目** 两个 tab 点执行按钮必崩（控制台 `step.fn is not a function`）的问题，并把连带暴露的「步骤落点契约不一致」一并修掉，补上能挡住同类回归的最小测试。

## Confirmed Facts

- **主因：`steps()` 首参类型错配。** `plugins/dsh/panel/lib/client.js:2150`
  ```js
  const steps = (init, extra = []) => [init, ...hostSteps(), ...extra].filter(Boolean);
  ```
  签名是「单个步骤对象 + 数组」。而 clone / create 两处传的是**数组**：
  - `client.js:2206-2209`（Clone 并初始化）`chain(steps([ {Clone 仓库}, {初始化 SpecRune} ], [reg()]))`
  - `client.js:2212-2215`（创建并初始化）`chain(steps([ {创建项目目录}, {初始化} ], [reg()]))`
  展开结果第一个元素是数组：`[[步骤,步骤], ...hostSteps, reg]`。
- **崩溃点：** `client.js:2047` 的 `const r = (await step.fn(d)) || {};` —— 数组没有 `.fn`，抛 `step.fn is not a function`，被 `chain` 的 catch（`:2075` 附近）接住，向导停在错误态。
- **为什么只有这两个 tab 坏：** local 路径传的是单个对象 `steps(localInit(), [reg()])`（`client.js:2202`），所以一直正常；因此该 bug 在 2026-11-09 引入后长期未暴露。
- **引入点：** `git log -S 'const steps = (init, extra = [])'` → `884cae63`（11-09「feat(dsh): 向导四平台项目级装配与 init 后版本自动对齐」）。该提交里就是 `steps([...], [reg()])` 的调用形态，即**从引入起 clone/create 就是坏的**，不是后续回归，也不是 DSH 升级引起。
- **连带问题 1：`nextDir` 契约没人读。** clone 步骤对象写了 `nextDir: () => cloneDirOf()`（`client.js:2207`），但 `chain` 只认 `r.dir`（`client.js:2056` 的 `if (typeof r.dir === "string" && r.dir) d = r.dir;`），`nextDir` 从头到尾没有消费方。
- **连带问题 2：clone 路由不返回落点。** `plugins/dsh/panel/lib/index.js:1205-1216` 只回 `{ exitCode, out, err }`，没有 `dir`。于是即使把嵌套修好，下一步 `init` 拿到的 `d` 仍是进入 `chain` 时算的 `cloneDirOf()`（按 URL 尾段推断目录名），**仓库名与 URL 尾段不一致时（如 `git clone ... foo` 之外的别名、或 URL 带查询串）会 init 到错的目录**。
- **无测试覆盖：** `plugins/dsh/test/` 现有 5 个测试文件（disable / goal-host-contract / install / package / volatile-context）都不覆盖 panel 的 `chain`/`steps`，所以这类纯前端装配错误没有任何拦截。
- 面板代码是**已发布插件**的用户可见路径（侧栏 插件 → 添加项目 → Clone URL/新建项目），影响面是真实用户。

## Requirements

- R1：`steps()` 的调用点改为与其签名一致（传单个步骤对象，其余步骤放 `extra`），或把 `steps` 改成接受数组——**二选一，但要统一，不留下两种形态**。
- R2：步骤「算出落点」的契约统一成一种：要么 `chain` 支持 `step.dir()` / `step.nextDir()` 之类的函数式落点，要么 clone/create 路由返回 `dir` 并由 `chain` 读取 `r.dir`。不允许再出现「写了 nextDir 但没人读」的状态。
- R3：clone 的落点必须来自**事实**而不是猜测：推荐 clone 路由跑完后返回真实目录（如 `git -C <parent> rev-parse --show-toplevel`，或 clone 后 `readdir` 校验唯一新目录），前端据此 init；至少要在 `d` 与磁盘不一致时给出明确错误而不是静默 init 到错目录。
- R4：给 `chain` / `steps` 的装配逻辑留下可测的最小单元（把纯计算部分抽成导出函数），并有测试覆盖「数组误传会被挡住或自动展平」与「落点传递正确」。
- R5：不改动 local tab 的现有正确行为；不改向导的 UI 形态与文案。

## 验收标准

- [x] Clone URL tab 点「Clone 并初始化」不再抛 `step.fn is not a function`；正常 URL 能依次跑完 clone → init → 登记，并落到真实 clone 出来的目录。 — 证据：clone 调用点改单对象 `steps({Clone 仓库}, [初始化, reg()])`（client.js）；`buildSteps` 对数组 throw；真 git E2E（clone 到 my-alias-dir → rev-parse 得真实根）见会话记录/本地实测（review Round 1/2 无 E2E 记录）。
- [x] 新建项目 tab 点「创建并初始化」同样不崩，create → init → 登记 全链通过。 — 证据：create 调用点改单对象 `steps({创建项目目录}, [初始化, reg()])`（client.js）；create 路由返回 `{ok:true, dir}`（index.js）。
- [x] 步骤落点契约只剩一种（`chain` 与步骤定义两侧一致），`nextDir` 要么被真正消费、要么删除；仓库内 `grep nextDir` 不再有「写了没人读」的残留。 — 证据：`nextDir` 已删，`advanceDir` 统一推进；`grep -rn nextDir plugins/dsh/panel/lib` 无命中（exit 1）。
- [x] clone 落点取自实际磁盘结果（路由返回 dir 或前端校验），URL 尾段与仓库名不一致时不会 init 到错目录；不可判定时给出可读错误。 — 证据：clone 路由 readdir 前后差集 + `git rev-parse --show-toplevel`；多/零新增 → 500 可读错误（index.js）；真 git E2E（别名目录落点正确）见会话记录/本地实测（review Round 1 无 E2E 记录）。
- [x] 新增测试覆盖 `steps`/`chain` 的装配与落点传递（含数组误传场景），且在改坏 `steps` 调用形态时会失败。 — 证据：`plugins/dsh/test/wizard-chain.test.mjs` 12 条全绿；Round 1 变异测试（改回数组形态 → 源码守卫转红）。
- [x] local tab 的「初始化并加入」「加入清单」「导入并加入」行为不变（有测试或手工核对记录）。 — 证据：diff 未触碰 local 三按钮，`steps(localInit(), [reg()])` 单对象形态保留；`npm --prefix plugins/dsh test` 180 全绿。

## Deliverables

- `plugins/dsh/panel/lib/client.js`：`chain` / `steps` / clone、create 两个 tab 的调用点
- `plugins/dsh/panel/lib/index.js`：clone 路由返回真实落点（若采用 R3 方案）
- 新增面板装配测试（`plugins/dsh/test/` 下）

## Out of Scope

- 不改向导 UI 布局、文案、平台勾选区。
- 不改 local / import Trellis 两条已正确的链。
- 不做 panel 整体的测试体系重构（只补这一处装配逻辑的最小覆盖）。

## Open Questions

- R3 取哪条路：clone 路由 `rev-parse --show-toplevel`（准，但要处理 bare/子目录），还是 clone 前后 `readdir` 差集（通用，但要处理已存在的同名目录）？实施时按实际代码择一，并在任务 design.md 里记下理由。
