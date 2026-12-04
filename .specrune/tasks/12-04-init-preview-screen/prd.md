# init 交互收成一屏预览：一次回车接受全部推导值

## Goal

`specrune init` 在交互终端里不再逐项打断问答。所有能自己算出来的事实——开发者身份、规范
类型、monorepo 包声明、任务追踪模式与坐标——先推导完，连同来源一起列成一屏，回车即接受全部；
要改就输序号只改那一项，改完重绘同一屏；`q` 取消，磁盘不动一个字节。

复杂性不来自参数多，来自「拿本该自己算出来的东西去问人」。因此本任务也负责收紧默认输出：
成功只打一行结果 + 最多一条「下一步」。

**技能与插件的安装已经不在 init 里**（技能由 `specrune skills install --adapter <宿主>` 管，
宿主插件由 `npm i -g specrune-<host>` 管）。所以那一屏不能假装 init 就是全部：它能做的是把
**当前宿主**认出来，把「还差哪一步」写成唯一那条下一步——而不是让用户自己从帮助里翻。

## Confirmed Facts

- 今日交互路径的五次打断分布在 `core/internal/cli/init_flow.go`（开发者姓名，
  `init_flow.go:53`）、`core/internal/cli/misc.go`（重初始化菜单 `misc.go:128`、monorepo 确认
  `misc.go:173`）、`core/internal/cli/tracker_mode.go`（追踪模式 `tracker_mode.go:214`、平台
  `:313`、owner `:329`、project `:339`）。
- 已有可复用的推导源：`gitUserName`（`core/internal/cli/init_flow.go:98`）、
  `specrune.ParseSpecProjectType`、`specrune.DetectMonorepoPackages`、`probeTrackerRemote` /
  `DetectTrackerFromRemote`（`core/internal/cli/tracker_remote.go`）、
  `probeTrackerRemote` 返回的 `git-remote:<名>` 来源串。
- 交互读入能力只在 `core/internal/ui`：`Env.Select`（`core/internal/ui/prompt.go:98`）走 huh
  单选列表；逐行读入 `askValue` 走 `App.lineReader`（`core/internal/cli/prompt.go:24`），并受
  「一个 App 只允许一个 reader」约束（`core/internal/cli/cli.go` 的 `inputReader` 注释）。
- 纯逻辑与终端读入必须分离：`core/internal/cli/prompt.go` 顶部与 `init_test.go` 顶部都写明
  交互路径不进单测，`chooseOption` 在非 TTY 上返回空串由调用方兜底。
- `--json` 不许接触样式层（`.specrune/spec/core/ui-guidelines.md` 的
  `#scope-and-boundaries`），`printInitResult` 已在 `core/internal/cli/misc.go:347`。
- **技能安装不在 init 内**：`.specrune/spec/scope.md:74` 第 1 条与 `initHelp`
  （`core/internal/cli/misc.go:276-279`）都写明「技能安装不在 init 里：用 `specrune skills
  install --adapter <adapter> [--scope global|project]`」；宿主插件同理，init 不写任何宿主文件
  也不识别平台旗标。接口一旦越过这条线就会重新把两种安装混成一团。
- 宿主可以认出来：`specrune.DetectPlatform()`（`core/internal/specrune/platform.go:46`）按
  `SPECRUNE_PLATFORM` / 各宿主环境变量表 / 可执行文件路径三条线索推断，认不出返回空串且**不猜**。
  适配器全集在 `specrune.SkillsAdapters`（`core/internal/cli/skills.go:93` 引用）。
- 重初始化菜单与追踪问答的放行条件已有 `shouldPromptReinit`（`core/internal/cli/misc.go:203`），
  列举了「哪种旗标算显式意图」并已有表驱动单测（`core/internal/cli/prompt_test.go:134`）。

## Requirements

**推导（默认值来源）**

1. 开发者身份缺省取 `git config user.name`；取不到再退到 `.developer` / `SPECRUNE_DEVELOPER`
   （沿用 `specrune.Developer` 的顺序），仍为空才在屏上标「需填写」并要求用户补。
2. 规范类型、monorepo 包声明沿用现有探测（`ParseSpecProjectType` 的空值分支、
   `DetectMonorepoPackages`）。
3. 追踪模式与坐标：remote 认出平台即按 `online` 推导，坐标取探测值；认不出时按 `local` 推导
   并在屏上写明「未识别 git remote」。
4. 每一项都带**来源**标签：`git config` / `磁盘线索` / `git remote origin` / `旗标` / `缺省`。
5. 屏上另起一行显示**宿主与技能状态**：用 `DetectPlatform()` 认宿主，`specrune.SkillsStatus`
   判该适配器的技能装没装（project / global 两个 scope 任一命中即算装了）；认不出宿主时这一行
   写「未识别宿主，技能可稍后单独安装」并给两条命令形态，不猜。

