# specrune

SpecRune 的 npm 安装入口：一个很小的 Node 启动器，按平台拉起对应的原生 Go 二进制。

```bash
npm i -g specrune
specrune version
```

真正的二进制放在 6 个平台包（`specrune-linux-x64`、`specrune-darwin-arm64`、`specrune-windows-x64` …）里，
由本包的 `optionalDependencies` 精确锁定版本。npm 只安装与当前平台匹配的那一个，所以安装体积就是一个
二进制的体积。

## 运行要求

- **Node.js >= 18**。
- 推荐全局安装（`npm i -g specrune`）；项目内安装仍不支持。
- `npx specrune <命令>` 也可以。npx 把包装进临时的 `_npx` 缓存目录，那份副本随时会被清，宿主钩子不能依赖它——所以经 npx 运行时，启动器在执行命令之前先找一份稳定的 `specrune`：`SPECRUNE_BIN` 指了就用那份（哪怕更旧）；否则按 PATH → `npm root -g` 找，没有或更旧时在交互终端里当场 `npm i -g specrune@<启动器版本>` 再继续；CI、`--dry-run`、没有终端时只在 stderr 打印该命令。`version` / `help` 这类只读入口不触发。

## 升级

二进制归 npm 管理，`specrune upgrade` 不替换二进制，而是走 npm：先 `npm view` 查最新，不是最新就 `npm i -g specrune@latest`，再对当前项目里版本落后的每个已装宿主经 npx 取用同版本的安装器（`npx --yes <npm 包>@<版本> install --scope project --dir <项目根>`）重装宿主插件。`<npm 包>` 是宿主插件包：`specrune-opencode` / `specrune-pi` / `specrune-claude` / `specrune-codex`，DSH 是 `specrune-dsh-host`。

```bash
specrune upgrade --check   # 只报告，不装
specrune upgrade           # CLI + 当前项目里已装的宿主插件（经 npx 取安装器重装）
```

等价的手工做法是 `npm i -g specrune@latest`，再对每个宿主跑 `npx <npm 包>@<版本> install`。

## 可选依赖被跳过时

启动器找不到平台包会直接退出并说明原因。常见情形：

- `npm i -g specrune --omit=optional`
- `npm i -g specrune --ignore-optional`
- pnpm 的 `--no-optional` 或镜像跳过了可选依赖

处置：`npm i -g specrune@latest` 重装。若该平台没有预编译包，改用
[Releases](https://github.com/SpecRune/SpecRune/releases) 里的独立二进制。

## 安装渠道

启动器给子进程注入 `SPECRUNE_LAUNCHER=npm`，SpecRune 据此识别自己由 npm 安装（这类安装的 `upgrade`
走 npm 而不是 GitHub Release）。

经 npx 运行时启动器还会注入 `SPECRUNE_NPX_BOOTSTRAP=<present|installed|hinted|failed|skipped>`，记录引导结果；`init` 据此决定是否再提示一次（绕过启动器直接执行缓存里的二进制时才会提示）。

npm 安装不执行任何 install/postinstall 脚本，也没有额外的网络下载。

## 卸载

```bash
npm uninstall -g specrune
```
