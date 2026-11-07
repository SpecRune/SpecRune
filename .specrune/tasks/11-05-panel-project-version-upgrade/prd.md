# 插件面板显示项目 specrune 版本与一键升级

## Goal

DSH 面板（specrune-panel）项目列表的每张项目卡显示该项目的 SpecRune 文件版本
（`.specrune/.version`）；与当前 CLI 工具版本不一致时提示可升级，点击一键执行
`specrune update`，弹出对话框显示升级过程与结果。

## Decompose verdict

单任务，`decompose_reason`：单一功能面（版本显示→差异提示→一键升级→过程对话框
是同一条交互链），改动集中在 panel 的 client.js / index.js 两个文件加一条新路由，
无并行子任务，MVP 在一个任务内闭环。验收 5 条，压线不拆。

## Confirmed Facts

（以下均为 panel 源码实证，2026-11-05 勘察）

- 宿主半侧已有 `GET /specrune/version` 路由（index.js:597），返回
  `{cli, panel, project, stamped, parity}`；但 `project` 读的是宿主进程
  `process.cwd()` 的 `.specrune/.version`——**不按 repo 参数读**，多项目面板下错位。
- `GET /specrune/projects`（index.js:627）返回 `{title, dir, hasSpecrune}`，无版本字段；
  `hasSpecrune` = 存在 `.specrune/workflow.md`。
- 客户端已有 `versionCache`/`loadVersion()`（client.js:860）与标题徽标
  （client.js:2516-2522，悬停 Tooltip 显示 cli/panel/project 三坐标系）。
- 项目列表是卡片流：`specProjects.map(p => ...)`（client.js:2757 附近），卡头有
  项目名 + 计数 + 项目级动作区——版本徽标与升级按钮的自然挂点。
- Modal 已有两处成熟用法（worktree 弹窗 640px、接入向导 620px，带宽度 class
  约束），升级对话框可直接复用该模式与官方 ui-primitives。
- `run()`/`runExe()`（index.js:386）是**一次性收集**：stdout 收集器 maxBytes 4MB，
  进程结束后全量读出；面板→宿主无流式输出通道。
- spawn 有 `graceMs: 10_000` 与 `SPAWN_TIMEOUT_MS` 兜底超时——`specrune update`
  含备份与多文件写入，耗时高于普通查询，路由需单独放宽超时。
- CLI 侧：`specrune update [-y] [-f|-s|-n] [--dry-run]`——`-y` 跳过「继续？」确认，
  冲突三策略 f=覆盖 / s=跳过 / n=另存 `.new`；`--dry-run` 零改动预演，输出
  分类（未变化/将升级/被你改过）即版本差异的权威判定。
- **`.version` 字符串比对不可靠的实证**（本仓 2026-11-05 上午实录）：强制同步
  上游后标记停在 v0.7.3 而文件内容已是 v0.9.1——纯比对会误报；反向场景漏报。
  但 `specrune update` 幂等安全（自动备份 + 三向合并），误报点击无实害。
- 升级走项目目录 `cwd` spawn CLI，与现有 tasks/inspect 路由同模式，无权限新面。

## Requirements

- R1 版本显示：项目卡头显示该项目 `.specrune/.version`（按 dir 读，多项目互不
  干扰）；CLI 版本沿用现有 `/specrune/version` 的 `cli` 值。
- R2 差异提示（Q1 已决：混合方案）：卡头徽标零成本显示 `.version`；「可升级」
  提示由 `specrune update --dry-run` 真检驱动——列表加载后 fire-and-forget
  逐项目后台跑（对齐预热模式，不阻塞首屏），结果按项目缓存，升级成功后失效重查；
  解析不出已知输出模式时降级为「未知」态（不显示提示，Tooltip 说明），不回退
  字符串比对（会复活幽灵提示，见 Confirmed Facts 实录）。
- R3 升级入口（二段式，用户迭代要求）：点击升级按钮先弹出**预览弹层**——
  展示 dry-run 变更清单全文（未变化/将升级/被你改过/新文件，来自真检响应
  的 detail，不二次请求）+「确认升级 / 取消」；确认后才执行
  `specrune update`（非交互旗标 + 无损冲突策略），执行期间按钮防重入、
  弹层不可关；预览期可随时取消（未写盘）。
- R4 过程对话框：三态——preview（dry-run 全文 + 确认/取消）、running
  （执行中）、done（成功显示新版本号与备份目录；失败显示 stderr 与退出码）；
  CLI 输出全程等宽字体、可滚动。
- R5 升级成功后刷新该项目的版本徽标与差异判定缓存。
- R6 路由安全：update / update-check 路由的 `repo` 参数必须命中已注册项目
  （或至少存在校验 + 路径收敛），不得对任意目录执行写操作的 update——对齐
  现有 project 路由「先校验原始参数非空、防 resolve("") 落 cwd」的守卫纪律。

## Acceptance Criteria

- [ ] 面板每个 SpecRune 项目卡头显示该项目自身的 `.specrune/.version`，多项目下各读各的
- [ ] 项目版本与 CLI 版本不一致时，卡头出现可升级提示且口径按 Q1 决议实现，判定结果有缓存
- [ ] 点击升级先弹出预览弹层（dry-run 变更清单全文 + 确认/取消），确认后才写盘；确认执行成功后版本徽标与提示状态即时刷新
- [ ] 升级期间对话框显示执行状态与 CLI 输出全文，失败时含 stderr 与退出码
- [ ] 升级遇到「被你改过」的冲突文件时不覆盖用户改动（另存或跳过，不选 -f 全覆盖）

## Deliverables

- `plugins/dsh/panel/lib/index.js`：按 repo 的版本读取（projects 路由带版本字段或
  version 路由支持 repo 参数）+ `POST /specrune/project/update` 路由（放宽超时）
- `plugins/dsh/panel/lib/client.js`：卡头版本徽标 + 可升级提示 + 升级按钮 +
  升级过程 Modal（复用现有 Modal/样式模式；仅改 STYLE 段时按仓库纪律 bump STYLE_REV）
- `plugins/dsh/panel/test/`：新路由与差异判定的测试（对齐现有 source/package 测试模式）

## Out of Scope

- CLI `specrune update` 本身的改动（冲突三策略、输出格式按现状消费）
- 面板→宿主的通用流式输出协议改造（见 Q3 决议；update 输出量小，一期不做流式）
- `specrune upgrade`（CLI 二进制自升级）——那是另一个坐标系（GitHub Release），
  仅提示层面已有 parity 徽标，不在本任务动
- 非 DSH 宿主（.pi/.opencode/.codex）的版本 UI

## Open Questions

（无——Q1 判定口径已决：混合方案，徽标 `.version` + dry-run 懒触发真检；
冲突策略取无损默认 `-n` 另存 `.new`，流式输出不做，均记录于 design.md。）
