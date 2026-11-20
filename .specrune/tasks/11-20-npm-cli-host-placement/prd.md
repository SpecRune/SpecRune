# 五个安装器改为指向全局 CLI

## Goal

claude 与 dsh 停止复制二进制；opencode / pi 注入的绝对路径、project 状态 `cliPath`、
claude / codex 的 hook 命令、dsh 中立目录解析结果，全部指向同一份全局 CLI。

## Confirmed Facts

- claude：`bundledRel()` = `<root>/specrune/bin/specrune[.exe]`（`plugins/claude/src/install.mjs:124-128`）；
  `hookCommandFor(root)` 把它拼成绝对路径 + `hook-claude`；`templateFiles()` 只在非 project 安装时
  带二进制条目（`:190-206`）。卸载时 `<root>/specrune/` 整目录清场（`:882`）。
- codex：`templateFiles()` 只返回 `templateAgents()`，不复制二进制；`hookInfo()`（`:576-584`）
  已是"指向解析到的全局 CLI"。本次基本不动，只复用新的解析函数。
- dsh：`bundledRel()` = `<neutral>/bin/specrune[.exe]`；`stateFields()`（`:1261-1270`）写
  `cliPath: <neutral>/bin/specrune…`；中立目录仍需要（插件源码 / panel / skills 都在那里）。
- opencode / pi：模板里 global 注入绝对路径、project 留占位符；`cliPath` 由共享核心写。
- `skills` 子命令通过同一个二进制调用（`runSkillsCli`，`installer-core.mjs:838-854`），
  所以只要 `locateBinary()` 换成全局 CLI，skills 安装自动跟着走。

## Requirements

1. claude：删掉 `templateFiles()` 里的二进制条目与 `bundledRel()` 的写入路径；`hookInfo()` 的
   hook 命令改用 `ensureSharedCli()` 解析到的绝对路径（旧版会写 `<root>/specrune/bin/` 那份，
   现在两个 scope 同一个答案）。**不再有「解析不到就退回裸命令」**：CLI 是安装前置，
   拿不到就让 `install` 失败并给出 `npm i -g specrune`，否则装出来的 hook 是坏的。
2. claude：卸载时仍清 `<root>/specrune/`（老版本副本），注释标明这是迁移清场。
3. dsh：`stateFields()` 的 `cliPath` 改为全局 CLI 路径；`templateFiles()` 去掉二进制条目；
   `<neutral>/bin/` 不再创建。中立目录其余内容（`plugin.js`、`panel/`、`skills/`）照旧。
4. opencode / pi：注入路径与 `cliPath` 用 `ensureSharedCli()` 的结果；找不到时按
   `ensureGlobalCli` 的失败语义处理（非交互直接失败），不再注入空串冒充成功。
5. codex：`hookInfo()` 改用新的解析函数，行为保持不变。
6. 五个 adapter 的 `missingBinaryWarning()` 覆盖（若有）随新语义调整：不再是"找不到自带二进制"，
   而是"全局 CLI 缺失/落后"。
6a. **接线（从切片 2 的 Req 7 移交）**：`ctx.locateBinary()` 改为「先 `resolveGlobalCli()`，
   探不到再回退 `locateBundledBinary()`」，只做解析；新增 `ctx.ensureSharedCli()` 供 `install`
   调用（内部 `ensureGlobalCli(adapter.version, ctx)`），`uninstall` / `status` 仍用
   `locateBinary()`，不得装包；`overrides.locateBinary` 显式接管时安装器不探测也不补装；
   `ensureSharedCli()` 抛错转 stderr 文案 + 退出码 1，不冒栈。
6b. 五个插件测试里的 `fakeSkillsCli`（`plugins/*/test/install.test.mjs`，claude 在 `:626`）现在
   对任何参数都回 skills 的 JSON，`--version` 也被这么答；接上 `resolveGlobalCli()` 后它会被当成
   "读不出版本"的 CLI。测试必须让它认 `--version` 并回与插件一致的版本，否则新语义测不出来。
7. `doctor`：新增「共享 CLI: <path>（<version>）」信息行与 `--json` 的
   `sharedCli`/`sharedCliVersion`；比对**各宿主之间**的落点——读
   `.specrune/.state/plugins/*.json`（`ReadPluginCLIRecords`，只看文件名是
   `[a-z0-9-]+` 的记录，坏 JSON 跳过），同一个仓库里各宿主记录的 `cliPath` 必须
   收敛到同一个存在的文件：落点分歧、记录的文件已删、缺 `cliPath`（旧版安装）
   各给一条 warning；另对每条记录顺带提示遗留的
   `node_modules/<插件包>/node_modules/specrune` 空壳（只提示，不删）。
   实现见 `core/internal/specrune/doctor_cli.go`、`core/internal/cli/doctor.go`。
7a. **不与当前进程的可执行文件比对**（原 AC 的版本比对取消）：`state.version` 是
   **插件版本**，不是 CLI 版本；而 npm 全局安装下记录是 JS 启动器 shim、进程映像是
   平台二进制，路径字符串永远不同——拿它当基准只会处处假阳性。CLI 全局唯一，
   各宿主版本天然一致，版本一致性本来就无从分叉，所以只守「落点收敛 + 文件存在」。

## Acceptance Criteria

