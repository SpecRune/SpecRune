# specrune-codex

首次安装默认通过 Codex 原生插件提供三个会话 Hook，并为当前用户安装共享技能和 implement、check、research 三个子代理。macOS 和 Linux 的 arm64、x64 还提供 [specrune-goal](goal/specrune-goal/SKILL.md) 和 Bash 前置检查。已有安装沿用原来的范围和 Hook 来源。

## 全局安装

需要支持本地插件市场的 Codex CLI 和共享的 `specrune` 命令。在项目目录中预览，确认范围、
CLI 路径和 Hooks 来源后再安装。

```bash
npx specrune-codex install --dry-run
npx specrune-codex install
npx specrune-codex status --json
```

1. 对尚未初始化的项目，在项目根运行一次 `specrune init --developer 你的名字`。
   没有 `.specrune/` 或根目录有 `.specrune-disabled` 时跳过自动注入。
2. 在 Codex 的 `/hooks` 中审阅并信任 `SessionStart`、`UserPromptSubmit` 和 `SubagentStart`。
   若同时安装了 Goal，再核对 Bash 的 `PreToolUse`。安装器不授予信任。插件列表未刷新时重启客户端，再新开会话。
3. 需要暂停注入时，在 Codex 插件页停用 `specrune@specrune-local`。重跑 `install` 可重新启用插件、
   修复缺失的受管文件。`status --json` 的 `hookMode` 显示 `plugin` 或 `file`，
   `hooks.hook` 和插件模式下的 `hooks.incomplete` 反映配置情况，信任状态以 Codex 为准。

### 选择安装方式

| 需求 | 新装命令 | Hooks 来源 |
|---|---|---|
| 多个项目共用，随 Codex 插件启停 | `npx specrune-codex install -g` | 原生插件，可显式指定 `--hooks plugin` |
| 全局安装，沿用文件配置 | `npx specrune-codex install -g --hooks file` | 用户目录的 `hooks.json` |
| 只在当前项目安装 | `npx specrune-codex install --scope project` | 项目的 `.codex/hooks.json` |

`-g` 等价于 `--scope global`。显式全局安装不初始化项目。项目安装缺少
`.specrune/workflow.md` 时会先运行 `specrune init`。在 Windows PowerShell 中可用以下命令。

```powershell
cd C:\path\to\project
npx specrune-codex install --scope project --developer "你的名字"
```

### 切换安装方式

安装器检查用户配置及工作目录到 Git 根之间的项目配置。显式指定项目路径时从目标目录开始检查。检测到其他来源的 SpecRune 插件、文件或内联 Hooks
时会停止，`--force` 也不会绕过重复注入检查。安装器不会扫描其他仓库。

1. 运行 `npx specrune-codex status --json` 确认当前安装。旧清单没有 `hookMode` 时沿用文件模式。
2. 卸载时可先加 `--dry-run` 预览。已有项目安装时，在每个相关仓库执行
   `npx specrune-codex uninstall --scope project`。已有全局宿主时执行
   `npx specrune-codex uninstall -g`。其他市场的插件请通过原安装入口卸载。
3. 选择上表中的一种方式重新安装，随后在 `/hooks` 中核对当前安装的事件。

旧版会把 `-g` 纠正为项目安装。升级后如需继续操作项目文件，请显式传 `--scope project`，
尤其是带有 `--dir <项目根>` 的脚本。

## 只安装原生 Hooks 插件

已有共享 CLI、技能和子代理并自行管理时，可单独管理当前用户的 `specrune@specrune-local`。
`plugin` 子命令不接受范围参数，不初始化项目，也不安装或卸载共享技能和子代理。受支持的平台会随原生插件安装或移除插件内的 Goal 技能。
默认全局安装已包含这个插件，无需重复执行。

```bash
npx specrune-codex plugin install --dry-run
npx specrune-codex plugin install
npx specrune-codex plugin status --json
npx specrune-codex plugin uninstall --dry-run
npx specrune-codex plugin uninstall
```

