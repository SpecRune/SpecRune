# `.trellis/spec/` 扫描 / `LoadSpecFile` off-by-one / `specrune specs` 呈现 / `path-ref` 判定

## 8. spec 目录如何被扫描成包/层

### 扫描入口：`core/internal/trellis/packages.go:227-251`

```go
// ListSpecs 列出全部规范文件及其元数据（控制台的规范覆盖视图用）。
func ListSpecs(repoRoot string, cfg *Config, pkg string) []SpecFile {
	var out []SpecFile
	targets := []string{SpecDir(repoRoot, "")}
	if pkg != "" {
		targets = []string{SpecDir(repoRoot, pkg)}
	}
	for _, base := range targets {
		_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".md") {
				return nil
			}
			sf := LoadSpecFile(repoRoot, path)
			out = append(out, sf)
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
```

事实：

- `filepath.WalkDir` **递归不限层数**，遇到目录直接 `return nil` 继续下潜（`packages.go:238-240`）。
- 只收 `.md` 后缀（`packages.go:241-243`）。
- `pkg == ""` 时扫整棵 `.trellis/spec/`（`packages.go:229-232`）。
- 结果按 `Path` 字典序排序（`packages.go:249`）。

**结论：`decisions/` 是普通子目录，会被 WalkDir 无条件递归收录，不需要任何注册或白名单。**

### `LoadSpecFile` 完整函数 —— `core/internal/trellis/spec.go:48-98`

```go
// LoadSpecFile 读取并解析一个规范文件。
func LoadSpecFile(repoRoot, absPath string) SpecFile {
	rel, err := filepath.Rel(repoRoot, absPath)
	if err != nil {
		rel = absPath
	}
	rel = filepath.ToSlash(rel)

	sf := SpecFile{Path: rel, AbsPath: absPath}
	// 路径推导包名与层：.trellis/spec/<pkg>/<layer>/<file>.md
	if parts := strings.Split(rel, "/"); len(parts) >= 5 && parts[0] == DirWorkflow && parts[1] == DirSpec {
		if len(parts) >= 6 {
			sf.Package = parts[2]
			sf.Layer = parts[3]
		} else {
			sf.Layer = parts[2]
		}
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return sf
	}
	content := string(raw)
	sf.Bytes = len(raw)

	body := content
	if meta, rest, ok := ParseFrontmatter(content); ok {
		sf.HasFrontmatter = true
		body = rest
		if s, ok := meta["scope"].(string); ok {
			sf.Scope = strings.TrimSpace(s)
		}
		sf.Globs = stringsFromAny(meta["globs"])
		sf.Tags = stringsFromAny(meta["tags"])
		if n, ok := toInt(meta["priority"]); ok {
			sf.Priority = n
		}
		if v, ok := meta["always"]; ok {
			sf.Always = IsTrueConfigValue(v)
		}
	}
	sf.Content = body
	sf.IsIndex = filepath.Base(absPath) == FileRepoIndex
	sf.Title = firstHeading(body)

	if sf.IsIndex {
		sf.IndexRefs = parseIndexRefs(rel, body)
	}
	return sf
}
```

### 本仓实际 spec 树（实测，共 14 个 `.md`）

```
.trellis/spec/backend/directory-structure.md
.trellis/spec/backend/disk-format.md
.trellis/spec/backend/error-handling.md
.trellis/spec/backend/index.md
.trellis/spec/backend/logging-guidelines.md
.trellis/spec/backend/quality-guidelines.md
.trellis/spec/backend/storage-guidelines.md
.trellis/spec/backend/ui-guidelines.md
.trellis/spec/guides/code-reuse-thinking-guide.md
.trellis/spec/guides/cross-layer-thinking-guide.md
.trellis/spec/guides/failure-mode-thinking-guide.md
.trellis/spec/guides/index.md
.trellis/spec/guides/karpathy-ponytail-thinking-guide.md
.trellis/spec/guides/test-thinking-guide.md
```

全部是 **4 段**（`.trellis/spec/<层>/<file>.md`），无包层级。

### off-by-one 逐例推导（PRD 未覆盖的一例）

