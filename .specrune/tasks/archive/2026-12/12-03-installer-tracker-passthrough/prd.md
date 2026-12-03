# 安装器透传追踪旗标给自动 init

## Goal

共享安装核心新增 `--tracker*` 旗标并原样透传给自动 `specrune init`，五个适配器在 `USAGE`
登记；不带这些旗标时 `init` 参数数组逐字不变。

## Confirmed Facts

- `npm/cli/lib/installer-core.mjs` 是唯一源码；插件包内 `lib/installer-core.mjs` 是 stage 时的
  复制产物（`plugins/pi/src/install.mjs:15-31`），不改副本。
- `ensureProjectCore` 在缺 `.specrune/workflow.md` 时拼 `["init", "--dir", root]` 并可能追加
  `--developer`；`runInitCli` 以 `stdio: "inherit"` 执行，所以安装器里的用法错退出码必须是 2。
- 既有测试锁死自动 init 的参数形态：`npm/cli/test/installer-core.test.mjs:891` 与各插件
  `test/install.test.mjs` 的「不带 scope 默认 project：自动 init 并落项目文件，--developer
  透传」都断言 `["init","--dir",root,"--developer","Ada"]`。
- 共享核心已有 `adapter.options` 扩展旗标机制，但那是**宿主私有**旗标的位置（dsh 的
  `--home` / `--profile`）；追踪旗标属于共享语义，与 `--developer` 同层。
- dsh 只有机器级安装（`allowDir: false`），没有 project 自动 init 分支，裸跑 install 就是
  global。

## Requirements

1. `TRACKER_FLAGS` 六项（`--tracker` / `-type` / `-owner` / `-project` / `-token-env` /
   `-base-url`）+ `trackerInitArgs(opts)`：值非空才拼，全空返回 `[]`。
2. `validateTrackerOptions(opts)`：`--tracker` 值域、online（含「只给平台字段」被推断为
   online）时三件套齐全。只做形态校验，语义权威仍是 `tracker.Config.Validate()`——两处都改
   会多一个漂移面。
3. `adapter.options` 与共享旗标同名即抛错：否则「谁生效」随代码顺序漂。
4. 追踪旗标在两种情况下按用法错（退出码 2）拒绝，而不是静默接受：显式 `--scope global`，
   以及根本不支持 project 的适配器（dsh 裸跑）。**不能**按 `opts.scope === "global"` 一刀切
   ——裸跑 install 时 scope 先按 `defaultScope` 预置，真实落点要等 `detectMode`，所以判据是
   `opts.scopeExplicit || !scopeSupported(adapter, "project")`。
5. `ensureProjectCore` 与 `rerunCommand` 都拼上 `trackerInitArgs(opts)`；`--dry-run` 的计划行
   同样含它们。
6. 五个适配器 `USAGE` 常量与（除 dsh 外的）四个插件 README 登记；dsh 文档保持「不初始化项目」
   的说明。

## Acceptance Criteria

- [x] `specrune-pi install --tracker online --tracker-type github --tracker-owner o
      --tracker-project r --tracker-token-env MY_TOKEN` 在无 `.specrune/` 的目录里，自动 init
      收到的参数依次包含这五个旗标。—— `plugins/pi/test/install.test.mjs`
      「追踪旗标透传到自动 init（端到端）」，真实进程读 fake CLI 的参数日志。
- [x] 不带追踪旗标时参数仍是 `init --dir <root> [--developer N]`（逐字不变）。
      —— `installer-core.test.mjs`「不传追踪旗标时 init 参数逐字不变」+ 各插件既有用例。
- [x] `--tracker mixed` / online 缺 `-type`/`-owner`/`-project` → 退出码 2，报错来自安装器
      自身解析，不调 init、不写宿主文件。—— `installer-core.test.mjs` 的 4 个 case，以及
      `plugins/pi/test/install.test.mjs`「追踪旗标缺字段：退出 2，不调 init、不写宿主文件」。
- [x] `--dry-run` 的计划行含追踪旗标，且不 init、不写盘。
      —— `installer-core.test.mjs`「--dry-run 的计划行也含追踪旗标」。
- [x] 显式 `--scope global` 与不支持 project 的适配器裸跑 → 退出码 2。
      —— `installer-core.test.mjs` 两条用例（后者用 `adapter.actualScope` 模拟只有 global）。
- [x] `adapter.options` 重定义共享追踪旗标被拒绝。
      —— `installer-core.test.mjs`「adapter.options 不能重定义共享追踪旗标」。
- [x] 五个适配器 `--help` 列出追踪旗标（`USAGE` 与实现同批改）。
      —— `task pr` 中五个 `plugins/*/test/install.test.mjs` 与 `installer-core.test.mjs` 全绿。
- [x] `--help` 与 README 的**用法行**也列 `--tracker-token-env` / `--tracker-base-url`（只列前三个
      等于只写了一半旗标集）。
      —— `plugins/{claude,codex,opencode,pi}` 的 `USAGE` 与 README 用法行同批修改。
- [x] 已初始化（有 `.specrune/workflow.md`）的项目重跑安装器带追踪旗标：退出 0、不调 init，
      但 stderr 出告警点明「本次未生效」并给出两条补救命令。报错会让可重复执行的 install 变脆。
      —— `installer-core.test.mjs`「已初始化仓库上追踪旗标落空但有告警」；实跑 `specrune-pi install
      --dir <已初始化项目> --tracker local` 输出该告警、退出 0。
- [x] 自动 init 失败的提示带上本次追踪旗标（`initHint` 与自动 init 共用 `trackerInitArgs`）；
      照提示手跑能复现同一个意图，不会静默变回 local。
      —— `installer-core.test.mjs`「自动 init 失败的提示带上追踪旗标」。
- [x] `--tracker` 取值判定与 init 归一一致（`trim().toLowerCase()`）：`--tracker Online` 不再在
      安装器退出 2 而在 init 成功。
      —— `installer-core.test.mjs`「大小写与 init 一致，不因安装器多一条拒绝面」。
- [x] 单给 `--tracker-token-env` / `--tracker-base-url`（不给 type/owner/project）也在安装器
      当成 online 意图做形态校验 → 退出 2，不再放行给 init 换成退出 1。
      —— `installer-core.test.mjs`「只给 token-env 也在安装器挡下，退出 2」；实跑
      `specrune-pi install --dir <空目录> --tracker-token-env MY_TOKEN` 退出 2、未建 `.specrune/`。
- [x] `status` / `uninstall` 带追踪旗标是用法错（退出 2），不静默忽略。
      —— `installer-core.test.mjs`「status / uninstall 带追踪旗标是用法错」；实跑两个子命令
      都是退出 2、报 `追踪旗标只对 install 生效`。

## Out of Scope

- dsh 的追踪旗标支持：它不建项目核心，没有落点。
- 安装器自己解析追踪配置语义、或替用户探测平台连通性。
- 把追踪旗标做成 `adapter.options` 的每插件开关：那会让同一语义在五个包里有五份真相。

## Open Questions

（已关闭）为何不把追踪旗标塞进 `adapter.options`：那是宿主私有旗标的位置，追踪是全共享语义；
已确立的纪律是「安装器只透传，解析与落盘都在 init」（`--developer` 同款）。