`plugin status --json` 的 `installed` 和 `incomplete` 显示插件是否安装及是否需要修复。
安装后同样需要在 Codex 的 `/hooks` 中审阅会话事件和可用的 Goal 处理器。

## 由用户在终端运行共享 Goal

先选定独立工作树。这里的前台命令与下节的原生 Goal、Persistent 使用独立的守卫，同一工作树只能选择一种。已有匹配的原生目标时优先保留原会话。新版 `preview` 和 `status` 不占位。用户确认后才会建立 `.specrune/.runtime/goal-v1.json`，只要记录存在，专用守卫就会拒绝新绑定。旧版预览可能留下该文件。首次原生绑定在验证完成后才一次登记目录和回执。未绑定、任务变化或竞争失败时不会留下空占位。已有 `.specrune/.runtime/codex-goal/` 目录的工作树仍无法启动共享驱动，即使目录看起来是空的也请保留。切换方式请使用另一工作树，保留现场以便查证和恢复。

安装本 npm 包提供的 `specrune-codex-goal` 命令后，在已激活任务的工作树根目录，用主会话 `specrune task current --json` 给出的身份和完整任务引用预览。下例预览单个文件和对应的本地验证命令，不会授权运行。

```bash
specrune-codex-goal preview --context-key "$KEY" --task "$REF" --file result.txt --verify '["node","check.mjs"]'
```

预览不派发模型。用户在终端明确批准 `run` 后，每份提议都会通过独立、临时的 `codex exec` 会话生成。使用只读沙箱并停用内置 shell、网页搜索、插件、应用和原生 Goal。请先核对受信的本机配置、MCP、模型服务与可发送的材料。命令需要支持这些选项的 Codex CLI。缺能力、会话异常或结果不明时停止。可用 `specrune-codex-goal status --current --context-key "$KEY"` 找回同一绑定的运行号。同一绑定可用 `resume --current --context-key KEY` 按 `requiredFlags` 补充原参数。在受信项目中用 `--verify @verify.json` 可复用验证配置。撤权和按任务引用接续要带原 `--run`。复审后恢复到收尾会先复验，详见[交付物与恢复说明](../../docs/goal-guard/README.md)。模型不得自行批准或启动该命令。

## 使用 Codex Goal 或 Persistent

Codex 插件提供技能和 Hook，守卫通过主程序的 `specrune goal` 命令执行。使用时需要 Git 和配套的 SpecRune CLI，无需安装 Go 或 Python。其他平台及全局 `--hooks file` 模式保留原来的三个会话事件。

| 安装方式 | 调用方式 | Goal 位置 |
|---|---|---|
| 默认全局插件或 `plugin install` | `$specrune:specrune-goal` | Codex 插件内的 `skills/specrune-goal/` |
| `install --scope project` | `$specrune-goal` | 项目的 `.codex/skills/specrune-goal/` |

在同一线程确认所需的 Goal 或 Persistent 模式可用，再明确任务和允许的操作。开启模式、安装插件或询问进度都不会授权执行。Persistent 会话不需要再创建一个 Goal。例如，在已绑定任务的全局安装中可以这样发起请求。

> 用 $specrune:specrune-goal 推进当前已批准的任务。先核对分支、任务、验收标准和工作流。只允许实现和验证。不要结束任务、提交、归档或写入外部系统。

通过宿主安装器执行 `status --json`，检查 `goal.installed`、`goal.hook`、`goal.supported` 和 `goal.runtime`。新版的 `goal.runtime` 为 `cli`。已登记的处理器仍需由用户在 Codex 中审阅。

### 从旧插件升级

