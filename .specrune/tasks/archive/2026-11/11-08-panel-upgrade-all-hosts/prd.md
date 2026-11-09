# 面板拆开「宿主管理」与「项目升级」两件事

## Goal

面板现在把两件独立的事混在一起：

- **装宿主**：藏在「添加项目」向导里，勾选平台后由 init 顺带跑安装器；已初始化的
  项目再也看不到平台区，无从安装或卸载。
- **升级项目**：只跑 `update`，但项目里 `.pi/` `.opencode/` `.claude/` `.codex/`
  的旧副本一个都不碰。

本任务把它们拆开：

1. **宿主管理**（新增）：面板上显示其他平台宿主的全局安装状态，可逐个安装/卸载。
   dsh 是面板自己的宿主，只显示状态、不给操作。
2. **项目升级**（收窄）：只跑 `update`，不再探测、不再重装宿主。`update` 的范围
   是 `.specrune/` 与 `.agents/skills/`——两者都在项目内，技能跟着项目走。
3. **添加/新建项目**：只做 init 初始化，平台勾选仍可自由选，但勾选不再触发安装。

## Decompose verdict

单任务，`decompose_reason`：验收 8 条超阈值，但两块功能共享同一套宿主表与探测函数
（11-08 已写的 `UPGRADE_HOSTS` / `detectHosts` 直接改造成宿主管理区的地基，升级侧
只是删掉调用），拆成子任务会让同一份表被两处各改一遍、还要跨任务对齐。三块改动
（宿主管理区、init 收窄、升级收窄）在同一组文件里，一次改完才自洽。

## Confirmed Facts

（2026-11-08 逐条核实）

| # | 事实 | 位置 |
|---|---|---|
| 1 | 五个安装器都支持 `--scope global`，pi/opencode/claude 默认就是 global | 各 install.mjs 用法行 |
| 2 | codex 没有全局安装，`actualScope` 恒纠正为 project | codex install.mjs:533-535 |
| 3 | dsh 只有 global，且 `allowDir: false` | dsh install.mjs:891-893 |
| 4 | global 装落在用户主目录（`~/.claude/` 等），项目目录里什么都不留 | 各 install.mjs `--scope` 说明 |
| 5 | 安装器有 `status --json`，返回 `installed`/`scope`/`files`，两种 scope 都能查 | installer-core.mjs:1252-1273 |
| 6 | 卸载默认保守：内容被改过的文件保留，`--force` 才删；技能随之 `skills remove` | installer-core.mjs:1148-1160、`runSkills` |
| 7 | init 路由现在按 `platforms` 参数顺带跑安装器（项目级） | index.js:1056-1085 |
| 8 | 向导三个 tab 都把 `platforms.join(",")` 拼进 initProject | client.js:2106、2164、2171 |
| 9 | 平台区只在 `!inspect.hasSpecrune` 时渲染，已初始化项目完全看不到 | client.js:2219 |
| 10 | `update` 必然更新技能（`MergeProjectSkillHashes`），没有跳过旗标 | lifecycle.go:253、540 |
| 11 | 项目卡按 `hasSpecrune` 过滤，只有已初始化项目才出现 | client.js specProjects |
| 12 | 页面头部只有「跟随 / 添加项目」，全局区没有现成挂点 | client.js:3066-3075 |
| 13 | `init` 是项目级一次性动作，建 `.specrune/`；与装哪个宿主无关 | scaffold.go `InitProject` |
| 14 | 全局 `status --json` 在没有项目目录时照常返回（实测），`files` 列已装文件、未装为空——宿主状态与卸载清单都不依赖项目上下文 | 2026-11-08 实测 |

## Requirements

- **R1 宿主管理区**：面板新增一块，列出 pi / opencode / claude 三个宿主的全局安装
  状态（已装 / 未装），各自可安装、可卸载。状态走 `status --scope global --json`。
- **R2 codex 单列**：codex 只能项目级，入口放项目卡上并注明「仅项目级」，不混进
  全局区。装/卸针对该项目目录。
