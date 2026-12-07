# specrune-panel

SpecRune 的 DSH 工作区面板：任务看板、任务详情（产物/上下文/调研）、项目接入
（初始化/导入/克隆/新建/登记）与 worktree 管理。

面板是 DSH 客户端插件包，由 `specrune-dsh` 安装器装配到 DSH 的机器级中立目录，
不由项目自己的 `specrune init` 写入。

## 安装

安装器不常驻，用到时经 npx 取。插件包不带 specrune CLI；找不到时，交互终端会在
首次安装时自动补装同版本：

```bash
npx specrune-dsh-host install              # 默认 profile：desktop
npx specrune-dsh-host install --profile work
```

npx 只负责把安装器取到缓存里运行。中立目录由安装器写进 `<DSH_HOME>/specrune/`，
链接由 profile 目录的 `pnpm add` 建立，都在缓存之外，清缓存不影响已装的适配。
想把安装器留在机器上就 `npm i -g specrune-dsh-host`，之后直接跑
`specrune-dsh install`。

安装器会：

1. 把宿主桥与面板源码落到 `<DSH_HOME>/specrune/`（默认 `~/.dsh/specrune/`）；
2. 把插件依赖里的平台二进制复制到 `<DSH_HOME>/specrune/bin/specrune[.exe]`；
3. 面板行 `- id: specrune-panel` 住在组合包自带的 `cordis.patch.yml` 里，由
   profile 的 `dsh.profile.bundles` 选中 `specrune-dsh-host` 后随组合包层加载；
4. 在 profile 目录执行 `pnpm add specrune-dsh-host@link:<中立目录> specrune-panel@link:<中立目录>/panel`。

卸载走同一个入口：

```bash
npx specrune-dsh-host uninstall
npx specrune-dsh-host status --json   # links.host / links.panel 分别报告
```

## 双半侧

| 文件 | 运行位置 | 职责 |
|---|---|---|
| `lib/client.js` | 浏览器（DSH 客户端） | 工作区页面 bundle；`window.__ModuleLoader__` 入口 |
| `lib/index.js` | 宿主（DSH Electron main） | `/specrune/*` HTTP 路由，经 `ctx.subprocess` 调 `specrune` CLI 与 `git`；「宿主适配」区的装 / 卸 / 查经 `npx` 取安装器，版本钉本机 CLI（`specrune version`），读不到时用面板包自己的版本 |

`package.json` 的 `dsh.client` 是 DSH 加载浏览器半侧的契约入口；`exports["./client"]`
指向同一个 bundle。`lib/index.js` 由 DSH 按包名加载（组合包 patch 里的 `name` 是裸包名）。

## 迁移说明

- 面板源码原先内嵌在 Go 资产（`core/internal/specrune/dshplatform/panel/`）里，
  由 CLI 的 `init --dsh` 铺进项目/机器目录。现在唯一源码是 `plugins/dsh/panel/`，
  Go 侧不再持有这份代码（P3c 下线旧资产）。
- 已安装的旧版本可继续用 `specrune-dsh uninstall` 取消组合包选择、清掉中立目录
  （旧装配遗留的 profile 受管块一并摘除）；
  在此之前按本文重新安装即可切到新布局。
- 面板本身的产品行为与路由集合未变；本包相对 PR #84 只修了参数校验与 base 记录
  清理的 bug。
