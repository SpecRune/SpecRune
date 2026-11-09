# 设计：安装器一条命令

## 目标架构

`npm/cli/lib/installer-core.mjs` 是唯一编排层，五个 `plugins/<adapter>/src/install.mjs` 只保留宿主差异。新行为全部落在共享核心，适配器只改 `defaultScope` 与 usage 文本。

```
parseArgs
  ├─ 默认 scope（adapter.defaultScope）
  ├─ -g / --scope（显式标记 scopeExplicit）
  └─ --developer / --dir（显式标记 dirExplicit）
        │
        ▼
resolveMode（仅无显式 scope）
  ├─ project 已装 → project
  ├─ global 已装 → global（install 时补当前项目 core）
  └─ 都没有 → project
        │
        ▼
resolveProjectRoot（project）
  ├─ --dir 显式 → 原样
  ├─ 最近 .specrune/ 祖先
  ├─ git rev-parse --show-toplevel
  └─ cwd
        │
        ▼
ensureProjectCore（project）
  ├─ .specrune/workflow.md 存在 → 跳过
  ├─ dry-run → 只打印计划
  └─ 调自带二进制 init --dir <root> [--developer N]
        │  失败 → 退出 1，不写宿主文件
        ▼
写宿主文件 → 合并配置 → skills install → 写状态 → 总结
```

## 边界与职责

| 层 | 职责 |
|---|---|
| `installer-core.mjs` | 参数、默认 scope、`-g`、项目根识别、模式识别、自动 init、技能失败语义、状态与帮助 |
| `plugins/<adapter>/src/install.mjs` | 落点、模板、settings/hooks 合并、scope 能力纠正；不重复实现自动 init |
| Go CLI `init` | 真正的 `.specrune/` 脚手架与开发者身份解析；安装器只调用，不复制逻辑 |
| `specrune skills` | 技能安装/移除；project scope 仍要求 `.specrune/` 已存在，由安装器先保证 |

## 关键契约

### 参数

- `opts.scope`：解析后的请求 scope；`opts.scopeExplicit` 表示用户是否显式给了 `-g` 或 `--scope`。
- `opts.dir`：显式目标；`opts.dirExplicit` 区分“用户传了 `--dir`”与“默认空”。
- `opts.developer`：新增选项，透传给 `specrune init`。
- `-g` 与 `--scope` 同时出现 → `UsageError`，退出 2。

### 模式识别

- `install` 无显式 scope：project 状态存在 → project；否则 global 状态存在 → global；否则 project。
- global 分支下若当前项目缺 core，仍执行 `ensureProjectCore`，但不写 project 宿主文件、不重复装技能；输出说明“沿用 global”。
- `status` / `uninstall` 无显式 scope：project 状态存在 → project；否则 global 状态存在 → global；两处都存在 → 报冲突，列出两条清理命令，不写盘。
- 显式 scope 完全跳过自动识别，保留现有互斥检测。

### 自动 init

- 触发条件：project scope 且 `.specrune/workflow.md` 不存在。
- 二进制来源：`ctx.locateBinary()`；为空时回退环境变量 `SPECRUNE_BIN`，再回退 PATH 上的 `specrune`。
- 参数：`init --dir <项目根>`；有 `--developer` 时追加 `--developer <名字>`；`--dry-run` 不执行。
- 子进程使用参数数组与 `stdio: inherit`，不拼 shell；开发者名提问由 Go init 负责。
- 失败：保留子进程 stderr，install 退出 1，不写任何宿主文件。
- 成功：继续原安装流程；输出记录“已初始化 <根>”。

### 技能失败

`runSkills` 返回值增加 `ok`。`install` 在写状态后判断：

- `ok=false`：打印告警与“安装未完成；重跑：<命令>”，返回 1。
- `ok=true`：维持 0。

状态仍写入，保证重跑时宿主文件被视为本安装器产物，不会误判为用户改动。

### 项目根识别

顺序固定，越靠前越优先：

1. 用户显式 `--dir`。
2. 从 cwd 向上最近的 `.specrune/` 目录。
3. `git rev-parse --show-toplevel`（支持 worktree / submodule 的 `.git` 文件形态）。
4. cwd。

不使用 `SPECRUNE_REPO`，避免“在 A 目录执行、写到 B 项目”的隐式行为。

## 兼容与迁移

- 已有 project 安装：默认 project，平滑升级。
- 已有 global 安装：默认裸跑 install 自动识别 global，不再要求用户记得加 `-g`；要升级全局仍可用 `-g`。
- 显式 `--scope`：行为与 v0.9.0 一致；global/project 互斥检测不变。
- 脚本依赖“裸跑 install = global”：新装机器上会变成 project；这是本次有意的默认值变更，README 与 release note 必须写清。
- 双装状态：不自动修复，只报冲突与两条清理命令，避免误删。

## 备选方案

1. **只给 project scope 加自动 init，保留 global 默认**：改动最小，但用户仍要记得加 `--scope project`，不满足“一条命令”的目标；否决。
2. **让 `init` 重新承担宿主安装**：回到 v0.8.x 的单入口，但破坏 v0.9.0 的平台包拆分与宿主独立发布；否决。
3. **默认 project 但不做模式自动识别**：实现简单，但已有 global 用户升级时会被互斥检测挡住；否决。
4. **技能失败保持 fail-open**：插件可用性优先，但用户会看到“成功”却缺技能；与“自动搞定”的承诺冲突；改为退出非 0、可重跑。
5. **自动迁移 global ↔ project**：用户少一步，但会删掉另一份安装，破坏性太强；保留显式 uninstall。

## 风险与回滚

- 默认 scope 变更影响脚本；回滚只需恢复 `defaultScope` 与移除自动 init/模式识别，不涉及数据迁移。
- 自动 init 依赖自带二进制；旧包缺二进制时走 PATH 回退，仍失败则明确提示 `npm i -g specrune`。
- git 根识别在非 git 项目回退 cwd；不会因为 git 不存在而失败。
- 所有写盘仍是原子写；init 失败发生在宿主写入之前，最坏情况只留下一个完整或半完整的 `.specrune/`，重跑幂等。
