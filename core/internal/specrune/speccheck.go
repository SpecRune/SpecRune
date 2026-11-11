package specrune

import (
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 规格引用校验（req:consistency#spec-ref-check）：规格文件里的路径引用、index 链接与锚点引用
// 一旦悬空，规格就从「权威」退化为「误导」。本文件只做存在性检查，不判断被引用内容的
// 语义是否过时（req:consistency#check-non-goals 非目标）。
//
// `spec/` 是单层规格树：根目录下的 `.md` 是行为权威（散文），`<layer>/` 子目录是实现约定
// （req:consistency#check-scope-classes）。锚点以 {#slug} 标记在契约块标题上，引用写作
// req:<file>#<slug>；带层前缀的历史写法 req:<layer>/<file>#<slug>（如
// req:backend/<file>#<slug>）在层目录里找不到文件时回退到根目录找同名文件。
// 扫描面覆盖 core/**/*.go 注释——那里也有活引用，同样会漂移（req:injection-chain#research-package-priority / req:mem-search-scoring#mem-search-scoring 曾长期无人校验而静默漂移，故须纳入扫描面）。
const (
	// RequirementsDirRel 是行为权威（散文）的仓库相对路径。单层化后散文文件住在 spec/ 根，
	// 但 spec/ 同时装着 backend/、guides/ 子目录，故权威落点仍是 spec/ 本身。
	RequirementsDirRel = ".specrune/spec"
	// DirRequirements 是无层前缀 token 的默认层。单层化后散文就在 spec/ 根，
	// 故默认层为空（直接命中 spec/<stem>.md），不再落到任何子目录名上。
	DirRequirements = ""
	// GoSourceRootRel 是 Go 注释扫描面的默认源码根（core/**/*.go，含 _test.go）。
	// 可被 .specrune/config.yaml 的 spec_check.source_roots 覆盖（req:consistency#check-scope-classes）；
	// 保留默认值是因为本仓库自己就是这个布局，未配置时行为不变。
	GoSourceRootRel = "core"
)

// gateExcludedTrees 是闸门显式排除的历史 / 运行期树（req:consistency#check-scope-classes）：
// 列在这里让「哪些树不扫」是可断言的事实，而不是隐含在遍历起点的副作用里。
var gateExcludedTrees = []string{
	".specrune/tasks",
	".specrune/sessions",
	".specrune/.state",
	".git",
}

// isGateExcluded 报告仓库相对路径是否落在显式排除的树内。
func isGateExcluded(rel string) bool {
	rel = filepath.ToSlash(rel)
	for _, tree := range gateExcludedTrees {
		if rel == tree || strings.HasPrefix(rel, tree+"/") {
			return true
		}
	}
	return false
}

// 引用问题类型（req:consistency#check-scope-classes）。
const (
	RefKindIndex  = "index-ref"  // index.md 指南表链接断链
	RefKindPath   = "path-ref"   // 正文路径引用无法解析
	RefKindAnchor = "anchor-ref" // req: 前缀标记解析不到存在的锚点
	// RefKindPathExample 是解析不出、但本来就不该解析的路径样 token：占位模式、机器本地路径、
	// Go 包路径、已核对过的行号锚点，以及尚未被创建的运行期产物目录（读 gitignore 规则判定，
	// 见 req:consistency#example-classification-exit-code 判据⑤）。默认只报计数，`--verbose` 逐条输出，但**不计入退出码**。
	RefKindPathExample = "path-example"
	// RefKindIndexOrphan 是本层 index.md 的文件清单未收录的本层规范文件：与引用存在性无关，
	// 是「规范存在但无人收录」的健康度信号。同属真错误，计退出码。
	RefKindIndexOrphan = "index-orphan"
	// RefKindAssertion 是契约块 ```assert 围栏里对代码事实的断言判假（req:spec-assertion#spec-assertion）。
	//
	// 这个常量名不得改成 RefKindPathExample：IsExampleRef 是退出码的唯一判据入口，断言判假是
	// 判定为假，不是「无法判定是不是路径引用」。套用豁免会让守护看起来在、实际退出 0。
	RefKindAssertion = "assertion"
	// RefKindAnchorDuplicate 是同一文件里同一个 `{#slug}` 被声明了两次（req:consistency#anchor-duplicate）。
	//
	// 重复声明**不**破坏解析——anchorTargetExists 命中第一个就返回 true，所以悬空类检查
	// 对它完全无感。它坏在别处：两份正文都在、引用方永远只看到其中一份、删掉哪一份都可能
	// 让另一个引用方的语义悄悄改变。真错误：它只会在合并/迁移时被写出来，没有合法场景。
	RefKindAnchorDuplicate = "anchor-duplicate"
	// RefKindRetiredBudget 是单文件里退役块占比超过阈值（req:spec-health#retired-budget）。
	//
	// **警告级，不计退出码**：刚退役一个大块是合法的瞬态，做成真错误会逼人「为了转绿而删正文」。
	// 这条只回答「这个文件的历史沉积是不是该清了」。
	RefKindRetiredBudget = "retired-budget"
	// RefKindLineAnchor 是反引号里 `*.go:N` 形态的裸行号引用（req:spec-assertion#spec-assertion-noline）。
	//
	// **警告级，不计退出码**：规则上线时存量可能还有残留，做成阻断会让门禁恒红；
	// 恒红的门禁训练所有人忽略它。它报的是「这条引用会用错的方式腐化」——
	// 行号偏一行、指到隔壁函数、指向已删符号都不会有任何输出。
	RefKindLineAnchor = "line-anchor"
)

// retiredBudgetPercent 是单文件退役块行数的容忍比例（req:spec-health#retired-budget）。
//
// 取 10%：实测当前全仓 0.6%，而清理前 consistency.md 曾到 17%。阈值要低于「已经明显发胖」
// 的位置、高于正常刚退役一个块的位置，10% 落在两者之间。
const retiredBudgetPercent = 10

// IsExampleRef 报告一条问题是否属于「示例」类别。它是退出码的唯一判据入口：
// CLI 只对真错误返回非零；示例默认只报计数，`--verbose` 逐条输出供审计。
//
// `retired-budget` 与 `line-anchor` 同 `path-example` 一样是**警告级**：默认只报计数、`--verbose` 逐条输出、都不计退出码。
// 但它们是不同的桶——示例说「解析不出是应该的」，预算说「这份文件该清了」，行号说
// 「这条引用的定位手段会静默腐化」。汇总行按 IsExampleRef 分桶，故这里三个都算进去；
// 断言判假、锚点重复是真错误，不算。
//
// 把警告级一律挂在这个入口上，而不是另开一个「警告」判断：CLI、闸门测试、审计脚本
// 都已经只认这一个函数，第二个入口迟早与它给出互相矛盾的结论。
func IsExampleRef(p RefProblem) bool {
	return p.Kind == RefKindPathExample || p.Kind == RefKindRetiredBudget || p.Kind == RefKindLineAnchor
}

// RefProblem 是一条悬空引用。Line 为 1 基行号，0 表示无法定位到行
// （如 index 级引用由解析器聚合、req: 校验的全局警告）。
type RefProblem struct {
	SpecPath string `json:"specPath"`
	Line     int    `json:"line"`
	Kind     string `json:"kind"`
	Ref      string `json:"ref"`
	Message  string `json:"message"`
	// Prose 标记该条来自 markdown 链接检查（`[text](target)`，非反引号 token）。
	// 这类 Ref 按链接所在文件目录解析，而 specfix 的改写基准是仓库根——基准错位
	// 会让「已修」写进报告、复检仍红，故 specfix 对 Prose 条目只报告不修。
	Prose bool `json:"prose,omitempty"`
}

// CheckOutput 是 `specs --check --json` 的输出契约（req:consistency#check-command-surface）。
type CheckOutput struct {
	Problems []RefProblem `json:"problems"`
	// AssertionCount 是规格树里的断言总数（req:spec-assertion#spec-assertion-reporting），供审计
	// 「断言被批量删除以消除红」读分母。加字段而非改结构：既有消费者逐字段读，加键向后兼容。
	AssertionCount int `json:"assertionCount"`
	// Tree 是规格树体积基线（req:spec-health#spec-tree-baseline），始终出现，
	// 让「spec 有没有变胖」有一个可 diff 的数字，而不是每次临时写脚本去数。
	Tree TreeStats `json:"tree"`
}

// TreeStats 是规格树体积基线（req:spec-health#spec-tree-baseline）。
//
// 只报告，不设闸门：体积该多大取决于项目，工具能提供的是**可比较的数字**。
type TreeStats struct {
	Files        int `json:"files"`
	Bytes        int `json:"bytes"`
	Lines        int `json:"lines"`
	RetiredLines int `json:"retiredLines"`
	// Largest / LargestBytes 是最大的那份规格——单文件超注入预算时它就是原因。
	Largest      string `json:"largest"`
	LargestBytes int    `json:"largestBytes"`
}

var (
	// 显式机器可读标记：req: 前缀 + <file>#<slug>（可跨层写 <layer>/<file>#<slug>）
	reqMarkerRe = regexp.MustCompile(`req:([A-Za-z0-9._/-]+)#([a-z0-9-]+)`)
	// 反引号包裹的行内代码 token
	backtickRe = regexp.MustCompile("`([^`\n]+)`")
	// 行内 markdown 链接目标（不含空格的括号目标）。含空格的目标只认尖括号形态 `<my file.md>`，
	// 无尖括号的仍按空格截断；标题式链接的标题由捕获组整体排除。
	inlineLinkRe = regexp.MustCompile(`\]\((<[^)>]+>|[^)\s]+)(?:\s+"[^"]*")?\)`)
	// 散文文件的 markdown 链接（含可选标题）。散文豁免反引号 token 的 path-ref 检查，
	// 但 `[text](rel-path)` 是明确引用意图，不在豁免之列（req:consistency#spec-ref-check）。
	proseLinkRe = regexp.MustCompile(`\[[^\]]*\]\((<[^)>]+>|[^)\s]+)(?:\s+"[^"]*")?\)`)
	// 域名风格的首段（golang.org/x/sys 是模块路径不是文件）。
	//
	// 要求后面必有 `/`：写成 `(/|$)` 会让 `prd.md` / `index.md` / `task.json` 被当成裸域名跳过
	// （`prd` 匹配首段、`md` 匹配 `[a-z]{2,}`、行尾匹配 `$`），`specBareExt` 那道门因此对任何
	// 正常裸文件名都不可达。
	// 要求 `/` 不会把裸域名变成误报：无 `/` 的 token 要过 `specBareExt`，`.org` / `.com` 不在
	// 文档后缀表内，仍被滤掉；而 `.md` 这类真后缀本就该走检查。
	domainLeadRe = regexp.MustCompile(`(?i)^[a-z0-9-]+\.[a-z]{2,}/`)
	// Go 标识符：判定「这是一个包名而不是一个文件名片段」
	goIdentRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// 环境变量前缀（$XDG_DATA_HOME、%APPDATA%）：机器本地路径的起点
	envLeadRe = regexp.MustCompile(`^(\$[A-Za-z_][A-Za-z0-9_]*|%[A-Za-z_][A-Za-z0-9_]*%)`)
	// 行号锚点后缀：`file.go:12`、`file.go:139/152/168`、`a.go:10-12`。
	// 只认**纯数字与分隔符**，所以 `C:/x`（Windows 盘符）不命中。
	lineAnchorRe = regexp.MustCompile(`^\d+(?:[/-]\d+)*$`)
	// 标题行上的锚点声明 `{#slug}`，供重复声明检测逐行抽取。
	headingAnchorRe = regexp.MustCompile(`\{#([a-z0-9-]+)\}`)
	// 反引号 token 里的 `<file>:<行号锚>` 形态：path 段不含空白、反引号与括号，行号锚
	// 沿用 lineAnchorRe 的口径（N / N-M / N/M）。path 段不再限定 `.go`——行号是唯一
	// 没有机制守护的代码事实形态，语言无关化后 TS/Python/Markdown 的行号引用同样报警。
	// 放开后的误报风险由 isLineAnchorPath 承接（端口与纯数字冒号对，见该函数注释）。
	bareLineAnchorRe = regexp.MustCompile(`^(.+):(\d+(?:[/-]\d+)*)$`)
)

// isLineAnchorPath 判定 line-anchor 的 path 段是否像文件路径。
//
// 正则放开成「任意 token + 数字」后，`localhost:8080`、`redis:6379`、`127.0.0.1:5432`
// 与 `file.go:12` 结构上完全同构，全都会命中。判据是 path 段必须先像路径：
//   - 带 `/`：形如 `cmd/server/main.ts:42` 的相对路径引用；
//   - 或带 specKnownExt 里的已知扩展名：裸 `main.go:3`、`run.py:10-12`。
//
// 不另造后缀清单：specKnownExt 已经是「哪些扩展名值得当文件看」的既有口径，
// 第二份清单迟早与它给出互相矛盾的结论。
// 端口误报因此被挡住：`localhost` / `redis` / `127.0.0.1` 既不含 `/` 也没有已知扩展名。
func isLineAnchorPath(path string) bool {
	if strings.Contains(path, "/") {
		return true
	}
	return specKnownExt[strings.ToLower(filepath.Ext(path))]
}

// goStdlibTop 是 Go 标准库的一级包名。
//
// 刻意不含 internal：本仓的 core/internal/ 就在这个名上，把它算成标准库会让
// internal/daemon 这类真陈旧引用被归成示例放过。分类规则宁可漏判也不能吞掉真错误。
var goStdlibTop = map[string]bool{
	"archive": true, "bufio": true, "builtin": true, "bytes": true,
	"cmp": true, "cmplx": true, "compress": true, "container": true,
	"context": true, "crypto": true, "database": true, "debug": true,
	"embed": true, "encoding": true, "errors": true, "expvar": true,
	"flag": true, "fmt": true, "go": true, "hash": true, "html": true,
	"image": true, "index": true, "io": true, "iter": true, "log": true,
	"maps": true, "math": true, "mime": true, "net": true, "os": true,
	"path": true, "plugin": true, "reflect": true, "regexp": true,
	"runtime": true, "slices": true, "sort": true, "strconv": true,
	"strings": true, "sync": true, "syscall": true, "testing": true,
	"text": true, "time": true, "unicode": true, "unique": true,
	"unsafe": true, "weak": true,
}

// specKnownExt 全后缀集：带 / 的路径 token 只要在集合内就值得检查。
var specKnownExt = map[string]bool{
	".md": true, ".go": true, ".ts": true, ".tsx": true, ".js": true, ".mjs": true,
	".json": true, ".jsonl": true, ".yaml": true, ".yml": true, ".sql": true,
	".mod": true, ".html": true, ".py": true,
}

// specBareExt 裸文件名（不带 /）的白名单后缀。裸 .go/.ts 文件名（如 main_test.go）
// 在正文里多为举例而非引用，解析基准链也覆盖不到深层目录，放进去只会制造误报——
// 检查器每多一个误报，用户就少一分对悬空报告的信任。
var specBareExt = map[string]bool{
	".md": true, ".yaml": true, ".yml": true, ".json": true, ".jsonl": true,
}

// CheckSpecRefs 校验 .specrune/spec/ 下所有规格文件内的引用，返回悬空清单。
// 顺序稳定（按规格路径、行号），保证两次运行输出可 diff。
func CheckSpecRefs(repoRoot string) ([]RefProblem, error) {
	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return nil, err
	}
	specs := ListSpecs(repoRoot, cfg, "")

	// gitignore 判定器只读忽略规则、不看被引用文件，整轮只建一次即可
	// （req:consistency#example-classification-exit-code 判据⑤）。
	ignore := newGitIgnoreChecker(repoRoot)

	// 非 nil 初始化：req:consistency#check-command-surface 契约要求无问题时输出空数组，而非 null。
	problems := []RefProblem{}
	for _, sf := range specs {
		// 显式排除的历史 / 运行期树（req:consistency#check-scope-classes）：ListSpecs 只走
		// .specrune/spec/**，这些树当前进不来，跳过写在这里是为了让排除成为可断言的事实。
		if isGateExcluded(sf.Path) {
			continue
		}
		// index-ref：指南表是「这个层有哪些规范」的权威清单，断链直接让清单失真。
		missingIndex := map[string]bool{}
		for _, ref := range sf.IndexRefs {
			// 键与正文扫描（下方 missingIndex 查表）统一到绝对路径量纲，否则键永不相等、
			// 去重不生效。ref 按仓库根解析，故键 = 仓库根 join ref。
			abs := filepath.Join(repoRoot, filepath.FromSlash(ref))
			if pathExists(abs) {
				continue
			}
			missingIndex[filepath.Clean(abs)] = true
			problems = append(problems, RefProblem{
				SpecPath: sf.Path, Kind: RefKindIndex, Ref: ref,
				Message: "index 指向的文件不存在",
			})
		}

		specDir := filepath.Dir(sf.AbsPath)
		// **散文文件**不参与 path-ref 校验：反引号 token 多是描述性引用与
		// req:consistency#example-classification-exit-code 的反例（`archive/2099-99/` 之类故意不存在的示例），
		// 打开只会制造误报。锚点（req:）与 index 仍全量校验（req:consistency#check-scope-classes）。
		//
		// 判据曾是「路径含 `/requirements/`」。两层合并成单层后散文文件搬到了 spec 根目录，
		// 按目录判据会整层失去豁免（实测打开即报 165 条真错误、逐类核对真错误 0 条）。判据改为
		// **文件形态**：散文是单层根目录下的 `spec/<file>.md`，实现规范带一层子目录
		// （`spec/<layer>/<file>.md`）。目录结构变了判据不该跟着失效。
		proseLayer := isRootProse(sf.Path)
		// 围栏里是引用的原文示例，不是活引用：围栏行与围栏内的行**整行跳过**——不做
		// 反引号剥离、不查 token、不查链接、不查 req 锚点。三个检查面同用一个状态机
		//（req:consistency#check-scope-classes）；先剥反引号再判围栏会把围栏行自己剥坏。
		fencedLines(sf.Content, func(lineNo int, line string) {
			if !proseLayer {
				for _, tok := range pathTokensInLine(line) {
					// index 表里已报告过的断链，正文扫描不重复报
					if missingIndex[filepath.Clean(filepath.Join(specDir, filepath.FromSlash(tok)))] {
						continue
					}
					if resolveSpecRef(repoRoot, specDir, tok) {
						continue
					}
					// 解析不出不等于写错了：占位模式、机器本地路径、Go 包路径、已核对过的行号锚点
					// 解析不出是应该的。归成 path-example 继续报告（默认计数，`--verbose` 逐条），但退出码只由
					// path-ref / index-ref / anchor-ref 决定（req:consistency#example-classification-exit-code）。
					if reason, ok := pathExampleReason(repoRoot, specDir, tok, ignore); ok {
						problems = append(problems, RefProblem{
							SpecPath: sf.Path, Line: lineNo, Kind: RefKindPathExample, Ref: tok,
							Message: reason,
						})
						continue
					}
					problems = append(problems, RefProblem{
						SpecPath: sf.Path, Line: lineNo, Kind: RefKindPath, Ref: tok,
						Message: "引用的路径不存在",
					})
				}
			}
			// markdown 链接照查：豁免只针对反引号 token（描述性引用与故意
			// 不存在的示例太多），`[text](rel-path)` 是明确引用意图，目标不存在就是真悬空。
			// 覆盖面与口径（req:consistency#check-scope-classes）：
			//   - 围栏外的行才查，且剥掉行内反引号 `...` 段里的链接——两者都是写法示例；
			//   - 目标先剥 `?query` 再剥 `#fragment`，剥完为空才跳过——`?raw=1` 剥完是空串，
			//     `a.md?raw=1#frag` 剥完是 `a.md`；`?` 在前时整个 query（含其中的 `#`）
			//     由第一个 Cut("?") 一并丢弃，第二个 Cut 在这条分支不起作用；
			//   - index 表已报过的断链不重复报（missingIndex，同一去重约定）；
			//   - 先按链接所在文件目录解析——散文住在 spec/ 根，作者写链接时天然以
			//     本文件为基准；未命中才回退反引号 token 的五段基准链（见下方 F8）；
			//   - 散文全查；子目录文件只查含 `..` 的链接，不含 `..` 的目标已被
			//     pathTokensInLine 的行内链接 token 检查覆盖（此处再查会双报），
			//     而 `..` 被 pathLikeToken 显式排除——index 也不例外：它的 token 检查
			//     同样跳过 `..`，按 `!IsIndex` 排除会让子目录 index 的 `..` 链接整条无守护，
			//     所以这里不再按 IsIndex 排除，覆盖面交给内层的 `..` 过滤。
			{
				// 剥行内反引号段：换成空反引号对 `` 占位，避免两侧文本粘连拼出新链接形态。
				stripped := backtickRe.ReplaceAllString(line, "``")
				for _, m := range proseLinkRe.FindAllStringSubmatch(stripped, -1) {
					// 尖括号只是允许空格的定界符，剥掉后照查；剥完仍含 `<` `>` 的是占位目标。
					target := strings.TrimSuffix(strings.TrimPrefix(m[1], "<"), ">")
					if proseLinkSkippable(target) {
						continue
					}
					target, _, _ = strings.Cut(target, "?")
					target, _, _ = strings.Cut(target, "#")
					if target == "" {
						continue
					}
					if !proseLayer && !strings.Contains(target, "..") {
						continue
					}
					abs := filepath.Clean(filepath.Join(specDir, filepath.FromSlash(target)))
					if missingIndex[abs] {
						continue
					}
					if pathExists(abs) {
						continue
					}
					// 链接所在目录未命中时回退反引号 token 的基准链（review F8）：散文里
					// `[x](start.md)` 这类按惯例写的裸文件名，目标概念上在别处，单靠文件
					// 目录会误报；同一张 path-ref 契约下两种写法不该一个能解析一个不能。
					if resolveSpecRef(repoRoot, specDir, target) {
						continue
					}
					problems = append(problems, RefProblem{
						SpecPath: sf.Path, Line: lineNo, Kind: RefKindPath, Ref: target,
						Prose:   true,
						Message: "markdown 链接目标不存在",
					})
				}
			}
			for _, m := range reqMarkerRe.FindAllStringSubmatch(line, -1) {
				if anchorTargetExists(repoRoot, m[1]+"#"+m[2]) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: sf.Path, Line: lineNo, Kind: RefKindAnchor, Ref: "req:" + m[1] + "#" + m[2],
					Message: "req: 标记指向的锚点不存在",
				})
			}
		})
	}

	// Go 源码注释扫描：活引用面不止 .specrune/spec/**。
	problems = append(problems, checkGoSourceAnchors(repoRoot, cfg)...)

	// 孤儿规范文件：本层 index.md 的文件清单没收录的本层 .md（req:consistency#index-orphan）。
	problems = append(problems, checkIndexOrphans(specs)...)

	// 锚点重复声明（req:consistency#anchor-duplicate）：同一文件里同一个 `{#slug}` 写了两遍。
	problems = append(problems, checkDuplicateAnchors(specs)...)

	// 退役块体积预算（req:spec-health#retired-budget）：警告级，IsExampleRef 需同时认它。
	problems = append(problems, checkRetiredBudget(specs)...)

	// 规格断言（req:spec-assertion#spec-assertion）：判定规格对代码的声称而非引用存在性。
	// 独立一趟；断言判假是新 kind，IsExampleRef 不豁免它，退出码逻辑不变。
	assertProblems, _ := collectAssertions(repoRoot, specs)
	problems = append(problems, assertProblems...)

	// 裸行号引用（req:spec-assertion#spec-assertion-noline）：警告级，IsExampleRef 需认它。
	problems = append(problems, checkLineAnchors(specs)...)

	sort.Slice(problems, func(i, j int) bool {
		if problems[i].SpecPath != problems[j].SpecPath {
			return problems[i].SpecPath < problems[j].SpecPath
		}
		return problems[i].Line < problems[j].Line
	})
	return problems, nil
}

