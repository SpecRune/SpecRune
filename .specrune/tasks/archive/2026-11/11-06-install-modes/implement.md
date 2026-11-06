# 实施计划

## 预启动检查

- [ ] 工作区干净（或只含本任务的规划产物）；`git status` 无未提交的产品代码改动。
- [ ] `bin/specrune.exe` 由当前 `core/` 构建（`cd core; go build -o ../bin/specrune.exe ./cmd/specrune`），否则 CLI 测试会跑旧二进制。
- [ ] `specrune specs --check` 与 `task test` 在当前基线上通过。
- [ ] 确认 DSH 全局技能发现路径：读 `plugins/dsh` 的宿主文档/源码；若仍不确定，CLI 以 `--skills-dir` 接收安装器传入的路径，不硬编码。
- [ ] 确认 Windows 链接策略：先 `os.Symlink`，失败回退复制；不引入新依赖。
- [ ] 与现有插件安装器的状态文件格式对齐（`{protocol, version, files}` → 追加 `skills`）。

## 子任务顺序

1. `11-06-skills-scope-cli`：CLI 能力与生命周期（无依赖）。
2. `11-06-plugin-installer-scope`：五个安装器接线（依赖 1）。
3. `11-06-project-disable`：自动禁用 + `.specrune-disabled` 标记（依赖 2）。
4. `11-06-install-modes-migration-docs`：迁移、文档、端到端（依赖 1、2；实施上排在 3 之后，文档要写禁用）。
5. `11-06-specrune-setup`：setup 技能重命名 + 初始化 + 规范 bootstrap + 幂等（依赖 1、3）。

## 阶段 1：CLI `skills` 子命令与 scope

- [ ] 新增 `core/internal/cli/skills.go`：`skills install|remove|status|migrate` 分发、参数解析、help、`--json`。
- [ ] 新增 `core/internal/specrune/skillsinstall.go`：
  - scope 解析（global/project；`--dir` 缺省 cwd）
  - 落点矩阵（sharedRoot + extraRoots）
  - 受管清单读写（项目 `.specrune/.state/skills.json`；全局 `~/.agents/skills/.specrune-managed.json`）
  - `install` / `remove` / `status` 的幂等实现
- [ ] 新增 `core/internal/specrune/skillslink.go`：目录链接优先、复制回退；`mode=symlink|copy` 记录。
- [ ] 保留 `InstallSharedSkills` 作为底层写入函数（被 `skills install` 与迁移复用），改它的注释与调用点。
- [ ] 改 `core/internal/cli/misc.go` 的 `cmdInit`：移除 skills 安装；检测项目受管技能时提示迁移命令。
- [ ] 改 `core/internal/specrune/managedpaths.go` 的 `UpdateTemplateSet`：只在项目清单存在且 `scope=project` 时纳入技能。
- [ ] 改 `core/internal/specrune/doctor_skills.go`：项目/全局两 scope 检查；链接失效、副本漂移、多处同名技能、宿主私有全局技能目录同名副本、CLI/插件/`.specrune/.version` 版本差告警。
- [ ] 改 `core/internal/cli/lifecycle.go` 的 `uninstall` / `ablate`：只处理项目受管路径，显式跳过全局清单。
- [ ] 单测：scope 解析、清单所有权、链接回退、init 不装技能、update 跳过、uninstall 不碰全局、doctor 两 scope 输出。

## 阶段 2：插件安装器接线

- [ ] 五个安装器：`project` scope 前置检查目标目录存在 `.specrune/`；缺失时 fail-closed 并提示 `specrune init`（不自动 init——开发者身份、项目类型、monorepo 选择需要交互）；`global` scope 不检查。
- [ ] 五个安装器：global / project 互斥检测——`install` 时检测另一 scope 的插件入口、settings/hooks、agents、commands，默认拒绝并提示先卸载；`--force` 才继续并打印重复加载警告。`status` 同时显示两处状态。
- [ ] Claude/Codex 的 project 安装器不再复制 CLI 二进制；hook 命令指向全局 CLI（npm 解析路径或 PATH），状态记录 `cli: global`；全局安装可保留宿主目录副本。

