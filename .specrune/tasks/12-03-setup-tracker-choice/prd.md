# setup 阶段完成 tracker 选择：skill 询问、安装器透传、init 菜单放行

## Goal

让「新仓库接入 SpecRune」这条路上，任务归属（本地 md / 在线 issue）在任何入口都能被
明确选定，而不是被三条互不相干的机制静默跳过。

具体修三处断点：

1. `specrune-setup` 技能正文没有追踪阶段——包已装、`.specrune/` 已存在，于是技能直接从
   spec workflow 开始，用户从未见过「本地还是在线」。
2. 安装器自动 `specrune init`（缺 `.specrune/` 时）不透传任何追踪旗标，agent / CI 里
   没有非交互的落定路径。
3. `specrune init` 的重初始化菜单拦在追踪解析之前，`--tracker*` 旗标不算「显式意图」，
   已初始化有任务的仓库给旗标也先弹菜单。

## Confirmed Facts

### 断点 1：setup skill 没有追踪阶段

- `.agents/skills/specrune-setup/SKILL.md` 的 `## State check` 只有三态：`.specrune-disabled`
  存在 / `.specrune/` 缺失（`specrune init --developer <name>`）/ 已存在（跳过 init，进
  spec workflow）。全文无 `tracker`、无 `config.yaml` 之外的追踪概念。
- 该文件与 `core/internal/specrune/assets/skills/specrune-setup/SKILL.md`、
  `plugins/claude/skills/specrune-setup/SKILL.md` 逐字节一致，三份由
  `core/internal/specrune/projectdisabled_skills_test.go` 的
  `TestSkillCopiesMatchEmbeddedSourceEverywhere` 锁死，必须同批改。
- `core/internal/specrune/setupskill_test.go:TestSetupSkillStateMachineAndIdempotency`
  按稳定 token 断言正文（如 `` `.specrune/` is missing ``、`Skip `specrune init``、
  `` `.specrune/config.yaml` ``），改写状态机要同步这条测试。

### 断点 2：安装器自动 init 不传追踪旗标

- `npm/cli/lib/installer-core.mjs:1057` `ensureProjectCore(root, opts, ctx)`：缺
  `.specrune/workflow.md` 时拼 `["init", "--dir", root]`，只可能追加
  `--developer`，随后 `runInitCli`（`:1032`，`stdio: "inherit"`）。
- 共享核心已有 adapter 扩展旗标机制：`adapterOptions(adapter)`（`:622`）读
  `adapter.options`，每项 `{name, key, takesValue?, default?}`；`parseArgs` 把它们解析进
  `opts[key]`（`:682`），`rerunCommand` 会回显它们（`:1549`）。目前只有
  `plugins/dsh/src/install.mjs:1228` 使用了它（`--home` / `--profile`）。
- `npm/cli/lib/installer-core.mjs` 是唯一源码，插件包内 `lib/installer-core.mjs` 是 stage
  时的复制产物（`plugins/pi/src/install.mjs:15-31`），不要改副本。
- 五个适配器各自写死 `USAGE` 常量：claude `install.mjs:86`、codex `:78`、dsh `:94`、
  opencode `:85`、pi `:87`；共享核心的 `commandUsage(adapter)` 只在适配器没提供 `usage`
  时兜底。新增旗标必须同时进 `USAGE`，否则帮助与实现错位。
- 现有测试锁死了 init 调用形态：`npm/cli/test/installer-core.test.mjs:891` 断言
  `{args: ["init","--dir",root,"--developer","Ada"]}`，`plugins/*/test/install.test.mjs`
  的「不带 scope 默认 project：自动 init 并落项目文件，--developer 透传」同形。不传追踪
  旗标时参数数组必须逐字不变，否则这些用例全红。

### 断点 3：init 重初始化菜单挡住追踪旗标

- `core/internal/cli/misc.go:126-129`：

  ```go
  if a.initializedWithTasks(root) && a.stdinInteractive() &&
      !forceFlag &&
      developerFlag == "" && len(packages) == 0 &&
      flags.flag("type") == "" && !flags.boolFlag("json") {
  ```

  判据只覆盖 `--developer` / `--package` / `--type` / `--json`，`--tracker*` 不在其中，
  已初始化且有任务的仓库带追踪旗标也会先弹「重设开发者 / 完整重初始化」菜单。
- `cmdInit` 里追踪解析 `a.resolveTrackerInit(root, flags)` 在菜单之后
  （`core/internal/cli/misc.go:171-177`），菜单先返回就永远走不到。
- `core/internal/cli/tracker_mode.go:71-75`：非交互或 `--json` 且没给 `--tracker` 时
  `return nil, nil`，即**不写 `external_tracker` 段**——「缺段」就是 local，是既有语义，
  不是缺陷。

### 可用的落盘路径与约束

- `specrune init` 的追踪旗标：`--tracker local|online`、`--tracker-type`、
  `--tracker-owner`、`--tracker-project`、`--tracker-token-env`、`--tracker-base-url`
  （`core/internal/cli/tracker_mode.go:24` 的 `trackerModeHelp`，由 `initHelp` 末尾调用；
  `help_flags_test.go` 按文件对账旗标，旗标与帮助必须同文件）。
- 段已存在时 `init --tracker` 只改 `mode` 一行（`specrune.SetTrackerMode`，
  `core/internal/specrune/config.go:427`），段不存在才追加（`SetExternalTracker`，
  `config.go:399`，段已存在则拒绝覆盖）；显式平台旗标必须与段内一致，否则 usage 错。