// isRootProse 报告一份规范文件是否是**散文文件**：直接位于 `spec/` 根下的 `.md`。
//
// 两层合并后，行为契约与实现约定同住在 `spec/` 下，靠**目录深度**区分形态：
// 根目录里的是散文（行为契约），子目录里的是实现规范。散文层不查 path-ref
// （req:consistency#check-scope-classes 的裁决：打开即 150+ 条误报、真错误 0 条）。
func isRootProse(relPath string) bool {
	rel := filepath.ToSlash(relPath)
	prefix := DirWorkflow + "/" + DirSpec + "/"
	if !strings.HasPrefix(rel, prefix) {
		return false
	}
	return !strings.Contains(strings.TrimPrefix(rel, prefix), "/")
}

// proseLinkSkippable 报告 markdown 链接目标是否可跳过存在性检查。
//
// 跳过的都不是「指到仓库内某文件」的引用意图：
//   - 外链（http://、https://、mailto: 及任意 scheme://）；
//   - 协议相对（`//host/a.md`）与绝对路径（`/etc/hosts`）：不相对本文件目录；
//   - 纯锚点（#slug）与纯查询串（?raw=1）：指向本文档自身，由调用方剥掉后判空；
//   - 含 `<` `>` 的占位目标（`archive/<YYYY-MM>/`）：模板不是引用；
//   - `req:` 锚点引用：req:<file>#<slug> 由 reqMarkerRe 全量校验，这里查会重复报。
func proseLinkSkippable(target string) bool {
	lower := strings.ToLower(target)
	if strings.Contains(lower, "://") || strings.HasPrefix(lower, "mailto:") {
		return true
	}
	if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "#") ||
		strings.HasPrefix(target, "?") || strings.HasPrefix(target, "req:") {
		return true
	}
	return strings.ContainsAny(target, "<>")
}

