# project 安装自动跟随 CLI 升级

## Goal

让 npm 全局 CLI 升级后，已安装的 project 能自动发现版本落差，并在不破坏用户改动的前提下安全对齐项目骨架与宿主插件；无法自动处理的部分明确交给用户。

## Confirmed Facts

- `.specrune/.version` 由 `init` / `update` 写入；`update` 是升级项目模板与版本戳的唯一入口，必须显式执行。
- `doctor` 只比较 `.specrune/.version` 与当前 CLI 版本并给出 warning，不修改任何文件。
- 宿主插件由各 `specrune-<adapter>` 安装器落盘，不在 `specrune update` 的模板集内。0.9.3 的 project 安装把本机二进制绝对路径写进插件；0.9.4 起改为保留占位符，并把路径记进 `.specrune/.state/plugins/<adapter>.json` 的 `cliPath`。
- 插件每轮 spawn 一次 `specrune hook-serve`；定位顺序为 `SPECRUNE_BIN` → 注入的平台二进制 → 项目状态 `cliPath` → npm 平台包 → PATH。0.9.3 插件不读状态文件，也不知道自身模板已落后。
- npm 安装形态下 `specrune upgrade` 被拒绝自更新，用户需执行 `npm i -g specrune@latest`。
- 现有规格明确写着「不做自动/后台检查更新」（`.specrune/spec/backend/cli-commands.md`），本需求会改写这条边界。
- 安装器已有「project 缺 `.specrune/workflow.md` 时自动执行 `specrune init`」的先例，说明自动调 CLI 并非新机制。
- CLI 父包（`specrune`）只发布 `npm/cli/lib/` 与平台二进制，**不包含宿主插件模板**；`.opencode/plugins/specrune.ts` 等模板由独立的 `specrune-opencode` / `specrune-pi` / `specrune-claude` / `specrune-codex` / `specrune-dsh-host` 包提供。
- 目标机器上的 CLI 是通过 `specrune-opencode` 的依赖树安装的（`dependencies.specrune`），因此全局安装器与 CLI 理论上是同一版本；实际不一致的是「npm 全局安装的版本」与「project 里由旧安装器落盘的插件/状态版本」。
- 存量 0.9.3 插件本身不含自动升级代码；只有它写死的二进制路径被 npm 全局升级替换成新版时，下一次 `hook-serve` 才会运行到新代码。路径未被替换（npx 缓存 / 项目本地 node_modules）时只能手动重装一次。

## Decisions

- 默认行为采用「安全自动」：只自动写可机械判定的内容；用户改过的文件、不可逆迁移、冲突只报告并给出手工命令。
- **范围收敛（2026-11-12 用户决定）**：自动升级主体放在宿主插件层，Go CLI 只保留最小 `hook-serve` 触发点；不新增 CLI 命令、不改 `update` 主流程、不改 `doctor`。
- 升级动作复用现有命令：项目骨架跑 `specrune update --yes`，宿主插件跑 `specrune-<adapter> install --scope project --dir <root>`；不把插件模板塞进 CLI 父包。
- 版本基准以当前可用的 `specrune-<adapter>` 安装器与其依赖的 CLI 为准；两者理论同版本，不单独设计跨版本对齐。
- 自动升级默认开启，配置 `auto_update.enabled: false` 可关闭；覆盖所有检测到的 project 级宿主安装。
- 触发点采用会话首轮后台执行：每项目每 CLI 版本只检测一次，升级不阻塞当前轮注入。
- 存量迁移采用「允许最小 hook 改动」：`hook-serve` 做轻量检测与 detached spawn，存量 0.9.3 插件在路径被替换后可自动闭环；路径未被替换时提示手动重装一次。

## Requirements

- R1 检测：`hook-serve` 的 `session.context` 入口比较当前 CLI 版本与项目 `.specrune/.version`，开发占位符与降级不触发。
- R2 项目骨架升级：检测到落后时 detached spawn `specrune update --yes`，不阻塞当前轮；非交互冲突跳过、迁移按备份执行。
- R3 宿主插件升级：扫描 `.specrune/.state/plugins/*.json`，对落后 adapter 定位 `specrune-<adapter>` 并 spawn `install --scope project --dir <root>`；找不到安装器只记录命令。
- R4 可见性：OpenCode / Pi 插件读取自动升级状态，在下一轮易变段提示结果与「重启宿主后插件生效」；日志落在 `.specrune/.state/auto-update.log`。
- R5 幂等与不阻塞：每项目每 CLI 版本只触发一次；锁 + 原子状态防并发；失败不向 hook 响应返回错误，同一版本不重复重试。

## 验收标准

- [ ] npm 全局 CLI 升级后，旧 project 在会话首轮自动把 `.specrune/.version` 对齐，模板按 `update` 语义更新。
- [ ] 用户改过的文件与不可逆迁移不被静默覆盖；跳过项与手工命令可在状态/日志/易变段看到。
- [ ] 宿主插件状态版本落后时自动调用对应安装器重装，不再出现「PATH 是 0.9.4、插件仍用 0.9.3」（存量路径未被替换的情况有明确提示）。
- [ ] 自动升级失败、锁占用或超时不阻塞会话，下一轮不重复轰炸。
- [ ] 开发构建（如 `0.1.0-dev`）与降级场景不触发自动升级。

## 交付物

- `hook-serve` 最小触发点与 `.specrune/.state/auto-update.*` 状态/锁实现。
- OpenCode / Pi 插件的易变段可见性提示。
- 覆盖检测、去重、失败降级与插件升级路径的自动化测试，以及相关规格更新。

## Out of Scope

- 新增 CLI `auto-update` 命令、重构 `update` 主流程、修改 `doctor` 输出。
- npm 全局包自身自动升级（仍由 `npm i -g specrune@latest` 负责）。
- prerelease / beta 通道与增量更新。
- 跨大版本的破坏性迁移自动执行。
- 用户配置关闭后的后台升级。

## Open Questions

- 无。剩余实现细节由 `design.md` 的「安全与并发」「兼容与迁移」两节约束。
