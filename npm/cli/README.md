# specrune

SpecRune 的 npm 安装入口：一个很小的 Node 启动器，按平台拉起对应的原生 Go 二进制。

```bash
npm i -g specrune
specrune version
```

真正的二进制放在 6 个平台包（`specrune-linux-x64`、`specrune-darwin-arm64`、`specrune-win32-x64` …）里，
由本包的 `optionalDependencies` 精确锁定版本。npm 只安装与当前平台匹配的那一个，所以安装体积就是一个
二进制的体积。

## 可选依赖被跳过时

启动器找不到平台包会直接退出并说明原因。常见情形：

- `npm i -g specrune --omit=optional`
- `npm i -g specrune --ignore-optional`
- pnpm 的 `--no-optional` 或镜像跳过了可选依赖

处置：`npm i -g specrune@latest` 重装。若该平台没有预编译包，改用
[Releases](https://github.com/jsfaint/SpecRune/releases) 里的独立二进制。

## 安装渠道

启动器给子进程注入 `SPECRUNE_LAUNCHER=npm`，SpecRune 据此识别自己由 npm 安装（这类安装不应走
`specrune upgrade` 自更新）。

npm 安装不执行任何 install/postinstall 脚本，也没有额外的网络下载。

## 卸载

```bash
npm uninstall -g specrune
```
