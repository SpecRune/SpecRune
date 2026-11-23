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
// pkgDir 是 monorepo 里的包目录（落在 `spec/<pkg>/` 下），单仓库为空。它只影响
// 正文里指回本层的那些路径：`req:` 与断言路径都从 `spec/` 根写起，落在
// `spec/<pkg>/` 下的模板若照抄单仓库写法，会被解析成一个不存在的文件。
//
// 层名不在该类型的集合里时返回 nil——这不是错误：调用方可能拿到了一个
// 历史遗留的层目录名。
func SpecDocsForLayer(t SpecProjectType, layer, pkgDir string) []SpecDoc {
	pkg := specRootRel(pkgDir)
	switch layer {
	case "backend":
		if NormalizedSpecType(t) == SpecTypeFrontend {
			return nil
		}
		return backendSpecDocs(pkg)
	case "frontend":
		if NormalizedSpecType(t) == SpecTypeBackend {
			return nil
		}
		return frontendSpecDocs(pkg)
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

// writeSpecDocs 铺一个规范根的层文档。
//
// pkgDir 为空表示单仓库（`spec/` 根），非空表示 monorepo 的 `spec/<pkg>/`。
func writeSpecDocs(t SpecProjectType, pkgDir string, write specWriter, mkdir specMkdir) error {
	base := DirWorkflow + "/" + DirSpec
	if pkgDir != "" {
		base += "/" + pkgDir
	}
	for _, layer := range SpecLayersForType(t) {
		docs := SpecDocsForLayer(t, layer, pkgDir)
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

// backendSpecDocs 只铺一份 index.md。
//
// 上游模板给每层铺六七个主题文件，正文是「(To be filled by the team)」。空节
// 不是中性的：它让读者以为规范已经完整，而内容为零——同一个仓库里边填边读的
// 结果是子代理把占位符当成项目事实。一份带形状说明和示例的 index 已经把
// 「该写什么、不该写什么」说到底，需要第二个文件时由填它的人自己判断。
func backendSpecDocs(pkg string) []SpecDoc {
	return []SpecDoc{
		{Rel: "index.md", Content: backendIndexDoc(pkg)},
	}
}

// frontendSpecDocs 同样只铺一份 index.md，理由见 backendSpecDocs。
func frontendSpecDocs(pkg string) []SpecDoc {
	return []SpecDoc{
		{Rel: "index.md", Content: frontendIndexDoc(pkg)},
	}
}

// specRootRel 把包目录拼成「相对 `spec/` 根」的前缀（`""` 或 `"api/"`）。
//
// 模板正文里的 `req:` 与断言路径都从这个根写起，所以返回的不是文件系统路径，
// 而是 `spec/` 内的相对引用。
func specRootRel(pkgDir string) string {
	pkgDir = strings.Trim(filepath.ToSlash(pkgDir), "/")
	if pkgDir == "" {
		return ""
	}
	return pkgDir + "/"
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
	return `## How to Fill This File

1. Write what this project **actually does**, not what it should do. Quote real
   code as the example.
2. Delete any section this project has no answer for, and delete the example
   block once you have replaced it. If an assertion below counts an anchor of a
   block you removed, delete that assertion with it: a leftover count fails
   ` + tick + `specs --check` + tick + ` forever. An empty heading with "To be filled" under it is worse
   than a missing one — it teaches every reader that the file is not maintained.
3. Point at the file that owns a fact and state the rule; never copy a signature,
   a field list, an error table or a count. Those are source facts with no gate
   behind them: they read fine long after they stopped being true.
4. State a number a machine can re-check (a limit, a default) in an assertion
   fence next to the prose, so drift fails ` + tick + `specrune specs --check` + tick + ` instead of
   reading like a fact.
5. Keep history out of the body: the file's **last** section may be ` + tick + `## 附录` + tick + ` (or ` + tick + `## Appendix` + tick + `);
   it is cut out on injection and left as a one-line pointer, so background and
   provenance stay in the file without costing every reader. Put the heading
   anywhere else and nothing is cut — the whole file is injected with a warning.
`
}

// -----------------------------------------------------------------------------
// backend
// -----------------------------------------------------------------------------

func backendIndexDoc(pkg string) string {
	return `# Backend Specs

> Only what the source cannot answer: why it is done this way, what is forbidden,
> and what breaks when a rule is crossed. Signatures, fields, env keys, error
> codes and counts are read from the code — copying them here only creates
> something that rots.

---

## Block shape

One constraint per heading; the heading ends in an anchor (` + tick + `{#slug}` + tick + `) so
` + tick + `req:<file>#<slug>` + tick + ` can point at it. Two parts only:

- **Trigger** — when the block applies.
- **Constraint** — what must hold, and what breaks when someone crosses it.

## Example: atomic write {#atomic-write}

**Trigger** any path that writes a spec file or a build artifact.

**Constraint**
- Write a sibling temp file and rename it into place; never overwrite in place.
  A failure halfway leaves half a file, and the reader cannot tell it from an old
  one — there is no error to observe afterwards.

## Example: no leftovers on failure {#no-leftovers}

**Trigger** any failure path of a writer.

**Constraint**
- Remove the temp file when the write fails. A leftover reads as corruption, and
  ` + "req:" + pkg + "backend/index#atomic-write" + ` is why the temp file exists at all.

## Sample assertion

A number a machine can re-check goes in an assert fence next to the prose, so
drift fails ` + tick + `specs --check` + tick + ` instead of reading like a fact:

` + fence + `assert
has-count ` + specFileRef(pkg, "backend") + ` {#no-leftovers} 2
` + fence + `

It counts non-overlapping occurrences of the literal in the target file. This
literal appears twice here — the heading above, and this line — which is why the
expected count is 2. Replace the path, the literal and the count with a fact this
project depends on, or delete the fence while there is no such fact.

## Files in this layer

One file until it stops fitting. Split after 16 KB, or when a second unrelated
subject shows up — and delete first: most of the time what goes is worth more
than what comes.

| File | Covers | Status |
|------|--------|--------|

---

` + fillInstructions()
}

func frontendIndexDoc(pkg string) string {
	return `# Frontend Specs

> Only what the source cannot answer: why it is done this way, what is forbidden,
> and what breaks when a rule is crossed. Props, types, hook signatures and state
> shapes are read from the code — copying them here only creates something that
> rots.

---

## Block shape

One constraint per heading; the heading ends in an anchor (` + tick + `{#slug}` + tick + `) so
` + tick + `req:<file>#<slug>` + tick + ` can point at it. Two parts only:

- **Trigger** — when the block applies.
- **Constraint** — what must hold, and what breaks when someone crosses it.

## Example: no fetching during render {#no-fetch-in-render}

**Trigger** any component that loads remote data.

**Constraint**
- Start the load in an effect or a route loader, never during render. A render-time
  fetch re-fires on every pass and turns a page into a request storm, with no error
  to point at.

## Example: failures are states, not throwaways {#error-is-state}

**Trigger** any component that renders a request.

**Constraint**
- Keep the error in state and render it; a caught-and-dropped error leaves a blank
  panel, and ` + "req:" + pkg + "frontend/index#no-fetch-in-render" + ` explains where the load lives.

## Sample assertion

A number a machine can re-check goes in an assert fence next to the prose, so
drift fails ` + tick + `specs --check` + tick + ` instead of reading like a fact:

` + fence + `assert
has-count ` + specFileRef(pkg, "frontend") + ` {#error-is-state} 2
` + fence + `

It counts non-overlapping occurrences of the literal in the target file. This
literal appears twice here — the heading above, and this line — which is why the
expected count is 2. Replace the path, the literal and the count with a fact this
project depends on, or delete the fence while there is no such fact.

## Files in this layer

One file until it stops fitting. Split after 16 KB, or when a second unrelated
subject shows up — and delete first: most of the time what goes is worth more
than what comes.

| File | Covers | Status |
|------|--------|--------|

---

` + fillInstructions()
}

// specFileRef 把「相对 `spec/` 根的层路径」拼成仓库根相对的规格文件路径。
//
// 断言与 `req:` 都按这个根写：落在 `spec/<pkg>/` 下的模板若照抄单仓库写法，
// 会被解析成一个不存在的文件。
func specFileRef(pkg, layer string) string {
	return DirWorkflow + "/" + DirSpec + "/" + pkg + layer + "/index.md"
}
