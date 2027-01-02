---
status: VERIFIED
sources:
  - path: plugins/opencode/package.json
    lines: 6-16
  - path: npm/stage.mjs
    lines: 211-233
  - path: plugins/opencode/src/install.mjs
    lines: 71-108,131-204,232-259
  - path: plugins/opencode/test/install.test.mjs
    lines: 277-321,334-408,720-855,884-899,1064-1068
  - path: npm/cli/lib/installer-core.mjs
    lines: 1261-1290,1507-1516,1714-1790,1946-1969,2152-2187,2237-2256,2285-2299,2371-2437,2496-2526
  - path: core/internal/install/skillsinstall.go
    lines: 20-41,185-191,265-277,710-732,799-810
  - path: core/internal/install/skillsmanage.go
    lines: 50-77,113-122
  - path: .specrune/spec/skills-commands.md
    lines: 12-35,57-62
  - path: .specrune/spec/upgrade-contract.md
    lines: 61-76,87-103
  - path: core/internal/cli/plugin_packages.go
    lines: 120-147
  - path: plugins/opencode/src/plugin.ts
    lines: 869-897,939-965,1006-1057,1090-1095,1158-1194
  - path: core/internal/task/create.go
    lines: 260-265
  - path: core/internal/task/archive.go
    lines: 107-115,183-195
  - path: core/internal/disk/movedir.go
    lines: 8-16
  - path: core/internal/cli/task.go
    lines: 522-570,1312-1344
  - path: https://github.com/anomalyco/opencode/blob/e78283a2217c8c7501c5b45a4687ab1781f8e8c2/packages/core/src/config/discovery.ts
    lines: 90-107,162-175
  - path: https://github.com/anomalyco/opencode/blob/e78283a2217c8c7501c5b45a4687ab1781f8e8c2/packages/core/src/config/plugin/skill.ts
    lines: 159-164,195-212
  - path: https://github.com/anomalyco/opencode/blob/e78283a2217c8c7501c5b45a4687ab1781f8e8c2/packages/core/src/config/plugin/skill-file.ts
    lines: 44-56
  - path: https://github.com/anomalyco/opencode/blob/e78283a2217c8c7501c5b45a4687ab1781f8e8c2/packages/core/src/tool/plugin/skill.ts
    lines: 10-13,40-67
  - path: https://github.com/anomalyco/opencode/blob/e78283a2217c8c7501c5b45a4687ab1781f8e8c2/packages/core/src/plugin/goal.ts
    lines: 47-71,145-177,197-200,238-262,376-382,416-495
  - path: https://github.com/anomalyco/opencode/blob/e78283a2217c8c7501c5b45a4687ab1781f8e8c2/packages/core/src/session/generate.ts
    lines: 75-104
revision: 8ff5a6f0e8cd9527a5f6cc096dfd562b67fc132a
---

# OpenCode 的安装范围和原生目标

## 基线包

`npm/stage.mjs:211-233` 按 `package.json:6-16` 的文件清单打包。#243 移除工作流命令后，安装器的 `templateFiles` 只列插件和代理，两个范围的基线包均未提供 `specrune-goal`。另一范围出现任一模板路径，安装器就会在自动初始化前拒绝安装，除非指定 `--force`（`install.mjs:131-204`，`installer-core.mjs:2152-2187`）。

| 安装入口 | 宿主配置根与安装记录 | CLI 管理的共享技能 |
| --- | --- | --- |
| `npx specrune-opencode install --scope project` | 项目下的 `.opencode/` 和 `.specrune/.state/plugins/opencode.json` | `.agents/skills/` |
| `npx specrune-opencode install -g` | `~/.config/opencode/` 和根内的 `specrune-install.json` | 同一配置根下的 `skills/` |

首次安装默认项目范围。省略范围时优先沿用已有项目安装，其次沿用用户安装。共享技能另由 `specrune skills` 根据自己的清单管理。只有项目范围向它传递 `--dir`（`installer-core.mjs:1261-1290,1507-1516`，`skills-commands.md:12-35,57-62`）。

