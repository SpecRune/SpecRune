# platform 拆分设计

## 目标与边界

CLI 退回「平台无关的后端 + 项目核心」，五个宿主各自成为独立分发的插件包。

| 归属 | 内容 |
|---|---|
| CLI 保留 | `.specrune/` 骨架、`.agents/skills`、workflow、`task` / `session` / `mem` / `specs` / `context` / `inject` / `hook-serve` / `dispatch`、`doctor`、`update`（仅核心）、`uninstall`（仅核心） |
| CLI 移除 | `Platform` 注册表、五个 `*_platform_install.go`、`*platform/` 资产、平台旗标、`PlatformTemplates`、`StructuredFileSpec`、`HomeManagedFileProvider`、平台相关的清单/擦除分支 |
| 插件包 | 运行时 glue、安装与卸载脚本、该宿主的 agent 定义与 commands、契约测试 |
| 留在 CLI 的共享资产 | `.specrune/workflow.md`、`.agents/skills`（2026-11-03 裁决） |

运行时身份（`DetectPlatform` / `ResolveSession` / `platformProjectEnv`）留在 CLI。它服务所有命令，不是安装逻辑。

安装位置（2026-11-03 裁决）：**全局优先**。OpenCode / Pi / Claude 写宿主用户级目录，DSH 写机器级 profile，Codex 保持项目级（现有规范不写全局 `config.toml`）。项目只留 `.specrune/` 与 `.agents/`。

## 仓库布局

```
plugins/
  shared/commands/          # 命令模板的规范源，打包时拷进各插件包
  opencode/                 # specrune-opencode
  pi/                       # specrune-pi
  dsh/                      # specrune-dsh（含 panel/ 子包）
  claude/                   # specrune-claude
  codex/                    # specrune-codex
core/internal/specrune/
  assets/skills/            # 仍由 CLI init 安装
  assets/commands/          # 源迁到 plugins/shared，Go 不再 embed
```

包名沿用现有 npm 约定，不加 scope：`specrune-opencode` / `specrune-pi` / `specrune-dsh` / `specrune-claude` / `specrune-codex`；面板仍叫 `specrune-panel`。

## 契约

### 后端命令面

| 命令 | 输入 | 输出 | 稳定性 |
|---|---|---|---|
| `hook-serve` | stdio 帧 | stdio 帧 | 冻结，帧格式不变 |
| `inject` | `--prompt` | 文本 | 冻结 |
| `context` / `context compile` | 模式、角色 | 文本 / 单行 JSON | 冻结 |
| `dispatch` | 角色、任务、上下文 | 单行 JSON | 冻结 |
| `task` / `session` / `mem` / `specs` | 现有参数 | 现有 `--json` 载荷 | 冻结 |
| `doctor` | `--json` | `version` / `installChannel` / 诊断项 | 新增字段向后兼容 |

冻结的判据：插件只依赖这些命令；命令删除或字段改名必须走弃用窗口。

### 插件安装器

每个插件包暴露一个可执行入口：

```
specrune-<host> install   [--scope global|project] [--dir <项目根>] [--dry-run] [--force]
specrune-<host> uninstall [--scope global|project] [--dir <项目根>] [--dry-run]
specrune-<host> status    [--json]
```

- 默认 `--scope global`：OpenCode 写 `~/.config/opencode/`，Pi 写 `~/.pi/agent/`，Claude 写 `~/.claude/`，DSH 写 `~/.dsh/`。
- Codex 只支持 `--scope project`：写 `.codex/`，不碰全局 `config.toml`。
- `--scope project` 对其余宿主也保留，作为例外与回退路径。
- 写入原子化：先写临时文件再 rename，崩溃不留半截文件。
- 安装状态写在宿主配置目录旁的 `specrune-install.json`（项目级则写 `.specrune/.state/plugins/<host>.json`），记录 `{ protocol, version, files: [{ path, sha256 }] }`。CLI 不读它。
- 退出码：0 成功，1 运行时失败，2 用法或协议不兼容。

### 版本协商

- 后端暴露 `protocol`（`doctor --json` 与 `hook-serve` 帧响应）：当前 `1`。
- 插件只检查协议版本，不检查 `specrune` 产品版本。
- 协议跨 major 冻结；加字段兼容，删字段或改语义才升 major。
- 产品命令与产品版本可以自由演进，不打断已装插件。

## 兼容与迁移

### 全局安装与项目数据

- 插件全局装一次，运行时按会话 cwd 找项目根；找不到 `.specrune` 就 no-op。
- 项目只留 `.specrune/` 与 `.agents/`；`.agents/skills` 仍由 `specrune init` 写。
- 全局插件不写任何项目文件，因此不会把一个仓库的配置带进另一个仓库。

### 重复加载

OpenCode 同时发现全局与项目级插件；同一个插件两处都在会重复挂 hook。迁移必须清掉项目级旧文件：

