# 实施计划

## 预启动检查

- [ ] 五个插件 `npm test` 在基线上全过。
- [ ] `node --test npm/stage.test.mjs npm/publish.test.mjs` 基线通过。
- [ ] 读五个 `install.mjs` 的重复函数清单，确认 adapter 边界（落点、模板、配置合并、scope 能力）。
- [ ] 确认 `npm/cli/package.json` 的 `files` 含 `lib`（已确认），共享核心随父包发布。
- [ ] 确认五个插件已声明 `dependencies.specrune`，stage 会改写为 `^<tag>`，无需新增包或改发布顺序。

## 阶段 1：核心骨架

- [ ] 新增 `npm/cli/lib/installer-core.mjs`：导出 `createInstaller(adapter)`，实现参数解析、CLI 定位、状态/哈希/原子写、scope 纠正、互斥检测、`skills` 调用、install/uninstall/status 通用流程、fail-open。
- [ ] 定义 adapter 接口与 `INSTALLER_CORE_VERSION`，并在插件入口校验版本。
- [ ] 新增核心单测（fake adapter）：parse、scope 纠正、互斥拒绝/`--force`、skills fail-open、状态所有权、uninstall 顺序。
- [ ] 此阶段不修改五个 `install.mjs`；核心测试独立通过。

## 阶段 2：迁移 OpenCode / Pi

- [ ] `plugins/opencode/src/install.mjs` 改为 adapter 定义 + `createInstaller(adapter)`；保留现有导出。
- [ ] `plugins/pi/src/install.mjs` 同上；`settings.json` 挂载合并留在 adapter。
- [ ] 跑 `plugins/opencode` / `plugins/pi` 的 `npm test`，修复行为差异。
- [ ] 对照迁移前确认：参数、输出、退出码、状态格式、global/project 布局不变。

## 阶段 3：迁移 Claude / Codex / DSH

- [ ] `plugins/claude/src/install.mjs`：adapter + `settings.json` hooks/env 合并 + 旧 hook 路径识别。
- [ ] `plugins/codex/src/install.mjs`：adapter + `hooks.json` 键级合并/擦除 + scope 强制 project + agent TOML。
- [ ] `plugins/dsh/src/install.mjs`：adapter + `installExtra`/`uninstallExtra`（profile 受管块、pnpm 链接、中立目录、二进制复制）。
- [ ] 跑三个包的 `npm test`，逐宿主修复；确认 DSH 的 status/uninstall 与 skills 参数不变。

## 阶段 4：清理、文档、发布

- [ ] 删除五个 `install.mjs` 中已迁走的重复函数；保留 adapter 特有函数。
- [ ] 更新五个插件 README 与主 README：共享核心随 `specrune` 包，插件只带 adapter 差异。
- [ ] 更新 `.specrune/spec/backend/platform-registry.md` / `npm-distribution.md`，记录 `installer-core` 契约（如实现改变契约）。
- [ ] 跑 `node --test npm/stage.test.mjs npm/publish.test.mjs`；确认 stage 产物含 `specrune/lib/installer-core.mjs`。
- [ ] 全量验证：五插件 `npm test`；`cd core && go test ./... -short -count=1`；`bin/specrune.exe specs --check`。

## 验证命令

```bash
# 核心单测（Node）
node --test npm/cli/test/installer-core.test.mjs

# 五插件
cd plugins/opencode && npm test
cd plugins/pi && npm test
cd plugins/claude && npm test
cd plugins/codex && npm test
cd plugins/dsh && npm test

# 发布链路
node --test npm/stage.test.mjs npm/publish.test.mjs

# CLI 回归（共享核心不影响 Go，但确认未破坏）
cd core && go test ./... -short -count=1
bin/specrune.exe specs --check
git diff --check
```

## 风险文件与回滚点

| 文件/区域 | 风险 | 回滚点 |
|---|---|---|
| `npm/cli/lib/installer-core.mjs` | 抽象漏掉宿主特例，行为漂移 | 核心是新增文件；逐 adapter 迁移；旧实现保留到该宿主测试全过 |
| `plugins/*/src/install.mjs` | 迁移后参数/输出/状态格式变化 | 五个包各自独立 commit 边界；可逐包 revert |
| `plugins/claude/src/install.mjs` | settings hooks/env 合并误删用户配置 | 现有测试锁键级合并；保留 `scrubSettings` 逻辑在 adapter |
| `plugins/codex/src/install.mjs` | hooks.json 键级擦除误伤用户事件 | 现有测试锁 matcher/组边界；adapter 保留 `mergeHooks`/`scrubHooks` |
| `plugins/dsh/src/install.mjs` | profile 受管块/pnpm 链接副作用 | `installExtra`/`uninstallExtra` 独立；保留现有 DSH 测试 |
| `npm/cli/package.json` | `files` 漏掉 `lib` 导致发布缺核心 | 已含 `lib`；stage 测试断言产物存在 |
| 插件测试直接 import 内部函数 | 迁移后 import 断裂 | 薄壳保留 re-export 或改测试公开面 |

## 交付验收

- 五个 `install.mjs` 的重复函数清零；共享编排只在 `installer-core.mjs` 一份。
- 五插件测试、stage/publish 测试、CLI 回归全过。
- 文档记录共享核心与 adapter 的分工。