1. 在原线程用原安装核对任务和回执。旧回执没有记录本次绑定的标识，无法判断中途是否换过任务。先按原授权处理正在运行或中断的任务。新版不会凭旧回执继续完成或归档。若提示 CLI 路径不一致，请保留现场，用原安装核对，不要改写或删除回执。
2. 确认没有待处理任务后，升级共享 CLI，运行 `specrune goal --help` 检查命令。若原 CLI 还不支持安装锁，先手动更新共享 CLI。
3. 在原范围重装插件。安装器只清理旧 Goal 清单中可核对且没有被修改的程序和脚本。项目升级还可能清理旧宿主清单登记的 `.codex/specrune/bin/specrune` 或 `specrune.exe`。若 `SPECRUNE_BIN` 或 PATH 指向待清理的程序（包括通过符号链接），预览和安装都会停止。请改用独立安装的 CLI 后重试。
4. 在 Codex 的 `/hooks` 中核对更新后的命令并自行决定是否信任。新绑定开始后，若切换到其他任务再切回，原授权会失效。

安装器与 Goal 共用工作树锁。如果提示锁被占用，等当前操作结束后再试。升级或卸载全局插件前，请确认其他工作树没有活动任务或待恢复记录。安装器无法遍历所有仓库。

### 自有本地市场

已有共享技能和子代理时，可以把本机原生插件导出到一个尚不存在的目录。先建好父目录，在市场配置里将 `specrune` 的来源指向 `./plugins/specrune`。

```sh
npx specrune-codex bundle --out ./plugins/specrune --cli "$(command -v specrune)"
```

`--cli` 指定的路径同时用于三个会话事件、Goal 的 `PreToolUse` 和技能中的守卫命令。省略它时使用 `PATH` 上的 `specrune`。此命令只导出文件。使用 Codex 注册市场、安装插件并核对 Hook 信任。一个项目只启用一套 SpecRune Hook。切换前停用并移除原有来源。

### 执行与恢复

在同一 Codex 线程和工作树中，用技能指定的 CLI 执行 `specrune goal <动作> --ref <完整任务引用>`。例如 `specrune goal status --ref .specrune/tasks/01-31-my-task` 只核查任务状态。若提示 CLI 或绑定已变化，请先用原来匹配的安装核实结果，保留回执，不要直接重做。程序处理完请求即退出。没有常驻进程或监听端口。状态存在 Git 已忽略的 `.specrune/.runtime/codex-goal/`，每个工作树的受保护操作串行执行。不要把运行记录提交到 Git。

| 动作 | 核查和副作用 |
|---|---|
| `pin` | 记录当前叶子任务、分支、线程、任务目录身份、PRD 和工作流，拒绝重复占用 |
| `status` | 核验相同任务和阶段，已归档时检查实际 Git 记录 |
| `finish` | 在专用的临时 Git 工作树中执行 CLI，重新核验来源、评审和会话后，向已核验目录写回完成状态 |
| `archive` | 要求完成凭证和已提交的任务资料。在临时工作树验证归档，再核对原件、移动目录、清理绑定和缓存，最后只提交任务移动并核对提交树 |
| `recover` | 根据原始任务摘要、完成凭证或 Git 历史恢复可证实的阶段，不重放写入 |
| `release` | 提前结束健康运行的本地保留状态，保留任务及绑定 |

使用有独立基线的工作分支。涉及其他写入者时，整个工作过程也应使用专属工作树。项目自定义 `after_finish`、`after_archive` 命令不能安全重定向到精简工作树，组件会拒绝相应自动操作。仅在允许本地 Git 提交且项目策略允许时归档。在线模式仅使用来源一致的现有缓存，依据项目要求检查时效。不要仅凭缓存存在、测试全绿或归档目录存在判断验收通过。

配置了 `session_auto_commit: false` 的项目会在移动前停止，保留人工提交策略。

若写入期间中断，在恢复前暂停同一工作树内所有提交，包括会话记录的自动提交。先检查 JSON 回执给出的文件、`git status --short`、`git diff --cached` 和归档目录。提交被拒时可能已移动且解绑。不得绕过 Git 钩子、自动清空索引或重新归档。已提交但缺回执时使用 `recover`。证据不全或身份有冲突时保留现场，人工核对。插件不能强制外部进程遵守锁，直接 shell 拦截也不能覆盖嵌套脚本、其他工具或任意系统写入。

