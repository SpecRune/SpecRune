# 设计：npm 安装形态识别

## 渠道判定

新增 `core/internal/trellis/installchannel.go`：

```go
const LauncherEnv = "SPECRUNE_LAUNCHER"

func InstallChannel() string              // 读当前进程
func InstallChannelFor(exePath string) string
func IsNpxTempPath(exePath string) bool
func ExecutablePath() string              // EvalSymlinks 后的真实路径
```

判定顺序：

1. `SPECRUNE_LAUNCHER` 等于 `npm`（忽略大小写）→ npm。
2. `exePath` 的 slash 归一化路径含 `/node_modules/` → npm。
3. 否则 standalone。

`SPECRUNE_LAUNCHER` 是显式信号；路径是兜底。两者都不改 `os.Executable` 的语义。

## upgrade 守卫

`runUpgrade` 的第一行（`fetchLatestRelease` 之前）：

```go
if deps.installChannel() == "npm" {
    return fmt.Errorf("specrune 由 npm 安装，不能自更新。请运行: npm i -g specrune@latest")
}
```

`deps.installChannel()` 优先用 `deps.exePath`（测试注入），为空时用当前进程。
失败发生在任何网络请求之前；`--check` 同样被拒，避免 npm 用户看到「可升级」却装不上。

## init 守卫

`cmdInit` 开头：

```go
if trellis.InstallChannel() == "npm" && trellis.IsNpxTempPath(trellis.ExecutablePath()) {
    return fmt.Errorf("npx 安装是临时的：退出后宿主钩子找不到 specrune。请先 npm i -g specrune，再重跑 init。")
}
```

只拦 `_npx` 临时目录；npm 全局安装允许 `init`。

## doctor

`DoctorResult` 增加 `InstallChannel string`；`Doctor()` 填 `InstallChannel()`；
`cmdDoctor` 的人读输出加一行，`--json` 加 `installChannel` 字段。
退出码不变。

## Windows 插件

两个 TS 文件各加同一套小助手：

```ts
type BinarySpec = { command: string; viaCmd: boolean };
function findOnPath(name: string): string | undefined;
function locateSpecruneBinary(): BinarySpec;
function spawnSpecrune(spec, args, options);
function killSpecrune(child, viaCmd);
```

- `SPECRUNE_BIN` 最优先；指向 `.cmd` / `.bat` 时 `viaCmd = true`。
- win32 下先找 `specrune.exe`，再找 `specrune.cmd`，都没有时回退 `specrune.exe`（让 spawn 报 ENOENT）。
- `.cmd` 用 `cmd.exe /d /s /c ""<path>" hook-serve"`，`windowsVerbatimArguments: true`。
- 超时终止：`taskkill /pid <pid> /T /F`；直接 exe 仍用 `child.kill()`。
- 其余逻辑（per-call 生命周期、帧协议、熔断）不动。

## 测试

- `installchannel_test.go`：env、node_modules 路径、普通路径、`_npx` 路径。
- `upgrade_test.go`：env 拒绝 + 路径拒绝，且 HTTP server 零请求。
- `misc` / init 测试：`_npx` 判定；守卫是单行，测谓词。
- `doctor_test.go`：`InstallChannel` 字段随 env 变化。
- 插件：保留 `SPECRUNE_BIN` e2e；加源码断言，钉住 `.cmd`、`cmd.exe`、`taskkill` 三个关键分支。

## 备选方案

- **只靠 `SPECRUNE_LAUNCHER`**：用户直接跑平台包里的二进制时没有 env；路径兜底更稳。
- **只靠路径**：pnpm / Yarn PnP 的路径形态多，且未来可能有非 node_modules 安装；显式 env 更直接。
- **在 npm 下把 `upgrade` 转成 `npm i -g` 子进程**：CLI 不该替用户改全局环境，且 npm 可能不在 PATH；只提示。
- **插件用 `where specrune` 再解析**：多一次进程；直接扫 PATH 更轻。
- **插件统一去掉 `.exe`**：不解决 `.cmd`，且失去独立安装的显式路径。
