# 插件包不再自带 CLI：全局共享单一 specrune 二进制

## Goal

五个宿主插件包（`specrune-opencode` / `specrune-pi` / `specrune-claude` / `specrune-codex` /
`specrune-dsh-host`）不再声明 `dependencies.specrune`、不再携带平台二进制副本；改为共享机器上
唯一一份全局 `specrune` CLI。缺失时安装器直接装上，不询问。

用户可见结果：装 N 个宿主插件只留 1 份 CLI（每个平台包约 15.8 MB，当前本机两份并存约 33 MB）；
升级 CLI 只有一处；宿主 hook、注入路径、`cliPath` 指向同一个二进制；"到底哪一份在跑"不再需要猜。

## Confirmed Facts

- 现状：五个插件包各自 `dependencies: {"specrune": "^0.8.3"}`，`npm/stage.mjs:176-178` 在打包时
  改写成 `^<tag>`。本机 `C:\Users\jiasui\scoop\persist\nodejs\bin\node_modules` 下
  `specrune-opencode`（v0.10.0）与 `specrune-pi`（v0.10.1）各带一份嵌套
  `node_modules/{specrune,specrune-windows-x64}`，实测 16M + 17M。
- 依赖是**安装器自身**的硬需求，不只是二进制来源：五个 `plugins/*/src/install.mjs` 第 22 行
  附近 `await import("specrune/lib/installer-core.mjs")`，失败才回退仓库内
  `../../../npm/cli/lib/installer-core.mjs`。所以砍掉依赖必须同时把共享核心随插件包发布，
  否则安装器启动即失败。
- `locateBundledBinary()`（`npm/cli/lib/installer-core.mjs:230-257`）当前四档：
  `SPECRUNE_BIN` → 以 `specrune` 依赖为锚解析平台包 → 自身依赖树解析平台包 → 向上 fs 查找。
  第一档读 `process.env.SPECRUNE_BIN`，所以 `SPECRUNE_BIN=... specrune-pi install` 今天就能
  手动指定二进制位置。
- 二进制落点现状：claude 全局复制到 `<claude-root>/specrune/bin/`（`plugins/claude/src/install.mjs:124-128`）；
  dsh 复制到 `<DSH_HOME>/specrune/bin/`；opencode / pi 全局安装把绝对路径注入插件源码，
  project 安装写 `.specrune/.state/plugins/<adapter>.json` 的 `cliPath`；codex 不复制，
  hook 指向全局 CLI（`plugins/codex/src/install.mjs:576-584`）。
- 运行时定位是三份独立实现且都把平台包排在 PATH 前：`plugins/pi/src/extension.ts:229-237`、
  `plugins/opencode/src/plugin.ts:145-154`、`plugins/dsh/locate.js:1-79`（五档，含
  `$DSH_HOME/specrune/bin` 旧中立目录）。`plugins/dsh/panel/lib/index.js:38-105` 是同一契约的第四份副本。
- DSH 是 Electron main，`createRequire().resolve` 对裸包名子路径抛 `Invalid URL`，只能纯 fs 向上找
  （`plugins/dsh/locate.js:19-22` 注释），所以"从 node_modules 解析"这条路在 DSH 上不可用。
- Windows GUI 进程不继承终端 PATH；`installer-core.mjs` 里已有 `findCommandOnPath()`（`installer-core.mjs:643-662`，
  处理 PATHEXT，`specrune.cmd` 等 shim）与 `cmd /d /s /c` 包装（`installer-core.mjs:678`、`:846`）可复用。
- 插件只承诺 `protocol` 兼容（当前 `core/internal/specrune/protocol.go:10` = 1），产品版本可自由演进
  （`.specrune/spec/backend/agent-plugin-contract.md`）。取消自带二进制后，插件代际与 CLI 代际解绑，
  protocol 是唯一兜底。
- 先例：技能已经共享根 `~/.agents/skills`（`core/internal/specrune/skillsinstall.go:136-142`）。
- 反向先例：DSH 缺 pnpm 时只告警不自装（`plugins/dsh/src/install.mjs:660-665`），并给手打命令。
- 已有规格约束：`.specrune/spec/backend/npm-distribution.md#anti-patterns` 禁止 `postinstall` 下载二进制、
  禁止把 6 个平台二进制塞进一个包、禁止从 `npm/cli` 直接 publish；`#package-model` 明确写
  "运行时或 hook 命令优先命中自带二进制，用户无需另装 CLI"——本次要改的正是这句。
- 历史决策 `.specrune/tasks/archive/2026-11/11-06-install-modes/design.md:180,249`：CLI 全局唯一、
  project 模式不复制 CLI；当时否决了"把 skills 复制进每个插件包"。

## Requirements

1. **共享核心随插件包发布**：stage 时把 `npm/cli/lib/installer-core.mjs` 复制进每个插件包的
   `lib/installer-core.mjs`，安装器改为从包内副本加载；仓库仍是唯一出处。插件包不再声明
   `dependencies.specrune`，`npm/stage.mjs:176-178` 的 `^tag` 重写整段删除。
