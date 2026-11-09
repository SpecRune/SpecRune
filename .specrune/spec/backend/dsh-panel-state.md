# DSH 面板客户端状态契约

> 面板（`plugins/dsh/panel/lib/client.js`）是打进 DSH web 应用的 client 插件。
> 本文是它的 UI 状态持久化与挂载语义的实现契约，来源是 11-08/11-09
> 「面板状态记不住」六轮拉锯的复盘（决策依据见该任务执行记录与 sessions）。

## 职责与边界 {#scope}

面板客户端状态分两类，持久化策略不同：

- **用户意图**（收起集合、宿主卡折叠、滚动位置）：必须跨「切换对话 →
  切回」存活——DSH 的 `main` 席位组件在切对话时整体卸载、切回时重新挂载，
  内存态必然清零，持久化是唯一活路。
- **数据缓存**（tasks、worktrees、真检结果）：挂载后重拉即可，不持久化。

## 存储介质：服务端文件，不用 localStorage {#server-side-storage}

DSH webview 的 `localStorage` 在会话切换时不保证落盘（11-08 实录：切对话
回来全丢）。面板 UI 状态一律走 `GET/POST /specrune/ui-state`，落到中立目录
state/ 下的 ui-state 状态文件（tmp + rename 原子写）。两条路由豁免 repo 守卫
（豁免必须按 `method + path` 精确匹配，见任务记录里的越权教训）。

读回必须禁缓存：服务端 `cache-control: no-store` + 客户端
`fetch(url, { cache: "no-store" })` 双保险，防内存缓存回放旧值。

## 水合闸必须是状态旗 {#hydrated-flag}

挂载时序：默认值 → fetch → apply（套用存档）→ 写 effect。写 effect 绝不能
在水合完成前落盘，否则初始默认值会覆盖存档。判据：

- **闸用 state（`hydrated`）不用 ref/consume-once 标记**：同一提交里 effect
  按声明顺序执行、闭包捕获的是本拍值——ref 标记是否已设取决于声明序，
  换个位置就漏（11-08 实录：hostsOpen 每次
  挂载被初始 true 覆盖）。`hydrated` 是 state 时，它的提交时序由 React
  保证，与声明顺序无关。
- apply 的 `setXxx(saved)` 与 `setHydrated(true)` 同拍，下一拍写 effect
  看到的已是存档值，写回同值无害。

## 预热只取数，不展开 {#warm-no-expand}

任何「进面板让内容立即可见」的预热逻辑只允许预取数据，不允许改用户意图
状态。11-09 实录：预热对每个项目调 `expandProject`，把水合回来的收起集合
清空还写回存档——这是「记不住」的最后真凶，且比持久化功能早出生，谁也
没想到它。新写预热时自查一句：**这个 effect 会不会动用户能手动改的状态？**

## 滚动位置：只在卸载时写 {#scroll-unmount-write}

scroll 事件的来源不可判定——用户滚轮、布局钳位（内容变矮浏览器夹回
scrollTop）、`scrollIntoView` 三者事件同貌。因此：

- **滚动期间不写盘**。scroll 事件只更新内存里的 `lastGood`，且须同时满足
  「1.5s 内有真实输入（wheel/touchmove/keydown）」与「scrollHeight 未收缩」
  ——前者排掉程序定位，后者排掉钳位（钳位只发生在容器变矮时）。
- **唯一落盘时机是组件卸载**（cleanup 写 `lastGood`，不写当前值——当前值
  可能已被钳到顶）。
- 还原（挂载后）：等内容长够（`scrollHeight - clientHeight >= 存档偏移`）
  再落位，逐帧探测、上限 90 帧；恢复窗口内的 scroll 事件一律不写。

## 测试形态：真装配优先 {#real-assembly-tests}

源码级正则断言钉的是**形状**（这行代码长什么样），对时序、竞态、提交序
类 bug 天然免疫——六轮拉锯里正则测试一直全绿。行为必须靠真装配端到端
验证（`plugins/dsh/panel/test/hosts.test.mjs` 的模式：假 ctx + 假 subprocess + 真 HTTP 路由）。
两类都要：正则钉契约形状防回退，端到端钉行为防假绿。

排查纪律：**同一个 bug 第二次修不死时，停止第三个假设，先上插桩**
（请求级日志 / 写入标记）拿证据。本次破案靠的就是 GET/POST 逐请求日志，
两轮无效假设的成本远高于插桩的十行代码。
