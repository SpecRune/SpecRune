package trellis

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
// 那会让 `.trellis/spec/` 看起来像一份与项目无关的模板包，而规范目录一旦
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
// 四条的顺序是有意的：先说「记实际做法而不是理想做法」，因为这一条决定了
// 文件有没有用；再说「带例子」，因为例子是唯一能让子代理照着写的东西。
func fillInstructions() string {
	return `## How to Fill These Guidelines

For each file:

1. Write down what this project **actually does**, not what it should do.
2. Quote real code from this repository as the example.
3. Name the patterns that are forbidden here, and the incident that made them forbidden.
4. Record the mistakes the team has already made — a mistake documented once is a
   mistake the next contributor does not repeat.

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

## Overview

Each file below covers one decision area. A file is only worth reading once it
states this project's real practice; the generic advice is already in the model's
training data, and the specifics are what it cannot guess.

---

## Guidelines Index

| Guide | Description | Status |
|-------|-------------|--------|
| [Directory Structure](./directory-structure.md) | Module organization and file layout | To fill |
| [Database Guidelines](./database-guidelines.md) | ORM patterns, queries, migrations | To fill |
| [Error Handling](./error-handling.md) | Error types, handling strategies | To fill |
| [Quality Guidelines](./quality-guidelines.md) | Code standards, forbidden patterns | To fill |
| [Logging Guidelines](./logging-guidelines.md) | Structured logging, log levels | To fill |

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

" + tick + "" + fence + " + tick + "
<!-- Replace with this project's real tree -->
src/
├── ...
└── ...
" + tick + "" + fence + " + tick + "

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

> How this project talks to its database.

---

## Overview

<!--
Describe this project's database conventions.

Questions worth answering:
- Which query layer or ORM is actually used?
- How are migrations authored, reviewed and applied?
- What are the naming rules for tables, columns and indexes?
- How are transactions scoped, and who is allowed to open one?
-->

(To be filled by the team)

---

## Query Patterns

<!-- How queries are written, how lists are batched, what N+1 looks like here -->

(To be filled by the team)

---

## Migrations

<!-- How to add, order, and roll back a migration -->

(To be filled by the team)

---

## Naming Conventions

<!-- Tables, columns, indexes, constraints -->

(To be filled by the team)

---

## Common Mistakes

<!-- Database mistakes this team has already made -->

(To be filled by the team)
`
}

func errorHandlingDoc() string {
	return `# Error Handling

> How failures travel through this codebase.

---

## Overview

<!--
Describe this project's error handling conventions.

Questions worth answering:
- What error types does this project define, and what does each one mean?
- How do errors cross layer boundaries — wrapped, translated, or replaced?
- Where are errors logged, and where are they deliberately not logged?
- What reaches the client, and what stays server-side?
-->

(To be filled by the team)

---

## Error Types

<!-- The project's own error types and what each one implies for the caller -->

(To be filled by the team)

---

## Error Handling Patterns

<!-- Propagation, wrapping, retries, and where failures are allowed to be swallowed -->

(To be filled by the team)

---

## API Error Responses

<!-- The response shape clients actually receive -->

(To be filled by the team)

---

## Common Mistakes

<!-- Error handling mistakes this team has already made -->

(To be filled by the team)
`
}

func loggingDoc() string {
	return `# Logging Guidelines

> What this project writes to its logs.

---

## Overview

<!--
Describe this project's logging conventions.

Questions worth answering:
- Which logging library is used, and where is it configured?
- What does each level mean here, in terms of who is expected to act on it?
- Which events must be logged?
- What must never be logged?
-->

(To be filled by the team)

---

## Log Levels

<!-- What debug / info / warn / error each mean in this project -->

(To be filled by the team)

---

## Structured Logging

<!-- Field names, formats, and correlation identifiers -->

(To be filled by the team)

---

## What to Log

<!-- The events that must leave a trace -->

(To be filled by the team)

---

## What NOT to Log

<!-- Secrets, credentials, personal data, and anything a support ticket should not contain -->

(To be filled by the team)
`
}

func backendQualityDoc() string {
	return `# Quality Guidelines

> The bar backend code is held to in this project.

---

## Overview

<!--
Describe this project's quality expectations.

Questions worth answering:
- Which patterns are banned, and what broke the last time one was used?
- Which lint and type rules are enforced in CI rather than by review?
- What testing is required before a change can land?
- What do reviewers look for first?
-->

(To be filled by the team)

---

## Forbidden Patterns

<!-- Patterns that must not be used, each with the reason it was banned -->

(To be filled by the team)

---

## Required Patterns

<!-- Patterns that must be used, even when a shorter alternative exists -->

(To be filled by the team)

---

## Testing Requirements

<!-- What must be covered, and at which level -->

(To be filled by the team)

---

## Code Review Checklist

<!-- What a reviewer checks before approving -->

(To be filled by the team)
`
}

// -----------------------------------------------------------------------------
// frontend
// -----------------------------------------------------------------------------

func frontendIndexDoc() string {
	return `# Frontend Development Guidelines

> How client-side code is written and organized in this project.

---

## Overview

Each file below covers one decision area. A file is only worth reading once it
states this project's real practice; the generic advice is already in the model's
training data, and the specifics are what it cannot guess.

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

---

` + fillInstructions()
}

