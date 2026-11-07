# 设计：安装器共享核心

## 架构与边界

```text
npm/cli/lib/installer-core.mjs        ← 通用编排，随 specrune 父包发布
plugins/opencode/src/install.mjs      ← adapter: opencode
plugins/pi/src/install.mjs            ← adapter: pi
plugins/claude/src/install.mjs        ← adapter: claude
plugins/codex/src/install.mjs         ← adapter: codex
plugins/dsh/src/install.mjs           ← adapter: dsh
```

- 共享核心负责**跨宿主一致**的部分：参数解析、CLI 定位、状态/哈希/原子写、scope 纠正、互斥检测、`skills install/remove/status` 调用、install/uninstall/status 流程、fail-open、输出。
- 五个 `install.mjs` 只保留**宿主差异**：落点、模板清单、settings/hooks 合并与擦除、scope 能力、legacy 警告。
- 宿主运行时插件（`src/plugin.ts` / `extension.ts` / `plugin.js`）不变；本任务只重构安装器。
- 共享核心随 `specrune` 父包发布，不新增 npm 包、不改 stage/publish 的包清单或发布顺序。

## Adapter 接口

```js
// plugins/<adapter>/src/install.mjs
import { createInstaller } from "specrune/lib/installer-core.mjs";

export const adapter = {
  name: "opencode",
  protocol: 1,
  resolveTargets(opts) { /* global/project root + statePath */ },
  templateFiles(binary) { /* [{ rel, content }] */ },
  mergeOwnedConfig(targets, templates, opts) {},   // optional
  scrubOwnedConfig(targets, state, opts) {},       // optional
  detectOtherScope(targets) {},                    // optional
  actualScope(requested) { return requested; },    // optional
  requireProject(targets) {},                      // optional
  legacyWarnings(targets, warnings) {},            // optional
  installExtra(targets, opts) {},                  // optional, e.g. DSH profile/pnpm
  uninstallExtra(targets, state, opts) {},         // optional
};

export const { install, uninstall, status, parse, main } = createInstaller(adapter);
```

通用流程：

```text
install:
  parse → locate CLI → resolveTargets → actualScope
  → requireProject → detectOtherScope（默认拒绝，--force 继续）
  → load state → templateFiles(binary) → 原子写/所有权
  → mergeOwnedConfig → installExtra → 写状态 → skills install（fail-open）→ 输出

uninstall:
  parse → resolveTargets → load state → skills remove
  → 删除清单内文件 → scrubOwnedConfig → uninstallExtra
  → 清空目录 → 删除状态 → 输出

status:
  插件状态 + skills status + otherScope；JSON 字段保持现状。
```

## 数据与契约

- 状态文件格式不变：`{protocol, version, files:[{path,sha256}], skills, cli, cliPath}`。
- `--json` 字段、人读输出、退出码不变。
- `skills` 调用参数与 fail-open 语义不变。
- 共享核心导出 `INSTALLER_CORE_VERSION`；插件可以校验，版本不匹配时给出可操作错误（不静默降级）。
- Cli 定位沿用现有 `locateBundledBinary` 逻辑，只实现一次。

## 兼容与迁移

- 无数据迁移：旧状态文件继续可读；旧安装器的入口命令不变。
- 五个 adapter 逐个迁移：OpenCode → Pi → Claude → Codex → DSH；每迁一个跑对应 `npm test`。
- Claude/Codex 的 settings/hooks 合并留在 adapter，不进入核心；DSH 的 profile/pnpm 放 `installExtra`/`uninstallExtra`。
- 插件测试若直接 import 安装器内部函数，薄壳保留必要的 re-export，或改为测试 adapter 的公开面。
- `npm/cli/package.json` 的 `files` 已包含 `lib`，stage 产物会带 `lib/installer-core.mjs`；`npm/stage.test.mjs` / `publish.test.mjs` 的包清单与依赖断言不变。

## 风险与边界

| 风险 | 处置 |
|---|---|
| 五宿主差异大，接口抽象漏掉特例 | 先迁 OpenCode/Pi 验证接口，再迁 Claude/Codex/DSH；保留 `*Extra` 回调 |
| 测试直接依赖内部函数 | 薄壳 re-export 或测试改 adapter 公开面 |
| 插件包与 CLI 版本不一致 | `INSTALLER_CORE_VERSION` 校验，错误提示升级 CLI |
| 共享核心随 CLI 升级，插件旧版本仍引用旧 API | 核心保持向后兼容；删除 API 时升 `INSTALLER_CORE_VERSION` |
| DSH 的 pnpm/profile 逻辑无法完全声明化 | 放 `installExtra`/`uninstallExtra`，核心只负责通用编排 |
| 重构改变输出/退出码 | 现有五套测试作为行为锁；逐宿主迁移、不一次性切换 |

## 备选方案

1. **独立 npm 包 `specrune-installer-core`**：源码边界最干净，但要多一个包、改 `EXPECTED_PACKAGE_COUNT`、发布顺序与依赖改写；否决，收益不抵发布复杂度。
2. **构建期复制 `plugins/_shared` 进每个包**：不新增包，但每个插件包仍带一份副本，编辑/升级要同步五处；否决。
3. **Go CLI 子命令 `specrune install --adapter`**：一致性最强，但 settings/hooks 合并是 JS/宿主特有逻辑，跨语言回调复杂；否决。
4. **保持现状**：五份重复继续漂移；否决。

## 回滚

- 纯 JS 重构，状态格式与安装布局不变；`git revert` 即可恢复旧安装器。
- 逐个 adapter 迁移，任一宿主可单独回退，不阻塞其余宿主。
- 共享核心是新增文件，旧安装器保留到迁移完成后再删除。

## 验证策略

- 核心单测：fake adapter 覆盖 parse、scope 纠正、互斥、状态所有权、skills fail-open、uninstall 顺序。
- 五插件现有 `npm test` 全过；新增 adapter 公开面断言。
- `node --test npm/stage.test.mjs npm/publish.test.mjs`。
- 隔离 HOME 的 OpenCode project/global 安装冒烟（复用现有 CLI 测试或插件测试）。
- `git diff --check`。
