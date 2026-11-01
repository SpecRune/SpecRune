package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// =============================================================================
// 项目类型
// =============================================================================
//
// 规范目录的初始内容按项目类型分派：后端项目不该收到一整套前端规范文件，
// 那会让 `.specrune/spec/` 看起来像一份与项目无关的模板包，而规范目录一旦
// 显得无关，就没人会去填它。
//
// 类型是在 init 时探测的，不由用户声明：一个 `go.mod` 已经把答案写在磁盘上了，
// 让人再回答一遍只会多一个可能答错的地方。要覆盖探测结果时用 --type。

// SpecProjectType 是本实现使用的项目类型集合。
//
// `fullstack` 是「两者都要」，也是探测失败时的落点：与项目实际类型不符时，
// 多给一套规范文件的代价是几个待填文件，少给一套的代价是子代理以为规范已经
// 完整了。
type SpecProjectType string

const (
	SpecTypeFrontend  SpecProjectType = "frontend"
	SpecTypeBackend   SpecProjectType = "backend"
	SpecTypeFullstack SpecProjectType = "fullstack"
	// SpecTypeUnknown 表示「磁盘上没有任何线索」。它会被归一成 fullstack 再使用。
	SpecTypeUnknown SpecProjectType = "unknown"
)

// ParseSpecProjectType 解析 --type 的取值。空串表示交给探测。
func ParseSpecProjectType(raw string) (SpecProjectType, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", true
	case string(SpecTypeFrontend):
		return SpecTypeFrontend, true
	case string(SpecTypeBackend):
		return SpecTypeBackend, true
	case string(SpecTypeFullstack), "full", "both":
		return SpecTypeFullstack, true
	case "auto", "detect":
		return "", true
	default:
		return "", false
	}
}

// NormalizedSpecType 把探测结果归一成实际要落盘的类型：unknown → fullstack。
func NormalizedSpecType(t SpecProjectType) SpecProjectType {
	if t == SpecTypeUnknown || t == "" {
		return SpecTypeFullstack
	}
	return t
}

// frontendIndicators / backendIndicators 是「这个目录属于哪种项目」的文件级线索。
//
// 目录性的线索（`src/`、`app/`）没有被收录：它们太常见，单独命中会把一个
// 后端仓库判成全栈。
var frontendIndicators = []string{
	"vite.config.ts",
	"vite.config.js",
	"next.config.js",
	"next.config.ts",
	"next.config.mjs",
	"nuxt.config.ts",
	"nuxt.config.js",
	"webpack.config.js",
	"rollup.config.js",
	"svelte.config.js",
	"astro.config.mjs",
	"angular.json",
	"vue.config.js",
	"src/App.tsx",
	"src/App.jsx",
	"src/App.vue",
	"src/app/page.tsx",
	"app/page.tsx",
	"pages/index.tsx",
	"pages/index.jsx",
}

var backendIndicators = []string{
	// Go
	"go.mod",
	"go.sum",
	// Rust
	"Cargo.toml",
	"Cargo.lock",
	// Python
	"requirements.txt",
	"pyproject.toml",
	"setup.py",
	"Pipfile",
	"poetry.lock",
	// Java / Kotlin
	"pom.xml",
	"build.gradle",
	"build.gradle.kts",
	// Ruby / PHP / .NET / Elixir
	"Gemfile",
	"composer.json",
	"*.csproj",
	"*.fsproj",
	"mix.exs",
	// Node 侧的服务端入口
	"server.ts",
	"server.js",
	"src/server.ts",
	"src/index.ts",
}

// frontendDeps / backendDeps 从 package.json 的依赖里取线索。
//
// 之所以还要看依赖：一个 Next.js 项目在 `next.config.ts` 之外，真正区分前后端
// 的证据往往在依赖表里，而配置文件可以改名或被删。
var frontendDeps = []string{
	"react", "vue", "svelte", "angular", "@angular/core", "next", "nuxt",
	"astro", "solid-js", "preact", "lit", "@remix-run/react",
}

var backendDeps = []string{
	"express", "fastify", "hono", "koa", "hapi", "nest", "@nestjs/core",
	"fastapi", "flask", "django",
}

