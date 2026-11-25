# host install 设计

## 边界与职责

`specrune host install` 是**编排器**，不是安装器本体：

| 层 | 职责 | 归属 |
| --- | --- | --- |
| Go CLI `host install` | 参数解析、前置探测、按序 spawn、错误兜底与手动命令输出 | 本任务新增 |
| npm | 取回 `<插件包>` 到全局树 | 外部 |
| Node 安装器 `<安装器>` | 探测宿主目录、写文件、装 skills、缺省 `specrune init` | 既有（不改） |

数据流：`--adapter` → `specrune.HostInstallerFor(adapter)` → `{包名, 安装器名}` → 探测 → `npm i -g <包>` → `<安装器> <透传 flag>` → 透传安装器退出码。

## 单一真源

新增 `core/internal/specrune/hosts.go`：

```go
type HostInstaller struct {
    Adapter string // opencode
    Package string // specrune-opencode
    Bin     string // specrune-opencode
}

func HostInstallers() []HostInstaller      // 顺序固定，help 与 dry-run 共用
func HostInstallerFor(adapter string) (HostInstaller, error) // 复用 NormalizeSkillsAdapter
func HostInstallCommands() []string        // "npm i -g <包> && <安装器>"
```

`SkillsAdapters`（`core/internal/specrune/skillsinstall.go:45`）改为从 `HostInstallers()` 派生，避免两份 adapter 名单。

`core/internal/cli/misc.go:229-235` 与 `core/internal/cli/cli.go:222` 的写死清单改为调用 `HostInstallCommands()`。

## 进程启动

复用 `core/internal/cli/autoupdate.go` 已有的 Windows 处理思路，抽成可复用的小函数（不直接复用 `findAutoUpdateInstaller`，因为它硬编码 `specrune-<adapter>` 命名与前缀校验）：

- 候选名：Windows 下 `name.exe` / `name.cmd` / `name.bat`，其它 `name`。
- `exec.LookPath` 命中 `.cmd` / `.bat` → 经 `ComSpec /d /s /c` 启动（`isCmdShimPath` 与 `quoteWindowsArg` 已存在，可直接调用）。
- `cmd.Stdout` / `cmd.Stderr` / `cmd.Stdin` 继承本进程，用户能看到 npm 与安装器输出。
- 子进程环境附加 `SPECRUNE_HOST_INSTALL=1`，避免安装器回调再触发 shell 自举（若将来有）。

**需要一个可注入的执行缝**：测试不能真跑 npm。把 `exec` 封装成 `hostRunner` 接口（`LookPath`、`Run`），`App` 上挂默认实现，测试替换。

## 前置探测顺序

1. `--adapter` 缺失或非法 → `NormalizeSkillsAdapter` 文案，退出 2。
2. `specrune` 在 PATH 上？不在 → 提示「安装器会回调全局 specrune，请先 `npm i -g specrune@`」并退出非 0。例外：`InstallChannel() == npm` 时本进程就在全局树里，跳过此检查（`go run` 场景才需要拦）。
3. 包管理器：固定 `npm`。找不到 → 打印手动命令并退出非 0（不猜 pnpm/bun：`InstallChannel()` 区分不出来）。
4. 安装器是否已存在：存在也照常走 npm（保证版本对齐），`--dry-run` 会显示；不额外加「跳过安装」开关。

## 失败处理

| 失败点 | 行为 |
| --- | --- |
| npm 非 0 | stderr 打印该条命令 + `npm i -g` 常见原因（EACCES / 离线）+ 手动兜底两行；退出码透传（取 npm 的退出码，拿不到用 1） |
| npm 成功、安装器缺失 | 提示包已装但 shim 未进 PATH，给出 `npm bin -g` 排查提示；退出 1 |
| 安装器非 0 | 原样透传退出码与 stderr（安装器自己已打印 scope 冲突/迁移指引） |
| `--dry-run` | 打印 `cd` 无关的两条命令 + 本次 scope，退出 0 |

## 备选方案

- **只打印命令，不 spawn**：零风险、零新代码，但没有达成「一条命令」的目标；用户已否决。
- **在 Node 侧（`npm/cli`）而不是 Go 侧做编排**：`specrune` 由 npm 启动器分发，standalone 用户拿不到；且 Go CLI 才是用户日常入口。否。
- **复用 `findAutoUpdateInstaller` 直接找安装器**：它假设名字恒为 `specrune-<adapter>`，而 dsh 的包是 `specrune-dsh-host`、安装器是 `specrune-dsh`，映射不同；只复用其中的 Windows shim 工具函数。
- **按 `InstallChannel()` 选包管理器**：只能分出 npm/standalone，分不出 pnpm/bun，会误导；先固定 npm。
- **每次都装 vs 已存在就跳过**：跳过会静默落后版本；固定每次 `npm i -g`，npm 自带增量，代价可接受。

## 兼容与回滚

- 新命令是纯增量，不改既有子命令语义；`init --help` 文案内容不变（仍由同一真源生成），只换生成方式。
- 回滚：删除 `host` 分支与 `hosts.go` 即可，其余改动都是「换成从映射表取值」。
