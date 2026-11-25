# 简化 SpecRune 安装方式

## Goal

把用户安装一个宿主的最短路径从「2–3 条命令」收敛到一条命令。本任务是统筹任务，只负责需求、验收与协调，具体实现落在四个子任务。

目标演变（2026-11-25）：立项时还包括「减少 npm 发布面（当前 12 个包）与适配器分发外壳的重复」。R1 落地后单宿主已是一条命令；R2、R3、R4 调研后相继取消，发布面与分发模型保持不变。

## Confirmed Facts

- npm 每次发布 12 个包：1 个 CLI 启动器 `specrune`、6 个平台二进制包 `specrune-<os>-<arch>`、5 个宿主插件包（`npm/stage.mjs` 头注释）。
- 5 个插件包**不带 CLI**，安装时向用户全局目录补装 `specrune`；stage 会把 `npm/cli/lib/installer-core.mjs` 与 `npm/cli/lib/platforms.cjs` 复制进每个插件包的 `lib/`（`npm/stage.mjs` `copySharedLib`）。
- 安装器无参数时只打印帮助：`npm/cli/lib/installer-core.mjs:684` 在 `argv.length === 0` 时置 `help = true` 并返回。因此用户装完包还必须再跑一次 `specrune-opencode install`，这是最容易漏掉的一步。（立项时的基线，R1 落地后已不成立）
- 一个宿主的最短安装路径是 `npm i -g <插件包>` → `<插件命令> install`（2 条命令）；先装 CLI 则是 3 条。project 模式下缺 `.specrune/workflow.md` 时安装器会自动 `specrune init`。（立项时的基线，R1 落地后是 `npm i -g <插件包> && <插件命令>` 一条）
- 五个宿主里 Claude / Codex 的运行时 hook 直接调全局 CLI（`"<全局 CLI>" hook-claude` / `codex-hook`），插件包只承担安装器与资源分发；OpenCode / Pi / DSH 的插件文件也是安装器写到宿主目录，不依赖 `node_modules` 常驻。
- standalone 二进制渠道（GitHub Releases）目前**无法安装宿主插件**：插件只能从 npm 获取，安装器会要求先 `npm i -g specrune`。
- `.specrune/spec/backend/npm-distribution.md` 的「反模式」已明确封死：用 `postinstall` 自动下载/安装（pnpm 10 默认禁）、单包含 6 平台二进制（约 95 MB/用户）、插件包 `dependencies` 依赖 `specrune`（约 60 MB 重复）。不支持 `npx` 是另一条既有约束（临时目录退出即清，钩子指空），出处是 `README.md:40`、`npm/cli/README.md:17` 和 `specrune init` 的拒绝逻辑，不在规范的反模式清单里。
- `.specrune/spec/backend/platform-registry.md` 把平台安装划归插件：CLI 不做宿主安装，已删除的安装面不得在 CLI 里恢复。
- 宿主安装是三周前才从 CLI 拆出去的：`.specrune/tasks/archive/2026-11/11-03-platform-plugin-split/prd.md:8` 的成功标准是「改一个宿主的插件不需要发 CLI 版本」。

## Requirements

- R1：插件安装器在无参数时执行默认 `install`（默认 scope 沿用各 adapter 的 `defaultScope`），`-h` / `--help` 仍打印帮助。验收归于 `11-25-plugin-default-install`（已完成并归档）。
- R2（已取消，2026-11-25）：原计划新增 `specrune host install --adapter <name>`，一条命令完成宿主探测、按需安装插件包、执行 `install` 与缺省 `init`。取消原因有两条：它与 `.specrune/spec/backend/platform-registry.md:18` 的边界判据冲突（CLI 里出现平台名用于安装即越界，`:78` 明确不得恢复）；命令住在 `specrune` 内，还没装 `specrune` 的人用不到，而安装器本来就会自己补装 CLI。R1 落地后 `npm i -g <插件包> && <安装器>` 已是从零可跑的一条命令。「不用记各宿主包名」的诉求原本改由 R3 承接，R3 取消后不再承接。取消记录见 `.specrune/tasks/archive/2026-11/11-25-host-install-command/prd.md` 的 Open Questions。
- R3（已取消，2026-11-25）：原计划把 5 个宿主插件包合并为 1 个 `specrune-hosts`，npm 发布包从 12 降到 8。取消原因：(1) R1 落地后单宿主已是一条命令、包名等于命令名，合并后要写 `specrune-hosts <宿主>`，不减少要记的东西；(2) 已发布的包名拿不掉，减数量就得停发旧包，与本任务验收标准第三条冲突；(3) `specrune-dsh-host` 是唯一在运行时按包名被加载的包，改它的身份只能在真实 DSH 桌面宿主上验证；(4)「5 个插件包、共十二个包」是 `.specrune/spec/backend/npm-distribution.md:25` 的既定事实，收益不足以改它。调研证据见 `.specrune/tasks/archive/2026-11/11-25-merge-host-packages/prd.md`。
- R4（已取消，2026-11-25）：原计划评估把适配器 `go:embed` 进单二进制。取消原因：(1) 嵌入正是 `11-03-platform-plugin-split` 三周前拆掉的架构，装回去等于放弃「改一个宿主的插件不需要发 CLI 版本」；(2) `.specrune/spec/backend/platform-registry.md:76-85` 明文禁止在 CLI 里恢复安装面；(3) 它的目标（`specrune host install`、npm 只留一个包）正是 R2、R3 当天取消的内容；(4) 量级约 6260 行 JS 安装逻辑要重写成 Go。调研证据见 `.specrune/tasks/archive/2026-11/11-25-embed-adapters-eval/prd.md`。
- R5：README 安装章节与实际命令保持一致；`specrune doctor` 对当前安装形态不误报。

