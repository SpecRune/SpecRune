---
status: VERIFIED
sources:
  - path: .specrune/spec/codex-host.md
    lines: 5-24
  - path: plugins/codex/src/install.mjs
    lines: 69-70,164-181,514-591,610-661,684-705,751-767,800-830,1037-1044,1092-1117,1130-1152
  - path: npm/cli/lib/installer-core.mjs
    lines: 91-133,1099-1116,1143-1155,1264-1290,1507-1517,1669-1790,1857-1865,2129-2183,2210-2255,2285-2299,2323-2329,2348-2438,2485-2513
  - path: plugins/codex/src/native-command.mjs
    lines: 45-93,122-139,141-175
  - path: plugins/codex/src/native-plugin.mjs
    lines: 20-31,37-88,248-290
  - path: plugins/codex/test/install.test.mjs
    lines: 147-149,375-395,578-590,653-670,769-792,1226-1240,1610-1631
  - path: plugins/codex/package.json
    lines: 9-17
  - path: npm/stage.mjs
    lines: 211-233
  - path: npm/stage.test.mjs
    lines: 73-92,406-408
  - path: .specrune/spec/skills-commands.md
    lines: 20-34,56-65
  - path: core/internal/specrune/skillsinstall.go
    lines: 180-196,265-278,539-559,717-727
  - path: plugins/dsh/plugin.js
    lines: 985-1010
  - path: .specrune/spec/task-workflow.md
    lines: 119-121
revision: 891e62ebface1fe38a1e282de397f84e3f02a855
---

# Codex 宿主安装的资产边界

- **三种安装**。项目用 `.codex/`，清单为 `.specrune/.state/plugins/codex.json`。全局按 `--dir`、`CODEX_HOME`、用户目录下的 `.codex/` 选根，清单为根下的 `specrune-install.json`。项目和全局 file 按条目合并或擦除 Hooks。全局默认 plugin，旧清单缺 `hookMode` 时沿用 file，切换须先卸载。三者的 `templateFiles()` 都只返回三个子代理（`install.mjs:164-181,514-529,612-633`）。
- **原生插件**。宿主安装和卸载先运行 `applyPlugin`，再处理文件和共享技能。插件模式无宿主清单时拒绝宿主卸载。独立 `plugin` 子命令直接走 `pluginCommand`，只管 Hooks。市场源和缓存另验文件与哈希，兼容旧版无图标清单，均未列入技能（`install.mjs:751-759,1143-1152`，`native-plugin.mjs:23-31,248-277`）。
- **归属与链接**。全局校验直接用 `templateAgents()` 核对每条路径，另验 host、协议和哈希格式，允许缺项。项目通用读取只要求 `files` 数组。宿主根按真实路径查重叠，`checkConfigLinks` 逐项检查 agents 目录、hooks.json 和清单，未检查技能目录。共享核心的 `resolveWithin` 只比较解析后的路径字符串（`install.mjs:531-578,652-660`，`installer-core.mjs:126-133,1099-1116`）。
- **重装与卸载**。缺文件补写，同模板内容登记。旧哈希匹配则升级，项目还可取 v2 模板哈希。改过的文件默认跳过并退出新清单，强制覆盖先备份。旧清单有而模板已撤下的文件也会检查删除。预览不落盘。查询只列清单项。卸载有清单按清单，无清单才枚举模板，默认核对哈希，`--force` 可跳过匹配。保留改动时仍移除清单（`installer-core.mjs:1669-1788,2285-2299,2376-2438,2496-2507`）。
- **跨范围**。自动选范围看清单存在性。安装和查询另调 `detectOtherScope`，直接枚举对侧 `templateAgents()`、自有 Hook 和旧项目二进制，未查技能。普通文件痕迹可强制忽略。安装前的 `checkHookSources` 单独检查用户和可见项目至 Git 根，重复注入不能强制绕过。另一次 `templateAgents()` 只生成旧子代理警告（`install.mjs:587-591,634-648,685-705,1037-1044`，`native-command.mjs:45-93`）。
- **分发与测试**。`stagePlugin` 按包的 `files` 复制再补共享库。Codex 白名单未列 skills。三种安装的清单断言共用仅枚举子代理的 `expectedRels()`（`npm/stage.mjs:211-230`，`plugins/codex/package.json:9-17`，`install.test.mjs:147-149,394,669,790`）。
- **同名技能**。CLI 独立管理项目或用户的 `.agents/skills/`，项目私有技能重名告警只查 Pi、OpenCode、DSH。DSH 随包的 `specrune-goal` 由宿主技能注册表加载，确认启动任务的同轮创建目标是 DSH 规则（`skillsinstall.go:539-559`，`plugins/dsh/plugin.js:985-1005`，`task-workflow.md:119-121`）。