// anchorTargetExists 报告 <file>#<slug> 目标是否存在。
//
// 单层规格树下的解析顺序：
//   - 裸 `<file>#<slug>`（今天推荐的写法）→ `spec/<file>.md`
//   - 带层前缀 `<layer>/<file>#<slug>`（历史写法，如 `backend/<file>`）→ 先 `spec/<layer>/<file>.md`，
//     找不到再回退 `spec/<file>.md`。两层并列时这些文件住在 `backend/` 里，合并成单层后
//     其中散文升到了根目录，回退让老引用不必整仓改写。
//   - 同名不同义的两个文件（`injection-chain` 是行为契约、`injection-chain-impl` 是实现）：
//     带层前缀的引用如果在指定层里没命中，**优先在子目录里找那个锚点真正所在的文件**，
//     再退回根目录。否则「`backend/injection-chain` 指向实现」这条历史意图会被同名散文抢走。
func anchorTargetExists(repoRoot, val string) bool {
	file, slug, ok := strings.Cut(val, "#")
	if !ok || file == "" || slug == "" {
		return false
	}
	// 防御：token 前缀来自规格正文，拒绝空段与 `..` 段，杜绝借路径穿越逃出规格树。
	if strings.Contains(file, "..") {
		return false
	}
	root := filepath.Join(repoRoot, DirWorkflow, DirSpec)
	base := filepath.Base(file)
	var cands []string
	if before, _, ok := strings.Cut(file, "/"); ok {
		layer := before
		cands = append(cands, filepath.Join(root, filepath.FromSlash(file)+".md"))
		// 同层里名字带后缀的实现文件（`<stem>-impl.md`）优先于根目录的同名散文。
		if stem := strings.TrimSuffix(base, ".md"); stem != "" {
			if matches, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(layer), stem+"-*.md")); len(matches) > 0 {
				sort.Strings(matches)
				cands = append(cands, matches...)
			}
		}
	}
	cands = append(cands, filepath.Join(root, filepath.FromSlash(base)+".md"))

	for _, cand := range cands {
		if raw, err := os.ReadFile(cand); err == nil {
			if fileHasAnchor(raw, slug) {
				return true
			}
		}
	}
	return false
}

