# 平台边界：运行时身份留在 CLI，安装归插件

> 平台安装层已从 CLI 移除（P5）。本文只保留**运行时身份**的契约，并说明 CLI 与
> `plugins/` 的职责边界。旧 `platform_registry.go` 与五个 `*platform_install.go`
> 已删除，不再有平台注册表、平台模板表或平台擦除面。

---

## 职责边界 {#scope-and-triggers}

| 层 | 内容 |
|---|---|
| CLI（`core/`） | `.specrune/` 骨架、`.agents/skills`、workflow、任务/会话/记忆/规范、注入桥、`doctor`、`update`/`uninstall`/`prune`（仅核心资产） |
| 运行时身份（仍在 CLI） | `DetectPlatform` / `ResolveSession` / `platformProjectEnv` / `platformFromContextKey`：从环境变量、shell 票据与可执行路径推断「当前运行在哪个宿主里」 |
| 安装器共享核心（源在 `npm/cli/lib/installer-core.mjs` + `platforms.cjs`，stage 时复制进每个安装器包的 `lib` 目录） | 四个安装器宿主共用的参数解析、CLI 定位（含"整机那份找不到就补装"）、状态/哈希/原子写、scope 纠正、互斥检测、`skills` 调用与 install/uninstall/status 编排 |
| 插件（`plugins/`） | 各宿主的运行时 glue、adapter 定义（落点、模板、settings/hooks 合并、scope 能力）、agent 定义、commands；按 `--scope global|project` 写宿主全局目录或项目目录。Codex 宿主的 install 只支持 project（独立的 plugin 入口见 req:codex-host#codex-native-plugin），DSH 插件只支持 global，纠正后必须打印实际 scope（技能 scope 独立于插件：Codex 技能可用 global） |

**判据**：CLI 里出现具体平台名用于「安装/卸载/模板落位」就是越界；运行时身份表里的
平台名（`PI_PROJECT_DIR` 等）不是安装逻辑，保留。升级链里 adapter → 插件包名的白名单
（`pi` → `specrune-pi`、`claude` → `specrune-claude`、`codex` → `specrune-codex`、
`opencode` → `specrune-opencode`）也在保留之列：它是
**信任边界**，只回答「这个 adapter 能否被翻译成一条 npx 命令」，安装本身仍由被取用的
安装器完成，CLI 不做宿主的安装决策。`dsh` 不在 npx 白名单里：`specrune-dsh-host`
是标准组合包，更新权归 DSH 插件管理器。新宿主随同一个版本集加进白名单即可
（req:upgrade-contract#installer-self-update）。

插件的 `install` / `uninstall` / `status` 统一调用整机那份 CLI 的
`specrune skills install|remove|status --adapter <adapter> --scope <实际 scope>`；
技能正文与落点细节不归插件。`specrune skills` 子命令在 project scope 仍要求目标
目录已有 `.specrune/`；插件安装器在 project scope 缺 `.specrune/workflow.md` 时
先调用同一个 CLI 执行 `specrune init --dir <项目根> [--developer <名字>]`，失败则
不写宿主文件。**CLI 不在插件包内**：安装期按 `SPECRUNE_BIN` → PATH →
`npm root -g` 的平台包 → 旧 DSH 中立目录找，找不到时交互终端当场
`npm i -g <同版本>`，非交互（CI / `--dry-run` / 无 TTY）打印安装命令并非 0 退出、
一个宿主文件都不写。裸跑默认 scope 为 project（dsh 仍 global）；`-g` 等价
`--scope global`，与 `--scope` 同时出现是用法错误。同一宿主的 global / project
互斥，重复安装默认拒绝并提示先卸载另一 scope；不带 scope 时优先沿用已安装的
project，其次沿用已安装的 global。**切 scope 不要手工删宿主目录**：跑另一 scope 的
`uninstall`（它会把 `.specrune/.state/plugins/<adapter>.json` 一并删掉）；手工删目录会
留下孤儿状态，后台跟随链按 req:upgrade-contract#auto-update-trigger 把它当已卸载处理，
只给清理命令、不装回来。

四个安装器包的安装器（如 `plugins/opencode/src/install.mjs`）是 adapter 定义 +
`createInstaller(adapter).main()` 的薄壳：通用编排只在 `npm/cli/lib/installer-core.mjs`
维护，宿主差异（落点、模板、settings/hooks 合并、scope 能力）留在 adapter。入口命令
仍是 `specrune-<adapter>`（不带子命令等价 `install`），首选经 npx 取用
（`npx <包名>[@<版本>] install`，安装器包不常驻；`npm i -g <插件包>` 之后直跑
安装器仍可用）；默认 project、支持 `-g` 与 `--developer`，project 缺核心时自动 `specrune init`，技能安装失败时 install 退出非 0 但状态仍写入可重跑。共享核心由
stage 复制进每个安装器包的 `lib` 目录（仓库里只有一份源），不新增 npm 包、不改
stage/publish 的包数与顺序；安装器包不再声明 `dependencies.specrune`（标准组合包
`specrune-dsh-host` 例外：它声明精确版本的 `dependencies.specrune`，CLI 随依赖树进
profile）。CLI 的升级链与 DSH 面板（opencode / pi / claude / codex 四宿主）按同一种
方式取用安装器（`npx --yes <包名>@<版本> <子命令>`，版本与超时的
取值见 req:upgrade-contract#installer-self-update）。

### Pi：扩展与 prompts 由宿主自动发现 {#pi-auto-discovery}

**触发**：给 Pi 的安装器增减落点、判断「要不要在 settings.json 里登记」，或给新宿主
设计安装面时对照。