// DetectSpecProjectType 探测目录属于哪种项目。
//
// 文件线索与依赖线索是**或**的关系，两侧都命中才算 fullstack：任何一种线索
// 单独出现都足以说明这套规范缺不得。
func DetectSpecProjectType(root string) SpecProjectType {
	hasFE := anyFileExists(root, frontendIndicators)
	hasBE := anyFileExists(root, backendIndicators)

	feDeps, beDeps := packageJSONProjectKind(root)
	hasFE = hasFE || feDeps
	hasBE = hasBE || beDeps

	switch {
	case hasFE && hasBE:
		return SpecTypeFullstack
	case hasFE:
		return SpecTypeFrontend
	case hasBE:
		return SpecTypeBackend
	default:
		return SpecTypeUnknown
	}
}

// anyFileExists 判断候选文件里是否有任意一个存在。
//
// 支持 `*.csproj` 这类只含单层通配的模式；目录不存在时按「没有线索」处理
// 而不是报错——探测失败不该让 init 失败。
func anyFileExists(root string, candidates []string) bool {
	for _, c := range candidates {
		if strings.Contains(c, "*") {
			dir := filepath.Dir(c)
			pattern := filepath.Base(c)
			search := filepath.Join(root, filepath.FromSlash(dir))
			entries, err := os.ReadDir(search)
			if err != nil {
				continue
			}
			// 通配只在文件名层面展开：`*.csproj` 不会递归，因为项目文件始终
			// 与它所描述的项目同目录。
			prefix, suffix, _ := strings.Cut(pattern, "*")
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				n := e.Name()
				if strings.HasPrefix(n, prefix) && strings.HasSuffix(n, suffix) {
					return true
				}
			}
			continue
		}
		if fileExists(filepath.Join(root, filepath.FromSlash(c))) {
			return true
		}
	}
	return false
}