1. 全局安装器装完后，`specrune doctor --json` 在每个项目里报告项目级旧插件。
2. `specrune doctor --fix`（或 `specrune migrate`）按哈希判断：一致则删除，改过则保留并告警。
3. 全局插件启动时检测同项目的旧插件文件，打一条警告，提示跑 `doctor --fix`。

### 存量文件认领

项目级旧文件按路径判断：

1. 不存在 → 无操作。
2. 哈希命中 `legacy/<host>.json` → 删除（迁移）或接管（`--scope project` 安装）。
3. 哈希不命中 → 保留文件，打印告警与建议路径（`--force` 才覆盖）。

`legacy/<host>.json` 从最后一个仍带模板的 CLI tag 生成，保留一个 minor 后删除。

### 弃用窗口

- `specrune init --<platform>` 保留一个 minor：只打印安装指引并退出 2，不再写文件。
- `specrune update` 不再更新平台模板；检测到旧文件时提示对应插件的 `uninstall`。
- `specrune uninstall` 只清核心；平台文件交由插件处理。

### 与 PR #84 的关系

PR #84 只合宿主桥部分（`plugin.js` + 定位链 + 面板跟随 + profile 挂载）。面板、`pnpm link`、链接体检与版本戳是过渡态，由本设计的 DSH 阶段取代。不要把它们固化成永久 Go 资产。

### 过渡期例外

- `init` 不再要求至少一个平台：空平台列表合法，只建 `.specrune/` 与 `.agents/skills`。
- `uninstall` 仍读取旧 `.template-hashes.json`，清理本工具写过的平台文件；窗口结束后删除这段分支。
- `update` 不再写平台模板，只提示旧文件的归属。

## 阶段

| 阶段 | 内容 | 退出条件 |
|---|---|---|
| P0 | 冻结后端契约，补 `doctor --json`，写契约测试 | 契约文档合并，测试锁住 |
| P1 | `specrune-opencode`：全局安装器 + 项目旧文件检测 + e2e | 新项目只装全局插件即可用，`init --opencode` 只打印指引 |
| P2 | `specrune-pi`：全局安装，处理 `settings.json` 合并 | 同上 |
| P3 | `specrune-dsh`：宿主桥 + 面板迁出，删除 Go embed/link/health | `init` 不再写 DSH 任何文件 |
| P4 | `specrune-claude`（全局）/ `specrune-codex`（项目级例外） | 两者不再经过 CLI |
| P5 | CLI 收敛：删 registry、平台旗标、模板与擦除分支 | CLI 只保留核心 |

顺序理由：opencode 是最小、最常用的宿主，先验证「插件包 + 安装器」模型；DSH 最大、依赖 pnpm，放第二位；claude/codex 需要新的安装器形态，放最后。

## 取舍

- 单二进制卖点让位于插件独立发版；claude/codex 用户需要 Node。
- 全局安装是机器级副作用：升级与卸载影响所有项目，团队与 CI 的插件版本可能不一致；用协议版本 + `doctor` 诊断兜底。
- Codex 仍是项目级，安装模型不统一；这是「不写全局 config.toml」的既有约束。
- 项目级旧文件无法由全局安装器清理，必须靠项目内诊断/迁移命令；漏跑会重复加载。
- 共享 skills 仍跟 CLI 走，技能与命令语义保持一条版本轴。
- DSH 面板从 Go 资产移出后，CLI 发布不再携带 4000 行 JS。

## 回滚

- 每个阶段独立发版，全局插件 `specrune-<host> uninstall` 或回退 semver 即可恢复上一版。
- 弃用窗口内旧旗标仍可识别（只打印指引），不会把用户卡死。
- 项目级旧文件迁移前先备份；`doctor --fix` 只删哈希一致的，改过的保留。
- P3 前保留 DSH 中立目录挂载路径；P3 合并后若面板不可用，可回退插件版本，不动 CLI。

## 备选方案

| 方案 | 否决理由 |
|---|---|
| CLI 保留薄编排（`init` 调包管理器） | 2026-11-03 裁决：CLI 完全不装；保留编排等于把安装知识留在 CLI |
| 一个大包承载五个宿主 | 版本耦合，任一宿主升级牵动全部；单包依赖膨胀 |
| 每个插件自带一份 skills | 多宿主共存会写同一个 `.agents/skills`，版本冲突无仲裁 |
| claude / codex 继续由 CLI 写配置 | 与「CLI 不装插件」冲突，CLI 永远带着两个特例 |
| 不承诺版本窗口 | 插件作者被迫频繁跟版，安装器要处理任意跨代组合 |
| 项目级安装（每仓库各装一份） | 2026-11-03 裁决：全局优先；项目级只保留给 Codex 与例外 |
| 全局 + 项目 pin 版本 | 最稳，但要多写一层版本解析与缓存；当前协议版本已覆盖主要风险 |
| 自动接管所有旧文件 | 会覆盖用户改过的插件与配置 |
| 保留 PR #84 的 embed + pnpm link 混合态 | 同时支付嵌入与包管理两份成本 |