- **R3 dsh 只显示**：dsh 的状态可以显示，但不给安装/卸载按钮。
- **R4 卸载确认**：卸载前先用 `uninstall --dry-run` 出计划，弹层列出会删哪些、
  保留哪些，用户看过再确认。
- **R5 卸载默认不强制**：默认 `uninstall`（改过的文件保留并告警），弹层给
  「连改过的文件一起删」勾选，勾了才带 `--force`。与升级的 `-f` 语义不同：
  卸载是删除且没有备份，升级是覆盖但有 `.backup-<ts>/` 兜底——所以升级一律
  `-f` 不提供选项，卸载默认保守。
- **R6 安装/卸载单项失败不中断**：逐行 ✓/✗，失败原因可见。
- **R7 添加/新建项目只做 init**：`platforms` 参数保留但不再触发安装；向导里的平台
  勾选保留，仅作为记录。
- **R8 项目升级收窄**：只跑 `update`，删掉 11-08 刚加的宿主探测与批量重装。
  执行旗标保持 `-y -f --allow-downgrade`，不提供选项——每次 update 都有
  `.backup-<ts>/` 全量备份，`-n` 会让冲突文件每轮重生成 `.new`、提示反复（11-07 实测）。
- **R9 升级范围说明**：升级仍是 `update` 的既定范围（`.specrune/` + `.agents/skills/`），
  技能跟着项目走，不另拆。

## Acceptance Criteria

- [x] 面板上有宿主管理区，显示 pi/opencode/claude 的全局状态，可安装、可卸载（缺安装器自动 npm 拉包，卸载连 npm 包一起卸）
- [x] ~~codex 入口在项目卡~~ → 11-09 终裁：codex 装卸入口在添加项目向导（勾选即项目级真装），项目卡图标移除
- [x] ~~dsh 显示状态~~ → 11-09 裁定：dsh 不列入状态（能开面板即在），宿主区只列三个全局宿主
- [x] 卸载先 `--dry-run` 出计划再确认；默认不带 `--force`，勾选后才带
- [x] 升级执行仍是 `-y -f --allow-downgrade`，不提供选项；分代迁移自动续跑（上限 3 轮），收尾零风险形态自动收拢技能
- [x] 向导勾选平台后，init 不再触发安装器（命令只剩 `init --developer N --json`）；~~11-09 二版：向导勾选平台恢复为项目级真装（走宿主路由，全局/项目二选一由后端互斥闸），init 本体不变，init 后自动跑一次 update 对齐版本戳
- [x] 升级只跑 `update`，不再探测或重装宿主
- [x] 安装器缺失时按 missing 分态提示，其余宿主照常
- [x] 断言钉住：init 不含安装器调用、升级不含宿主阶段、dsh 无按钮；另：dry 必拼 `--dry-run`、守卫按 method+path 豁免、UI 状态服务端持久化（见 req:backend/dsh-panel-state）

## Deliverables

- `plugins/dsh/panel/lib/index.js`：宿主状态/安装/卸载路由；init 去掉安装器段；升级去掉宿主段
- `plugins/dsh/panel/lib/client.js`：宿主管理区、codex 项目卡入口、卸载确认
- `plugins/dsh/panel/test/source.test.mjs`：上述断言

## Out of Scope

- 技能的 scope 切换（`specrune skills migrate`），面板暂不提供
- 旧代 CLI 兼容
- 全局安装的机器级路径覆盖（`--home` / `--profile`），走安装器默认值

## 反目标

以下任一成立即算这次交付失败，哪怕功能能跑：

- 向导勾选平台后 init 仍然顺带装宿主——两件事还是黏在一起
- 升级里残留宿主探测或重装——用户以为「升级只升项目」，结果宿主的文件被重写
- 卸载不给确认、或默认就带 `--force`——改过的文件被静默删掉
- dsh 出现安装/卸载按钮——它是面板自己的宿主，卸了面板跟着坏
- codex 被塞进全局区——它的入口指向某个项目，混进去用户不知道装哪
- 宿主状态是缓存的旧值——装完/卸完必须重查，不能靠一次加载

## Open Questions

（无）
