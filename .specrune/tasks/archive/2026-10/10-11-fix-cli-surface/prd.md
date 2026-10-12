# 修复 CLI 输入面：旗标吞并、帮助短路、注入防护

## 目标

修复四处 CLI 输入面的真实缺陷（原始审计描述中的五项经代码复核后不成立，见「复核排除」）：相邻短旗标被吞成值、`task finish --help` 执行写操作、session record 标题换行注入 frontmatter、`--dir` 缺值静默回退。

## 复核排除（2026-10-11 逐项读代码核实，不实现）

原始任务描述里的五项，逐一核对后确认**不成立**或**已覆盖**。它们不进入需求：

- **「import 补缺无门禁询问」——不成立**。三条 import 路径全有闸门：`cmdImportCurrent`（`import_flow.go:196-207`，非 `--yes` 时非交互走 `requireInteractive` 拒绝、交互走 `confirmPrompt`）、旧目录迁移（:395-397）、`import --restore`（:725-726，连删除动作都逐项点名）。`--yes` 才跳过确认，那是显式同意的正确设计。
- **「workflow/platforms 位置参数被忽略」——不成立**。两者用标准 `flag` 包（`workflow.go:30`、`platforms.go:17`），未定义的位置参数会**报错退出**，不会静默忽略。`workflow.go:26-28` 已有注释说明这是刻意的，不要补回。
- **「hook 帮助位置」——不成立**。`hookClaudeHelp` 明确引用 `req:cli-contract#cli-self-discovery-contract`（帮助路径与 task 同构），且 `help_test.go` 锁着命令表一致性。
- **「`--grep` 缺值静默」——已覆盖**。`mem.go:494-502` 已用 `flags.raw` 判「出现过但切不出 token」并返回 `usagef`。真实残留只有 `--dir`。
- **`task list --status` 无白名单**——保留为低优先观察项，本次不改（拼错过滤条件返回空集，是 fail-visible 而非危险方向；改动面大于收益）。见「不在范围」。

## 确认事实（2026-10-11 读代码核实）

- `core/internal/cli/cli.go:359-364`：`if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--")`——只排除 `--` 前缀，**漏判单个 `-`**。于是 `task finish -f -y` 会把 `-y` 当成 `-f` 的值吞掉，`-y` 从未生效。
- `core/internal/cli/task.go:401-439`：`taskFinish` 全程无 `--help` 分支。`parseArgs(args, "json")` 只把 `json` 登记为布尔旗标，`--help` 落入 `bools` 后被忽略，函数继续走到 `trellis.FinishTask(root, contextKey)`——**带 `--help` 会真的执行写操作**。
- `core/internal/trellis/sessionrecord.go:194`：`fmt.Fprintf(&b, "title: %s\n", rec.Title)` 裸写。`rec.Title` 含换行时，后续行会被 YAML frontmatter 解析器读成新的字段，等于让标题内容注入结构化字段。`sessionrecord.go:118` 的 `parseSessionRecordFrontmatter` 是按行解析的，会把注入行当作字段。
- `core/internal/cli/misc.go:113-119`：`if v := flags.flag("dir"); v != ""`——`--dir` 不带值时落进 `bools`，`flag("dir")` 返回空串，**静默回退到 cwd**。用户以为指定了目录，实际作用在别处。
- `core/internal/cli/lifecycle.go:33-47`：`confirmPrompt` 在 `ReadString` 遇 EOF 且无内容时返回 `true`（:40-44），注释写「与 inquirer 的 default: true 一致」。

## 需求