// fileHasAnchor 报告 raw 里是否有标题行挂着 slug 锚点。
// 锚点只认标题行上的标记：散文里的 `{#slug}`（示例、说明）不是锚点，否则指向它的
// 引用会因目标文件正文提到过这个字面量而被误判为可解析。
// 代码围栏内的伪标题同理不算（那是待复制的模板，不是本文的契约节）。
func fileHasAnchor(raw []byte, slug string) bool {
	found := false
	fencedLines(string(raw), func(_ int, rawLine string) {
		if found {
			return
		}
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "## ") && !strings.HasPrefix(line, "### ") && !strings.HasPrefix(line, "#### ") {
			return
		}
		// 标题行可并列多个锚点（`### 已退役：X {#a} {#b}`），供墓碑块把多个退役 slug
		// 收进同一行——一个 slug 一个标题时，墓碑会把「删掉正文」省下的行又还回去。
		if hasAnchorMarker(line, slug) {
			found = true
		}
	})
	return found
}

// anchorMarkerExists 报告 line 上是否挂着 slug 这个锚点标记 `{#slug}`。
//
// 只认**完整 token**（前后是空白或行首尾）：散文里提到 `{#a}-{#b}` 这类字面量不是锚点。
// 抽成独立函数是为了让「一个标题行挂多个锚点」与「散文提及」两个判据共用同一段规则，
// 而不是各自写一遍前缀/后缀判断——它们曾经不一致（只判 HasSuffix），并列锚点因此全部判悬空。
func hasAnchorMarker(line, slug string) bool {
	marker := "{#" + slug + "}"
	idx := strings.Index(line, marker)
	for idx >= 0 {
		before := idx == 0 || line[idx-1] == ' ' || line[idx-1] == '\t'
		end := idx + len(marker)
		after := end == len(line) || line[end] == ' ' || line[end] == '\t'
		if before && after {
			return true
		}
		next := strings.Index(line[idx+1:], marker)
		if next < 0 {
			return false
		}
		idx += 1 + next
	}
	return false
}