| 路径 | `parts` | len | 外层 `>=5` | 内层 `>=6` | Package | Layer |
|---|---|---|---|---|---|---|
| `.trellis/spec/backend/disk-format.md` | `[.trellis, spec, backend, disk-format.md]` | 4 | **false** | — | `""` | `""` |
| `.trellis/spec/guides/index.md` | `[.trellis, spec, guides, index.md]` | 4 | **false** | — | `""` | `""` |
| `.trellis/spec/backend/decisions/<name>.md` | `[.trellis, spec, backend, decisions, <name>.md]` | **5** | **true** | **false** | `""` | **`"backend"`** |
| `.trellis/spec/<pkg>/<layer>/<file>.md`（假想单仓两层） | 6 段 | 6 | true | **true** | `<pkg>` | `<layer>` |

**关键事实（PRD 表格未提）：`decisions/<name>.md` 是 5 段，会拿到 `Layer="backend"`、`Package=""`，而 `decisions` 这一段被整体吞掉，不出现在任何字段里。**

PRD 表格「单仓布局（4 段）下 Package/Layer 全空」对 4 段文件成立，但对本任务将要生成的 5 段 decisions 文件不成立。这是 R2 层推断与 R4 落点必须知道的事实：`inferLayer` 若拿 `Layer` 字段做校验，decisions 文件会自称 `backend`。

## 9. `specrune specs` 输出里 decisions 文件的呈现

CLI 入口：`core/internal/cli/context.go:419-471` `func (a *App) cmdSpecs(args []string) error`。

### 人读输出（默认）—— `core/internal/cli/context.go:453-469`

```go
	fmt.Fprintf(a.Stdout, "共 %d 个规范文件\n\n", len(res.Entries))
	for _, e := range res.Entries {
		marker := "  "
		if e.IsIndex {
			marker = "▸ "
		}
		title := e.Title
		if title == "" {
			title = "(无标题)"
		}
		fmt.Fprintf(a.Stdout, "%s%-56s %6d  %s\n", marker, e.Path, e.Bytes, title)
		if len(e.IndexRefs) > 0 {
			for _, ref := range e.IndexRefs {
				fmt.Fprintf(a.Stdout, "      └─ %s\n", ref)
			}
		}
	}
```

**Package / Layer 在人读输出里根本不打印。** 唯一呈现维度是：`marker`（`▸ ` or `  `）、`Path`（左对齐 56 宽）、`Bytes`（右对齐 6 宽）、`Title`。

- `Title` 来自 `firstHeading`（`core/internal/trellis/spec.go:101-109`），取正文里第一个 `# ` 标题；生成器若不写一级标题则显示 `(无标题)`（`context.go:459-462`）。
- `IsIndex` 判据是 `filepath.Base(absPath) == FileRepoIndex`（`spec.go:91`，`FileRepoIndex = "index.md"`，`paths.go:58`）→ **`decisions/index.md` 若被创建，会被标成 index 并解析 Guidelines Index 表**（`spec.go:94-96` → `parseIndexRefs`，`spec.go:116-151`）。

### JSON 输出 —— `core/internal/cli/context.go:438-443`

```go
		res.Entries = append(res.Entries, ipc.SpecEntry{
			Path: s.Path, Package: s.Package, Layer: s.Layer, Title: s.Title,
			IsIndex: s.IsIndex, Scope: s.Scope, Globs: s.Globs, Tags: s.Tags,
			Priority: s.Priority, Always: s.Always, Bytes: s.Bytes,
			HasFrontmatter: s.HasFrontmatter, IndexRefs: s.IndexRefs,
		})
```

`trellis.SpecFile` 的 json tag 带 `omitempty`（`core/internal/trellis/spec.go:20-21`）：

```go
	Path           string `json:"path"`
	Package        string `json:"package,omitempty"`
	Layer          string `json:"layer,omitempty"`
```

→ `Package` 空则 **JSON 里键缺失**；decisions 文件会输出 `"layer":"backend"`。

### 排序位置

`sort.Slice(out, ..., out[i].Path < out[j].Path)`（`packages.go:249`）。字典序比较
`.trellis/spec/backend/decisions/x.md` 与 `.trellis/spec/backend/directory-structure.md`：
公共前缀 `.trellis/spec/backend/d`，随后 `e`（0x65）< `i`（0x69）→ **decisions 排在 `directory-structure.md` 之前**，即会插在 `backend/` 分组的首位（`index.md` 因为是 `i` 仍在后）。

## 10. `specs --check` 的 `path-ref` 检查

文件：`core/internal/trellis/speccheck.go`。三类检查常量在 `speccheck.go:22-26`：