**约束与代价**：Pi 自动发现宿主目录下的 extensions/ 与 prompts/（全局 `~/.pi/agent/`
与项目级 `.pi/` 同布局），并与 settings.json 的显式登记按真实路径去重。所以 Pi 安装器
落在这些目录里的文件**不得**再写进 settings.json：`install` 对该文件零接触（不存在
不创建，存在逐字节不变，含非法 JSON）；`status` 不报告挂载；`--help` 的安装说明与
`--dry-run` 计划不提它。agents/ 不在其中：Pi 本体不内置子代理，角色文件由用户另装的
子代理扩展按其自身规则读取——安装器照常落文件，但别把它算作「Pi 会自动加载」的资源。
`uninstall` 仍按键擦除旧版安装器留下的 `extensions` / `prompts` 两条挂载，其它键是
用户的：扩展挂载直接摘；prompts 挂载的值 ./prompts 是约定俗成名，可能是用户自己的
目录，只有宿主里确有本工具的 prompts 文件时才摘。互斥检测只认旧版留下的扩展挂载，把它
算作「那个 scope 装过」的证据；prompts 挂载单独出现不算，另一 scope 的 settings.json 里
只有用户自己的挂载时也不算。

### 安装器包名 {#installer-package-names}

**触发**：在帮助文案、运行时提示、文档或代码里写出取用安装器的命令
（`npx … install|status|uninstall`）时。

**约束与代价**：包名只取上文判据里的白名单（`specrune-opencode` / `specrune-pi` /
`specrune-claude` / `specrune-codex`），命令形态里的占位符写 `<包名>`，不写
`<host>` / `<adapter>`。`dsh` 不在 npx 安装器白名单里：它是标准组合包 `specrune-dsh-host`，
由 DSH 插件管理器（Plugins 页，或 `dsh plugin --profile <p> add specrune-dsh-host`）
安装，不走 npx 安装器；`specrune-dsh` 是它的 bin 命令（cleanup/status），不是安装器。
提示里列包名时与白名单取同一份清单。来源：任务 12-07-npx-installer-no-global。

---

## 运行时身份 {#signatures}

```go
// core/internal/specrune/platform.go
func DetectPlatform() string
func ResolveSession(explicitContextKey string) (platform, contextKey string, err error)
func ResolveSessionFor(o ResolveOptions) (platform, contextKey string, err error)
func platformFromContextKey(contextKey string) string
```

契约不变：

1. `SPECRUNE_PLATFORM` 权威；未设置时按 `*_PROJECT_DIR` 探测（`CLAUDE_PROJECT_DIR`
   最后检查，它是多宿主共享别名）；再退化到可执行路径里的点目录名。
2. 认不出时返回空串，**不猜**。空串是一等结果。
3. 大小写映射走 `jscompat.LowerCase`（req:architecture#disk-key-case-mapping），
   结果会进会话键，是落盘格式的一部分。
4. `ResolveSession` 在环境里出现多个不同身份时拒绝猜测并报 `--context-key` 指引。

---

## `platforms` 命令 {#platforms-command}

`specrune platforms` 只报告 `DetectPlatform` 检测到的宿主：

- 文本：`检测到的宿主: opencode`；认不出时 `检测到的宿主: 未知（…均未命中）`。
- `--json`：`{"platform":"opencode","detected":true}`；未知时 `platform` 为空串、
  `detected` 为 false。

它不再读取清单、列安装器或判断「装了哪些平台」——那些是插件安装器的状态。

---

## 已删除的安装面 {#removed-install-layer}

以下机制随 P5 删除，不要再在 CLI 里恢复：

- `Platform` 接口、`RegisterPlatform` / `Platforms()` / `PlatformIDs()`、`platformByID`；
- `PlatformTemplates` / `PlatformOfTemplate` / `ConfiguredPlatforms` / `PlatformInfo`；
- `StructuredFileSpec` / `BuildStructuredFileSpecs` / `HomeManagedFiles` /
  `ScrubPiSettings` / `ScrubCodexHooks` / `ScrubClaudeSettings`；
- `init --pi/--opencode/--claude/--codex/--dsh`、`--platform` 与交互平台勾选；
- `doctor` 的项目级旧宿主文件检测与 `legacyPlugins` 字段。

旧项目里的平台文件按弃用窗口结束处理：需要时由用户在对应项目运行插件安装器的
`install` / `uninstall`，或按 README 的手工删除指引清理。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 条件 | 结果 |
|---|---|
| `SPECRUNE_PLATFORM` 与 `*_PROJECT_DIR` 同时给出不同身份 | `ResolveSession` 报冲突，要求 `--context-key` |
| 所有探测都没命中 | `DetectPlatform()` 返回空串；`platforms` 明确说「未知」 |
| 插件未安装 | CLI 不报错；运行时身份仍可识别宿主，但注入链由插件负责 |

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 |
|---|---|
| `TestDetectPlatformFullCaseMapping` | `SPECRUNE_PLATFORM=İstanbul` → `i_stanbul`（完整映射） |
| `TestDetectPlatformEnvPrecedence` | `SPECRUNE_PLATFORM` 优先于 `*_PROJECT_DIR` |
| `TestResolveSessionEnvironment` | 会话键前缀、别名、冲突与显式覆盖 |
| `cli.TestPlatformsJSONReportsDetectedHost` | `platforms --json` 只报探测到的宿主 |

---

## Wrong vs Correct {#wrong-correct}

```go
// 错：在 CLI 里恢复平台安装表
func PlatformTemplates() map[string]string { /* .pi/... .claude/... */ }

// 对：CLI 只回答「我在哪个宿主里运行」
host := specrune.DetectPlatform()
```
