# B 侧：`task start` 零副作用拒绝关口 / design.md 模板 / 活跃任务判定

## 1. 零副作用拒绝关口的实际位置

**位置：`core/internal/trellis/store.go:707-722`**，位于 `StartTask` 内。

函数签名 `core/internal/trellis/store.go:690`：

```go
func StartTask(repoRoot, ref, contextKey, platform string, allowEmptyContext bool) (*StartResult, error)
```

关口原文（`store.go:703-722`）：

```go
	// 上下文清单闸门（上游 #573）：一个「已播种但未整理」的 implement/check
	// 清单意味着为这个任务派发的每个子代理都在零规范上下文下运行，而且
	// 下游没有任何地方会把这件事暴露给主会话。清单**不存在**不拦——
	// create 只在子代理平台上播种它们，不存在就等于没有子代理会读它。
	if !allowEmptyContext {
		var empty []string
		for _, name := range []string{FileImplementJL, FileCheckJL} {
			if n, exists := CuratedEntryCount(filepath.Join(taskDir, name)); exists && n == 0 {
				empty = append(empty, name)
			}
		}
		if len(empty) > 0 {
			return nil, fmt.Errorf("%s 没有未整理的条目\n"+
				"  子代理（implement/check）将在零规范上下文下运行。\n"+
				"  整理:  specrune task add-context %s implement <path> \"<原因>\"\n"+
				"  校验:  specrune task validate %s\n"+
				"  确实要留空？重跑 start 并加 --allow-empty-context",
				strings.Join(empty, " 与 "), ref, ref)
		}
	}
```

### 错误文案形态

- `fmt.Errorf` + `nil` result（`return nil, err`），调用方据此不产生任何输出副作用。
- 多行消息：**首行**是问题句，**后续每行**以 `\n  `（两空格缩进）起头，末段给出「修复命令 → 校验命令 → 确实要留空时的旁路 flag」三段递进。
- 收集多个失败对象用 `strings.Join(empty, " 与 ")` 拼进首行。

### 零副作用是怎么保证的

`return nil, err` 发生在**全部**写动作之前。关口之前只有三个只读动作与一次内存构造：

| 序 | 动作 | 锚点 | 性质 |
|---|---|---|---|
| 1 | `ResolveTaskDir(ref, repoRoot)` | `store.go:691` | 只读（内部有符号链接解析） |
| 2 | `os.Stat(taskDir)` + `info.IsDir()` | `store.go:695` | 只读 |
| 3 | `CanonicalTaskRefOrRaw(taskDir, repoRoot)` | `store.go:698` | 只读 |
| 4 | `res := &StartResult{...}` | `store.go:701` | 纯内存 |

关口之后的**全部**有副作用动作：

| 动作 | 锚点 |
|---|---|
| `SetActiveTask(...)`（写会话指针文件） | `store.go:743` |
| `recordStartState(taskJSON, ...)`（写 task.json）— 降级分支 | `store.go:733` |
| `recordStartState(taskJSON, ...)`（写 task.json）— 正常分支 | `store.go:750` |
| `RunTaskHooks("after_start", ...)` — 降级分支 | `store.go:736` |
| `RunTaskHooks("after_start", ...)` — 正常分支 | `store.go:754` |

即：**PRD 说的「与现有『清单为空拒绝激活』并列」就是这个 `if !allowEmptyContext { ... }` 块**。新关口与它并列放在同一位置，天然继承零副作用性质。

辅助符号：`CuratedEntryCount(path string) (count int, exists bool)` 定义在 `core/internal/trellis/store.go:347`（`exists` 为 false 表示清单文件不存在 → 不拦）。

## 2. `task start` 的文件分界

### CLI 层：`core/internal/cli/task.go:237-290`

```go
func (a *App) taskStart(args []string) error {
	flags := parseArgs(args, "allow-empty-context", "json")
	ref := strings.TrimSpace(flags.arg(0))
	if ref == "" {
		return usagef("需要一个任务名或路径：specrune task start <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	platform, contextKey := a.sessionForTask("start", ref, flags)
	...
	allowEmpty := flags.boolFlag("allow-empty-context")
	res, err := trellis.StartTask(root, ref, contextKey, platform, allowEmpty)
	if err != nil {
		return err
	}
```

职责：

| CLI 层做什么 | 锚点 |
|---|---|
| flag 声明（`allow-empty-context`、`json`） | `task.go:238` |
| 空 ref 检查 → `usagef` | `task.go:240-242` |
| 仓库根解析 | `task.go:243` |
| 会话身份解析（`platform`、`contextKey`） | `task.go:247` |
| 组装匿名 remote 结构体（`TaskRef/Degraded/StatusFlip/Branch/Warnings`） | `task.go:249-255` |
| 读取 flag 传参 | `task.go:256` |
| 调 trellis 层 | `task.go:257` |
| 错误直接上抛（**不做格式化、不加提示**） | `task.go:258-260` |
| `--json` 输出 | `task.go:264-266` |
| 人读输出：Warnings 逐条以 `说明: ` 前缀走 Muted 色 | `task.go:267-271` |
| 降级 → `u.Warn`；正常 → `u.OK` | `task.go:273-286` |

**CLI 层不做任何任务有效性判定**（不 stat task.json、不看清单、不看 design.md）。

### trellis 层：`core/internal/trellis/store.go:690-758`

`StartTask` 承担全部判定与写盘；辅助函数 `recordStartState` 在 `store.go:761-809`。

结论：B 侧新关口落在 trellis 层 `StartTask` 内、与 `store.go:707-722` 并列；PRD 说「不提供旁路 flag」，因此 CLI 层 `parseArgs`（`task.go:238`）与 `allowEmpty` 变量（`task.go:256`）都无需改动。

