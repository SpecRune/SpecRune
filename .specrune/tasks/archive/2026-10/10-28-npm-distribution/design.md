# 设计：npm 分发

## 包结构

```text
npm/
  cli/                     # 父包源：specrune
    package.json           # version 占位，stage 时改写
    bin/specrune.js        # 入口壳，只调 lib/launcher.js
    lib/launcher.js        # 平台解析、spawn、信号与退出码
    README.md
  stage.mjs                # 从 bin/ 产物生成 dist/npm/ 七个包
  publish.mjs              # 平台包先发、父包后发、幂等
  stage.test.mjs           # node --test
```

`dist/npm/` 是构建产物，不入库。

## 版本与发布

- 版本唯一来源是 git tag：包版本去掉 `v`，产物名保留 `v`。
- 父包的 `optionalDependencies` 精确锁到同版本：`"specrune-linux-x64": "0.8.0"`。
- 预发布 tag（含 `-`）发到 dist-tag `next`，稳定 tag 发 `latest`。
- 发布顺序：6 个平台包 → 父包。父包最后发，避免指向不存在的平台包。
- 幂等：发布前 `npm view <pkg>@<version> version`，存在就跳过，支持失败重跑。

## 启动器契约

`bin/specrune.js` 只做三件事：

1. 按 `process.platform` / `process.arch` 选平台包。
2. `require.resolve("<pkg>/package.json")` 拿到包目录，拼出 `bin/specrune[.exe]`。
3. 用 `stdio: "inherit"` spawn，注入 `SPECRUNE_LAUNCHER=npm`，透传退出码与信号。

缺平台包时给可操作报错，覆盖三种原因：`--omit=optional`、`--ignore-optional`、包管理器跳过可选依赖。

平台包声明 `"bin": { "specrune": "bin/specrune" }`，让 npm 在安装时恢复可执行位；该 bin 不会被链接到顶层，启动器仍按绝对路径解析。POSIX 下启动器再做一次 best-effort `chmod 0755` 兜底。

## 安装形态识别

- `SPECRUNE_LAUNCHER=npm` 是启动器注入的显式信号；`upgrade` 见到就拒绝。
- 兜底判据：`os.Executable()` 解析符号链接后，路径含 `/node_modules/`。
- 拒绝发生在任何网络请求之前，返回普通错误（退出码 1），提示 `npm i -g specrune@latest`。
- `init` 额外识别 npm 的 `_npx` 临时目录；命中就拒绝，避免生成的宿主钩子指向会被清掉的临时包。
- `doctor` 输出 `安装渠道: npm|standalone`，便于排障。

## Windows 定位

- 独立安装：`specrune.exe` 在 PATH；`spawn("specrune")` 由 CreateProcess 自动补 `.exe`。
- npm 安装：PATH 只有 `specrune.cmd`；插件必须显式找 `.cmd`，用 `cmd.exe /d /s /c` 拉起。
- `.cmd` 分支的 `child.pid` 是 cmd.exe；超时终止用 `taskkill /PID <pid> /T /F` 杀进程树。
- `SPECRUNE_BIN` 仍然最优先；指向 `.cmd` 时同样走 cmd.exe。

## 认证与供应链

- 仓库私有，npm provenance 不生成；发布用 `NPM_TOKEN`（GitHub Actions secret）。
- 不跑任何 install 脚本；供应链面收敛到 npm 包本体。
- 发布包带 `repository` 与 `engines.node >= 18`；平台包带 `os` / `cpu` / `preferUnplugged`。
- 许可证暂标 `UNLICENSED`；仓库没有 LICENSE，本期不替用户选许可证。

## 回滚

- 发布错误版本：72 小时内 `npm unpublish <pkg>@<version>`，或把 dist-tag 指回上一版。
- 平台包已发、父包失败：父包重跑即可；平台包幂等跳过。
- npm 渠道整体故障不影响 GitHub Releases；两条渠道共用同一批构建产物。

## 备选方案

- **postinstall 下载二进制**：被 pnpm 10 默认拦截，`--ignore-scripts` 也常见；还引入第二条网络路径。放弃。
- **单包塞 6 个二进制**：安装体积约 95 MB，每个用户下载全部平台。放弃。
- **只发 `go install`**：目标用户是 AI 编码代理用户，不保证有 Go 工具链。放弃。
- **WASM 单包**：需要文件系统、子进程、SQLite 与 git 调用，WASM 形态不成立。放弃。
- **把平台包的 bin 直接暴露到 PATH**：npm 不链接传递性可选依赖的 bin，且 Windows 仍是 `.cmd`。放弃。
- **npm 下保留自更新**：会替换 npm 管理的文件，版本与 lockfile 漂移。放弃。