**呈现**

6. 一屏列出全部推导值；`回车` 全接受，`q` 取消（零写入，退出码 0），输序号进入单项修改。
7. 单项修改复用现有交互原语（追踪模式与平台走 `chooseOption`，名字/owner/project 走
   `askValue`），改完回到同一屏。
8. 重初始化场景并入同一屏：展示「将重初始化」并列出将被覆盖的项，而不是先弹「要做什么」再弹别的。
9. 非 TTY、`--json`、`--force`、或任意显式旗标给出时**完全不进这一屏**，走今日静默路径。
10. 技能那行只读不写：**init 绝不安装技能、也不写宿主文件**；用户若想装，提示里的命令自己跑。

**落盘与输出**

11. 屏上确认的推导值以等效旗标传给 `specrune.InitParams` / `trackerInitPlan`，落盘仍由
    `InitProject` + `applyTrackerInit` 完成——不新增写入路径。
12. 成功输出收成一行结果 + 最多一条下一步；`--verbose` 恢复今日的逐项清单。
13. 那条「下一步」按宿主动态选取：认出宿主且技能未装 → `specrune skills install --adapter
    <宿主>`；认出宿主且技能已装 → 指向 `specrune workflow --template` / 引导任务（取排在前的
    未被做过的一项）；认不出宿主 → 既有的「任务 create / 编辑 workflow.md」那条，不提技能。
14. `--json` 输出形状不变（`initJSONWithTracker`），新增字段一律 `omitempty`（宿主与技能状态
    若要落地，用 `host` / `skills` 两个 `omitempty` 字段，不改既有键与顺序）。

## Acceptance Criteria

- [ ] 在 `origin = git@github.com:o/r.git` 的仓库里，交互终端跑裸 `specrune init`：只出现一屏，
      五项推导值齐全且各带来源标签，回车后 `config.yaml` 得到 `mode: online` / `type: github` /
      `owner: o` / `project: r` / `token_env: GITHUB_TOKEN`，`.developer` 内容为 `git config
      user.name` 的值。
- [ ] 屏上输 `2` 改规范类型、再回车提交：`config.yaml` / 目录布局按新类型落盘，且屏幕上先是
      改项提示、改完重绘同一屏（断言：两次屏渲染的固定行一致，被改项的值不同）。
- [ ] 屏上输 `q`：退出码 0，仓库里一个文件都没新建（对空目录断言目录内容为空）。
- [ ] 无 remote 的目录（`git init` 后不配 remote）跑裸 `init`：追踪那行推导为 `local` 且注明
      「未识别 git remote」，回车后不写 `external_tracker` 段。
- [ ] 非交互三种情形都不弹屏：`--json`、`--force`、给了任意显式旗标；是否进屏与今日一致，
      且 `--json` 的 `tracker` 对象字段顺序不变（默认输出统一按需求 12 收成一行，
      `--verbose` 才是今日的逐项清单）。
- [ ] 默认输出一行结果 + 至多一条下一步；`--verbose` 输出含逐项 `+ / ~ / =` 清单。
- [ ] 宿主与技能行按真实状态分三种：`SPECRUNE_PLATFORM=pi` 且 `~/.agents/skills` 无该适配器
      清单 → 行内显示「技能未安装」，那条下一步是 `specrune skills install --adapter pi`；
      已装 → 不再提技能；清空宿主环境变量且可执行文件名无宿主线索 → 显示「未识别宿主」且
      下一步不含技能命令。
- [ ] init **不写任何宿主文件**：跑完裸 `init` 后项目里除 `.specrune/` 与 `.developer` 外无新增；
      技能行只读 `specrune.SkillsStatus` 判定的结果，不触发安装。
- [ ] 门禁全绿：`cd core && gofmt -l ./internal` 无输出、`go vet ./...` exit 0、`go test ./...` 全绿。

## Out of Scope

- 新增 `specrune setup` 向导（插件安装 + init + 第一个任务串起来）——单独任务。
- **让 init 安装技能或插件**（已明确迁出：`scope.md:74` 第 1 条、`initHelp` `misc.go:276-279`）。
  本任务只在屏上读状态、在下一步里给命令，不越过这条边界。
- 屏内直接编辑 `workflow.md` / 规范正文。
- 探测结果的联网校验（例如 remote 是否真实存在、token 是否有权限）。
- `--json` 的字段重排或改名。

## Open Questions

- 无。默认边界的四项（身份取 git config、追踪取 remote、monorepo 自动启用、类型按探测）已由
  用户确认；输出精简已确认为「一行 + 至多一条下一步」，细节收进 `--verbose` / `--json`。
