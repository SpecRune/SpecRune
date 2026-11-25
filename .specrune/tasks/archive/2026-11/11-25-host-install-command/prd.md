# 新增 host install 一键安装命令

> **状态：已取消（2026-11-25）。** 与 `.specrune/spec/backend/platform-registry.md` 的边界冲突，且还没装 `specrune` 的用户用不到。原因见文末 Open Questions；下方 Requirements 与 Acceptance Criteria 只是当时的规划记录，不是待办。

## Goal

在 Go CLI 增加 `specrune host install --adapter <opencode|pi|claude|codex|dsh>`，内部完成宿主探测、按需 `npm i -g` 插件、调用安装器 install 与缺省 init，把三条命令收敛为一条；无 npm / CI / 非 TTY 时给出可复制的命令而非静默失败。

## Confirmed Facts

- Go CLI 的子命令分发在 `core/internal/cli/cli.go:101-161`，当前没有 `host`（也没有 `install`）分支；新增子命令必须同时接 `switch` 与帮助文案。
- 五个宿主 adapter 的唯一真源是 `core/internal/specrune/skillsinstall.go:45`：`var SkillsAdapters = []string{"opencode", "pi", "claude", "codex", "dsh"}`；`NormalizeSkillsAdapter`（`:146`）负责校验与报错文案。
- 安装命令清单目前**硬编码**在 `core/internal/cli/misc.go:229-235`（五行 `npm i -g <包> && <安装器> install`），由 `core/internal/cli/init_test.go:125` 与 `core/internal/cli/help_contract_test.go:147-155` 锁定字符串；`core/internal/cli/cli.go:222` 另有一处同样的文案。
- `core/internal/cli/platforms.go:13-15` 的注释确立了现状立场：CLI 只做运行时探测，不预测也不负责安装平台。
- Go 侧**没有** spawn npm 的先例，但**有** Windows `.cmd` shim 的成熟封装：`core/internal/cli/autoupdate.go:628` `findAutoUpdateInstaller`（PATH → 二进制同级 → 同级 bin/，`.cmd`/`.bat` 记 `viaCmd`）与 `:695` `execCmd`（经 `cmd.exe /d /s /c`）。
- 项目态 skill 安装是 Go 自己写文件（`core/internal/specrune/skillsinstall.go`、`skillslink.go`），不经 Node。
- 插件包已在本任务的前置任务里改为**无参等价 install**（`.specrune/tasks/archive/2026-11/11-25-plugin-default-install/`），所以 `npm i -g <包> && <安装器>` 现在确实是两条命令。
- 插件包的安装器会调用全局 `specrune` CLI（`ensureSharedCli`），所以一键安装必须先确保 `specrune` 本体可用，否则第三步会失败。
- 安装器已有完整守卫：跨 scope 冲突非 0 退出、`--dry-run` 只打印计划、缺 `.specrune/` 自动 init。
- `core/internal/specrune/installchannel.go:27` `InstallChannel()` 只能区分 `npm` / `standalone`，区分不出 pnpm/bun；无法据此选包管理器。

## Requirements

- **R1 命令面**：`specrune host install --adapter <a>`，接受 `--scope project|global`（`-g` 等价 global）、`--developer <名字>`、`--force`、`--dry-run`；位置参数写 adapter 也接受（与 `--adapter` 二选一）。
- **R2 前置探测**：先确认 PATH 上有全局 `specrune`（安装器会回调它），并确认包管理器可用；任一缺失时打印原因 + 可复制命令，退出非 0，不执行后续步骤。
- **R3 执行顺序**：`npm i -g <插件包>` → `<安装器> [--scope/-g] [--developer] [--force]`；stdio 继承给用户看进度；任一步失败即停，退出码透传，并在 stderr 打印失败的那条命令与手动兜底命令。
- **R4 只读入口**：`--dry-run` 只打印将要执行的两条命令与本次 scope，退出 0，不 exec 任何子进程、不联网。
- **R5 单一真源**：新增 adapter → `{包名, 安装器名}` 映射（放 `core/internal/specrune`），`misc.go:229-235`、`cli.go:222`、`init --help`、`host install --dry-run` 全部从它生成；删掉重复硬编码。
- **R6 文档同步**：`.specrune/spec/cli-commands.md` 命令表加一行（写盘/只读、退出码），`README.md` 与五个插件 README 的安装段把 `specrune host install` 列为推荐路径、`npm i -g <包> && <安装器>` 保留为等价手动路径。

