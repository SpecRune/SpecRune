# C 侧：`ArchiveTask` 插入点 / `autoCommitArchive` pathspec / 清单读取 API

## 5. `autoCommitArchive` 的 pathspec 怎么构造

**PRD 注「原指令提到的 `addPaths` 符号在当前代码中不存在」不准确**——它存在，是 `autoCommitArchive` 内的局部变量：`core/internal/trellis/store.go:1133`。

函数签名 `core/internal/trellis/store.go:1107`：

```go
func autoCommitArchive(taskName, repoRoot string, modifiedChildren []string, cfg *Config) (bool, error)
```

注释 `store.go:1095-1106`（说明范围为何窄、以及 bool 的诚实性契约）。

### 路径列举：`store.go:1115-1127`

```go
	sourceRel := DirWorkflow + "/" + DirTasks + "/" + taskName
	code, trackedOut, _ := RunGit([]string{"ls-files", "--", sourceRel}, repoRoot)
	sourceWasTracked := code == 0 && strings.TrimSpace(trackedOut) != ""

	archiveDestRel := DirWorkflow + "/" + DirTasks + "/" + DirArchive + "/" + ArchiveMonth() + "/" + taskName
	paths := []string{
		DirWorkflow + "/" + DirTasks + "/" + DirArchive,
		DirWorkflow + "/" + DirTasks + "/" + FileRepoIndex,
	}
	for _, child := range modifiedChildren {
		paths = append(paths, DirWorkflow+"/"+DirTasks+"/"+child)
	}
	paths = append(paths, archiveDestRel)
```

四类路径：源任务目录（仅用于 `rm --cached`）、归档月目录、`.trellis/tasks/index.md`、`archive/<月>/<task>` 目的地，外加 `modifiedChildren` 里每个被改过 task.json 的子任务目录。

### 存在性过滤 → `addPaths`：`store.go:1129-1138`

```go
	// git 对 add/commit 的 pathspec 只要有一个不匹配就整体 fatal（exit 128），
	// 一个文件都处理不了。tasks/index.md 这类可选工件可能从未生成，
	// 不过滤会让自动提交在所有仓库里永久失败（§16.2）；archiveDestRel
	// 刚在磁盘上生成，存在性恒真。
	addPaths := make([]string, 0, len(paths))
	for _, p := range paths {
		if pathExists(filepath.Join(repoRoot, filepath.FromSlash(p))) {
			addPaths = append(addPaths, p)
		}
	}
```

### `addPaths` 的三个下游用途

| 用途 | 锚点 | 代码 |
|---|---|---|
| 暂存 | `store.go:1140-1145` | `addArgs := append([]string{"add", "--"}, addPaths...)` |
| 「有无改动」探测 | `store.go:1155-1159` | `diffArgs := append([]string{"diff", "--cached", "--quiet", "--"}, addPaths...)`，`sourceWasTracked` 时再追加 `sourceRel` |
| 提交 | `store.go:1168-1172` | `commitPaths := append([]string{}, addPaths...)`，`sourceWasTracked` 时再追加 `sourceRel`；`commitArgs := append([]string{"commit", "-m", msg, "--"}, commitPaths...)` |

另有幽灵删除保险 `store.go:1151-1153`：`git rm -r --cached --ignore-unmatch -- <sourceRel>`。

### R4 的真实约束（关键）

`paths` 初值是 `store.go:1120-1123` 的**硬编码字面量**，`modifiedChildren` 是唯一外部注入通道，而它的注入值在 `store.go:1125` 被强制加上 `DirWorkflow+"/"+DirTasks+"/"` 前缀。

**因此：`modifiedChildren` 只能表达 `.trellis/tasks/` 下的相对路径，无法承载 `.trellis/spec/<pkg>/<layer>/decisions/<name>.md`。** R4「把生成的 decisions 文件追加进提交范围」不是改 `addPaths` 能做到的——要么改 `paths` 的构造，要么改函数签名多带一个不带前缀约束的路径列表。

`ArchiveTask` 里的调用点 `store.go:1023`：

```go
		committed, acErr := autoCommitArchive(dirName, repoRoot, modifiedChildren, cfg)
```

## 6. `ArchiveResult` 结构定义

`core/internal/trellis/store.go:888-895`：

```go
// ArchiveResult 是归档结果。
type ArchiveResult struct {
	DirName     string
	ArchivedRef string
	Month       string
	Committed   bool
	Warnings    []string
}
```

`Warnings` 类型为 `[]string`。

