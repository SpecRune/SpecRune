# 实施计划

## 前置检查

- [ ] Q1–Q6 裁决已写入 prd.md
- [ ] 后端契约文档合并，`doctor --json` 的 `protocol` 字段就位
- [ ] 五个 npm 包名可用（`specrune-opencode` / `-pi` / `-dsh` / `-claude` / `-codex`）
- [ ] 目标宿主各跑一次基线 `specrune doctor --json`
- [ ] 确认宿主全局目录：OpenCode `~/.config/opencode/`、Pi `~/.pi/agent/`、Claude `~/.claude/`、DSH `~/.dsh/`
- [ ] P0–P5 子任务已建，依赖关系写入 task.json

## P0 冻结契约

- [ ] 新增 `.specrune/spec/backend/agent-plugin-contract.md`：命令面、帧格式、`--json` 字段、错误码
- [ ] `doctor --json` 增加 `protocol` / `version`；`installChannel` 保持；帧响应带 `protocol`
- [ ] 加 Go 契约测试：`hook-serve` / `inject` / `context` / `dispatch` / `task` / `session` / `mem` 的输入输出
- [ ] 写协议版本策略：当前 `protocol: 1`，跨 major 冻结；删字段或改语义才升 major

验证：

```bash
cd core && go test ./internal/cli/ ./internal/specrune/ -run 'Contract|Plugin|HookServe' -count=1
```

风险：只加字段、不改语义。改到既有输出会让所有宿主同时受影响。

## P1 specrune-opencode

- [ ] 建 `plugins/opencode/`：`package.json`、`src/plugin.ts`、`agents/`、`commands/`、`bin/specrune-opencode.mjs`
- [ ] 安装器默认 `--scope global`：写 `~/.config/opencode/plugins/specrune.ts` 或 `opencode.json` 的 `plugin` 条目；状态写 `<host-config>/specrune-install.json`
- [ ] `--scope project` 保留为回退：写 `.opencode/plugins/specrune.ts`
- [ ] 重复检测：全局安装后，`specrune doctor --json` 报告项目级旧插件；`specrune doctor --fix` 按 `legacy/opencode.json` 哈希删除一致的文件
- [ ] e2e：全局安装、项目级安装、旧文件删除、改过的文件保留、重复加载告警
- [ ] CLI：`init --opencode` 改为只打印安装指引并退出 2；`scaffold.go` 允许平台列表为空
- [ ] 更新帮助与测试：`cli.TestInitHelpCoversPlatformRegistry` 改为弃用提示断言

验证：

```bash
node --test plugins/opencode/*.test.mjs
cd core && go test ./internal/cli/ ./internal/specrune/ -run 'OpenCode|Oc|Init' -count=1
```

风险文件：`core/internal/specrune/scaffold.go`（空平台列表）、`core/internal/cli/misc.go`（旗标与帮助）。
回滚：撤掉 `plugins/opencode` 与旗标 stub，恢复旧 `Install` 调用。

## P2 specrune-pi

- [ ] 迁 `piplatform/extension.ts`、agents、prompts 到 `plugins/pi/`
- [ ] 安装器默认全局：写 `~/.pi/agent/extensions/specrune/` 或用户级 `settings.json` 的 `packages`
- [ ] 合并 `settings.json` 时只增删本工具的键，保留用户条目；卸载走结构化擦除
- [ ] e2e 覆盖 `settings.json` 被用户改过、项目级旧扩展重复加载
- [ ] `init --pi` 改为弃用提示

验证：`node --test plugins/pi/*.test.mjs`；`go test ./internal/specrune/ -run 'Pi|Settings' -count=1`。

## P3 specrune-dsh

- [ ] 迁 `dshplatform/` 的 `plugin.js` / `locate.js` / `panel_follow.js` / `panel/` / `locale/` / `package.json` 到 `plugins/dsh/`
- [ ] 安装器写 profile managed 块与中立目录；需要 pnpm 时给出明确失败与修复命令
- [ ] 删除 Go 侧 `fork_assets.go`、`dshplatform_extra.go`、`dshplatform_link.go`、`dshplatform_health.go` 与对应测试
- [ ] 面板修掉评审问题：`hit[1]`、`resolve("")` 守卫、`base` 参数校验、`clone` 参数校验
- [ ] 删除面板预热里的 `specrune worktrees list --json`（命令不存在）
- [ ] `init --dsh` 改为弃用提示；profile managed 块只在安装器内维护

验证：

```bash
node --test plugins/dsh/*.test.mjs
cd core && go build ./... && go vet ./... && go test ./internal/specrune/ -run 'Dsh' -count=1
```

风险文件：`core/internal/specrune/dshplatform_install.go`、`dshplatform_health.go`、`panel/lib/index.js`。
回滚：插件版本回退到上一版；CLI 不再引用 DSH 资产后，回退只需重装旧插件。

## P4 specrune-claude / specrune-codex

- [ ] 两个包各带 `bin/specrune-<host>.mjs`：`npx specrune-claude install` / `uninstall`
- [ ] claude：默认全局写 `~/.claude/`（agents、settings hooks）；`--scope project` 写 `.claude/`
- [ ] codex：只支持 `--scope project`，写 `.codex/agents/*.toml` 与 `hooks.json`；不碰全局 `config.toml`
- [ ] 两者都做结构化合并与擦除，保留用户条目
- [ ] e2e：空项目、已装旧版、用户改过配置三种夹具
- [ ] `init --claude` / `init --codex` 改为弃用提示

验证：`node --test plugins/claude/*.test.mjs plugins/codex/*.test.mjs`。

## P5 CLI 收敛

- [ ] 删除 `platform_registry.go`、五个 `*platform_install.go`、`*platform/` 资产目录
- [ ] 删除 `PlatformTemplates` / `PlatformOfTemplate` / `StructuredFileSpec` / `HomeManagedFileProvider` 的平台分支
- [ ] `init` 只建核心；空平台列表合法；交互模式不再弹平台勾选
- [ ] `update` 不再更新平台模板；`uninstall` 只清核心
- [ ] **过渡期例外**：`uninstall` 仍读取旧 `.template-hashes.json`，清理本工具写过的平台文件；窗口结束后删除
- [ ] 删除平台旗标与帮助条目；`platforms` 命令改为列出检测到的宿主，不再列安装器
- [ ] 更新规范：`platform-registry.md` 退休或重写、`architecture.md`、`scope.md`、`npm-distribution.md`
- [ ] 删除 `legacy/*.json`，完成一个 minor 的弃用窗口

验证：

```bash
cd core && go build ./... && go vet ./... && gofmt -l . && task lint && go test ./... -count=1
node --test plugins/**/*.test.mjs && task npm:test
```

风险文件：`scaffold.go`、`managedpaths.go`、`managedremoval.go`、`cli/lifecycle.go`、`cli/misc.go`、`cli/init_flow.go`。
回滚：P5 是最后一步；合并前保留上一版 CLI 的 tag，出问题回退整版。

## 完成判据

- 新项目：`specrune init` + `npx specrune-opencode install`（全局）即可用，项目里只有 `.specrune/` 与 `.agents/`。
- 旧项目：`specrune doctor --fix` 清理项目级旧插件；同一个插件不会重复加载。
- 卸载：全局插件 `uninstall` 清干净；CLI `uninstall` 只清核心。
- 发布：改插件只发插件包，不发 CLI。