// checkGoSourceAnchors 扫各源码根下 *.go（含 _test.go）注释里的 req: 前缀标记。
//
// 用 go/scanner 抽取注释，而不是逐行嗅探 `//`：整行注释、行尾注释与块注释一视同仁；
// 字符串 / 字符 / 原始字符串字面量里的 `req:` 是夹具数据，不是活引用——扫描器按 Go 词法
// 天然跳过它们。逐行切 `//` 做不到：它会把 `http://` 当注释，也无法区分注释与字符串。
//
// 扫描面来自 config 的 spec_check.source_roots（默认 core）：非 Go 项目可能没有 core/，
// 目录不存在时静默跳过——该检查对这个项目不适用，不是错误。
func checkGoSourceAnchors(repoRoot string, cfg *Config) []RefProblem {
	var problems []RefProblem
	for _, root := range cfg.SpecCheckSourceRoots() {
		problems = append(problems, checkGoSourceAnchorsInRoot(repoRoot, root)...)
	}
	return problems
}

// checkGoSourceAnchorsInRoot 扫单个源码根（仓库相对路径）下的 Go 注释。
// 根不存在或读不了时返回空——扫描面缺失不是规格腐化。
func checkGoSourceAnchorsInRoot(repoRoot, sourceRoot string) []RefProblem {
	var problems []RefProblem
	_ = filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(sourceRoot)), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(repoRoot, path)
		if d.IsDir() {
			if isGateExcluded(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel = filepath.ToSlash(rel)
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		for _, c := range goCommentsInFile(raw) {
			for _, m := range reqMarkerRe.FindAllStringSubmatchIndex(c.Text, -1) {
				file, slug := c.Text[m[2]:m[3]], c.Text[m[4]:m[5]]
				if anchorTargetExists(repoRoot, file+"#"+slug) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: rel,
					// 块注释可跨行：命中处相对注释起点的换行数换成绝对行号。
					Line:    c.Line + strings.Count(c.Text[:m[0]], "\n"),
					Kind:    RefKindAnchor,
					Ref:     "req:" + file + "#" + slug,
					Message: "req: 标记指向的锚点不存在",
				})
			}
		}
		return nil
	})
	return problems
}

// goComment 是一段注释：起始行（1 基）与正文（含 `//` 或 `/* */` 定界符）。
type goComment struct {
	Line int
	Text string
}

// goCommentsInFile 返回 raw 里全部注释。
//
// 用 go/scanner（ScanComments 模式）而不是正则匹配 `//`：扫描器按 Go 词法区分注释与
// 字符串字面量，字符串里的 `req:` 因此不会混进活引用面。
// 错误处理器传 nil——坏文件不该让整轮检查失败。
func goCommentsInFile(raw []byte) []goComment {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(raw))
	var s scanner.Scanner
	s.Init(file, raw, nil, scanner.ScanComments)
	var out []goComment
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.COMMENT {
			continue
		}
		out = append(out, goComment{Line: fset.Position(pos).Line, Text: lit})
	}
	return out
}

// checkIndexOrphans 报告「本层 index.md 的文件清单未收录的本层规范文件」。
//
// 判据只认**直接子 `.md`** 与**已解析出清单**的 index，两条都是防误报的承重墙：
//   - 直接子文件：子目录里的文件不属于本层清单的收录范围，递归扫会把它们全部误报成孤儿；
//   - 有清单才判：`IndexRefs` 为空说明这份 index 没有可对的权威清单（如
//     `guides/index.md` 的标题不在识别表），跳过而不是乱猜。
func checkIndexOrphans(specs []SpecFile) []RefProblem {
	problems := []RefProblem{}
	// IndexRefs 与候选文件都归一成「POSIX 清理形态」再比，跨平台一致。
	norm := func(p string) string {
		return filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
	}
	for _, sf := range specs {
		if !sf.IsIndex || len(sf.IndexRefs) == 0 {
			continue
		}
		entries, err := os.ReadDir(filepath.Dir(sf.AbsPath))
		if err != nil {
			continue
		}
		listed := make(map[string]bool, len(sf.IndexRefs))
		for _, ref := range sf.IndexRefs {
			listed[norm(ref)] = true
		}
		indexDir := filepath.Dir(sf.Path)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == FileRepoIndex {
				continue
			}
			rel := norm(filepath.Join(indexDir, e.Name()))
			if listed[rel] {
				continue
			}
			problems = append(problems, RefProblem{
				SpecPath: sf.Path, Kind: RefKindIndexOrphan, Ref: rel,
				Message: "规范文件未被本层 index.md 的文件清单收录",
			})
		}
	}
	return problems
}