## CLI 和安装器

两种安装范围共用全局 `specrune` CLI，三个会话 Hook 都通过其绝对路径调用 `codex-hook`。
机器上找不到 CLI 时，交互终端会尝试运行 `npm i -g specrune@<本包版本>` 补上。
非交互环境请先运行 `npm i -g specrune`，否则安装器报错退出，不写入宿主文件。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包负责 Codex 的落点、模板、原生插件管理与
`hooks.json` 键级合并。用户入口是 `npx specrune-codex install`（安装器常驻后是 `specrune-codex install`）。

通过 npx 可直接运行 `npx specrune-codex status`、`npx specrune-codex uninstall` 等命令。
`npm i -g specrune-codex` 只把安装器加入 PATH。随后运行 `specrune-codex install` 才会安装宿主。

### 安装模式与四宿主矩阵

同一宿主应选一种安装范围，避免重复注入和同名技能。下表 global / project 指**插件安装范围**。技能随插件安装到相同范围，也可用 `specrune skills` 单独管理。DSH 插件只支持 global，但技能支持 project。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `codex` | `specrune-codex` | ✓ | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | ✓（技能） |

## 文件位置

| 范围 | Codex 根目录 | 技能目录 | 安装清单 |
|---|---|---|---|
| project | `<项目>/.codex/` | `<项目>/.agents/skills/` | `<项目>/.specrune/.state/plugins/codex.json` |
| global | `CODEX_HOME`，默认 `~/.codex/` | `~/.agents/skills/` | `<Codex 根>/specrune-install.json` |

两个范围都在 Codex 根目录下写入 `agents/specrune-{implement,check,research}.toml`。
修改 Codex 根目录不会改变共享技能目录。原生插件通过 Codex CLI 注册个人市场，源文件位于
`<Codex 根>/specrune-marketplace`，不会再往根目录的 `hooks.json` 添加事件。
`specrune-setup` 只能由用户显式调用（`agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`）。

文件模式只增删 `hooks.json` 中属于 SpecRune 的条目。下面是两个安装范围共用的三个会话事件。Goal 另为 Bash 添加 `PreToolUse`，通过同一 CLI 执行 `specrune goal hook`。

```json
{
  "hooks": {
    "SessionStart": [
      { "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 3 }] }
    ],
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 3 }] }
    ],
    "SubagentStart": [
      {
        "matcher": "^specrune_(implement|check|research)$",
        "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 30 }]
      }
    ]
  }
}
```

如果同一对象中有重复键（包括写成 Unicode 转义的同名键），安装和卸载都会停止。请先核对并合并重复项，再重试。
单独执行 `goal install` 时，已有的会话 Hook 必须与项目安装清单中的 CLI 路径和包内事件模板匹配。遇到来源冲突时，请先检查命令、参数和 matcher。

用户自己的其它事件、分组与顶层键原样保留。同一事件里已经有本工具组且
matcher 与模板一致时只更新命令，不重复追加；升级（路径变化）也只会替换旧
命令。遇到无法解析的配置会保留原文件并提示。项目已安装受管 Goal 时，若项目被禁用，或无法同时更新会话 Hook 和 Goal，重装会在写入宿主文件前停止。
请先核对项目启用状态和 `.codex/hooks.json`，修好后重新执行 `install --scope project`。
卸载时只摘除本工具的条目，依次清理
空分组、事件和 `hooks` 键。顶层 `description` 只在仍是模板原文时删除。
项目级卸载会清理旧宿主清单中登记且内容摘要匹配的 `.codex/specrune/bin/specrune`（Windows 为 `specrune.exe`），并回收空目录。清单缺失、损坏或未登记该程序时，即使用 `--force` 也会保留文件。旧程序的登记路径不规范、条目重复或缺少有效的 SHA-256 摘要时，重装和卸载都会停止，请先核对项目清单。升级或卸载后若有遗留副本，请先核对文件来源和用途。