func frontendDirectoryDoc() string {
	return `# Directory Structure

> Where frontend code lives in this project.

---

## Overview

<!--
Describe this project's frontend layout.

Questions worth answering:
- Where do components live, and what separates a component from a page?
- Are features grouped by route, by domain, or by type?
- Where do shared utilities go?
- Where do assets live, and how are they referenced?
-->

(To be filled by the team)

---

## Directory Layout

" + tick + "" + fence + " + tick + "
<!-- Replace with this project's real tree -->
src/
├── ...
└── ...
" + tick + "" + fence + " + tick + "

---

## Module Organization

<!-- How a new feature is laid out, from route to shared pieces -->

(To be filled by the team)

---

## Naming Conventions

<!-- File and folder naming rules -->

(To be filled by the team)

---

## Examples

<!-- Link to features that already look the way new ones should -->

(To be filled by the team)
`
}

func typeSafetyDoc() string {
	return `# Type Safety

> How types are written and trusted in this project.

---

## Overview

<!--
Describe this project's type conventions.

Questions worth answering:
- How much of the codebase is typed, and where does typing stop?
- Where do shared types live, as opposed to types local to one module?
- What validates untrusted input at runtime?
- When is inference preferred over an explicit annotation?
-->

(To be filled by the team)

---

## Type Organization

<!-- Where types are declared; what belongs in a shared module and what does not -->

(To be filled by the team)

---

## Validation

<!-- Runtime validation at the boundaries: API responses, form input, URL state -->

(To be filled by the team)

---

## Common Patterns

<!-- Generics, type guards, discriminated unions, and utilities the project relies on -->

(To be filled by the team)

---

## Forbidden Patterns

<!-- Escape hatches that must not appear, and the alternative to use instead -->

(To be filled by the team)
`
}

func hookDoc() string {
	return `# Hook Guidelines

> How reusable stateful logic is written in this project.

---

## Overview

<!--
Describe this project's hook conventions.

Questions worth answering:
- Which custom hooks already exist, and what do they own?
- How is data fetching done, and what happens on error or refetch?
- What separates a hook from a utility function?
- How is shared stateful logic kept out of components?
-->

(To be filled by the team)

---

## Custom Hook Patterns

<!-- How a hook is structured, and what it may and may not do -->

(To be filled by the team)

---

## Data Fetching

<!-- The fetching approach, caching, invalidation, and loading/error states -->

(To be filled by the team)

---

## Naming Conventions

<!-- Naming rules for hooks and for what they return -->

(To be filled by the team)

---

## Common Mistakes

<!-- Hook mistakes this team has already made -->

(To be filled by the team)
`
}

func componentDoc() string {
	return `# Component Guidelines

> How components are built in this project.

---

## Overview

<!--
Describe this project's component conventions.

Questions worth answering:
- What component patterns are used, and when is each appropriate?
- How are props shaped and named?
- How is composition done — children, slots, render props?
- Which accessibility requirements are non-negotiable?
-->

(To be filled by the team)

---

## Component Structure

<!-- The standard shape of a component file, top to bottom -->

(To be filled by the team)

---

## Props Conventions

<!-- How props are declared, typed, defaulted and documented -->

(To be filled by the team)

---

## Styling Patterns

<!-- Where styles live and how they are applied -->

(To be filled by the team)

---

## Accessibility

<!-- The rules this project enforces, and how they are verified -->

(To be filled by the team)

---

## Common Mistakes

<!-- Component mistakes this team has already made -->

(To be filled by the team)
`
}

func frontendQualityDoc() string {
	return `# Quality Guidelines

> The bar frontend code is held to in this project.

---

## Overview

<!--
Describe this project's quality expectations.

Questions worth answering:
- Which patterns are banned, and what broke the last time one was used?
- Which lint and type rules are enforced in CI rather than by review?
- What testing is required before a change can land?
- What do reviewers look for first?
-->

(To be filled by the team)

---

## Forbidden Patterns

<!-- Patterns that must not be used, each with the reason it was banned -->

(To be filled by the team)

---

## Required Patterns

<!-- Patterns that must be used, even when a shorter alternative exists -->

(To be filled by the team)

---

## Testing Requirements

<!-- What must be covered, and at which level -->

(To be filled by the team)

---

## Code Review Checklist

<!-- What a reviewer checks before approving -->

(To be filled by the team)
`
}

func stateManagementDoc() string {
	return `# State Management

> Where state lives in this project, and why.

---

## Overview

<!--
Describe this project's state conventions.

Questions worth answering:
- Which state solutions are in use, and for what kind of state?
- What decides whether state is local or shared?
- Is server data kept in the same place as UI state?
- How is derived state computed versus stored?
-->

(To be filled by the team)

---

## State Categories

<!-- Local, shared, server, and URL state: what falls into each -->

(To be filled by the team)

---

## When to Use Global State

<!-- The threshold for promoting state out of a component -->

(To be filled by the team)

---

## Server State

<!-- How remote data is cached, refreshed and invalidated -->

(To be filled by the team)

---

## Common Mistakes

<!-- State mistakes this team has already made -->

(To be filled by the team)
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

" + tick + "" + fence + " + tick + "bash
grep -rn "the_value_you_are_about_to_change" .
" + tick + "" + fence + " + tick + "

This one habit prevents most "forgot to update the other place" defects.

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

" + tick + "" + fence + " + tick + "bash
grep -rn "field_or_event_name" .
" + tick + "" + fence + " + tick + "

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

" + tick + "" + fence + " + tick + "bash
grep -rn "the_thing_you_are_about_to_write" .
" + tick + "" + fence + " + tick + "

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
| A UI pattern | The component directory, not a generic " + tick + ""utils/" + tick + " |

A shared helper in " + tick + ""utils/" + tick + " has no owner and no reason to exist, which is why
" + tick + ""utils/" + tick + " grows and nobody can say what may be deleted from it.

---

## Naming the Extraction

Name it after the rule it enforces, and say the rule in a comment. A function named
after the operation it performs (" + tick + ""processData" + tick + ") cannot be reused, because nobody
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