// checkDuplicateAnchors 报告同一文件里被声明了两次以上的锚点（req:consistency#anchor-duplicate）。
//
// 判据只认**标题行**上的 `{#slug}`，与 anchorTargetExists 同源——散文里提到的字面量
// 不算锚点，重复提及也就不算重复声明。围栏内的伪标题同样跳过。
//
// 为什么它值得独立成一类真错误：重复声明不破坏解析（命中第一个就返回 true），悬空类
// 检查对它完全无感。两层合并那轮就在 engineering.md 里留下了两句逐字相同的墓碑，
// 两份正文并排放着，而当时所有检查全绿。这类错误只由「复制粘贴」产生，没有合法场景。
func checkDuplicateAnchors(specs []SpecFile) []RefProblem {
	problems := []RefProblem{}
	for _, sf := range specs {
		if isGateExcluded(sf.Path) {
			continue
		}
		seen := map[string]int{} // slug → 首次出现的行号
		fencedLines(sf.Content, func(i int, raw string) {
			line := strings.TrimSpace(strings.ReplaceAll(raw, "\r", ""))
			if !strings.HasPrefix(line, "## ") && !strings.HasPrefix(line, "### ") && !strings.HasPrefix(line, "#### ") {
				return
			}
			for _, m := range headingAnchorRe.FindAllStringSubmatch(line, -1) {
				slug := m[1]
				if first, ok := seen[slug]; ok {
					problems = append(problems, RefProblem{
						SpecPath: sf.Path, Line: i, Kind: RefKindAnchorDuplicate,
						Ref:     "{#" + slug + "}",
						Message: fmt.Sprintf("锚点重复声明：本文件第 %d 行已声明过同一个 slug", first),
					})
					continue
				}
				seen[slug] = i
			}
		})
	}
	return problems
}

// checkRetiredBudget 报告单文件里退役块行数占比超阈值的文件（req:spec-health#retired-budget）。
//
// 「退役块」= 一个 `#{2,4}` 标题到下一个同级/更高级标题之间，且满足下列任一条的区域：
//   - 块内有行以 `>` 开头并提到「已被」「墓碑」「已废弃」；
//   - 标题本身含「已废弃」「退役」「墓碑」。
//
// **只报不计退出码**：刚退役一个大块是合法瞬态，做成真错误会逼人为了转绿去删正文，
// 而那正是这条想防的反面。它只把「该清了」这个判断从「靠人偶尔想起来」变成每次都可见。
func checkRetiredBudget(specs []SpecFile) []RefProblem {
	problems := []RefProblem{}
	for _, sf := range specs {
		if isGateExcluded(sf.Path) {
			continue
		}
		lines := strings.Split(strings.ReplaceAll(sf.Content, "\r\n", "\n"), "\n")
		total := 0
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				total++
			}
		}
		if total == 0 {
			continue
		}
		retired, blocks := retiredBlockLines(lines)
		if retired == 0 {
			continue
		}
		pct := retired * 100 / total
		if pct < retiredBudgetPercent {
			continue
		}
		problems = append(problems, RefProblem{
			SpecPath: sf.Path, Line: 0, Kind: RefKindRetiredBudget, Ref: sf.Path,
			Message: fmt.Sprintf("退役块占 %d%%（%d/%d 行，%d 个块）超过 %d%%：历史沉积该清了",
				pct, retired, total, blocks, retiredBudgetPercent),
		})
	}
	return problems
}

// retiredBlockLines 数出一份文件里退役块占用的行数与块数。口径与 index.md 的
// 「墓碑压缩」约定一致：块内标记行或标题关键词命中即整块计入。
func retiredBlockLines(lines []string) (retiredLines, blockCount int) {
	type heading struct{ idx, level int }
	var heads []heading
	fencedLines(strings.Join(lines, "\n"), func(i int, raw string) {
		if level := headingLevel(strings.TrimSpace(raw)); level > 0 {
			heads = append(heads, heading{idx: i - 1, level: level})
		}
	})
	for k, h := range heads {
		end := len(lines) - 1
		for j := k + 1; j < len(heads); j++ {
			if heads[j].level <= h.level {
				end = heads[j].idx - 1
				break
			}
		}
		if isRetiredBlock(lines[h.idx : end+1]) {
			retiredLines += end - h.idx + 1
			blockCount++
		}
	}
	return retiredLines, blockCount
}

// isRetiredBlock 判定一个标题块是否是退役块。
//
// 判据刻意窄，只认两种形态：
//  1. **标题**含「已废弃 / 退役 / 墓碑」——整块就是退役台账；
//  2. 块内有一行以 `> 已被` 或 `> 墓碑` **开头**——取代声明与墓碑指路的标准写法。
//
// 不认 `> 已废弃`：那个词在活文档里也常用（「写侧已废弃…见 X」这种指路句、引用真实输出里
// 的「已废弃」字样），按行首匹配会把它所在的**整个现役块**判成退役块，体积虚高到 113 行。
// 2026-10-24 首版两个错都在这里：`strings.Contains` 误判 `index.md` 的「何时读」与
// `quality-guidelines.md` 的「自查命令」；`> 已废弃` 误判 `sessions-memory.md` 的
// 「逐会话权威记录」。**误报比漏报更贵**——它会让「该清了」这个信号直接失去可信度。
func isRetiredBlock(block []string) bool {
	if len(block) == 0 {
		return false
	}
	head := block[0]
	for _, kw := range []string{"已废弃", "退役", "墓碑"} {
		if strings.Contains(head, kw) {
			return true
		}
	}
	for _, line := range block[1:] {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, ">") {
			continue
		}
		t = strings.TrimSpace(strings.TrimLeft(t, ">"))
		t = strings.TrimPrefix(t, "**")
		for _, kw := range []string{"已被", "墓碑"} {
			if strings.HasPrefix(t, kw) {
				return true
			}
		}
	}
	return false
}

// fenceState 是围栏代码块的开合状态机，供检查器与各锚点判定**共用**。
//
// 旧实现每个消费者各写一份「行首是 ``` 或 ~~~ 就翻转」的布尔，四个同根 bug 随之各留一份：
// 带信息串的开栏形态在围栏内被当关闭、短于开栏的标记被当关闭、`~~~` 围栏里的 ``` 行假关闭、
// 缩进 4 格的缩进代码块被当成围栏。这里只有一份判定（req:consistency#check-scope-classes）：
//   - 定界符是 ``` 或 ~~~，前导缩进至多 3 空格（4 格是缩进代码块）；
//   - 开栏可带信息串；关闭必须同种字符、长度不短于开栏、标记后仅余空白（CommonMark）；
//   - 其余行一律是围栏内容。
//
// **已知缺口**：缩进 4 空格起的缩进代码块不在跳过范围，其中的链接会被当正文报
// （req:consistency#spec-ref-check 的已知限制已写明；本仓零实例，暂不加判定）。
//
// 调用方必须先判围栏行再判内容：围栏行整行跳过，围栏外的行才做反引号剥离之类的加工。
// 反过来做（先剥反引号）会把围栏行自己剥坏：行内代码 `x` 被剥成两个空反引号后行首不再是 ```。
type fenceState struct {
	char   byte
	length int
}