- 升级重跑新版 `install`。npm 渠道的 `specrune upgrade` 对落后的项目安装调用指定版本的安装器，用户安装手动更新。安装器自身的 `upgrade` 退出 2（`plugin_packages.go:132-147`，`install.test.mjs:1064-1068`）。
- `install` 补缺失模板，跳过相同内容，按旧哈希更新未改文件。用户修改默认保留且不进入本次文件清单，强制覆盖先备份。`status --json` 分列文件、共享技能和另一范围（`installer-core.mjs:1714-1790,2285-2299,2496-2526`）。
- `uninstall` 先请求 CLI 移除该适配器的共享技能，再按安装记录逐文件清理。无记录时按模板路径核对内容。修改默认保留，`--force` 可删除。安装与卸载均支持 `--dry-run` 预览（`installer-core.mjs:1946-1969,2371-2437`）。

## OpenCode 2.6.7

配置目录下的 `skills/specrune-goal/SKILL.md` 以父目录名为技能 ID，`skill` 工具按 ID 加载并核对权限（上游 `config/plugin/skill.ts:159-164,195-212`，`skill-file.ts:44-56`，`tool/plugin/skill.ts:40-67`）。原生目标插件注册用户命令和读取接口，未注册 `create_goal` 模型工具（`plugin/goal.ts:47-71,416-495`）。

| 用户命令 | 宿主行为 |
| --- | --- |
| `/goal` | 通过命令错误通道显示用法和已有目标状态，不写入目标。 |
| `/goal pause` | 将活动目标改为暂停。此分支没有中断在途调用。 |
| `/goal resume` | 仅恢复暂停目标，沿用目标 ID 和正文，在原会话续轮。 |
| `/goal clear` | 移除该会话的目标记录。 |
| `/goal <正文>` | 其他有效正文创建新 ID，替换原目标。隔离试验中 `status`、`edit changed` 和普通新正文均替换了已暂停目标。 |

## 隔离试验的证据范围

客户端实际执行技能加载、shell、续轮、暂停和恢复。试验使用临时技能，模型回答、工具选择和完成判词由脚本模拟。用户中断或服务器重启后目标暂停。恢复后原会话的续轮和判定请求仍使用所选模型。宿主收到 `done` 后显示 `complete`，项目任务仍可为 `in_progress`（上游 `plugin/goal.ts:172,197-200,238-262,376-382`，`session/generate.ts:75-104`）。

现有插件逐轮注入上下文，并为 `specrune task current --json` 写入会话票据（`plugin.ts:869-897,1006-1057,1158-1166`）。同目录覆盖重建会更换 `instance_id`（`create.go:260-265`）。重建、取消、禁用、未绑定和规划中等场景的暂停由试验脚本发令。这些观察无法证明正式技能会自主识别变化并停止。

归档时，CLI 将非取消任务的状态写为 `completed`，只在缺少日期时补写本地当天日期。目录移动失败时会尝试复制再移除源目录。跨设备后不能只靠目录号认定是否是本次归档，还要核对本会话的成功结果、任务内容和历史（`task/archive.go:107-115,183-195`、`disk/movedir.go:8-16`、`cli/task.go:1312-1344`）。

## 子目录启动

OpenCode 的技能发现与 CLI 选择初始化目录用途不同。用 2.6.7 从隔离项目的 `group/sub` 启动，在不同位置放入带有独立正文标记的同名技能，调用真实 `skill` 工具并核对正文。回答由本地脚本提供。

- 当前目录、中间层、Git 根和用户配置根的技能分别可见。当前目录、中间层与全局范围并存时，优先加载较近一层。兄弟目录不可见。
- 在中间层增加工作流后，Git 根、根的上级仍分别可见。非 Git 目录也能读取祖先目录的技能。
- 中间层的 `.opencode`、`skills`、`specrune-goal` 或 `SKILL.md` 为链接时，四组均能读取目标正文。只读冲突检查须识别可见的同名技能。安装和卸载仍不得通过这些链接改写文件。
