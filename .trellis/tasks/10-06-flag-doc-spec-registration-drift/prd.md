# 已实现选项在帮助与规格两侧都缺登记

## Goal

一批已实现（有读点、真生效）但帮助与规格两侧都没登记的选项。帮助不列 = §14 自发现
契约的盲区（agent 敲 help 查不到、报错也指不到）；规格不记 = 现状漂移。本任务逐条
裁决「写进帮助 / 写进规格 / 删除」，并按 §14 同步。

## 取证结论（本次复核）

**帮助侧缺登记（`initHelp` 与根帮助都没列，全部真读点）：**

| 选项 | 读点 | 语义 | 裁决 |
|---|---|---|---|
| `init --dir <路径>` | `misc.go:87` | 目标目录覆盖；帮助尾注「目标目录是当前目录，不向上寻找」是**默认值**表述，--dir 是显式覆盖 | **写进帮助** |
| `init --platform pi\|opencode\|none` | `misc.go:121` | 存量单选；`piplatform/extension.ts:1533` 的提示语让用户跑 `init --platform pi`，帮助却查不到——§14 直接违反；与 `--pi/--opencode` 互斥（misc.go:123 报错） | **写进帮助** |
| `init --json` | `misc.go:137,234` | JSON 输出 InitResult；给了它**不弹重初始化菜单**（脚本化重初始化的前提） | **写进帮助** |

**未文档别名（5 处读点、5 个别名名，零文档零消费方）：**

| 别名 | 正名 | 读点 | 裁决 |
|---|---|---|---|
| `--dev` / `--assignee` | `--developer` | `misc.go:128` | **删** |
| `--desc` | `--description` | `task.go:179` | **删** |
| `--root` | `--repo` | `cli.go:457` | **删** |
| `--contextKey` | `--context-key` | `cli.go:485,497`、`session.go:271` | **删** |

删除理由：别名是隐藏面——用了不报错、帮助规格都不提、读代码要维护两份真相；
`.pi/`、`.opencode/`、平台资产、docs、parity 测试全部核实零使用。parseArgs 不拒
未知 flag，删除后旧用法静默失效，但正名的缺失报错可自我纠错（§14.2 精神）。
项目早期是删除的最低成本窗口。

**规格侧缺登记（全部真实现，语义已核实，写进规格）：**

| 选项 | 语义 |
|---|---|
| `init --json` | InitResult 走 JSON；抑制重初始化菜单 |
| `snapshot show --full` | 缺省只列元数据与注入条目/被裁清单，不打印正文；`--full` 追加打印完整注入块正文（`misc.go:423`；条目上的「已截断」是注入时预算截断的记录，不是显示截断） |
| `inject --quiet` | 非 SpecRune 项目 / workflow 出错时静默返回 nil（全局钩子注册时不污染终端，`context.go:408,421`） |
| `mem --include-children` | search / context：把 OpenCode 子智能体的子会话合并进父会话（消费点 `mem.go:321` search 与 `mem.go:515` context；`list` 不读取） |
| `session record --content-file <路径>` | 从文件读正文（`session.go:243`） |
| `session record --stdin` | 从 stdin 读正文（`session.go:249`） |
| `session record --idempotency-key <键>` | 幂等键（`session.go:270`） |
| `context --mode` 取值清单 | 七值：`default / stable / volatile / split / record / packages / phase`（`sessionModes` 是唯一来源，`context.go:168`）；`--step` 仅 phase 用 |

## Requirements

1. `initHelp` 补三个选项（含互斥说明与 --json 的菜单抑制语义），尾注的「目标目录是
   **当前目录**」改为「默认当前目录（`--dir` 可显式指定），不向上寻找」。
2. 删五处别名（上表），rg 复核零残留；不解析决理由写进代码注释（为什么不留别名）。
3. 新增守护断言：init 帮助必须列出 `--dir` / `--platform` / `--json`（落 help_test.go，
   防再次漂移；风格随 TestTaskHelpStatusVocabulary）。
4. `docs/需求规格.md` 新增 **§47**（编号只追加；取证时拟为 §45，落地时 §45/§46 已被先行任务占号，故为 §47）：「选项登记补全与未文档别名清除」，
   含上面两张表的登记与裁决记录（日期、为什么删别名、parseArgs 不拒未知 flag 的
   边界影响）；§14.2 或 §14.5 若有清单需要同步（如根帮助契约的选项条款），一并追记。
5. `.trellis/spec/backend/cli-command-surface.md` 若记载了这些选项或别名，同步；
   功能对比文档「未登记在规格的已实现选项」「init 的未文档选项」两行按决议标注。
6. 行为验证：`task create --desc "x" ...` → 报错且报错文本列正名 `--description`
   （自我纠错闭环）；`init --help` 输出含三选项。

## Acceptance Criteria

- [x] `init --help` 输出含 `--dir` / `--platform` / `--json` 及其语义
- [x] 五处别名删除，rg 零残留；守护断言存在且当前树绿
- [x] 变异验证：守护断言的红灯路径（临时删掉 initHelp 一行 → 红；还原绿）
- [x] `task create ... --desc` → 报错文本含 `--description`
- [x] §47 新节落盘且 `specs --check` 退出码 0
- [x] `cd core && go test ./... -count=1` 全绿，`golangci-lint run ./...` 0 issues

## 非目标

- 不给 `parseArgs` 加未知 flag 拒绝（既有契约，改动波及全部命令，独立任务）。
- 不动 `--package`、`--type` 等已登记选项。
- 根帮助是否列 init 选项：根帮助是组级汇总，init 细项在 `init help`（§14.3 不做
  逐子命令帮助的既定边界内），不重复展开。