- [ ] `plugins/opencode/src/install.mjs`：`install` 调 `skills install --adapter opencode`；`uninstall` 调 `skills remove`；`status` 合并 skills 状态。
- [ ] `plugins/pi/src/install.mjs`：同上（adapter `pi`）。
- [ ] `plugins/claude/src/install.mjs`：同上（adapter `claude`）；删除/停用包内 skills 副本的独立安装逻辑，改由 CLI 链接/副本。
- [ ] `plugins/codex/src/install.mjs`：接受 `--scope global|project`，内部强制 project 并输出纠正说明；adapter `codex`。
- [ ] `plugins/dsh/src/install.mjs`：接受 `--scope global|project`，内部强制 global 并输出纠正说明；传 `--skills-dir <DSH_HOME>/skills`（或确认后的实际路径）。
- [ ] 五个安装器的状态文件追加 `skills: {scope, sharedRoot, extraRoots, version}`；旧状态缺字段按 unknown 处理。
- [ ] skills 安装失败时 fail-open：插件安装仍成功，stderr 告警并给出重跑命令。
- [ ] `node --test`：scope 纠正、调用参数、状态合并、卸载只摘本 adapter、找不到 CLI 时的告警。

## 阶段 3：项目级禁用

- [ ] 新增 Go 辅助 `specrune.ProjectDisabled(root) bool`：`!isDir(root/.specrune) || exists(root/.specrune-disabled)`；`hookclaude.go` 与 `codex_hook.go` 共用。
- [ ] OpenCode `plugin.ts` 的 `setup`：解析 repoRoot 后判断；禁用时直接 return，不注册任何 SpecRune hook。
- [ ] Pi `extension.ts` 扩展入口：注册 hook 前判断；禁用时返回空扩展。
- [ ] DSH `plugin.js` 的 `repoRootFor`：加 `.specrune-disabled` 检查，返回 undefined。
- [ ] Claude `hookclaude.go`：找不到 `.specrune/` 或标记存在 → 静默 `return nil`（不再写 stderr；保留 `--quiet` 语义）。
- [ ] Codex `codex_hook.go`：同上。
- [ ] `doctor` 报告 `disabled` 状态与原因（缺 `.specrune/` / 标记文件）。
- [ ] `init` 检测 `.specrune-disabled` 时提示「初始化后仍禁用，删除文件才激活」。
- [ ] 除 `specrune-setup` 外的 9 个执行型技能正文开头加统一停止规则；`specrune-next` 加一行指路；`specrune-setup` 例外（嵌入源 `core/internal/specrune/assets/skills/`）。
- [ ] 同步仓库根 `.agents/skills/` 与 `plugins/claude/skills/` 的副本，保持逐字节一致。
- [ ] 更新 `TestSkillDocsGate` / `write-time-conflict` 断言，覆盖 9 个停止规则、next 指路、setup 例外。
- [ ] 测试：无 `.specrune/`、有标记、删除标记恢复、显式 `task`/`context`/`session` 仍可用。

## 阶段 4：迁移、文档与端到端

- [ ] `specrune skills migrate --scope global|project`：先写目标、后删源；只搬清单内哈希匹配的文件；`--dry-run`；用户改过的保留并告警。
- [ ] `init` / `update` 检测两处都有受管技能时提示，不自动搬。
- [ ] README：安装章节重写为两种模式、五宿主支持矩阵、迁移命令。
- [ ] README/help 不使用 `<host>` 占位符：统一用 `<adapter>`（宿主适配器，取 `opencode` / `pi` / `claude` / `codex` / `dsh`），首次出现直接列出五个真实包名；给出 Windows 的 `npm i -g specrune-opencode` + `specrune-opencode install` 完整示例，避免读者把 `specrune-windows` 当成安装器。
- [ ] `specrune help` / `skills --help` / 各插件 README：同一套矩阵与示例。
- [ ] 规格层：更新 `req:scope` 的 init 描述、`req:backend/directory-structure` 的技能落点、`req:subagents` 的宿主安装说明；补 `skills` 命令契约。
- [ ] 端到端（隔离 HOME / `DSH_HOME`）：
  - `init` → global install → 项目只有 `.specrune/`，全局共享根有 11 个技能
  - `init` → project install → `.specrune/`、`.agents/skills/`、宿主目录都在项目内
  - global ↔ project 切换 → `update` / `uninstall` 不误删另一 scope
  - Claude 链接失败 → 回退副本 → `doctor` 报告 `mode=copy`
  - 无 `.specrune/` 项目打开宿主 → 不注册 hook、无 stderr；放 `.specrune-disabled` → 同样；删除 → 恢复
- [ ] 全量验证：`task test`、各插件 `npm test`、`node --test npm/stage.test.mjs`。

## 阶段 5：specrune-setup 技能