2. **全局 CLI 定位链**：新增 `resolveGlobalCli()`，顺序为 `SPECRUNE_BIN`（开发期覆盖）→ PATH 上的
   `specrune` → `npm prefix -g` 推出的 `<prefix>/node_modules/specrune-<os>-<arch>/bin/…` →
   `<DSH_HOME>/specrune/bin/specrune` 旧中立目录。必须在 Windows 上按 PATHEXT 解析 `.exe`/`.cmd`，
   并返回"是否需要经 `cmd /d /s /c` 启动"。
3. **缺失时自动安装，不询问**：`ensureGlobalCli()` 在探测不到、或探测到的版本低于插件自身
   `PKG.version` 时，执行 `npm i -g specrune@<PKG.version>`（精确锁同代，不装 `@latest`）；
   装完重探一次。成功打印一行"已安装共享 CLI <版本> → <路径>"，不中途提问。
4. **永不降级**：已装的全局 CLI 版本高于插件版本时保留不动，只告警。
5. **失败即硬失败**：`--dry-run`、非 TTY（CI / 脚本）、`EACCES`/`EPERM`（权限不足）三种情形不尝试
   安装，直接以非 0 退出并给出可复制的 `npm i -g specrune@<版本>` 命令；不写任何宿主文件。
6. **落点统一到全局 CLI**：claude 与 dsh 停止复制二进制；opencode / pi 注入的绝对路径、
   project 状态的 `cliPath`、claude / codex 的 hook 命令、dsh 中立目录的 `bin/` 全部指向同一份
   全局 CLI 路径。卸载插件不删除全局 CLI。
7. **运行时探测对齐**：pi / opencode / dsh（含 panel）的运行时定位顺序改为 全局 CLI 优先 →
   平台包兜底 → PATH 兜底，四份实现保持同一契约。
8. **doctor 可诊断**：`specrune doctor` 报告全局 CLI 路径与版本、各宿主状态文件里记录的引用路径与
   版本，版本不一致时给 warning。
9. **规格与文档同步**：`npm-distribution.md`（包模型、落点、反模式）、`agent-plugin-contract.md`
   （代际解绑的后果）、`README.md` 安装章节、各插件 README 一并更新；顺带修掉 codex README 里
   已漂移的"复制到 `.codex/specrune/bin/`"描述。

## Acceptance Criteria

- [ ] `npm i -g specrune-pi` 后，全局 `node_modules` 下不再出现嵌套的 `specrune` 与
      `specrune-<os>-<arch>`；插件包内自带 `lib/installer-core.mjs`，安装器离线可启动。
- [ ] 干净机器（无 specrune CLI）上 `specrune-pi install -g` 能自行装上同版本 CLI 并完成安装，
      全程无交互提问，输出标明装到了哪个路径。
- [ ] 已装高版本 CLI 时，低版本插件安装不触发降级安装，并输出一条告警。
- [ ] `--dry-run` 与 `CI=1` 环境下不执行任何 npm 安装，缺失 CLI 时以非 0 退出且提示命令。
- [ ] 五个宿主安装完成后，claude hook 命令、codex hook 命令、opencode/pi 注入路径、
      `.specrune/.state/plugins/*.json` 的 `cliPath`、dsh 中立目录解析结果全部指向同一个绝对路径。
- [ ] `<claude-root>/specrune/` 与 `<DSH_HOME>/specrune/bin/` 不再新增二进制副本；卸载插件后
      全局 CLI 仍在。
- [ ] `specrune doctor` 输出包含全局 CLI 路径与版本，并能报出与某宿主引用版本不一致。
- [ ] `npm/` 与 `plugins/*/` 的测试全绿，`npm/stage.mjs` 仍生成 12 个包且包清单不变。

## Out of Scope

- 不改 Go 侧二进制本身：`upgrade`、`init`、`hook-serve` 行为不动（`installChannel` 检测已覆盖 npm 渠道）。
- 不引入新 npm 包、不改包数量与发布顺序。
- 不给 project 模式加本地 CLI 副本（与既有决策"CLI 全局唯一"冲突）。
- 不处理 pnpm / yarn / bun 全局安装目录的差异（只保证 npm `root -g` 探测 + PATH 兜底）。
- 不做 CLI 引用计数与自动卸载：全局 CLI 的删留由用户负责，`doctor` 只报告。

## 反目标（跑通也算失败的情形）

- 全局 CLI 成为单点：一个宿主升级 CLI 后，其他三家 hook 全部失败或静默降级。`protocol`
  兼容层必须仍能挡住，`doctor` 必须能直接报出是哪个宿主拖着的旧版本。
- 安装器在用户没预期的地方联网（hook 自动升级链、CI）：会成为最难排查的一类故障。
- 每轮 hook 注入多出一次 npm spawn（200–500ms）：省了磁盘却拖慢交互，用错的维度换钱不算成功。
- 只改复制逻辑而没写迁移清场：老用户机器上同时存在全局 CLI 与旧副本，`doctor` 报两种互相
  矛盾的版本，用户无法判断到底在跑哪个。

## Open Questions

（无。两个用户决策已定：采用 B 档（全局共享单一 CLI）；缺失时直接安装、不询问。）