1. **`parseArgs` 不得把相邻的旗标吞成值**：取值时若下一个 token 以 `-` 开头（单 `-` 或 `--` 均算），该选项应视为「无值」，不得消费它。注意 `arg == "-"` 已在 :328 被当作位置参数（保留给 stdin 之类），取值判定要与之对齐。
2. **`task finish --help` 等写操作命令的 help 短路**：在执行任何副作用前识别 `--help`/`-h`，打印该子命令用法并正常退出（退出码 0），不触碰任务状态。至少覆盖 `task finish`；若同类命令（`archive` 等）存在同样形态，一并处理。
3. **session record 标题转义**：`renderSessionRecord` 写 `title` 前必须保证值里不含换行（换行替换为空格，或按 YAML 规则加引号）。取哪种以「渲染出的 frontmatter 仍能被 `parseSessionRecord` 往返解析」为准。
4. **`--dir` 缺值显式报错**：值选项缺值时返回 `usagef`，不静默回退。
5. **`confirmPrompt` 的 EOF 语义**：EOF（读不到内容）按「否」并输出说明；用户直接回车仍按「是」。裁定依据见下方「裁定」节（8 个调用点 7 个破坏性），本项已裁定、可实现。

## 裁定：confirmPrompt 的 EOF 语义（已定，据证据）

**结论：改。EOF 按「否」，并输出说明；直接回车仍按「是」。**

判定依据是调用点的破坏性。枚举全部 8 个调用点（`confirmPrompt` 定义在 `lifecycle.go:33`）：

| 调用点 | 操作性质 |
|---|---|
| `lifecycle.go:374` | update 覆盖被改动的文件（写） |
| `lifecycle.go:840` | uninstall（删除） |
| `lifecycle.go:1018` | ablate 即时反采（批量移动/删除） |
| `lifecycle.go:1363` | restore 恢复演练前状态（回滚写） |
| `import_flow.go:203` | import（备份+补缺+清理） |
| `import_flow.go:397` | 旧目录迁移（搬移） |
| `import_flow.go:725` | import --restore（逐项点名删除动作） |
| `misc.go:220` | 启用 monorepo 模式（良性，唯一非破坏性） |

**7/8 破坏性**。在这种分布下，EOF 默认同意的失败方向最贵——正是 `confirmPrompt` 自己注释里反对的那种事故（`update` 在 CI 里静默覆盖文件）。仓库既有传统也一致：非交互已走 `requireInteractive` fail-visible，EOF 属同一类「拿不到答案」的情形，不该走向相反的方向。

**改动范围要窄**：`ReadString` 返回 `err != nil` 且无内容才算 EOF → 返回 false 并打印说明；用户直接回车（`line == "\n"`、`err == nil`）走既有 `answer == ""` 分支，仍按「是」。这样 `[Y/n]` 的提示语义不变，只把「没答上来」与「答了是」区分开。`misc.go:220` 的良性调用点因此行为微变（回车不受影响，仅 EOF），可接受。

## 验收标准（可复核）

- [ ] `parseArgs`：`task finish -f -y` 解析后 `bools["y"] == true` 且 `flags["f"]` 为空；`--flag -1` 不吞 `-1`；`--flag -`（单横线）仍按既有语义处理。
- [ ] `task finish --help` 打印用法、退出码 0，且**不修改**任务状态（断言 `task.json` 的 status 字段前后一致）。
- [ ] `renderSessionRecord`：标题含 `\n` 时，渲染结果经 `parseSessionRecord` 往返解析，`Title` 与其它字段均正确、无额外字段被注入。
- [ ] `--dir` 无值：返回 `usagef`（退出码 2），不落到 cwd。
- [ ] 现有 CLI 测试全绿；`cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue。
- [ ] 规范同步：`cli-command-surface.md` `{#parse-args}` 的「六条关键语义」表中取值回退那一行、以及判定顺序表第 7 条，改为新边界（并说明为何要给纯数字开口子）；校正该节已漂移的行号锚点。**不改规范就会当场与实现分叉**——该行现状正是把吞并写成了契约。

## 不在范围

- `task list --status` 白名单（fail-visible 方向，收益小于改动面）
- `import` 的确认闸门设计（复核已确认其正确）
- `workflow`/`platforms` 的 flag 定义（刻意收窄，注释禁止补回）
- 统一 help 框架（本次只在既有形态上补短路，不做全局重构）

## 开放问题

- 需求 5 的裁定（见「待裁定」）。