# P3b specrune-panel 面板包与评审修复

## Goal

把 DSH 任务面板从 PR #84 分支迁成独立子包 `specrune-panel`，由宿主安装器挂进 profile，并修掉评审发现的路径与参数校验问题。

## Confirmed Facts

- 素材在 `pr84-review`：`core/internal/specrune/dshplatform/panel/{package.json,lib/client.js,lib/index.js,locale/{en,zh}.json}`。
- 宿主安装器 `plugins/dsh/src/install.mjs` 已有 `panelMountLines()` 扩展点与 profile/pnpm link 逻辑；P3a 只挂宿主桥。
- 面板双半侧：`lib/client.js` 浏览器 bundle，`lib/index.js` 宿主半侧（HTTP 路由 + subprocess 调 CLI）；`package.json` 的 `dsh.client` 是 DSH 加载客户端 bundle 的契约入口。
- 评审发现的具体问题：
  - `worktrees/delete` 用 `hit[1]`（对象上恒 undefined），base 记录永不清理。
  - `/project/init|import|gitinit|clone|register|create` 先 `resolve("")` 再判空，守卫永远不成立。
  - `POST /worktrees` 的 `base` 未做 `-` 前缀校验与 ref 校验。
  - `clone` 的 `url` 未做 `-` 前缀校验。
  - `create` 的 `name` 只拦 `/`，Windows 下 `\` 与 `..` 可越出 parent。
  - 面板预热 spawn 了不存在的 `specrune worktrees list --json`。
- 面板是 DSH 客户端插件包，宿主半侧在 DSH Electron main 内运行；测试可覆盖安装器与源码级回归。

## Requirements

1. 新建 `plugins/dsh/panel/`：`package.json`（`specrune-panel`，带 `dsh.client`）、`lib/client.js`、`lib/index.js`、`locale/{en,zh}.json`、README。
2. 宿主安装器：
   - `templateFiles` 把 `panel/*` 落进中立目录；
   - `panelMountLines()` 返回 `- id: specrune-panel` 的挂载行；
   - `pnpm add` / `remove` 同时处理 `specrune-dsh-host` 与 `specrune-panel`；
   - `status` 分别报告两个包的 link 状态。
3. 评审修复：`hit.branch`、`resolve("")` 守卫前置、`base` 的 `-` 与 ref 校验、`clone` 的 `-` 校验、`create` 的 `\`/`..` 校验、删除死预热命令。
4. 测试：面板包资产与 `dsh.client` 断言；宿主安装器的 panel 文件/挂载/pnpm/状态断言；源码级回归守住上述修复。
5. 不改变面板的产品行为与路由集合，只搬迁与修 bug。

## 验收标准

- [ ] `plugins/dsh/panel` 包完整（双半侧 + locale + `dsh.client`），可被 DSH 认成客户端插件包。
- [ ] 宿主安装后 profile 块含 `specrune-panel`，`panel/*` 落进中立目录，pnpm 同时 link 两个包。
- [ ] `uninstall` 同时移除两个包的链接与文件；`status` 分别报告。
- [ ] 评审列出的 6 个问题全部修复，源码级回归测试会在回退时变红。
- [ ] Node e2e / `task plugins:test` 全绿；`go build/vet/test` 不受影响。

## 交付物

- `plugins/dsh/panel` 面板包
- 宿主安装器的面板挂载与双包 link
- Node 测试

## Out of Scope

- 不删除 Go 资产、不改 `init --dsh`（P3c）。
- 不重设计面板功能或路由。
- 不改 DSH 宿主桥的注入逻辑。

## Open Questions

- 无。继承父任务。
