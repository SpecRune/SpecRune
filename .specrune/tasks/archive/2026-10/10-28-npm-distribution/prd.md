# 通过 npm 分发 SpecRune 二进制

## Goal

用「父包 `specrune` + 六个平台包」把 SpecRune 发布到 npm，让用户用一条 `npm i -g specrune` 安装，并保证自更新、宿主插件定位、文档与规范不因安装渠道变化而失效。

## Confirmed Facts

- 现有发布渠道是 GitHub Releases，产物由 `task release` 交叉编译 6 个静态二进制。
- 仓库私有；npm provenance 需要公开源码仓，因此本期不生成 provenance。
- npm 的 bin 链接在 Windows 只有 `.cmd`，没有 `.exe`；`spawn` 不能直接执行 `.cmd`（本机探针见 `research/npm-distribution.md`）。
- OpenCode 与 Pi 插件在 win32 下写死 `specrune.exe`，npm 安装后找不到。
- `specrune upgrade` 会替换当前 exe；npm 安装后该文件属于 npm。
- 7 个包名在 npm registry 均未占用。

## Requirements

- **R1** 父包 `specrune` 提供 `bin/specrune` 启动器，用 `optionalDependencies` 精确锁 6 个平台包。
- **R2** 平台包 `specrune-<os>-<arch>` 只放一个二进制，声明 `os` / `cpu`，并加 `preferUnplugged` 兼容 Yarn PnP。
- **R3** 打包脚本复用 `task release` 产物，不重新编译；版本来自 tag。
- **R4** 发布顺序固定：先 6 个平台包，后父包；重复发布同一版本要幂等跳过。
- **R5** 安装形态可识别：npm 安装时 `upgrade` 拒绝自更新，`init` 拒绝 npx 临时安装，`doctor` 报渠道，Windows 插件能定位 `.cmd`。
- **R6** README 与规范写清 npm 渠道、全局安装限制、Windows 差异与回滚方式。

## Acceptance Criteria

- [x] 用本地打包产物在 Windows / Linux / macOS 安装后，`specrune version` 可运行。
      Windows 本机与 WSL Linux 已实跑；macOS 由 CI `npm-smoke` 覆盖，待首次 PR 实跑。
- [x] 一次发布产生 6 个平台包与 1 个父包，版本与 tag 一致，父包精确锁平台包版本。
- [x] `upgrade` 在 npm 安装下拒绝替换自身，并给出 `npm i -g specrune@latest`。
- [x] Windows 上 OpenCode / Pi 插件能找到 npm 安装的 `.cmd` 并成功跑 `hook-serve`。
      源码断言与 `.cmd` 探针已过；Windows 宿主实机 e2e 待验。
- [x] README 与 `.specrune/spec/` 的安装、升级契约同步更新。

## Verification Notes

- Windows 本机 + WSL Linux：stage → `npm pack` → 隔离 prefix 全局安装 → `specrune version` 通过。
- 真实 npm registry 发布未执行：需要 `NPM_TOKEN`，推 `v*` tag 后由 `release.yml` 首次实跑。
- Windows 宿主插件：补了 `.cmd` 定位、`cmd.exe` 拉起与 `taskkill /T` 树终止；源码断言与探针通过，
  OpenCode / Pi 的 Windows 实机 e2e 仍需单独验证。
- 许可证：包元数据 `UNLICENSED`，仓库未新增 LICENSE；是否转正式许可证待单独决策。

## Out of Scope

- 项目内安装（`devDependencies`）支持；本期只支持全局安装。
- `--omit=optional` 时的自动下载兜底；只给可操作报错。
- npm provenance 与公开源码仓迁移。
- Homebrew / Scoop / winget。
- Windows 代码签名。

## Open Questions

- 许可证：仓库当前无 LICENSE。本期 npm 包标 `UNLICENSED`，不新增许可证文本；是否转 MIT 由后续单独决策。
