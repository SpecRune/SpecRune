# specrune

SpecRune 的 npm 安装入口：一个很小的 Node 启动器，按平台拉起对应的原生 Go 二进制。

```bash
npm i -g specrune
specrune version
```

## 运行要求

- **Node.js >= 18**。
- 推荐全局安装（`npm i -g specrune`）；项目内安装仍不支持。
- `npx specrune <命令>` 也可以。经 npx 运行时，启动器会先确保有一份稳定的全局 `specrune`（必要时 `npm i -g`），再执行命令。

## 升级

```bash
specrune upgrade --check   # 只报告，不装
specrune upgrade           # CLI + 当前项目里已装的宿主插件（经 npx 取安装器重装）
```

等价的手工做法是 `npm i -g specrune@latest`，再对每个宿主跑 `npx <npm 包>@<版本> install`。`<npm 包>` 是宿主插件包：`specrune-opencode` / `specrune-pi` / `specrune-claude` / `specrune-codex`，DSH 是 `specrune-dsh-host`。

## 可选依赖被跳过时

常见情形：

- `npm i -g specrune --omit=optional`
- `npm i -g specrune --ignore-optional`
- pnpm 的 `--no-optional` 或镜像跳过了可选依赖

处置：`npm i -g specrune@latest` 重装。若该平台没有预编译包，改用
[Releases](https://github.com/SpecRune/SpecRune/releases) 里的独立二进制。

## 安装渠道

由 `stage 产物不带 lifecycle 脚本，启动器不做网络下载`（`npm/stage.test.mjs`）强制。

## 卸载

```bash
npm uninstall -g specrune
```
