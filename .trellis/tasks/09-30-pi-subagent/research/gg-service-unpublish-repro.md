# GG 服务撤销缺陷实测（globalThis 接缝可被会话生命周期拆除）

取证日期：2026-09-30。环境：pi 0.99.1，@gotgenes/pi-subagents 21.8.1（用户级 package）。

## 现象

主会话（pi 进程 03:48 启动，期间经 GG `subagent` 工具跑完两个子代理）调用
`specrune_subagent` 报「pi-subagents extension is not installed or not enabled」——
但 GG 显然在运行（其工具可用）。扩展源码 `getSubagentsService()` 读
`globalThis[Symbol.for("@gotgenes/pi-subagents:service")]` 返回 undefined。

## 复现实验（探针扩展，`pi -e probe.ts -a -p --no-session --offline -nt`）

| 时点 | servicePresent |
|---|---|
| 扩展 init | **false**（项目扩展先于用户包加载，GG 尚未发布服务） |
| agent_start | true |
| agent_settled | true |
| settled 后 +3s（-p 模式即进程退出路径） | **false** |

结合源码：

- 发布只在扩展 init（`src/index.ts:202`），早于工具注册（:247/251/255）；
- 撤销在 `SessionLifecycleHandler.handleSessionShutdown`（`src/handlers/lifecycle.ts:59`），
  注释说「parent teardown」，**但 in-process 子会话（GG 的核心模型）结束同样走
  session_shutdown**——jiti 模块缓存使父子共享同一模块实例，子会话关停即调用
  模块级 `unpublishSubagentsService()`，从共享 globalThis 上删掉服务；
- 撤销后无任何再发布路径（`handleSessionStart` 不重新 publish），**接缝在本进程内永久死亡**，
  直至重启 pi。GG 自家工具不受影响（闭包直接持有 manager 引用）。

## 结论与影响

1. **globalThis+Symbol.for 接缝是「可撤销的单次写入」**：任何一次子会话关停都会拆除它。
   SpecRune 当前「调度时现查」的实现方向正确，但错误文案误导（把「服务被撤销」报成「未安装」）。
2. **对 design.md 的两处修正**：
   - GG 适配器**禁止缓存探测结果**——每次派发现查，服务可在会话中途消失；
   - 降级文案区分两种态：从未安装（引导安装）vs 服务被撤销（提示「GG 已知缺陷：
     本进程内有子代理结束过，重启 pi 可恢复；或改用 pi-subagents(NB)」）。
3. 结构性教训：宿主介导的接缝（NB 的 `pi.events` RPC）不会被模块状态拆除；
   globalThis 符号接缝（GG）会。兼容层应把 NB 视为更稳的长期路径、GG 为兼容存量。
4. 附带实证：pi 0.99.1 全包（--no-ignore）零 `steer_subagent`，确无原生 subagent 工具；
   扩展经 jiti 同进程同 globalThis 加载（`dist/core/extensions/loader.js:464`），
   排除 realm 隔离假设。