安装清单记录版本、Hooks 来源、CLI 路径和受管文件的哈希。`hooks.json` 按条目管理，不会按整文件哈希删除。

## 命令

```bash
specrune-codex install   [-g | --scope project|global] [--hooks plugin|file] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-codex uninstall [-g | --scope project|global] [--dir <路径>] [--dry-run] [--force]
specrune-codex status    [-g | --scope project|global] [--dir <路径>] [--json]
specrune-codex bundle --out <新目录> [--cli <绝对路径>]
specrune-codex --version
```

- `-g` 和 `--scope` 不能同时使用。不带子命令等价于 `install`。
- 首次安装未指定范围时，`--dir`、`--developer` 或追踪参数会选择项目安装。其他情况下默认全局安装。
- 已有安装且省略范围时，`install` 优先沿用项目安装，其次沿用全局安装。沿用全局文件模式时仍会为当前项目补齐缺失的 `.specrune/`。全局插件模式默认不初始化项目。
- `status` 和 `uninstall` 按已有安装清单选择范围和 Hooks 来源。两处都有清单时需要显式指定范围，即使其中一份清单损坏也不会自动切换到另一处。
- 项目级 `--dir` 指定项目根。省略时依次查找最近的 `.specrune/` 祖先、Git 工作树根、当前目录。
- 全局 `--dir` 直接指定 Codex 根目录，可用相对路径，优先于 `CODEX_HOME`。环境变量须使用绝对路径。两者都不能指向文件系统根。自定义目录须与 Codex 实际使用的目录一致。
- 文件模式允许 Codex 根目录是目录链接。原生插件要求使用真实目录。为避免跨范围操作，安装器遇到链接形式的 `agents/`、`hooks.json` 或安装清单时会停止并提示检查。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 允许安装时覆盖、卸载时删除已修改的受管子代理，也允许清理旧宿主清单仍有登记的已修改 CLI。旧 Goal 技能、程序和脚本仍须通过摘要检查。
- 自动初始化项目时，安装器将 `--tracker*` 传给 `specrune init`。online 需同时给出 `--tracker-type`、`--tracker-owner` 和 `--tracker-project`。
- 手动升级时带版本号重跑安装命令，如 `npx specrune-codex@<版本> install -g`。`--version` 打印本包版本。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从旧版 `init --codex` 迁移

旧版 `specrune init --codex` 会写 `<项目>/.codex/`，文件名为下划线形态
（`agents/specrune_implement.toml`）。新版安装器写连字符形态
（`agents/specrune-implement.toml`），两者靠 TOML 内的 `name` 字段区分身份，
两套同时存在会让 Codex 看到重复的子代理定义。

请在项目里
手工删除旧版写入的 `.codex/agents/specrune_*.toml`（下划线形态），并从
`.codex/hooks.json` 移除 `command` 为裸 `specrune codex-hook` 的旧分组（新版写的是
绝对路径 + `codex-hook`，不受影响）；用户自己的
hooks 与其它事件保留。已装新插件的项目（连字符 agents 或状态文件）不要动 hooks
里的新分组。内容已改过的文件先备份再删。

## 开发

在仓库根目录运行 `task pr`。在 macOS 和 Linux 上可以单独复验原生守卫和插件。

```sh
go -C core test -count=1 -race ./internal/goalguard
task build
SPECRUNE_TEST_BIN="$PWD/bin/specrune" WF_CODEX="$(command -v codex)" node --test plugins/codex/test/*.test.mjs
```

Go 测试在临时 Git 仓库运行同一份主 CLI，验证共享入口与原生入口互斥、强制中断后的恢复和归档。测试无需模型账号，桌面 Persistent 的交互需在桌面环境另验。

原生守卫直接使用[核心的文档判定规则](../../docs/goal-guard/README.md#让核心读取任务文档)，和共享终端入口按同一套规则核对 PRD 范围、工作流与最终裁决。
