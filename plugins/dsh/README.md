# specrune-dsh-host

SpecRune 的 DSH 宿主桥与任务面板安装器。安装器负责：

- 机器级中立目录 `<DSH_HOME>/specrune/`（默认 `~/.dsh/specrune/`）：宿主桥、定位链、面板跟随、locale、agents、DSH 专属技能（`skills/`）与面板；
- profile 组合包登记：`<DSH_HOME>/profiles/<DSH_PROFILE 或 desktop>/package.json` 的
  `dsh.profile.bundles` 追加 `specrune-dsh-host`（幂等、追加到末尾）。5 条插件行住在包自己的
  `cordis.patch.yml`（`package.json` 的 `dsh.bundle.patch` 指向它），安装器不再往 profile 的
  `cordis.patch.yml` 写任何条目——面板因此把这 5 条显示成该包「包含的组件」；
- 整机共用**一份**全局 `specrune`：安装期把它的绝对路径写进
  `<中立目录>/specrune-install.json` 的 `cliPath`，`locate.js` 与面板都先读它。
  不再往 `<中立目录>/bin/` 复制二进制（旧版留下的副本卸载时清掉）；
- pnpm 把 `specrune-dsh-host` 与 `specrune-panel` 链进 profile 的 `node_modules`。

## 安装

```bash
npx specrune-dsh-host install
```

不带子命令等价 `install`，安装前会打印本次 scope 与目标目录。

安装器不进 npm 全局，事后的状态与卸载同样经 npx 取用：`npx specrune-dsh-host status`、
`npx specrune-dsh-host uninstall`。想把安装器常驻时，
`npm i -g specrune-dsh-host && specrune-dsh install` 是等价做法，之后可以直接用 `specrune-dsh`。
机器上没有全局 `specrune` 时安装器会当场 `npm i -g specrune@<本包版本>`
补上；非交互环境（CI、`--dry-run`、没有 TTY）不装，直接打印安装命令并非 0 退出。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包只保留 DSH 的中立目录落点、组合包登记与
pnpm link。用户入口是 `npx specrune-dsh-host install`（安装器常驻后是 `specrune-dsh install`）。

`DSH_HOME` / `DSH_PROFILE` 可覆盖落位；`-g`（等价 `--scope global`，DSH 默认就是
global）/ `--home` / `--profile` / `--dry-run` / `--force` 见
`specrune-dsh install --help`。共享安装器也接受 `--developer`，但 DSH 不初始化项目，
该值不参与 DSH 安装。

没有 `upgrade` 子命令：npm 渠道下 `specrune upgrade` 在升完 CLI 后经 npx 重装本安装器；
手动升级是带上版本号重跑安装命令（`npx specrune-dsh-host@<版本> install`），它会刷新
`--home` / `--profile` 指的那一处安装。`specrune-dsh --version` 打印本包版本。

### 安装模式与五宿主矩阵

同一宿主在同一台机器上只能选一种模式：两处同时启用会每轮重复注入，技能也会在两处同名出现。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**；技能 `--scope` 由 `specrune skills` 单独决定（Codex 的技能可用 global，只有插件必须 project；DSH 技能与插件都只有 global）。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | —（自动纠正为 project） | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

本适配器是 `dsh`，**只支持 global**：集成装在机器级 `~/.dsh/`，传
`--scope project` 会被纠正为 global 并打印提示。global 模式下项目里只有
`.specrune/`；技能落 `~/.agents/skills/` 并链接到 `<DSH_HOME>/skills/`。

Windows 完整示例（PowerShell）：

```powershell
npm i -g specrune
specrune init --developer "你的名字"
npx specrune-dsh-host install   # 只能 global
```

Windows 上 `npm i -g` 生成的 `specrune.cmd` 是 shim，不能被直接 `spawn`：宿主桥
（`plugin.js`）统一经 `cmd.exe /d /s /c` 拉起，超时用 `taskkill /T /F` 杀整棵进程树；
面板侧把路径交给 DSH 自己的 `subprocess` 服务，由 DSH 处理 shim。

技能由 CLI 统一安装：`specrune skills install --adapter dsh --scope global`；
`specrune skills migrate --scope global` 可把项目技能收拢到全局。项目根放
`.specrune-disabled` 可禁用该项目的自动注入；DSH 没有 explicit-only 等价机制，
`specrune-setup` 靠正文首行规则约束（技能仍可能出现在列表里，已知边界）。

## 卸载

```bash
npx specrune-dsh-host uninstall   # 安装器常驻时用 specrune-dsh uninstall
```

取消组合包登记、摘掉发现链接、擦除旧装配残留的 profile 受管块并删除中立目录。
旧装配（profile patch 里有 `# --- specrune managed` 块）在**重装时自动迁移**：先摘块、
再登记组合包——反序会让同 id 在组合包层与 profile 层各插一次。`specrune-dsh status`
会报告 `bundle.selected` / `bundle.staleBlock`，残留块与未登记都能一眼看出。

## 面板

面板是 `specrune-panel` 子包，随本包的 `panel/` 目录落盘，并由组合包 patch 里的
`specrune-panel` 行挂载；不单独安装。
