# SpecRune DSH 工作区面板

SpecRune 的 DSH 工作区面板：任务看板、任务详情（产物/上下文/调研）、项目接入
（初始化/导入/克隆/新建/登记）与 worktree 管理。

面板不是独立 npm 包：它是 `specrune-dsh-host` 标准组合包的一部分。

| 半侧 | 导出 | 承担 |
|---|---|---|
| Host 半侧 | `./panel` 子路径 → `panel/lib/index.js` | 组合包 patch 的 `specrune-panel` 行（`name: "specrune-dsh-host/panel"`） |
| Web Client 半侧 | `dsh.client` + `exports["./client"]` → `panel/lib/client.js` | 模块 id 等于包名 `specrune-dsh-host` |

## 安装

随 `specrune-dsh-host` 一起经 DSH 插件管理器安装：DSH 的 **Plugins 页**，或
`dsh plugin --profile <profile> add specrune-dsh-host`。面板不需要、也不能单独安装。
更新与卸载同样归 DSH 插件管理器。

## 双半侧

| 文件 | 运行位置 | 职责 |
|---|---|---|
| `lib/client.js` | 浏览器（DSH 客户端） | 工作区页面 bundle；`window.__ModuleLoader__` 入口 |
| `lib/index.js` | 宿主（DSH Electron main） | `/specrune/*` HTTP 路由，经 `ctx.subprocess` 调 `specrune` CLI 与 `git`；「宿主适配」区的装 / 卸 / 查经 `npx` 取安装器（只列 opencode / pi / claude / codex 四个，DSH 自己不走 npx） |

`package.json` 的 `dsh.client` 是 DSH 加载浏览器半侧的契约入口；`exports["./client"]`
指向同一个 bundle。`lib/index.js` 由 DSH 按 `./panel` 子路径加载（组合包 patch 里那一行
的 `name` 是 `specrune-dsh-host/panel`）；裸包名行承载宿主桥与 client。

## 状态

面板 UI 状态 `ui-state.json` 与宿主桥的 `active-repo` 一样落在
`<DSH_HOME>/specrune/state/`（`DSH_HOME` 缺省 `~/.dsh`）——与包目录解耦，
插件升级/重装不丢。

## 迁移说明

- 0.3.0 起面板并回 `specrune-dsh-host` 同一包：不再有独立的 `specrune-panel` 子包，
  也不再有 `<DSH_HOME>/specrune/panel/lib/` 那份安装器写的副本。旧安装首次激活时
  由 `quarantineLegacy` 隔离到 `<DSH_HOME>/specrune/backup-<时间戳>/`（`state/` 原地保留）。
- 旧装配在 profile 里留下的 `specrune-panel` link 依赖成了孤儿：`dsh plugin --profile <p> remove specrune-panel`
  （或 `pnpm remove`）可清掉。
- 面板源码原先内嵌在 Go 资产（`core/internal/specrune/dshplatform/panel/`）里，
  由 CLI 的 `init --dsh` 铺进项目/机器目录。现在唯一源码是 `plugins/dsh/panel/`，
  Go 侧不再持有这份代码（P3c 下线旧资产）。
- 面板本身的产品行为与路由集合未变；本包相对 PR #84 只修了参数校验与 base 记录
  清理的 bug。
