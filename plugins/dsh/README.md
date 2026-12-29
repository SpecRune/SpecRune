# specrune-dsh-host

`specrune-dsh-host` 在 DSH 中注册以下四个组件。

| 组件 | 用途 |
|---|---|
| `specrune` | 宿主桥，逐轮注入 SpecRune 上下文并提供子代理角色 |
| `specrune-subagent-implement` | 通过 `specrune_implement` 委派实现 |
| `specrune-subagent-check` | 通过 `specrune_check` 委派检查 |
| `specrune-subagent-research` | 通过 `specrune_research` 委派调研 |

从 0.4.0 起，任务看板、任务详情、项目接入和工作树管理由独立的 SpecRune App 提供。DSH 包移除了 `./panel`、`./client` 及面板资源导出。原有任务、技能和会话数据保留。

## 安装

在 DSH 的 **Plugins 页**搜索 `specrune-dsh-host` 安装并启用。命令行等价形态：

```bash
dsh plugin --profile <profile> add specrune-dsh-host
```

`dsh.bundle.patch` 指向 `cordis.patch.yml`。DSH 启用组合包时挂载这四行。
正式发布包通过精确版本的 `dependencies.specrune` 提供 CLI，并随依赖自动装进
profile，不需要全局安装或手工下载。直接从源码目录 `npm pack` 的本地包使用 PATH 中的
`specrune`，也支持 `SPECRUNE_BIN` / `SPECRUNE_BIN_APP` 显式覆盖。

插件激活时自动调用该 CLI 执行 `specrune skills install --adapter dsh --scope global`
（传入 `--skills-dir <DSH_HOME>/skills`），把共享技能写入 DSH 原生目录
`<DSH_HOME>/skills/`；旧 `~/.agents/skills/` 安装由 CLI 按 adapter 迁移。已存在且被用户改过的文件由 CLI 保留并告警。安装失败只记告警，
不阻断插件启动。需要关闭自动安装时，在插件配置里设 `autoInstallSkills: false`。

## 更新与卸载

更新和卸载同样归 DSH 插件管理器：

- 更新：Plugins 页点更新，或 `dsh plugin --profile <profile> add specrune-dsh-host@<版本>`；
- 卸载：Plugins 页卸载，或 `dsh plugin --profile <profile> remove specrune-dsh-host`。

`specrune upgrade` 不管理 DSH 组合包。升级后请重新加载 DSH。若曾手工添加
`specrune-dsh-host/panel`，需移除该自定义注册。标准安装会随组合包更新自动移除面板。

## 旧安装与历史数据

新版不再逐轮写入 `active-repo`，也不读写面板的 `ui-state.json`。已有
`<DSH_HOME>/specrune/state/` 文件保留原位，`DSH_HOME` 默认是 `~/.dsh`。

0.2.0 及更早由自定义安装器装配，把包副本写在 `<DSH_HOME>/specrune/`（`specrune-install.json`
登记）。从 0.3.0 起，宿主桥首次激活时自动**隔离**它：只把登记过的代码类条目移进
`<DSH_HOME>/specrune/backup-<yyyyMMddHHmmss>/`，`state/` 原地保留，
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

包自带 `skills/specrune-goal/SKILL.md`，由宿主技能注册表经 `ctx.skills.register` 注册
（`source: bundled`），不需要往 `<DSH_HOME>/skills` 建发现链接。它注册在宿主插件的
global 层，项目 `.dsh/skills` / `.agents/skills` 或用户 `~/.dsh/skills` 的同名技能会
覆盖它——这正是「项目可覆盖」的期望语义。

`specrune-start` / `specrune-next` / `specrune-finish-work` 三个斜杠命令与
`specrune-before-dev` / `specrune-review` 等共享技能按项目共享 `.agents/skills/`、
全局原生 `~/.dsh/skills/` 工作；插件激活时由随包 CLI 自动安装
（见「安装」），也可手动运行 `specrune skills install --adapter dsh` 排查或刷新。

## 受控 Goal

用户可在 macOS 或 Linux 终端调用 `specrune-dsh-goal --help`。该命令随包提供，也可用 `node /path/to/package/bin/specrune-dsh-goal.mjs`。先在 DSH 主会话核对 `specrune task current --json`，按[授权、暂停与恢复说明](../../docs/goal-guard/README.md)操作。

前台入口通过 `dsh headless` 逐步启动独立会话，使用临时 `DSH_HOME`、只读预设和禁用内置工具、原生目标续轮的补丁。只使用环境提供的模型配置，无法读取原桌面配置。实际使用会把任务材料交给模型并可能产生费用。`preview` 和 `status` 不占用工作树。用 `specrune-dsh-goal status --current --context-key KEY` 核对运行号和进度。同一绑定可用 `resume --current --context-key KEY` 按 `requiredFlags` 补充原参数。在受信项目中用 `--verify @verify.json` 可复用验证配置。撤权和按任务引用接续要带原 `--run`。复审后恢复到收尾会先复验，详见[交付物与恢复说明](../../docs/goal-guard/README.md)。已有原生目标时继续用原生驱动，不要同时运行终端入口。

## 平台矩阵

| 适配器 | npm 包 | 安装方式 |
|---|---|---|
| `opencode` | `specrune-opencode` | `npx specrune-opencode install` |
| `pi` | `specrune-pi` | `npx specrune-pi install` |
| `codex` | `specrune-codex` | `npx specrune-codex install` |
| `dsh` | `specrune-dsh-host` | **DSH Plugins 页**（或 `dsh plugin add`）——不是 npx 安装器 |

Windows 上 `npm i -g` 生成的 `specrune.cmd` 是 shim，不能被直接 `spawn`：宿主桥
（`plugin.js`）统一经 `cmd.exe /d /s /c` 拉起，超时用 `taskkill /T /F` 杀整棵进程树。

项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 靠正文首行规则
约束（技能仍可能出现在列表里，已知边界）。

## 市场条目

`market-entry.yml` 是提交给 `awesome-dsh-plugin` 目录（`data/plugins/SpecRune__SpecRune--plugins-dsh.yml`）
的条目：dshmarket 与 DSH 官方 Discover 共用这一份目录，一次提交覆盖两者。提交步骤：

1. fork `awesome-dsh-plugin` 仓库，把 `market-entry.yml` 复制为
   `data/plugins/SpecRune__SpecRune--plugins-dsh.yml`；
2. 核对 CI 形状校验：文件名 slug 与 `url` 一致（`https://github.com/SpecRune/SpecRune/tree/main/plugins/dsh`）、
   `name: SpecRune/SpecRune#dsh`、`category: workflow`、`description.en` 单行且句号结尾、
   `dsh.bundle` 指向 `plugins/dsh` 子包；
3. 开 PR 提交（每 PR ≤3 条）。

前置检查：**npm 新版本发布后 24h 内 `dsh plugin add`（经 registry 解析）可能还查不到新版本**；
先 `npm view specrune-dsh-host@<版本> version` 确认可见，再提交条目。