// fenceLine 报告 line 是否是一行围栏标记，并翻转状态。开栏与关闭都返回 true：
// 两者都是「这一行本身不算内容」。
func (f *fenceState) fenceLine(line string) bool {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	rest := line[indent:]
	if indent > 3 || rest == "" || (rest[0] != '`' && rest[0] != '~') {
		return false
	}
	ch := rest[0]
	n := 0
	for n < len(rest) && rest[n] == ch {
		n++
	}
	if f.length > 0 {
		// 围栏内：只有同字符且不短于开栏、后随仅空白的标记才是关闭。后者是 CommonMark 口径
		// ——关闭标记后不得有内容，所以 ```` ``` 尾注释 ```` 在围栏里仍是内容，不是关闭。
		if ch != f.char || n < f.length || strings.TrimSpace(rest[n:]) != "" {
			return false
		}
		*f = fenceState{}
		return true
	}
	// 反引号信息串不能含反引号（`` ```a`b `` 不是围栏，是行内代码）。波浪线没有信息串限制，
	// 改由长度下限挡：`~~删字~~` 这类散文段落以 ~~ 起头，只有 ``` ~~~ ``` 及以上才是围栏。
	if n < 3 || (ch == '`' && strings.Contains(rest[n:], "`")) {
		return false
	}
	*f = fenceState{char: ch, length: n}
	return true
}

// fencedLines 按围栏状态逐行回调：围栏行与围栏内的行都跳过，只把围栏外的行交给 fn。
func fencedLines(content string, fn func(lineNo int, line string)) {
	var f fenceState
	for i, line := range strings.Split(content, "\n") {
		if f.fenceLine(line) {
			continue
		}
		if f.length > 0 {
			continue
		}
		fn(i+1, line)
	}
}

// headingLevel 返回 markdown 标题层级（`## `..`#### `），非标题返回 0。
func headingLevel(line string) int {
	for n := 2; n <= 4; n++ {
		if strings.HasPrefix(line, strings.Repeat("#", n)+" ") {
			return n
		}
	}
	return 0
}

// RetiredBlockLines 数出一份规格正文里退役块占用的行数（req:spec-health#retired-budget）。
// 供外部（CLI 的体积基线、审计脚本）复用同一套口径，避免第二份「怎么算退役块」。
func RetiredBlockLines(content string) int {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	retired, _ := retiredBlockLines(lines)
	return retired
}

// checkLineAnchors 报告规格正文里反引号内的 `*.go:N` 裸行号引用
// （req:spec-assertion#spec-assertion-noline）。
//
// 为什么它值得一类独立的问题而不是并进 path-ref：path-ref 问的是「这个文件在不在」，
// `file.go:12` 的基路径通常存在，于是行号部分**从来没被任何人看过**——行号偏一行、
// 指到隔壁函数、指到已删的符号，全部静默通过。判据④甚至把它归成 path-example 明确放过。
// 这条不判断行号对不对（判断不出稳定意义），只报「这里用了行号」。
//
// 只扫反引号内：围栏里的代码片段是引用它的原文，逐行改它的行号没有意义，反而会把
// 一大片合法示例变成警告；正文反引号是规格自己的定位手段，正是要管的那一面。
//
// **警告级**：存量可能仍有残留，做成真错误会让门禁恒红，而恒红的门禁训练所有人忽略它。
func checkLineAnchors(specs []SpecFile) []RefProblem {
	problems := []RefProblem{}
	for _, sf := range specs {
		if isGateExcluded(sf.Path) {
			continue
		}
		fencedLines(sf.Content, func(i int, raw string) {
			line := strings.TrimSpace(raw)
			for _, m := range backtickRe.FindAllStringSubmatch(line, -1) {
				tok := strings.TrimSpace(m[1])
				// 先过 path 形态判据再报：正则放开成「任意 token + 数字」后，
				// `localhost:8080` 这类纯数字冒号对与行号引用同构，必须靠 isLineAnchorPath 挡住。
				base, _, ok := strings.Cut(tok, ":")
				if !ok || !isLineAnchorPath(base) {
					continue
				}
				if !bareLineAnchorRe.MatchString(tok) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: sf.Path, Line: i, Kind: RefKindLineAnchor, Ref: tok,
					Message: "裸行号引用：行号不是稳定的定位手段（改一行代码就会指错且没有任何输出），" +
						"请改为「文件 + 符号」——正文写符号名，需要机器判定时用 `has-symbol` 断言",
				})
			}
		})
	}
	return problems
}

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
		add(strings.TrimSuffix(strings.TrimPrefix(m[1], "<"), ">"))
	}
	return out
}

// pathLikeToken 判定 token 是否像仓库路径。规则从窄不从宽（req:consistency#check-scope-classes：宁漏报不误报）。
func pathLikeToken(tok string) bool {
	if len(tok) < 4 {
		return false
	}
	if strings.ContainsAny(tok, " \t{}*?\"'()`|") {
		return false
	}
	// 命令行开关与相对路径修饰不是引用；`+` 开头同理是 diff 行的装饰前缀。
	if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "+") || strings.Contains(tok, "..") || strings.Contains(tok, "=") {
		return false
	}
	lower := strings.ToLower(tok)
	if strings.Contains(lower, "://") || strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(tok, "#") {
		return false
	}
	// 含 `:` 但冒号后不是行号锚点形态的 token 不是文件路径（`position:absolute/z-index` 这类
	// CSS 属性值长得像路径）。行号锚点形态（`file.go:12`）放行——它引的是真文件，基路径交由
	// 判据④审计；`C:/x` 盘符同样落在此分支，仓库内引用从不带盘符。
	if i := strings.IndexByte(tok, ':'); i >= 0 && !lineAnchorRe.MatchString(tok[i+1:]) {
		return false
	}
	if strings.Contains(tok, "§") {
		return false
	}
	// 首段是域名的（golang.org/x/sys、modernc.org/sqlite）是模块路径，不是仓库内文件。
	if domainLeadRe.MatchString(tok) {
		return false
	}
	if strings.Contains(tok, "/") {
		return filepath.Ext(lower) == "" || specKnownExt[filepath.Ext(lower)]
	}
	// 不带 / 的裸文件名只认文档与配置后缀
	return specBareExt[filepath.Ext(lower)]
}

