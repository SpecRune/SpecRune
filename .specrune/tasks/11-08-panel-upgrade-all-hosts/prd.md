# 面板升级覆盖项目内所有宿主

## Goal

面板的升级动作目前只跑 `specrune update`，它管 `.specrune/` 与 `.agents/skills/`；
项目里若同时装着 `.pi/` / `.opencode/` / `.claude/` / `.codex/` 的插件文件，升级
**一个都不碰**，那些宿主的旧副本原样留着，只能靠用户自己去敲 `doctor` 看告警。

本任务让升级一次覆盖全部：先跑 `update`，再对检测到的每个宿主批量执行项目级
`install --force`，一次点击把整个项目的宿主适配升到当前 CLI 版本。

## Decompose verdict

单任务。改动集中在 update 路由与升级弹层，链路是同一条，拆开会让「先 update
后宿主」的顺序失去意义。

## Confirmed Facts

（2026-11-08 逐条核实）

| # | 事实 | 位置 |
|---|---|---|
| 1 | 升级只跑 `update -y -f --allow-downgrade`，不含任何宿主安装器 | index.js:888 |
| 2 | 五个宿主目录都有已装检测 `PLATFORM_DIRS`（pi/opencode/claude/codex/dsh） | index.js:110-117 |
| 3 | 但平台区是 `!inspect.hasSpecrune && platformRow`——项目一已初始化就整块不渲染 | client.js:2219 |
| 4 | 所以已初始化项目的宿主状态**完全看不见**，检测白做 | 同上 |
| 5 | 安装器有 `--force`：覆盖已修改文件 + 忽略另一 scope 的检测 | installer-core.mjs:293 |
| 6 | pi/opencode/claude 两者 scope 都支持，`--dir` 指定项目根 | 各 install.mjs 用法行 |
| 7 | codex 只有 project（`actualScope` 恒纠正为 project） | codex install.mjs:533-535 |
| 8 | dsh 只有 global，且 `allowDir: false`（不认 `--dir`） | dsh install.mjs:891-893 |
| 9 | init 路由已有批量安装范式：`PROJECT_HOST_INSTALLERS` + `resolveExecutable` + 逐行 ✓/✗，单项失败不中断 | index.js:980-1010 |
| 10 | `--force` 只忽略另一 scope 的**检测**，不卸载它——两处会并存，安装器给 forceWarning | installer-core.mjs:1002-1008 |
| 11 | `status --json` 返回 `installed` 与 `otherScope`，但需先指定 scope | installer-core.mjs:1252-1273 |
| 12 | `update` 每次建全量备份 `.backup-<ts>/` | lifecycle.go `CreateBackup` |
| 13 | 上游已把迁移设为默认，面板**不再传** `--migrate`；传了反而错 | index.js:785、888 |
| 14 | `init` 是项目级一次性动作，建 `.specrune/`；宿主与它无关，无需按宿主重复 init | scaffold.go `InitProject` |
| 15 | 反过来宿主 project scope **依赖** `.specrune/` 已存在：安装器前置检查直接打回（`defaultRequireProject`），CLI 侧同样 fail-closed | installer-core.mjs:467-476、skillsinstall.go:432-437 |
| 16 | 升级按钮只在 `hasSpecrune` 的项目上出现，未初始化项目到不了这里——面板无需补判项目状态，也无需补 init | client.js 项目卡过滤 |

## Requirements

- **R1 检测面**：升级前探测每个宿主**任一 scope** 是否已装。项目目录存在即已装；
  目录不在时再查 `status --json` 的 global 侧（事实 11），命中则一并升级。不能只看
  项目目录——global 装的宿主项目里本来就没有目录（事实 10）。
  实测（2026-11-08）：`status --json` 两种 scope 都能跑，`installed` 如实反映状态，
  项目目录不存在时也照常返回 `false` 而不是报错。
- **R2 顺序**：先 `update`，成功后再逐个宿主。`update` 失败则不跑宿主。
- **R3 强制覆盖**：宿主一律带 `--force`（事实 5），与 `update -f` 同语义。
- **R4 scope 按宿主能力选**：codex 传 `--scope project --dir <项目根>`（它只认 project）；
  dsh 传 `--scope global` 且**不带** `--dir`（`allowDir: false`，带了直接 usagef）；
  其余三个传 `--scope project --dir <项目根>`。不靠安装器自己纠正——dsh 纠正时虽然
  能跑，但白多一条告警噪音（事实 7、8）。
- **R5 单项失败不中断**：沿用 init 的逐行 ✓/✗，全部跑完再汇总；有失败时整体状态是
  失败，日志里能看到是哪个宿主、什么原因（事实 9）。
- **R6 可观测**：宿主阶段的行实时进升级日志（已有流式通道），预览弹层在执行前说明
  「本次还会重装 N 个已检测到的宿主」。
- **R7 无检测命中**：只跑 `update`，行为与现在完全一致。
- **R8 不补 init、不补项目状态判断**：`.specrune/` 由 init 一次性建立，与宿主无关；
  升级入口只在已初始化项目上出现，安装器自己也会拦未初始化目录（事实 14-16）。

## Acceptance Criteria

- [ ] 已初始化项目升级时，检测到的宿主全部被执行，各带 `--force`
- [ ] codex 传 `--scope project`，dsh 传 `--scope global` 且不带 `--dir`
- [ ] `update` 失败时一个宿主都不跑
- [ ] 无宿主命中时命令序列与改动前逐字一致
- [ ] 某宿主安装器未装（`resolveExecutable` 抛）只记该行 ✗，其余宿主照常跑完
- [ ] 宿主阶段每行进日志，弹层可看到 ✓/✗ 与原因
- [ ] 断言钉住：`--force` 必带、dsh 不带 `--dir`、宿主阶段在 `update` 之后

## Deliverables

- `plugins/dsh/panel/lib/index.js`：宿主探测 + 批量升级段，接在 update 成功之后
- `plugins/dsh/panel/lib/client.js`：预览弹层的宿主数量说明
- `plugins/dsh/panel/test/source.test.mjs`：上述断言

## Out of Scope

- 全局 scope 的 dsh 重装是否要 `--home`/`--profile` 透传（先用默认值）
- 两处并存后的自动清理（事实 10，只提示不删）
- 安装器本身任何改动

## Open Questions

（无——用户已定：一次点击批量、一律 `-f` 强制覆盖）
