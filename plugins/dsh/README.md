# specrune-dsh-host

SpecRune 的 DSH 标准组合包：DSH 宿主桥（逐轮上下文注入）+ 三个 subagent provider（implement / check / research）+ 任务面板。

一个包同时是四样东西，全部由 `package.json` 声明：

| 角色 | 声明 |
|---|---|
| 组合包 | `dsh.bundle.patch` → `./cordis.patch.yml`（5 条插件行） |
| 宿主桥 | `main` / `exports["."]` → `plugin.js` |
| 面板 Host 半侧 | `exports["./panel"]` → `panel/lib/index.js`（loader 行 `specrune-dsh-host/panel`） |
| Web Client 半侧 | `dsh.client` + `exports["./client"]` → `panel/lib/client.js`（由裸包名行承载） |

## 安装

在 DSH 的 **Plugins 页**搜索 `specrune-dsh-host` 安装并启用。命令行等价形态：

```bash
dsh plugin --profile <profile> add specrune-dsh-host
```

装好以后，插件页会显示本包的标题/描述/图标，5 个组件（宿主桥、三个角色工具、面板）由
组合包的 `cordis.patch.yml` 一起挂载。`specrune` CLI 是本包 `dependencies` 里的精确
版本依赖，平台二进制随依赖树落进 profile——**不需要全局装 specrune**，也支持
`SPECRUNE_BIN` / `SPECRUNE_BIN_APP` 显式覆盖。

## 更新与卸载

更新和卸载同样归 DSH 插件管理器：

- 更新：Plugins 页点更新，或 `dsh plugin --profile <profile> add specrune-dsh-host@<版本>`；
- 卸载：Plugins 页卸载，或 `dsh plugin --profile <profile> remove specrune-dsh-host`。

`specrune upgrade` 不再把 DSH 当 npx 安装器（它只升仍在走 npx 安装器的四个宿主）；
面板的宿主管理里也没有 DSH —— DSH 自己管自己。

## 状态与旧安装隔离

运行时状态放在与包目录解耦的 `<DSH_HOME>/specrune/state/`（`DSH_HOME` 缺省 `~/.dsh`）：
`active-repo`（宿主桥每轮写的「最近活跃仓库」）与 `ui-state.json`（面板 UI 状态）。
插件升级/重装替换包目录，状态不受影响。

0.2.0 及更早由自定义安装器装配，把包副本写在 `<DSH_HOME>/specrune/`（`specrune-install.json`
登记）。0.3.0 首次激活时自动**隔离**它：只把登记过的代码类条目移进
`<DSH_HOME>/specrune/backup-<yyyyMMddHHmmss>/`，`state/` 原地保留（就是新状态目录的位置），
不删除任何用户文件。隔离幂等；失败只记日志，不阻断插件启动。

配置 `quarantineLegacy` 可改这一行为：`auto`（默认）/ `off` / `dry-run`。
手动执行同一隔离：

```bash
specrune-dsh cleanup         # 把旧安装代码副本移到 backup-<时间戳>/（--dry-run 只看计划）
specrune-dsh status          # 打印 CLI 解析结果、状态目录与遗留目录
specrune-dsh --version
```

旧装配在 profile 里留下的 `specrune-panel` link 依赖成了孤儿：`dsh plugin --profile <p>
remove specrune-panel`（或 `pnpm remove`）可把它从 profile 清掉。备份目录确认不需要后
可以整体删除；旧 `<DSH_HOME>/specrune/` 从此只剩 `state/` 与 `backup-*`。

## 技能

包自带 `skills/specrune-goal/SKILL.md` 与 `skills/specrune-workflow-canvas/SKILL.md`，
由宿主技能注册表经 `ctx.skills.register` 注册（`source: bundled`），不需要往
`<DSH_HOME>/skills` 建发现链接。注册名单是 `plugin.js` 里的 `BUNDLED_SKILLS` 显式列表，
不扫目录——加技能要同时改名单。它们注册在宿主插件的 global 层，项目 `.dsh/skills` /
`.agents/skills` 或用户 `~/.dsh/skills` 的同名技能会覆盖——这正是「项目可覆盖」的期望语义。

`specrune-start` / `specrune-next` / `specrune-finish-work` 三个斜杠命令与
`specrune-before-dev` / `specrune-review` 等共享技能仍按项目/全局技能路径
（`.agents/skills/`、`~/.agents/skills/`）工作，由 `specrune skills install --adapter dsh`
安装。

## 面板

面板随本包走，不是独立 npm 包：Host 半侧是 `./panel` 子路径（组合包 patch 的
`specrune-panel` 行 `name: "specrune-dsh-host/panel"`），Client 半侧是 `./client`
（`dsh.client`，模块 id 等于包名 `specrune-dsh-host`）。面板路由与 UI 见
`panel/README.md`。

## 平台矩阵

| 适配器 | npm 包 | 安装方式 |
|---|---|---|
| `opencode` | `specrune-opencode` | `npx specrune-opencode install` |
| `pi` | `specrune-pi` | `npx specrune-pi install` |
| `claude` | `specrune-claude` | `npx specrune-claude install` |
| `codex` | `specrune-codex` | `npx specrune-codex install` |
| `dsh` | `specrune-dsh-host` | **DSH Plugins 页**（或 `dsh plugin add`）——不是 npx 安装器 |

Windows 上 `npm i -g` 生成的 `specrune.cmd` 是 shim，不能被直接 `spawn`：宿主桥
（`plugin.js`）统一经 `cmd.exe /d /s /c` 拉起，超时用 `taskkill /T /F` 杀整棵进程树；
面板侧把路径交给 DSH 自己的 `subprocess` 服务，由 DSH 处理 shim。

项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 靠正文首行规则
约束（技能仍可能出现在列表里，已知边界）。

## 市场条目

`market-entry.yml` 是提交给 `awesome-dsh-plugin` 目录（`data/plugins/SpecRune__SpecRune--plugins-dsh.yml`）
的条目：dshmarket 与 DSH 官方 Discover 共用这一份目录，一次提交覆盖两者。提交步骤：

1. fork `awesome-dsh-plugin` 仓库，把 `market-entry.yml` 复制为
   `data/plugins/SpecRune__SpecRune--plugins-dsh.yml`；
2. 核对 CI 形状校验：文件名 slug 与 `url` 一致（`https://github.com/SpecRune/SpecRune/tree/master/plugins/dsh`）、
   `name: SpecRune/SpecRune#dsh`、`category: workflow`、`description.en` 单行且句号结尾、
   `dsh.bundle` 指向 `plugins/dsh` 子包；
3. 开 PR 提交（每 PR ≤3 条）。

前置检查：**npm 新版本发布后 24h 内 `dsh plugin add`（经 registry 解析）可能还查不到新版本**；
先 `npm view specrune-dsh-host@<版本> version` 确认可见，再提交条目。