// pathExampleReason 判定一个解析不出的 token 是否属于「文档示例」（req:consistency#example-classification-exit-code），
// 第二项为 true 时，第一项是归为示例的具体理由——理由必须逐条可见，否则「已分类」会
// 退化成「不可审计的豁免」。
//
// 判据刻意很窄：反引号内形如路径的 token，只有结构上不可能是仓库内真实引用时才算示例。
// 宽规则（如「含 `<` 就放过」）会把真写错的 `archive/2099-99/` 一起放过，门禁就此失去价值。
// 五条判据各自给出可证伪的反例（TestPathExampleRuleIsNarrow 与
// TestRuntimeArtifactRuleIsNarrow 的反向验证）。
func pathExampleReason(repoRoot, specDir, tok string, ignore *gitIgnoreChecker) (string, bool) {
	// ① 占位标记：`<YYYY-MM>`、`<taskDir>`、`<主题>`。占位符一旦被替换成真实名字
	//    （`archive/2026-10/`），token 立刻不再命中本判据，重新回到真错误。
	if strings.ContainsAny(tok, "<>") {
		return "文档示例：含 <> 占位标记", true
	}
	// ② 机器本地路径：`~/.claude/...`、`$XDG_DATA_HOME/...`、`%APPDATA%\...`。
	//    判据是机器前缀而不是「看起来像用户目录」——后者会连带放过 `.specrune/config.yaml`
	//    这类真引用。
	if strings.HasPrefix(tok, "~/") || envLeadRe.MatchString(tok) {
		return "文档示例：机器本地路径", true
	}
	// ③ Go 包路径：`os/exec`、`x/sys`。三条附加条件缺一不可，否则 `internal/daemon`
	//    这类真陈旧引用会被吞掉：无文件扩展名、末段是合法 Go 标识符（`archive/2099-99/`
	//    的末段不是，据此回到真错误）、首段是标准库一级包名或 golang.org/x 简写。
	//    带尾斜杠的不走本判据：`archive/` 是仓库内目录形态的引用，走真错误。
	if !strings.HasSuffix(tok, "/") && filepath.Ext(tok) == "" {
		segs := strings.Split(tok, "/")
		last := segs[len(segs)-1]
		if len(segs) >= 2 && goIdentRe.MatchString(last) && (goStdlibTop[segs[0]] || segs[0] == "x") {
			return "文档示例：Go 包路径", true
		}
	}
	// ④ 行号锚点：`specrune/scaffold.go:139/152/168`。锚点形态让整条 token 不可解析，
	//    但基路径可解析就说明它引的是真文件——只是后面还挂着行号表。
	//    反例：基路径解析不出（`specrune/ghost.go:12`）仍是真错误。
	if base, _, ok := strings.Cut(tok, ":"); ok && lineAnchorRe.MatchString(tok[len(base)+1:]) {
		if resolveSpecRef(repoRoot, specDir, base) {
			return "行号锚点：基路径可解析", true
		}
	}
	// ⑤ 运行期产物目录引用：`.specrune/.state/`、`.specrune/.runtime/`。这些 token 描述的是
	//    「工具运行时写在哪」，形态合法、路径真实，只是尚未被创建——在只跑过注入的机器上
	//    它们存在，在新鲜 clone 上不存在。
	//    判据是「读出来的 gitignore 规则 + 当前磁盘上不存在」，两个条件缺一不可：
	//    缺「当前不存在」会放过 gitignored 但本该存在的路径（被误加进 .gitignore 的源文件、
	//    被删掉的 `.developer`）；缺 gitignore 读取则退化成硬编码 `.state` 字面量，以后新加的
	//    运行期目录会漏掉。
	//    只认目录型规则（尾斜杠）命中的路径：`.state/` 是整片运行时命名空间，而 `.developer`
	//    这类文件型规则圈的是单个文件，缺失时必须报真错误。
	if reason, ok := runtimeArtifactReason(repoRoot, specDir, tok, ignore); ok {
		return reason, true
	}
	return "", false
}

// runtimeArtifactReason 判定 token 是否是「gitignored 且当前不存在」的运行期产物引用。
//
// 必须按 resolveSpecRef 的基准链逐个试：规格作者写 `.state/` 时以 `.specrune/` 为基准，
// 写 `.specrune/.state/` 时以仓库根为基准。只试仓库根会漏掉前一种写法。
func runtimeArtifactReason(repoRoot, specDir, tok string, ignore *gitIgnoreChecker) (string, bool) {
	if ignore == nil {
		return "", false
	}
	// 「当前不存在」是整条基准链的合取，必须单独走一遍、不能提前返回：`.specrune/.state/`
	// 存在时，以 `.specrune/` 为基准的候选是 `.specrune/.specrune/.state`——它不存在又被
	// 无锚点的 `.state/` 规则圈住，合在一个循环里会把一个真实存在的目录引用误判成示例。
	bases := refBases(repoRoot, specDir)
	for _, base := range bases {
		if pathExists(filepath.Join(base, filepath.FromSlash(tok))) {
			return "", false
		}
	}
	// 目录型规则只圈目录：token 带尾斜杠才说明规格引的是目录本身；不带尾斜杠的同名项
	// 可能是文件，git 也不会拿目录型规则去圈它。
	dirShaped := strings.HasSuffix(tok, "/")
	for _, base := range bases {
		rel := repoRelative(repoRoot, filepath.Join(base, filepath.FromSlash(tok)))
		if rel == "" {
			continue
		}
		if v := ignore.match(rel, dirShaped); v.ignored && v.viaDir {
			return fmt.Sprintf("运行期产物：路径在 gitignore 内（%s:%d 规则 %s）且当前不存在",
				v.source, v.line, v.rule), true
		}
	}
	return "", false
}

// refBases 是 req:consistency#check-scope-classes 的解析基准链，**resolveSpecRef 与判据⑤共用同一份**。
//
// 「能否解析」与「是否被 gitignore 忽略」必须问同一批位置：写成两份时，
// 一份加了新基准而另一份没加，两者会对同一 token 给出互相矛盾的结论。
func refBases(repoRoot, specDir string) []string {
	return []string{
		specDir,
		repoRoot,
		filepath.Join(repoRoot, "core"),
		filepath.Join(repoRoot, "core", "internal"),
		filepath.Join(repoRoot, DirWorkflow),
	}
}

// resolveSpecRef 按 req:consistency#check-scope-classes 的基准链解析 token：
// 规格所在目录 → 仓库根 → core/ → core/internal/ → .specrune/。
// 规格作者的路径习惯是以 core/internal/ 为基准（如 ipc/frame.go），所以它必须是基准链的一员。
// 命中文件或目录都算存在。
func resolveSpecRef(repoRoot, specDir, tok string) bool {
	for _, base := range refBases(repoRoot, specDir) {
		if pathExists(filepath.Join(base, filepath.FromSlash(tok))) {
			return true
		}
	}
	// 任务工件（prd.md / implement.jsonl 等）按任务逐目录存在，静态解析只能确认
	// 「至少有一个任务里有它」。必须同时覆盖归档任务：活跃在 tasks/<任务>/，归档在
	// tasks/archive/<YYYY-MM>/<任务>/；只 glob 活跃那一层的话，活跃任务数为 0 的时段里
	// 全部任务工件引用都解析不了。
	if taskArtifactNames[tok] {
		tasksRoot := filepath.Join(repoRoot, DirWorkflow, DirTasks)
		patterns := []string{
			filepath.Join(tasksRoot, "*", tok),
			filepath.Join(tasksRoot, DirArchive, "*", "*", tok),
		}
		for _, pattern := range patterns {
			if hits, err := filepath.Glob(pattern); err == nil && len(hits) > 0 {
				return true
			}
		}
	}
	return false
}

// taskArtifactNames 是任务目录下的标准工件名，裸文件名引用按「任意任务中存在」解析。
// task.json 在其中：每个任务目录都有它，规格引用它的频次仅次于 prd.md，漏列会让这些
// 引用全部变真错误。
var taskArtifactNames = map[string]bool{
	"prd.md": true, "design.md": true, "implement.md": true,
	"implement.jsonl": true, "check.jsonl": true, "task.json": true,
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