- 独立配置入口 `specrune task tracker init --type --owner --project [--token-env --base-url]`
  （`core/internal/cli/tracker.go:105` `trackerInit`）：三旗标缺一即 `UsageError`（判定在
  `requireRepo` 之前）；**写段之后立刻 `p.Probe(ctx)` 联网探测**，探测失败命令返回错误，
  但配置段已落盘；token 只从 `cfg.TokenEnv` 指定的环境变量读，缺 token 时
  `trackerPlatform` 报 `env 变量 GITHUB_TOKEN 未设置`，根本走不到写段——见 Open Questions。
- `tracker.Config.Validate()`（`core/internal/tracker/tracker.go:184`）：mode ∈ {"", local,
  online}，type ∈ {github, gitlab, azure-devops, azure}，owner / project / token_env 非空。
- 本仓库自身 `.specrune/config.yaml` 没有 `external_tracker` 段，即 local 模式；仓库内已
  安装的全局 CLI 是 v0.12.1，无 `task tracker` 子命令，验证必须用 `go run ./core/cmd/specrune` 或本地构建。

## Requirements

1. **setup skill 增加追踪阶段**，位置在 `## State check` 与 `## Spec workflow` 之间：
   - 判据是 `.specrune/config.yaml` 是否有顶格 `external_tracker:` 段，不是「有没有 config.yaml」。
   - 有段 → 读 `mode` / `type` / `owner` / `project`，只复述，不改写（不碰 `mode` 切换）。
   - 无段且用户选本地 → 什么都不写（缺段即 local，不写 `mode: local` 存根）。
   - 无段且用户选在线 → 收 type / owner / project，用
     `specrune task tracker init --type … --owner … --project …` 落盘，禁止手写 config.yaml、
     禁止为了追踪再跑一次 `specrune init`。
   - 非交互（无人可问）→ 明确停在 local 并说明「在线追踪稍后用一条命令补」，不猜。
2. **安装器透传追踪旗标**：共享核心新增 `--tracker` / `--tracker-type` / `--tracker-owner` /
   `--tracker-project` / `--tracker-token-env` / `--tracker-base-url`，透传给自动 init；
   五个适配器在 `USAGE` 与 README 里登记；不带这些旗标时 init 参数数组逐字不变。
3. **init 菜单放行追踪旗标**：`misc.go` 的菜单条件把已给出的 `--tracker*` 视为显式意图。
4. **规格与文档同步**：`.specrune/spec/external-tracker.md`（init 选项与独立入口的边界）、
   `.specrune/spec/npm/npm-distribution.md`（安装器自动 init 的参数）、
   `plugins/pi/README.md` 等适配器 README、以及 `setupskill_test.go` 的契约 token。

## 交付物

1. `core/internal/cli/misc.go`（菜单条件）、`core/internal/cli/tracker.go`（`--no-probe`）、
   `core/internal/cli/tracker_mode.go`（帮助）三处 CLI 改动。
2. `npm/cli/lib/installer-core.mjs` 的追踪旗标透传与校验，五个适配器的 `USAGE` 与 README 登记。
3. `core/internal/specrune/assets/skills/specrune-setup/SKILL.md` 的追踪阶段正文（三处副本同批）。
4. 规格同步：`.specrune/spec/external-tracker.md`、`.specrune/spec/npm/npm-distribution.md`，
   以及 `setupskill_test.go` / `installer-core.test.mjs` / `plugins/*/test/install.test.mjs` 的新契约用例。

## Acceptance Criteria

- [x] `specrune-pi install --tracker online --tracker-type github --tracker-owner o --tracker-project r`
      在无 `.specrune/` 的目录里，自动 init 收到的参数依次包含这五个旗标；`--dry-run` 的
      计划行同样含它们；不带旗标时参数仍是 `init --dir <root> [--developer N]`（逐字不变）。
- [x] 追踪旗标取值非法（`--tracker mixed`）或缺字段时，安装器退出码 2、报错来自安装器自身
      解析，且不调用 init、不写任何宿主文件。
- [x] 已初始化且有任务的仓库执行 `specrune init --tracker online --tracker-type github
      --tracker-owner o --tracker-project r`（非 `--force`、非 `--json`），不再弹重初始化菜单，
      直接走追踪解析；不带追踪旗标时菜单照旧弹出。
      （证据是 `TestShouldPromptReinit` 逐成员枚举——终端里的菜单本身未实机点击验证。）
- [x] `specrune-setup` 正文含追踪阶段：缺段问一次本地/在线、有段只读不改、非交互不猜、
      落盘只走 `specrune task tracker init`；三份副本逐字节一致，`TestSetupSkill*` 全绿。
- [x] `specrune task tracker init --type github --owner o --project r --no-probe` 在 token 缺失、
      网络不通时退出码 0 并写入配置段；去掉 `--no-probe` 时行为不变（仍探测，失败即报错）。
- [x] `go build ./... && go test ./...`、`npm --prefix npm/cli test`、`npm --prefix plugins/pi test`
      全绿，`specrune specs --check` 无新增报告项。—— `task pr` 退出码 0（lint + Go 全量 +
      npm 单测 + 插件测试 + 本机构建），`specs --check` 无悬空引用。

## Out of Scope

- 在线模式的正文分节、push/pull/adopt/comment 行为，以及平台适配实现。
- `specrune-setup` 的 spec workflow 部分（层选型、规范写作）——本次只在它前面插入追踪阶段。
- 把「本地/在线」做成项目级一次性向导或交互式 TUI；只做技能里的文字状态机与 CLI 旗标。
- DSH 适配器（`allowDir: false`，只有机器级安装、不写 `--developer`）的追踪旗标支持：
  它没有 project 自动 init 分支，本次不涉及。

## Open Questions

（已关闭）在线追踪是否要求 token 就位：**不要求**。setup 只落配置、不探测连通性，token 缺失
不阻塞；为此 `task tracker init` 需要 `--no-probe`，见 `design.md` 的决策一。