- [ ] 五个宿主各装一次后，claude hook 命令、codex hook、opencode/pi 注入路径与 `cliPath`、
      dsh 状态 `cliPath` 五处字符串完全相同，都指向 `resolveGlobalCli()` 的路径。
- [ ] `<claude-root>/specrune/` 与 `<DSH_HOME>/specrune/bin/` 不再出现二进制；dsh 中立目录的
      `plugin.js` / `panel/` / `skills/` 仍在。
- [ ] 卸载 claude / dsh 插件后全局 CLI 仍在，且 claude 的旧 `<root>/specrune/` 被清理。
- [ ] `specrune doctor` 输出包含当前 CLI 路径与版本（信息行），并在各宿主落点不一致、
      记录的文件已删、记录缺 `cliPath` 时各给一条 warning（落点一致时零告警）。
- [ ] 六个目录 `node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/`
      全绿（`fail 0`；用例被改写而非删掉，总数因新增用例而上升）。
- [ ] `cd core && go build ./... && go vet ./... && go test ./internal/specrune/ ./internal/cli/`
      全绿，`doctor_cli_test.go` 不靠 `SpecruneDir()` 自证（测试自己拼
      `<root>/.specrune/<DirState>/plugins`）。

承自切片 2 的端到端验收（那里的 Req 7 把接线移交到这里，行为验收也跟着来）：

- [ ] 干净环境（PATH 上无 specrune、无 npm 全局安装）下 `specrune-pi install -g` 自动装上与插件
      同版本的 CLI 并完成安装，输出含安装路径，全程无提问。
- [ ] 已装更高版本 CLI 时装低版本插件不触发降级，只给一条告警。
- [ ] `--dry-run` 下不执行任何 npm 命令；缺 CLI 时以非 0 退出并打印待执行命令，且不落盘插件文件。
- [ ] 非 TTY（自动升级链的真实形态）下 CLI 过旧时安装继续成功、只告警；完全探不到时才失败。

## Out of Scope

- 不改宿主运行时探测（extension.ts / plugin.ts / locate.js / panel）：下一个切片。
- 不删 `locateBundledBinary()` 本身与平台包兜底档：保留到下个大版本（design.md:92-93）。
- 不改 Go 侧 doctor 的字段结构以外的命令（`--json` 只新增字段，不改既有键）。

## Open Questions

（无）

## 从前序切片继承的 finding

出处：`.specrune/tasks/11-20-npm-cli-bundled-core/review.md` 的 F5 / F9（deferred 到本切片）。
本切片动二进制来源解析与缺二进制告警时，必须一并收口下面几项：

- **同一句告警有五处，不是四处**。四个 adapter 各有一份覆盖
  （`plugins/claude/src/install.mjs:149`、`plugins/codex/src/install.mjs:142`、
  `plugins/dsh/src/install.mjs:259`、`plugins/pi/src/install.mjs:342`），第五处是共享默认
  `defaultMissingBinaryWarning()`（`npm/cli/lib/installer-core.mjs:1220-1225`）——
  opencode 没有自己的覆盖，走的就是它，`plugins/opencode/test/install.test.mjs:369` 断言的
  正是这段文本。只改四个 adapter 的话，opencode 用户读到的仍是旧告警。
- 五处都还写着「缺少 specrune 依赖」，而该依赖已在切片 1 删除；尾部建议
  「请用 `npm i -g specrune-<adapter>` 安装（npx 的临时目录会被清理）」也不再解决问题——
  重装插件不再带来任何 CLI。应改成「用 `npm i -g specrune` 装全局 CLI，或设置
  `SPECRUNE_BIN`」。尾句所在形态不统一，改的时候五处都要跟：claude / codex / dsh 抽了
  `const tail`（`plugins/claude/src/install.mjs:145`、`plugins/codex/src/install.mjs:138`、
  `plugins/dsh/src/install.mjs:255`），pi 与共享默认是内联整句
  （`plugins/pi/src/install.mjs:342`、`npm/cli/lib/installer-core.mjs:1220-1225`）。
- **不存在 `resolvePlatformBinary()` 这个符号**（全仓库零命中）。真实符号是
  `locateBundledBinary()`：定义在 `npm/cli/lib/installer-core.mjs:232`，五个 adapter 各自转发
  一行 `return core.locateBundledBinary({ anchor: import.meta.url })`
  （claude `:122`、codex `:118`、dsh `:131`、opencode `:66`、pi `:66`）。
  「优先读 `node_modules/specrune`」也不是 dsh/opencode 的特殊行为，而是这份共享核心
  `:241-249` 的 `req.resolve("specrune/package.json")`，五家共用——要在这一档换成
  `resolveGlobalCli()`，只改 adapter 无用。
- 相关断言随文案同步改：`plugins/claude/test/install.test.mjs:1011`、
  `plugins/codex/test/install.test.mjs:906`（断言 `/缺少 specrune 依赖/` 与 `/保留裸/`），
  以及 `plugins/dsh/test/install.test.mjs:753`、`plugins/pi/test/install.test.mjs:798`、
  `plugins/opencode/test/install.test.mjs:369`（断言 `/未找到本机平台的 specrune 二进制/`）。
- `npm/stage.mjs:189` 的错误文案提到 `ensureGlobalCli`，切片 2 落地后要确认命名与真实符号一致。