## Acceptance Criteria

- [x] 四个子任务全部完结并归档（完成，或取消并在其 `prd.md` 留有原因）。`11-25-plugin-default-install` 完成；其余三个取消并留有原因，都在 `.specrune/tasks/archive/2026-11/`。
- [x] 至少一个宿主（OpenCode）在干净环境下端到端验证：一条命令完成安装，`specrune doctor` 无安装类错误。2026-11-25 用当前 HEAD 构建六平台二进制、`npm/stage.mjs` 打包、`npm pack` 后装进隔离的 npm 前缀与隔离家目录：`specrune-opencode --developer <名字>` 一条命令完成初始化、7 个宿主文件、30 个技能；`specrune doctor` 退出 0，0 个错误，1 个警告（见「验证范围与遗留」）。
- [x] 旧路径（`npm i -g <插件>` + `<插件> install`）继续可用，不出现破坏性变更。同一份打包产物里，`specrune-opencode install --developer <名字>` 在全新项目安装成功。重复执行无变化这一条是用无参写法抓取的；显式 `install` 的重复安装由单元测试覆盖。
- [x] 未触碰反模式清单中的四条红线。插件包仍无 `dependencies.specrune`、无 `postinstall`，没有引入 `npx`，平台二进制分发未改；`.specrune/spec/backend/npm-distribution.md` 的反模式一节未动。四条里 npx 一条的出处是 README 与 `specrune init` 的既有约束，不在规范的反模式清单里，见 Confirmed Facts。
- [x] `task npm:test` 与 `task test` 通过。最终提交上 `task npm:test` 107 项（106 通过，1 项既有跳过），`task test` 退出 0。

## 验证范围与遗留

- 端到端验证的边界：隔离方式是给子进程换家目录、npm 前缀与缓存，机器本身不是全新系统。没有覆盖交互终端下的两条路径：缺 CLI 时当场补装，初始化时提示输入开发者名字。非交互环境里不带 `--developer` 的无参安装会在写任何宿主文件之前以退出码 1 停下；README 的项目安装命令本来就带 `--developer`。
- 新装项目 `specrune doctor` 必有一条警告：`specrune init` 把 `.specrune/.version` 写成常量 `ScaffoldVersion`（`core/internal/specrune/scaffold.go:16`、`:1012`），`doctor` 在它与 CLI 版本不一致时提示运行 `specrune update`（`core/internal/cli/doctor.go:36-44`）。这是既有行为，与本次改动无关，未在本任务处理；只对发布版成立，`-dev` 占位版本不触发。
- `--dry-run` 在尚未初始化的项目里会多打一行「技能安装失败（项目未初始化）」，退出码仍是 0（`npm/cli/lib/installer-core.mjs:1925`、`:1993`）。属于演练输出里的误报噪声，未在本任务处理。
- 任务一评审遗留两项，都留在归档任务的 `review.md`：F7（无参等价性测试的断言面偏窄）；F8 的剩余部分（DSH 帮助 `plugins/dsh/src/install.mjs:97-98` 与 `plugins/dsh/panel/README.md:14-16` 的示例仍是 `specrune-dsh install` 两步写法；其中「插件包自带 CLI」的错误说法已在 `354e9180` 修正）。本轮评审另记一项既有的文案问题：`core/internal/cli/misc.go:236` 的 `specrune init --help` 仍写「插件自带 CLI」，见本任务 `review.md` 的 F4。

## Out of Scope

- 不新增原生安装渠道（curl / irm 脚本、scoop、winget、brew）——列为 Open Question，单独立项
- 不改 Go CLI 的二进制分发模型与 `upgrade` 自更新契约
- 不重写安装器语言，不把适配器嵌回 CLI
- 不改 global / project 二选一的语义与冲突检测规则
- 不在 Go CLI 内新增宿主安装命令（`.specrune/spec/backend/platform-registry.md` 的边界：安装归插件）
- 不合并、不改名已发布的五个插件包（R3 已取消，理由见 R3）

## Open Questions

- 是否值得提供原生安装脚本，覆盖没有 Node.js 的用户？CLI 已是单二进制，standalone 通道已有 `upgrade`，缺口只在宿主插件。（R4 取消后这是本主题下唯一留下的缺口，需要时单独立项。）