// packageJSONProjectKind 从 package.json 的依赖与 devDependencies 里判断项目类别。
//
// 解析失败一律当作「没有线索」：一个语法坏掉的 package.json 是另一个问题，
// 不该在这里被报成「项目类型未知」。
func packageJSONProjectKind(root string) (hasFrontend, hasBackend bool) {
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return false, false
	}
	var pkg struct {
		Dependencies    map[string]json.RawMessage `json:"dependencies"`
		DevDependencies map[string]json.RawMessage `json:"devDependencies"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return false, false
	}
	names := make(map[string]bool, len(pkg.Dependencies)+len(pkg.DevDependencies))
	for n := range pkg.Dependencies {
		names[n] = true
	}
	for n := range pkg.DevDependencies {
		names[n] = true
	}
	for _, d := range frontendDeps {
		if names[d] {
			hasFrontend = true
			break
		}
	}
	for _, d := range backendDeps {
		if names[d] {
			hasBackend = true
			break
		}
	}
	return hasFrontend, hasBackend
}

// SanitizePkgName 把包名变成安全的目录名：去掉 npm scope 前缀。
//
// `@acme/desktop` → `desktop`。scope 里的斜杠会凭空多出一层目录，而规范路径
// 是被写进 jsonl 清单、由子代理按路径读取的，多一层就找不到。
func SanitizePkgName(name string) string {
	s := strings.TrimSpace(name)
	if strings.HasPrefix(s, "@") {
		if i := strings.Index(s, "/"); i >= 0 {
			s = s[i+1:]
		}
	}
	return strings.TrimSpace(s)
}

// =============================================================================
// 规范文档集合
// =============================================================================

// SpecDoc 是一份要落盘的规范文档。
type SpecDoc struct {
	// Rel 是相对所属层的文件名，始终用 `/` 分隔。
	Rel string
	// Content 是文件内容。规范文档按字面写出（LF），不参与宿主换行翻译。
	Content string
}

// fence 是 markdown 代码围栏。模板正文本身包含围栏，而 Go 的原始字符串字面量
// 用反引号定界——两者不能共存，所以围栏必须从字面量里拼出去。
const fence = "```"

// tick 是行内代码的反引号。同样因为原始字符串字面量的定界符就是它。
const tick = "`"

// SpecLayersForType 返回某个项目类型要铺的层目录名。
//
// 层名就是目录名，也是 `specrune packages` 输出的 specLayers 内容，所以它们
// 不是内部实现细节：子代理按名字找目录。
func SpecLayersForType(t SpecProjectType) []string {
	switch NormalizedSpecType(t) {
	case SpecTypeFrontend:
		return []string{"frontend"}
	case SpecTypeBackend:
		return []string{"backend"}
	default:
		return []string{"backend", "frontend"}
	}
}

// SpecDocsForLayer 返回某一层要落盘的文档。
//
// 层名不在该类型的集合里时返回 nil——这不是错误：调用方可能拿到了一个
// 历史遗留的层目录名。
func SpecDocsForLayer(t SpecProjectType, layer string) []SpecDoc {
	switch layer {
	case "backend":
		if NormalizedSpecType(t) == SpecTypeFrontend {
			return nil
		}
		return backendSpecDocs()
	case "frontend":
		if NormalizedSpecType(t) == SpecTypeBackend {
			return nil
		}
		return frontendSpecDocs()
	default:
		return nil
	}
}

// =============================================================================
// 落盘
// =============================================================================

// specWriter / specMkdir 由 InitProject 注入：它们负责「已存在就不覆盖」与
// 结果记账，规范模板层不重复实现那套规则。
type specWriter func(rel, content string, perm os.FileMode) error
type specMkdir func(rel string) error

// resolveSpecProjectType 决定单仓库用哪套规范模板。
//
// 显式值优先；没有显式值时探测。探测不出结果按 fullstack：多铺几个待填文件
// 的代价是噪音，少铺一套的代价是子代理以为规范已经完整了。
func resolveSpecProjectType(root string, explicit SpecProjectType) SpecProjectType {
	if explicit != "" {
		return NormalizedSpecType(explicit)
	}
	return NormalizedSpecType(DetectSpecProjectType(root))
}

// resolvePkgSpecProjectType 决定 monorepo 里某个包用哪套规范模板。
//
// 探测的是**包目录**而不是仓库根：一个仓库里前端包与后端包并存是常态，
// 用根的类型给所有包铺同一套文件，等于给一半的包铺错。
func resolvePkgSpecProjectType(root, pkgPath string) SpecProjectType {
	dir := root
	if strings.TrimSpace(pkgPath) != "" {
		dir = filepath.Join(root, filepath.FromSlash(strings.TrimSpace(pkgPath)))
	}
	return NormalizedSpecType(DetectSpecProjectType(dir))
}

// writeGuidesDocs 铺 `spec/guides/`。
//
// 无论单仓库还是 monorepo 都只铺一次，而且总是落在 `spec/` 根：guides 讲的是
// 「动手之前该问自己什么」，这个问题与包无关。每个包各写一份会得到 N 份内容
// 相同的副本，读者无法判断哪一份才是权威的那份。
func writeGuidesDocs(write specWriter, mkdir specMkdir) error {
	base := DirWorkflow + "/" + DirSpec + "/" + DirGuides
	if err := mkdir(base); err != nil {
		return err
	}
	for _, d := range GuidesSpecDocs() {
		if err := write(base+"/"+d.Rel, d.Content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// writeSpecDocs 铺一个规范根的层文档。
//
// pkgDir 为空表示单仓库（`spec/` 根），非空表示 monorepo 的 `spec/<pkg>/`。
func writeSpecDocs(t SpecProjectType, pkgDir string, write specWriter, mkdir specMkdir) error {
	base := DirWorkflow + "/" + DirSpec
	if pkgDir != "" {
		base += "/" + pkgDir
	}
	for _, layer := range SpecLayersForType(t) {
		docs := SpecDocsForLayer(t, layer)
		if len(docs) == 0 {
			continue
		}
		if err := mkdir(base + "/" + layer); err != nil {
			return err
		}
		for _, d := range docs {
			if err := write(base+"/"+layer+"/"+d.Rel, d.Content, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// GuidesSpecDocs 返回 `spec/guides/` 的初始文档。
//
// 指南与项目类型无关：它讲的是「写代码之前该问自己什么」，这个问题在前端和
// 后端都存在。
func GuidesSpecDocs() []SpecDoc {
	return []SpecDoc{
		{Rel: "index.md", Content: guidesIndexDoc()},
		{Rel: "cross-layer-thinking-guide.md", Content: crossLayerGuideDoc()},
		{Rel: "code-reuse-thinking-guide.md", Content: codeReuseGuideDoc()},
	}
}

func backendSpecDocs() []SpecDoc {
	return []SpecDoc{
		{Rel: "index.md", Content: backendIndexDoc()},
		{Rel: "directory-structure.md", Content: backendDirectoryDoc()},
		{Rel: "database-guidelines.md", Content: databaseDoc()},
		{Rel: "logging-guidelines.md", Content: loggingDoc()},
		{Rel: "quality-guidelines.md", Content: backendQualityDoc()},
		{Rel: "error-handling.md", Content: errorHandlingDoc()},
	}
}

func frontendSpecDocs() []SpecDoc {
	return []SpecDoc{
		{Rel: "index.md", Content: frontendIndexDoc()},
		{Rel: "directory-structure.md", Content: frontendDirectoryDoc()},
		{Rel: "type-safety.md", Content: typeSafetyDoc()},
		{Rel: "hook-guidelines.md", Content: hookDoc()},
		{Rel: "component-guidelines.md", Content: componentDoc()},
		{Rel: "quality-guidelines.md", Content: frontendQualityDoc()},
		{Rel: "state-management.md", Content: stateManagementDoc()},
	}
}

// fillInstructions 是两份 index 共用的「怎么填」段落。
//
// 前三条的顺序是有意的：先说「记实际做法而不是理想做法」，因为这一条决定了
// 文件有没有用；再说「带例子」，因为例子是唯一能让子代理照着写的东西；最后说
// 「没答案就删」，因为空节会把整份文件读成「这里有人占坑、没内容」。
//
// 后两条讲这份文件怎么才能不腐：引用按符号定位而不是行号，机械可判的事实写成
// 断言。缺了它们，规范写得越具体，代码一动就越快变成错的——而错法没有任何输出。
func fillInstructions() string {
	return `## How to Fill These Guidelines

For each file:

1. Write down what this project **actually does**, not what it should do.
2. Quote real code from this repository as the example.
3. Delete any section this project has no answer for. An empty heading with
   "To be filled" under it is worse than a missing one — it teaches every reader
   that the file is not maintained.
4. Reference code by the **symbol** that owns the fact, then by its file. Never
   use a line number as a locator: it is stale after the next edit and nothing
   checks it. A symbol name survives a rename; a line number survives nothing.
   For references between spec files, write ` + tick + `req:<file>#<anchor>` + tick + ` — the shared
   hygiene rules are at req:guides/index#spec-hygiene.
5. State numbers a machine can re-check (a count, a limit, a default) in an
   assertion fence next to the prose (see the sample below), so drift fails
   ` + tick + `specrune specs --check` + tick + ` instead of reading like a fact.

   ` + fence + `assert
   has-count .specrune/spec/guides/index.md {#spec-hygiene} 1
   ` + fence + `

   <!-- SAMPLE: this one only proves the hygiene section of the guides index
   still exists. Replace the path, the literal, and the count with a fact this
   project depends on, or delete the fence while there is none. A tree with zero
   assertions has no defence against a spec and its code drifting together. -->

Forbidden patterns and recorded mistakes each cost one line and save the next
contributor a repeat; keep the reason they were banned, not the story of finding out.

These files are read by AI assistants and by new team members. Both need the same
thing: enough specifics to produce code that looks like it was written here.

---

**Language**: Write these documents in **English**.
`
}

// -----------------------------------------------------------------------------
// backend
// -----------------------------------------------------------------------------

func backendIndexDoc() string {
	return `# Backend Development Guidelines

> How server-side code is written and organized in this project.

---

## Guidelines Index

| Guide | Description | Status |
|-------|-------------|--------|
| [Directory Structure](./directory-structure.md) | Module organization and file layout | To fill |
| [Database Guidelines](./database-guidelines.md) | ORM patterns, queries, migrations | To fill |
| [Error Handling](./error-handling.md) | Error types, handling strategies | To fill |
| [Quality Guidelines](./quality-guidelines.md) | Code standards, forbidden patterns | To fill |
| [Logging Guidelines](./logging-guidelines.md) | Structured logging, log levels | To fill |

Each file covers one decision area. A file is only worth reading once it states
this project's real practice; the generic advice is already in the model's
training data, and the specifics are what it cannot guess.

---

` + fillInstructions()
}

func backendDirectoryDoc() string {
	return `# Directory Structure

> Where backend code lives in this project.

---

## Overview

<!--
Describe this project's backend layout.

Questions worth answering:
- Are modules grouped by layer, by feature, or by domain?
- Where does business logic sit relative to transport and storage code?
- Where are endpoints declared?
- Where do shared helpers live, and what keeps that directory from becoming a
  junk drawer?
-->

(To be filled by the team)

---

## Directory Layout

` + fence + `
<!-- Replace with this project's real tree -->
src/
├── ...
└── ...
` + fence + `

---

## Module Organization

<!-- How should a new module be laid out? What makes one "finished"? -->

(To be filled by the team)

---

## Naming Conventions

<!-- File and folder naming rules, and what a name is expected to predict -->

(To be filled by the team)

---

## Examples

<!-- Link to modules that already look the way new ones should -->

(To be filled by the team)
`
}

func databaseDoc() string {
	return `# Database Guidelines

> How this project talks to its database. Delete any section below that this
> project has no answer for — an empty section costs the reader a scroll and
> teaches them the file is not maintained.

---

## Overview

Which query layer or ORM is actually used, and where it is configured. Migrations:
how they are authored, reviewed and applied. Transactions: how they are scoped and
who is allowed to open one.

<!-- Replace with this project's real answer, e.g.
We use sqlc over PostgreSQL. Queries live beside the migration that created the
table; ` + tick + `db.WithTx` + tick + ` is the only way to open a transaction, and only handlers may call it. -->

---

## Query Patterns

How queries are written and where the boundaries are (batching, N+1, what a
"query" file is allowed to contain).

<!-- Replace with a real 5-10 line excerpt from this repo. -->

---

## Naming Conventions

Tables, columns, indexes and constraints.

<!-- Replace with the actual rules, e.g. table names are plural snake_case;
index names are ` + tick + `idx_<table>_<column>` + tick + `. -->

---

## Common Mistakes

Database mistakes this team has actually made, each with what broke.

<!-- Replace with a real incident, or delete this section. -->
`
}

func errorHandlingDoc() string {
	return `# Error Handling

> How failures travel through this codebase. Delete any section below that this
> project has no answer for.

---

## Overview

The error types this project defines and what each one means to a caller; how
errors cross layer boundaries (wrapped, translated, replaced); where errors are
logged and where they are deliberately not.

<!-- Replace with this project's real answer. -->

---

## Error Handling Patterns

Propagation, wrapping, retries, and where failures are allowed to be swallowed.

<!-- Replace with a real 5-10 line excerpt from this repo. -->

---

## API Error Responses

The response shape clients actually receive, with one real example.

<!-- Replace with the actual payload, or delete this section for a library. -->

---

## Common Mistakes

Error-handling mistakes this team has actually made, each with what broke.

<!-- Replace with a real incident, or delete this section. -->
`
}

func loggingDoc() string {
	return `# Logging Guidelines

> What this project writes to its logs. Delete any section below that this
> project has no answer for.

---

## Overview

Which logging library is used and where it is configured; what each level means
here, in terms of who is expected to act on it.

<!-- Replace with this project's real answer. -->

---

## Log Levels

What debug / info / warn / error each mean in this project.

<!-- Replace with the actual rules, e.g. warn = someone will act on it tomorrow. -->

---

## Structured Logging

Field names, formats, and correlation identifiers.

<!-- Replace with a real log line from this repo, or delete for a plain-text logger. -->

---

## What NOT to Log

Secrets, credentials, personal data, and anything a support ticket should not
contain.

<!-- Replace with the actual rules. -->
`
}

func backendQualityDoc() string {
	return `# Quality Guidelines

> The bar backend code is held to in this project. Delete any section below that
> this project has no answer for.

---

## Overview

Which patterns are banned and what broke the last time one was used; which lint
and type rules are enforced in CI rather than by review; what testing is required
before a change can land.

<!-- Replace with this project's real answer. -->

---

## Forbidden Patterns

Patterns that must not be used, each with the reason it was banned.

<!-- Replace with real entries, e.g. raw SQL string concatenation (one injection
incident in 2025); direct map iteration where order matters. -->

---

## Required Patterns

Patterns that must be used, even when a shorter alternative exists.

<!-- Replace with real entries, or delete this section. -->

---

## Testing Requirements

What must be covered, and at which level.

<!-- Replace with the actual rule, e.g. every new endpoint needs one test that
fails when the endpoint is deleted. -->
`
}

// -----------------------------------------------------------------------------
// frontend
// -----------------------------------------------------------------------------

func frontendIndexDoc() string {
	return `# Frontend Development Guidelines

> How client-side code is written and organized in this project.

---

## Guidelines Index

| Guide | Description | Status |
|-------|-------------|--------|
| [Directory Structure](./directory-structure.md) | Module organization and file layout | To fill |
| [Component Guidelines](./component-guidelines.md) | Component patterns, props, composition | To fill |
| [Hook Guidelines](./hook-guidelines.md) | Custom hooks, data fetching patterns | To fill |
| [State Management](./state-management.md) | Local state, global state, server state | To fill |
| [Quality Guidelines](./quality-guidelines.md) | Code standards, forbidden patterns | To fill |
| [Type Safety](./type-safety.md) | Type patterns, validation | To fill |

Each file covers one decision area. A file is only worth reading once it states
this project's real practice; the generic advice is already in the model's
training data, and the specifics are what it cannot guess.

---

` + fillInstructions()
}

func frontendDirectoryDoc() string {
	return `# Directory Structure

> Where frontend code lives in this project. Delete any section below that this
> project has no answer for.

---

## Overview

Where components live and what separates a component from a page; whether features
are grouped by route, domain or type; where shared utilities and assets live.

<!-- Replace with this project's real answer. -->

---

## Directory Layout

` + fence + `
<!-- Replace with this project's real tree -->
src/
├── ...
└── ...
` + fence + `

---

## Naming Conventions

File and folder naming rules.

<!-- Replace with the actual rules, e.g. components are PascalCase folders with
an index.tsx; hooks are use<Thing>.ts. -->
`
}

func typeSafetyDoc() string {
	return `# Type Safety

> How types are written and trusted in this project. Delete any section below
> that this project has no answer for.

---

## Overview

How much of the codebase is typed and where typing stops; where shared types live
versus types local to one module; when inference is preferred over an annotation.

<!-- Replace with this project's real answer. -->

---

## Type Organization

Where types are declared; what belongs in a shared module and what does not.

<!-- Replace with a real 5-10 line excerpt from this repo. -->

---

## Validation

Runtime validation at the boundaries: API responses, form input, URL state.

<!-- Replace with the actual mechanism, e.g. every fetch goes through
` + tick + `parseResponse(schema)` + tick + `; no unvalidated cast from JSON. -->

---

## Forbidden Patterns

Escape hatches that must not appear, and the alternative to use instead.

<!-- Replace with real entries, e.g. ` + tick + `as any` + tick + ` (banned after the
2025 incident where a renamed field passed silently). -->
`
}

func hookDoc() string {
	return `# Hook Guidelines

> How reusable stateful logic is written in this project. Delete any section
> below that this project has no answer for.

---

## Overview

Which custom hooks already exist and what they own; how data fetching is done and
what happens on error or refetch; what separates a hook from a utility function.

<!-- Replace with this project's real answer. -->

---

## Data Fetching

The fetching approach, caching, invalidation, and loading/error states.

<!-- Replace with the actual mechanism, e.g. every query goes through
` + tick + `useApi` + tick + `, which owns retry and error surface. -->

---

## Naming Conventions

Naming rules for hooks and for what they return.

<!-- Replace with the actual rules, or delete this section. -->
`
}

func componentDoc() string {
	return `# Component Guidelines

> How components are built in this project. Delete any section below that this
> project has no answer for.

---

## Overview

What component patterns are used and when each applies; how props are shaped and
named; how composition is done (children, slots, render props).

<!-- Replace with this project's real answer. -->

---

## Component Structure

The standard shape of a component file, top to bottom.

<!-- Replace with a real 10-15 line excerpt from this repo. -->

---

## Styling Patterns

Where styles live and how they are applied.

<!-- Replace with the actual mechanism, e.g. CSS modules colocated with the
component; no global stylesheet. -->

---

## Accessibility

The rules this project enforces, and how they are verified.

<!-- Replace with real entries, e.g. every interactive element is reachable by
keyboard; axe runs in CI on the component story. -->
`
}

func frontendQualityDoc() string {
	return `# Quality Guidelines

> The bar frontend code is held to in this project.

---

## Overview

Which patterns are banned and what broke the last time one was used; which lint
and type rules are enforced in CI rather than by review; what testing is required
before a change can land.

<!-- Replace with this project's real answer. -->

---

## Forbidden Patterns

Patterns that must not be used, each with the reason it was banned.

<!-- Replace with real entries, e.g. global CSS imports; inline event handlers
that bypass the analytics wrapper. -->

---

## Required Patterns

Patterns that must be used, even when a shorter alternative exists.

<!-- Replace with real entries, or delete this section. -->

---

## Testing Requirements

What must be covered, and at which level.

<!-- Replace with the actual rule, or delete this section. -->
`
}

func stateManagementDoc() string {
	return `# State Management

> Where state lives in this project, and why.

---

## Overview

Which state solutions are in use and for what kind of state; what decides whether
state is local or shared; whether server data lives with UI state.

<!-- Replace with this project's real answer. -->

---

## State Categories

Local, shared, server and URL state: what falls into each.

<!-- Replace with the actual mapping, or delete this section. -->

---

## When to Use Global State

The threshold for promoting state out of a component.

<!-- Replace with a real rule, e.g. only when three or more unrelated subtrees
need it; otherwise lift to the nearest common parent. -->

---

## Server State

How remote data is cached, refreshed and invalidated.

<!-- Replace with the actual mechanism, or delete this section for a static app. -->
`
}

// -----------------------------------------------------------------------------
// guides
// -----------------------------------------------------------------------------

func guidesIndexDoc() string {
	return `# Thinking Guides

> Questions worth asking before writing the code.

---

## Why Thinking Guides

Most defects and most accumulated complexity come from something nobody thought
about, not from something nobody knew how to do. These guides are checklists of
the questions that get skipped under time pressure.

---

## Available Guides

| Guide | Purpose | When to Use |
|-------|---------|-------------|
| [Code Reuse Thinking Guide](./code-reuse-thinking-guide.md) | Spot a repeated pattern before it becomes a fifth implementation | When what you are about to write feels familiar |
| [Cross-Layer Thinking Guide](./cross-layer-thinking-guide.md) | Trace data across layer boundaries | When a change touches three or more layers |

---

## Quick Reference: Thinking Triggers

### Cross-Layer

- [ ] Does the change touch three or more layers?
- [ ] Does the data format change between layers?
- [ ] Do several consumers need the same value?
- [ ] Are you unsure which layer a piece of logic belongs to?
- [ ] Are you adding an event kind, a record format, a payload field, or a config key?

→ Read the [Cross-Layer Thinking Guide](./cross-layer-thinking-guide.md)

### Code Reuse

- [ ] Does something like this already exist? (Search before writing.)
- [ ] Is this the second or third place the same rule appears?
- [ ] Are you adding a field that has to be added in several places?
- [ ] Are you changing a constant or a config default?
- [ ] Are you creating a new helper? ← Search first.

→ Read the [Code Reuse Thinking Guide](./code-reuse-thinking-guide.md)

### Reviewing a Change

- [ ] Is the finding verified against the code, or inferred from the diff?
- [ ] Is the flagged data actually untrusted, or internal and already validated?
- [ ] Does a comment say the flagged behaviour is intentional?
- [ ] Does the test still pass if the feature it covers is deleted?

---

## Pre-Modification Rule

> **Before changing any value, search for it first.**

` + fence + `bash
grep -rn "the_value_you_are_about_to_change" .
` + fence + `

This one habit prevents most "forgot to update the other place" defects.

---

## Keeping These Specs True {#spec-hygiene}

A spec that points at something which no longer exists is worse than a missing
one: it teaches every reader a fact that has already expired. ` + tick + `specrune specs --check` + tick + `
verifies what can be verified mechanically — file paths, ` + tick + `req:` + tick + ` anchor
references, and the assertions declared next to the facts they guard.

Rules that keep a reference from rotting:

- Point at a **symbol** before pointing at a file. A symbol survives a rename, a
  file path survives a move, a line number survives nothing.
- Never locate code by line number: the next edit shifts it and no check notices.
- State numbers in an ` + tick + `assert` + tick + ` fence, not only in prose. Prose cannot fail.

---

## How to Use This Directory

1. **Before coding** — skim the guide that matches the change you are about to make.
2. **While coding** — when something feels repetitive, stop and read the reuse guide.
3. **After a bug** — add the question that would have caught it to the relevant guide.

---

## Contributing

Found a "didn't think of that" moment? Add it to the matching guide, as a question
someone can answer, not as a story.
`
}

func crossLayerGuideDoc() string {
	return `# Cross-Layer Thinking Guide

> Trace the data, not just the call.

---

## Why This Matters

Most expensive bugs live between layers, not inside them. Each layer is internally
consistent; the defect is in what one layer assumes about another.

Typical shapes:

- A field is optional in one layer and required in the next.
- A value is computed in two layers, and the two computations disagree.
- An error is swallowed at a boundary and surfaces as a wrong result rather than
  a failure.
- A payload is cast into a local shape at each consumer, so a schema change breaks
  the ones nobody remembered to update.

---

## When to Use This Guide

- [ ] The change touches three or more layers.
- [ ] A data format changes anywhere in the path.
- [ ] Several consumers read the same value.
- [ ] You are adding a field to something that crosses a boundary.
- [ ] You cannot decide which layer a piece of logic belongs to.

---

## Step 1 — Draw the Path

Write down where the value is produced, where it is transformed, and where it is
consumed. Include the places it is *not* used, if that surprised you while writing
the list.

---

## Step 2 — Name the Shape at Each Hop

For every boundary, answer:

- What is the field called here?
- Is it required or optional here?
- What is its type, exactly?
- What is the single source of truth for its meaning?

Two different names for the same thing is a rename waiting to be forgotten; two
different meanings for the same name is a bug that reads as correct code.

---

## Step 3 — Find the Consumers

Search for every reader before changing a producer.

` + fence + `bash
grep -rn "field_or_event_name" .
` + fence + `

The cost of this search is seconds. The cost of skipping it is a defect in the one
consumer you did not think of.

---

## Step 4 — Decide the Ownership of Each Rule

For every rule you find, ask which layer owns it. A rule enforced in two layers is
enforced in neither once they disagree.

---

## Step 5 — Check the Change Propagation

When adding a kind, a record format, a payload field or a config key, walk this list:

- [ ] Producer
- [ ] Every intermediate transformation
- [ ] Every consumer
- [ ] Validation and schema definitions
- [ ] Tests that assert the old shape
- [ ] Documentation that describes the old shape

---

## Anti-Patterns

### Casting at the Consumer

Each consumer declaring its own local type for a shared payload. It compiles, and
it means a schema change has as many blast radii as there are consumers.

### The Silent Boundary

A layer that converts a failure into a default value. The caller cannot distinguish
"absent" from "failed", so the wrong result looks like a valid one.

### Two Writers, One Field

Two layers both deriving a value. They agree today. The first change to either
reasoning makes them disagree, and nothing fails at the point of the change.

---

## Checklist

- [ ] Path drawn, producers and consumers listed
- [ ] One name per concept, one meaning per name
- [ ] Every consumer found by search, not by memory
- [ ] Ownership of each rule assigned to exactly one layer
- [ ] Errors at boundaries either propagated or deliberately converted, and said so
- [ ] Tests cover the boundary, not just each side
`
}

func codeReuseGuideDoc() string {
	return `# Code Reuse Thinking Guide

> The second occurrence is the one that decides.

---

## Why This Matters

Duplication is not a style problem; it is a correctness problem with a delay. Two
copies agree on the day they are written and diverge on the day one of them is
fixed. Nothing fails at the moment of divergence — the failure arrives later, from
the copy nobody changed.

The inverse mistake is just as expensive: extracting an abstraction after the first
use produces a helper shaped like one call site, which the second call site has to
bend around.

---

## The Rule

- **First occurrence** — write it where it belongs. Do not extract yet.
- **Second occurrence** — look at both. Are they the same rule, or the same shape?
- **Third occurrence** — extract, and name it after the rule, not after the code.

"Same shape" duplicates can stay duplicated; "same rule" duplicates cannot. Two
functions that both loop over a list are not sharing a rule. Two functions that both
compute the same cut-off date are.

---

## Before Writing Anything New

` + fence + `bash
grep -rn "the_thing_you_are_about_to_write" .
` + fence + `

Search by meaning, not by name — the existing implementation is usually called
something else.

---

## Places Duplication Hides

- A constant repeated as a literal in several files.
- A default value written both in the config loader and in the consumer.
- The same validation performed in a form and again in the handler.
- The same derivation of a status, computed independently in two components.
- The same string used as a key, an id, and a display label.
- The same path, route, or file name assembled in more than one place.

---

## Where to Put the Shared Version

| Kind of thing | Home |
|---|---|
| A rule about the domain | The domain layer, next to the data it constrains |
| A format or a wire contract | The boundary module that owns serialization |
| A path or file name | The module that owns the directory layout |
| A UI pattern | The component directory, not a generic ` + tick + `utils` + tick + ` directory |

A shared helper in ` + tick + `utils` + tick + ` has no owner and no reason to exist, which is why
` + tick + `utils` + tick + ` grows and nobody can say what may be deleted from it.

---

## Naming the Extraction

Name it after the rule it enforces, and say the rule in a comment. A function named
after the operation it performs (` + tick + `processData` + tick + `) cannot be reused, because nobody
can tell whether their case is included.

---

## Checklist

- [ ] Searched the codebase before writing
- [ ] Decided explicitly: same rule, or same shape
- [ ] Shared version has an owner and a home
- [ ] The rule is stated, not implied by the implementation
- [ ] Every existing copy replaced, or a note left saying why one was not
`
}