- [ ] 将嵌入源 `core/internal/specrune/assets/skills/specrune-spec-bootstrap/` 重命名为 `specrune-setup/`。
- [ ] 重写 `SKILL.md`：`name: specrune-setup`；`disable-model-invocation: true`；description 只写用途、不写「Use when / 当用户…时」这类自动触发词；正文加状态机、幂等规则与 explicit-only 首行，保留 references。
- [ ] 新增 `agents/openai.yaml`：`policy.allow_implicit_invocation: false`（Codex explicit-only）。
- [ ] 同步仓库根 `.agents/skills/specrune-setup/` 与 `plugins/claude/skills/specrune-setup/` 副本（含 `agents/openai.yaml`）；删除旧目录。
- [ ] 改 `initbootstrap_prd.go` 与 `initbootstrap_test.go` 的技能名引用。
- [ ] `manifestprune.go` 加 rename 迁移：`.agents/skills/specrune-spec-bootstrap` → `.agents/skills/specrune-setup`。
- [ ] `specrune-next/SKILL.md` 只加一行指路：提示用户显式运行 `specrune-setup`，不自动调用。
- [ ] 更新 README、`.specrune/spec/` 引用、技能哈希清单/一致性测试。
- [ ] 测试：frontmatter 含 `disable-model-invocation`、Codex `openai.yaml` 存在、description 不含自动触发词、无 `.specrune` 首次调用、二次幂等、`.specrune-disabled` 不擅自删、旧目录迁移后无孤儿。

## 验证命令

```bash
# CLI 快速反馈
cd core && go test ./... -short -count=1

# 全量（发布前）
cd core && go test ./... -count=1
task test
task lint

# 插件安装器
cd plugins/opencode && npm test
cd plugins/pi && npm test
cd plugins/claude && npm test
cd plugins/codex && npm test
cd plugins/dsh && npm test

# npm 打包
node --test npm/stage.test.mjs npm/publish.test.mjs
```

## 风险文件与回滚点

| 文件/区域 | 风险 | 回滚点 |
|---|---|---|
| `core/internal/specrune/assets_install.go` | 改技能写入的认领语义会影响 update 的所有权判断 | 保留旧函数签名与行为，新增 scope 包装；单测锁定 |
| `core/internal/specrune/managedpaths.go` | `UpdateTemplateSet` 是差集检测基准，改错会产生孤儿剪枝 | 只在末尾按清单条件追加技能；守护测试跑全量 |
| `core/internal/specrune/managedremoval.go` | 删除规划器误碰全局路径 | 全局清单与项目清单分属不同根；uninstall 显式拒绝全局根 |
| `core/internal/cli/lifecycle.go` | uninstall/ablate 的目录清理顺序 | 先删文件后清空目录；保留现有 `SortManagedDirsByDepth` |
| `plugins/*/src/install.mjs` | 状态文件格式变化导致旧版无法卸载 | 只追加字段，不改 `files` 结构；旧版忽略未知字段 |
| `plugins/claude/skills/` | 删除包内副本会让旧安装器失去技能来源 | 保留包内副本一个版本周期；新版优先走 CLI |
| `plugins/opencode/src/plugin.ts`、`plugins/pi/src/extension.ts`、`plugins/dsh/plugin.js` | 在 setup/入口提前 return 可能影响宿主其他 hook | 只跳过 SpecRune 自有 hook；用户 hook 不受影响；测试覆盖禁用/恢复 |
| `core/internal/cli/hookclaude.go`、`core/internal/cli/codex_hook.go` | 静默返回让原有调试信息消失 | 正常路径静默，保留 `--quiet`/调试语义；测试覆盖 |
| `core/internal/specrune/assets/skills/**`、`.agents/skills/**`、`plugins/claude/skills/**` | 三处技能副本漂移会让停止规则不一致 | 改一份就同步三处；一致性测试锁定 |
| DSH 无 explicit-only 等价机制 | `specrune-setup` 仍可能出现在模型可选列表 | 正文首行 explicit-only 规则兜底；文档标注已知边界 |
| CLI 版本漂移 | 全局 CLI、插件二进制、项目 `.version` 不一致 | `doctor` 报告；协议只检查 protocol |
| 多项目 project 安装 + 全局卸载 | 其他项目失效 | 文档/警告；不建全局注册表 |

## 交付验收

- 四个子任务全部 `completed`，父任务才能 `finish`。
- 每个子任务至少有一条端到端或集成测试覆盖自身 scope 行为。
- 文档与帮助中的矩阵与实际 `resolveTargets` 逻辑一致（测试断言矩阵）。