## Acceptance Criteria

- [ ] `specrune host install --adapter opencode --dry-run` 退出 0，stdout 含 `npm i -g specrune-opencode`、`specrune-opencode`，且未启动任何子进程（测试用 PATH shim 断言零调用）。
- [ ] 默认真装按 `npm i -g <包>` → `<安装器>` 顺序执行，`-g`/`--developer`/`--force` 原样透传给安装器；测试用 PATH shim 记录 argv 顺序。
- [ ] 缺 npm、缺安装器、或安装器非 0 退出时：进程退出非 0，stderr 含失败命令与手动兜底命令，且不继续执行后续步骤。
- [ ] 未知 adapter 或缺 `--adapter` 复用 `NormalizeSkillsAdapter` 的文案，退出 2。
- [ ] 安装命令只剩一份真源：`init --help`、`cli.go:222` 提示、`host install --dry-run` 输出一致；`init_test.go:125` 与 `help_contract_test.go:147-155` 的锁定随之更新并通过。

## Out of Scope

- 不做原生安装渠道（winget / brew / scoop），不改二进制分发。
- 不改 Node 安装器的行为与 flag；`host install` 只是调用方。
- 不自动提权（不代跑 sudo / 管理员），EACCES 只给提示。
- 不做版本对齐或自动升级（属 `specrune update` / autoupdate 的职责）。
- 不合并五个插件包（属 `11-25-merge-host-packages`）。
- 不为 standalone 渠道发明非 npm 的插件获取路径（属 `11-25-embed-adapters-eval`）。

## Open Questions

**阻塞：是否继续做本任务（2026-11-25 发现，待用户决定）。** 用户已定「默认真装，`--dry-run` 只打印」，但规划自查发现该方向有两个硬伤：

1. **与成文规范冲突**。`.specrune/spec/backend/platform-registry.md:18` 判据「CLI 里出现具体平台名用于『安装/卸载/模板落位』就是越界」；`:72` `platforms` 不列安装器；`:78` 已删除的安装面「不要再在 CLI 里恢复」。本任务要在 Go 侧放 adapter → npm 包名映射并执行安装命令，属越界。
2. **目标用户够不着**。命令住在 `specrune` 内，而未安装者用不到；npx 入口被禁（`core/internal/cli/misc.go:50`）。安装器自己会补装 CLI（`npm/cli/lib/installer-core.mjs:565` `ensureGlobalCli`：找不到且交互非 dry-run → `npm i -g specrune@<版本>` 后重探；非交互打印命令并非 0 退出）。前置任务后 `npm i -g <包> && <安装器>` 已是从零可跑的一行路径，本任务只剩「已装 CLI 者免记包名」。

规划中已证伪、不得照做的地方：

- R2「先确认 PATH 有全局 specrune」重复且弱于安装器既有探测链（`installer-core.mjs:1508-1517`：`SPECRUNE_BIN` → PATH → `npm root -g` → 补装），应删。
- AC#4「退出 2」不成立：`NormalizeSkillsAdapter` 返回普通 error，按 `cli-command-surface.md:92` 退出 1；要 2 须用 `usagef`（`core/internal/cli/skills.go:92`）。
- R1「位置参数也接受」与同族 `skills install`（仅 `--adapter`，`.specrune/spec/cli-commands.md:103`）不一致，应删。
- design.md 的 `SPECRUNE_HOST_INSTALL=1` 环境变量无对应问题，属臆造，应删。
- adapter 特有 flag（dsh `--home` / `--profile`）不透传，未写入 Out of Scope。