### 同族结果结构的 Warnings 形态

| 结构 | 锚点 |
|---|---|
| `StartResult` | `core/internal/trellis/store.go:672-680`，`Warnings []string`（`:679`） |
| `FinishResult` | `core/internal/trellis/store.go:811-816`，`Warnings []string`（`:815`） |

### `ArchiveTask` 内追加 Warnings 的既有写法（3 处先例）

| 锚点 | 场景 |
|---|---|
| `store.go:937-938` | task.json 读取失败 |
| `store.go:977-979` | 子任务 task.json 读取失败 |
| `store.go:1025` | `autoCommitArchive` 返回错误 |

形态统一为 `res.Warnings = append(res.Warnings, fmt.Sprintf(...))`。

## 7. `ReadContextFile` / `RealEntries` / `ContextEntryRow` / `ContainsContextEntry`

### `ReadContextFile` —— `core/internal/trellis/task.go:396-427`

```go
// ReadContextFile 读取 implement.jsonl / check.jsonl。
//
// 兼容三种形态：
//   - 正常行 `{"file":..,"reason":..}`
//   - 上游的种子行 `{"_example": ...}` —— 标记为 Example 并跳过消费
//   - 研究代理写出的 `{"path":..,"description":..}` 变体（research.md 里的示例）
func ReadContextFile(path string) ([]ContextEntryRow, error) {
```

行为要点：

- 文件不存在 → `return nil, nil`（`task.go:399-401`），**不报错**。
- 坏行跳过而非整份失效（`task.go:411-414`）。
- `_example` 种子行 → `ContextEntryRow{Example: true}`（`task.go:415-418`）。
- 字段兼容：`file := firstNonEmpty(str(obj["file"]), str(obj["path"]))`（`task.go:419`）；`reason := firstNonEmpty(str(obj["reason"]), str(obj["description"]))`（`task.go:423`）。
- 两者皆空 → 跳过（`task.go:420-422`）。

### `ContextEntryRow` —— `core/internal/trellis/task.go:429-434`

```go
// ContextEntryRow 是 jsonl 里的一行。
type ContextEntryRow struct {
	File    string `json:"file"`
	Reason  string `json:"reason"`
	Example bool   `json:"-"`
}
```

字段名是 **`File`**（Go 侧大写），JSON tag 是 `file`。

### `RealEntries` —— `core/internal/trellis/task.go:436-446`

```go
// RealEntries 过滤掉种子行，只留真实条目。
func RealEntries(rows []ContextEntryRow) []ContextEntryRow {
	out := make([]ContextEntryRow, 0, len(rows))
	for _, r := range rows {
		if r.Example || r.File == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}
```

### `ContainsContextEntry` 归一化原文 —— `core/internal/trellis/ops.go:57-71`

```go
// ContainsContextEntry 判断清单里是否已有该文件（忽略种子行）。
func ContainsContextEntry(taskDir, jsonlName, file string) (bool, int) {
	rows, err := ReadContextFile(filepath.Join(taskDir, jsonlName))
	if err != nil {
		return false, 0
	}
	real := RealEntries(rows)
	target := filepath.ToSlash(strings.TrimSpace(file))
	for _, r := range real {
		if filepath.ToSlash(r.File) == target {
			return true, len(real)
		}
	}
	return false, len(real)
}
```

**注意：归一化是不对称的。**

| 侧 | 处理 |
|---|---|
| 入参 `target` | `filepath.ToSlash(strings.TrimSpace(file))` —— 斜杠归一 + 去空白 |
| 清单侧 `r.File` | 只有 `filepath.ToSlash(r.File)` —— **没有 TrimSpace** |

PRD R2 要求「归一化必须与 `ContainsContextEntry` 同款：`filepath.ToSlash(strings.TrimSpace(file))`」。若严格照抄这个不对称形态，清单里带尾随空白的条目会漏配；`ReadContextFile` 本身在 `task.go:406` 已对整行 `TrimSpace`，但**不裁剪 `file` 字段值内部/末尾的空白**。

### 其他相关

| 锚点 | 内容 |
|---|---|
| `core/internal/trellis/task.go:382-388` | `countContextEntries(path string) int`，`ReadContextFile` 出错即返回 0 |
| `core/internal/trellis/store.go:347` | `CuratedEntryCount(path string) (count int, exists bool)` |
| `core/internal/trellis/paths.go:53-54` | `FileImplementJL = "implement.jsonl"` / `FileCheckJL = "check.jsonl"` |