```go
const (
	RefKindIndex   = "index-ref"   // index.md 指南表链接断链
	RefKindPath    = "path-ref"    // 正文路径引用无法解析
	RefKindSection = "section-ref" // §N 在需求规格中不存在
)
```

PRD 说「只有三类检查」——与本文件一致（无第四类）。

### 主循环 —— `speccheck.go:109-123`

```go
		specDir := filepath.Dir(sf.AbsPath)
		for i, line := range strings.Split(sf.Content, "\n") {
			lineNo := i + 1
			for _, tok := range pathTokensInLine(line) {
				// index 表里已报告过的断链，正文扫描不重复报
				if missingIndex[filepath.Clean(filepath.Join(specDir, filepath.FromSlash(tok)))] {
					continue
				}
				if resolveSpecRef(repoRoot, specDir, tok) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: sf.Path, Line: lineNo, Kind: RefKindPath, Ref: tok,
					Message: "引用的路径不存在",
				})
			}
```

判定代码即 `:116-118`：`if resolveSpecRef(...) { continue }` —— 解析不出来就记一条 `path-ref`。

### token 抽取 —— `speccheck.go:152-170`

```go
// pathTokensInLine 抽出一行里值得做存在性检查的路径 token。
// 来源：反引号行内代码、行内 markdown 链接目标。
func pathTokensInLine(line string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(tok string) {
		tok = strings.TrimSpace(tok)
		if !pathLikeToken(tok) || seen[tok] {
			return
		}
		seen[tok] = true
		out = append(out, tok)
	}
	for _, m := range backtickRe.FindAllStringSubmatch(line, -1) {
		add(m[1])
	}
	for _, m := range inlineLinkRe.FindAllStringSubmatch(line, -1) {
		add(m[1])
	}
	return out
}
```

两个来源正则（`speccheck.go:49` / `:51`）：

