# npm 分发调研

## 结论

采用 `optionalDependencies` 平台包模型，不用 `postinstall` 下载。

## 外部证据

- esbuild、Biome、Turborepo 用「父包 + 平台包 + optionalDependencies」分发原生二进制。
- Sentry 的 npm 二进制分发文章建议 optionalDependencies 与 postinstall 互为兜底；本项目先只用前者。
- pnpm 10 默认拦截依赖的生命周期脚本，`--ignore-scripts` 在 CI 也常见。
- Yarn PnP 的原生二进制在 zip 内不能执行，平台包需要 `preferUnplugged: true`。
- npm Trusted Publishing 需要 npm CLI >= 11.5.1、Node >= 22.14；provenance 只支持公开源码仓。
- npm 的 bin 链接在 Windows 生成 `specrune` / `specrune.cmd` / `specrune.ps1`，不生成 `.exe`。

## 本机探针（Windows，Node v26.12.1）

隔离 PATH 后：

```text
只有 specrune.cmd：spawn("specrune")      -> ENOENT
只有 specrune.cmd：spawn("specrune.cmd")  -> EINVAL
只有 specrune.cmd：cmd.exe /d /s /c       -> 成功
同时有 specrune.exe：spawn("specrune")    -> 成功
```

npm 全局安装的 prefix 里只有：

```text
specrune
specrune.cmd
specrune.ps1
```

结论：去掉 `.exe` 不解决 npm 安装问题；必须在插件里加 `.cmd` 分支并走 shell。

## 仓库事实

- `Taskfile.yml` 的 `release` 任务交叉编译 6 个目标：windows/linux/darwin × amd64/arm64，`CGO_ENABLED=0`。
- `.github/workflows/release.yml` 在 tag 上构建并创建 GitHub Release。
- `core/internal/cli/upgrade.go` 用 rename 替换当前 exe；npm 安装后该文件归 npm 所有。
- `core/internal/trellis/ocplatform/plugin.ts` 在 win32 下写死 `specrune.exe`；Pi 扩展同样写死。
- 仓库私有：`gh repo view` 返回 `visibility: PRIVATE`，`licenseInfo: null`。

## 包名抽查（2026-10-28，registry.npmjs.org）

`specrune`、`specrune-linux-x64`、`specrune-linux-arm64`、`specrune-darwin-x64`、
`specrune-darwin-arm64`、`specrune-win32-x64`、`specrune-win32-arm64` 全部返回 404。

## 体积

每个 Go 二进制本机约 15–16 MB；npm 压缩后每个平台包预计 5–7 MB。六个平台包每版本合计约 35–45 MB。