## 3. `design.md` 有没有生成模板

**没有。** `scaffold.go:188-200` 那段是**生成 workflow.md 的模板正文**里的说明文字，不是模板文件。

`core/internal/trellis/scaffold.go:188-200` 原文（Go 原始字符串内，围栏用 `+ "\`\`\`" +` 转义）：

```
### Task System

```
.trellis/tasks/<MM-DD-slug>/
  task.json          metadata (status, assignee, parent/children, branch)
  prd.md             requirements and acceptance criteria
  design.md          technical design          (complex tasks)
  implement.md       execution plan            (complex tasks)
  implement.jsonl    context manifest for the implement sub-agent
  check.jsonl        context manifest for the check sub-agent
  research/          research output
.trellis/tasks/archive/<YYYY-MM>/...            archived tasks
```
```

同类「说明文字」还有两处：

- `scaffold.go:242-244`（Planning Artifacts 段）：

```
A lightweight task can stay PRD-only. Add `design.md` when there is a real
technical decision to make, and `implement.md` when execution needs an ordered
plan. Adding an artifact you will not use is worse than not adding it.
```

- `scaffold.go:284-287`（`[workflow-state:planning]` 面包屑内）：

```
Step 1.1 requirement exploration — load the specrune-brainstorm skill. Write prd.md
with checkable acceptance criteria; add design.md for real technical decisions.
```

### 全仓无任何写 design.md 的代码

常量 `FileDesign = "design.md"` 定义在 `core/internal/trellis/paths.go:50`。它在整个 `core/` 内的**全部**引用：

| 锚点 | 用途 |
|---|---|
| `core/internal/trellis/context.go:630` | 任务工件注入清单里显示 `{FileDesign, relDir + "/" + FileDesign + " (Technical Design)", "技术设计文档"}` |
| `core/internal/trellis/task.go:175` | `func (t *TaskInfo) DesignPath() string` |
| `core/internal/trellis/task.go:348` | `TaskSummaryOf` 里的 `"hasDesign": fileExists(...)` |

对照 `prd.md`：引导任务确实会生成 `prd.md`——`core/internal/trellis/initbootstrap.go:264` 的 `WriteFileAtomic(filepath.Join(taskDir, FilePRD), []byte(prdContent), 0o644)`，内容由 `core/internal/trellis/initbootstrap_prd.go`（17395 B）构建。**design.md 无对应物。**

结论：新任务的设计文档是纯人工产物，由 `specrune-brainstorm` skill 与 Phase 1 流程驱动产生；仓库内既无模板文件也无生成代码，只有 workflow.md 里的两处散文提示。这就是 PRD「无制度性产出源」判断的代码依据。

## 4. 「活跃任务」的判定函数

**`IsWithinTasksDir(taskDir, repoRoot string) bool`**，定义在 `core/internal/trellis/store.go:255`，注释 `:250-254`：

```go
// IsWithinTasksDir 判断路径是否是 tasks 目录的**直接**子目录。
//
// 这一条比「在 tasks 树内」更严：`archive/<YYYY-MM>/<task>` 也在 tasks 树内，
// 但把已归档的任务再归档一次会在归档目录里套出一层同名子目录，最终打印出
// 一个任务并不在那里的路径。
func IsWithinTasksDir(taskDir, repoRoot string) bool {
	resolved, err := filepath.EvalSymlinks(taskDir)
	if err != nil {
		resolved = filepath.Clean(taskDir)
	}
	tasksResolved, err := filepath.EvalSymlinks(TasksDir(repoRoot))
	if err != nil {
		tasksResolved = filepath.Clean(TasksDir(repoRoot))
	}
	if normForCompare(filepath.Dir(resolved)) != normForCompare(tasksResolved) {
		return false
	}
	return filepath.Base(resolved) != DirArchive
}
```

### archive/ 豁免的表达方式 —— **无需新增**

豁免已经内建在 `:264-267` 两道判定里：

1. `filepath.Dir(resolved)` 必须等于 `TasksDir` → `tasks/archive/2026-10/foo` 的父目录是 `tasks/archive`，不等于 `tasks` → **false**；
2. 即使是 `tasks/archive` 本身，`filepath.Base(resolved) != DirArchive` → **false**。

已有两处调用先例：

| 调用点 | 用途 |
|---|---|
| `core/internal/trellis/store.go:915` | `ArchiveTask` 拒绝二次归档 |
| `core/internal/trellis/rename.go:271` | 重命名任务的落点校验 |

### 相关的宽松版枚举（「树内，含归档」）

| 锚点 | 形态 |
|---|---|
| `core/internal/trellis/task.go:319` | `FindTask`：`for _, base := range []string{TasksDir(repoRoot), ArchiveDir(repoRoot)}`，再兜一层 `IterArchivedTasks`（`:325`） |
| `core/internal/trellis/worktree.go:70` | 同款双基遍历 |
| `core/internal/cli/init_flow.go:27` | 注释：「判据与任务读取侧一致：只数『任务目录』，`.gitkeep` 与 `archive/` 不算。」 |

### 相关常量

| 锚点 | 定义 |
|---|---|
| `core/internal/trellis/paths.go:41` | `DirArchive = "archive"` |
| `core/internal/trellis/paths.go:147-148` | `func TasksDir(repoRoot string) string { return filepath.Join(repoRoot, DirWorkflow, DirTasks) }` |
| `core/internal/trellis/paths.go:150-153` | `func ArchiveDir(repoRoot string) string { return filepath.Join(TasksDir(repoRoot), DirArchive) }` |