```go
	// 反引号包裹的行内代码 token
	backtickRe = regexp.MustCompile("`([^`\n]+)`")
	// 行内 markdown 链接目标（不含空格的括号目标；空格目标是标题式链接，不查）
	inlineLinkRe = regexp.MustCompile(`\]\(([^)\s]+)\)`)
```

注意 `add` 入口做了 `strings.TrimSpace(tok)`（`speccheck.go:156`），但正则本身已排除含换行的 token。

### 过滤 —— `pathLikeToken` —— `speccheck.go:173-200`

```go
// pathLikeToken 判定 token 是否像仓库路径。规则从窄不从宽（§12.3：宁漏报不误报）。
func pathLikeToken(tok string) bool {
	if len(tok) < 4 {
		return false
	}
	if strings.ContainsAny(tok, " \t{}*?\"'()`|") {
		return false
	}
	// 相对路径修饰与命令行开关不是引用
	if strings.HasPrefix(tok, "-") || strings.Contains(tok, "..") || strings.Contains(tok, "=") {
		return false
	}
	lower := strings.ToLower(tok)
	if strings.Contains(lower, "://") || strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(tok, "#") {
		return false
	}
	if strings.Contains(tok, "§") {
		return false
	}
	// 首段是域名的（golang.org/x/sys、modernc.org/sqlite）是模块路径，不是仓库内文件
	if domainLeadRe.MatchString(tok) {
		return false
	}
	if strings.Contains(tok, "/") {
		return filepath.Ext(lower) == "" || specKnownExt[filepath.Ext(lower)]
	}
	// 不带 / 的裸文件名只认文档与配置后缀
	return specBareExt[filepath.Ext(lower)]
}
```

白名单集合：

```go
// specKnownExt 全后缀集：带 / 的路径 token 只要在集合内就值得检查。
var specKnownExt = map[string]bool{                              // speccheck.go:57-61
	".md": true, ".go": true, ".ts": true, ".tsx": true, ".js": true, ".mjs": true,
	".json": true, ".jsonl": true, ".yaml": true, ".yml": true, ".sql": true,
	".mod": true, ".html": true, ".py": true,
}

// specBareExt 裸文件名（不带 /）的白名单后缀。...                   // speccheck.go:66-68
var specBareExt = map[string]bool{
	".md": true, ".yaml": true, ".yml": true, ".json": true, ".jsonl": true,
}
```

### 解析 —— `resolveSpecRef` —— `speccheck.go:206-227`

```go
func resolveSpecRef(repoRoot, specDir, tok string) bool {
	bases := []string{
		specDir,
		repoRoot,
		filepath.Join(repoRoot, "core"),
		filepath.Join(repoRoot, "core", "internal"),
		filepath.Join(repoRoot, DirWorkflow),
	}
	for _, base := range bases {
		if pathExists(filepath.Join(base, filepath.FromSlash(tok))) {
			return true
		}
	}
	// 任务工件（prd.md / implement.jsonl 等）按任务逐目录存在，
	// 静态解析只能确认「至少有一个任务里有它」。
	if taskArtifactNames[tok] {
		if hits, err := filepath.Glob(filepath.Join(repoRoot, DirWorkflow, "tasks", "*", tok)); err == nil && len(hits) > 0 {
			return true
		}
	}
	return false
}

// taskArtifactNames 是任务目录下的标准工件名，裸文件名引用按「任意任务中存在」解析。
var taskArtifactNames = map[string]bool{                             // speccheck.go:230-233
	"prd.md": true, "design.md": true, "implement.md": true,
	"implement.jsonl": true, "check.jsonl": true,
}
```

`pathExists`（`speccheck.go:235-238`）用 `os.Stat`，**文件或目录都算存在**。

### 答案：反引号包的不存在路径**会被判红**

判定路径：`pathTokensInLine` 抽出 → `pathLikeToken` 放行 → 五级基准链（`specDir` / `repoRoot` / `core` / `core/internal` / `.trellis`）全不命中 → `resolveSpecRef` 返回 false → `speccheck.go:119-122` 记一条 `path-ref`，`Message: "引用的路径不存在"`。

具体到本任务会碰到的三类正文 token：

| 正文 token 形态 | `pathLikeToken` | 基准链结果 | 结论 |
|---|---|---|---|
| `.agents/notes/`（不存在的目录） | 放行（含 `/`，`filepath.Ext("")` 为空 → `speccheck.go:196` 的 `== ""` 分支） | 五级全不命中 | **判红** |
| `.trellis/spec/backend/decisions/<name>.md`（生成后确实存在） | 放行（`.md` 在 `specKnownExt`） | `repoRoot` 基准命中 | 安全 |
| `.trellis/tasks/archive/<月>/<task>/design.md`（归档后确实存在） | 放行（`.md` 在 `specKnownExt`） | `repoRoot` 基准命中 | 安全 |
| `design.md`（裸文件名） | 放行（`.md` 在 `specBareExt`） | `taskArtifactNames` 命中 `speccheck.go:221-225` | 安全 |
| `.trellis/tasks/archive/<月>/<task>/design.md` 若写成 `tasks/archive/...`（少 `.trellis/`） | 放行 | `specDir` / `repoRoot` / `core` / `core/internal` / `.trellis` 五级都不命中 | **判红** |

**注意 `speccheck.go:222` 的 glob 模式是 `.trellis/tasks/*/<tok>`，只扫一层活跃任务、不含 `archive/`** —— 所以「归档后的任务工件」不能靠 `taskArtifactNames` 兜底，只能靠 `repoRoot` 基准 + 真实存在的完整仓库相对路径兜底。

即：生成器只要保证正文里每个反引号 token 满足「要么按 `repoRoot` 基准真实存在，要么不含 `/` 且后缀不在 `specBareExt`」，就不会新增 `path-ref` 悬空。

### 其他

| 锚点 | 内容 |
|---|---|
| `speccheck.go:72-148` | `CheckSpecRefs(repoRoot string) ([]RefProblem, error)`，结果按 `(SpecPath, Line)` 排序（`:141-146`） |
| `speccheck.go:19` | `const RequirementDocRel = "docs/需求规格.md"`；文档缺失时 `section-ref` 整段跳过（`:124-126`），不记 problem |
| `speccheck.go:30-36` | `RefProblem{SpecPath, Line, Kind, Ref, Message}` |
| `speccheck.go:45` / `:47` | `reqSectionRe = ^##\s+(\d+)\.` / `sectionRefRe = §\s*(\d+)` |
| `speccheck.go:53` | `domainLeadRe = ^([a-z0-9-]+\.[a-z]{2,}(/\|$))`（忽略大小写） |
| `core/internal/cli/context.go:425-427` | `--check` 分派到 `a.specsCheck(root, flags)` |
