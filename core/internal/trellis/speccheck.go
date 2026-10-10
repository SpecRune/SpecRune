package trellis

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 规格引用校验（需求规格 §12）：规格文件里的路径引用、index 链接与锚点引用
// （§N 与 req: 前缀标记）一旦悬空，规格就从「权威」退化为「误导」。本文件只做
// 存在性检查，不判断被引用内容的语义是否过时（§12.4 非目标）。
//
// 行为权威层是 .specrune/spec/requirements/（§12.3）：锚点以 {#slug} 标记在契约
// 块标题上，旧 §N 引用经 requirements/anchors.json 双认解析（子①→子② 的临时别名
// 表）。扫描面覆盖 core/**/*.go 注释——此前只扫 .specrune/spec/**，Go 注释里的
// §57 / §50 长期无人校验，静默漂移了数个任务周期（R5 漂移根因）。
const (
	// RequirementsDirRel 是行为权威新层的仓库相对路径。
	RequirementsDirRel = ".specrune/spec/requirements"
	// DirRequirements 是层目录名（路径段级匹配用）。
	DirRequirements = "requirements"
	// AnchorsFileRel 是 §N → <file>#<slug> 的别名索引（子②移除）。
	AnchorsFileRel = ".specrune/spec/requirements/anchors.json"
	// GoSourceRootRel 是 Go 注释扫描面（core/**/*.go，含 _test.go）。
	GoSourceRootRel = "core"
)

// gateExcludedTrees 是闸门**显式排除**的历史 / 运行期树（§12.3，R8 历史冻结）。
// 扫描面写成 core/** 与 .specrune/spec/** 时它们本就不在内，清单在此是为了让
// 「哪些树不扫」成为可断言的事实，而不是隐含在遍历起点的副作用里。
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

// 引用问题类型（§12.3）。
const (
	RefKindIndex  = "index-ref"  // index.md 指南表链接断链
	RefKindPath   = "path-ref"   // 正文路径引用无法解析
	RefKindAnchor = "anchor-ref" // §N / req: 前缀解析不到存在的锚点
	// RefKindPathExample 是**解析不出、但本来就不该解析**的路径样 token：
	// 占位模式、机器本地路径、Go 包路径、已核对过的行号锚点，以及尚未被创建的
	// 运行期产物目录（读 gitignore 规则判定，见 §12.5 判据⑤）。它们照样逐条
	// 输出（分类而非隐藏，§12.5），但**不计入退出码**——退出码只由真错误决定。
	RefKindPathExample = "path-example"
)

// IsExampleRef 报告一条问题是否属于「示例」类别。它是退出码的唯一判据入口：
// CLI 只对真错误返回非零，示例继续出现在输出里供审计。
func IsExampleRef(p RefProblem) bool {
	return p.Kind == RefKindPathExample
}

// RefProblem 是一条悬空引用。Line 为 1 基行号，0 表示无法定位到行
// （如 index 级引用由解析器聚合、§N 校验的全局警告）。
type RefProblem struct {
	SpecPath string `json:"specPath"`
	Line     int    `json:"line"`
	Kind     string `json:"kind"`
	Ref      string `json:"ref"`
	Message  string `json:"message"`
}

// CheckOutput 是 `specs --check --json` 的输出契约（§12.2）。
type CheckOutput struct {
	Problems []RefProblem `json:"problems"`
}

var (
	// 行内 §N 锚点引用（含 §N.M 与 §4.3-1 / §6.1-10 这类小节内编号）
	anchorTokenRe = regexp.MustCompile(`§\s*(\d+(?:\.\d+)*(?:-\d+)?)`)
	// 显式机器可读标记：req: 前缀 + <file>#<slug>（可跨层写 <layer>/<file>#<slug>）
	reqMarkerRe = regexp.MustCompile(`req:([A-Za-z0-9._/-]+)#([a-z0-9-]+)`)
	// 反引号包裹的行内代码 token
	backtickRe = regexp.MustCompile("`([^`\n]+)`")
	// 行内 markdown 链接目标（不含空格的括号目标；空格目标是标题式链接，不查）
	inlineLinkRe = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	// 域名风格的首段（golang.org/x/sys 是模块路径不是文件）
	//
	// **要求后面必有 `/`**：这一条曾经写成 `(/|$)`，于是 `prd.md` / `index.md` /
	// `task.json` 全部被当成「裸域名」跳过——`prd` 匹配首段、`md` 匹配 `[a-z]{2,}`、
	// 行尾匹配 `$`。后果是 `specBareExt` 那道「裸文件名只认文档与配置后缀」的
	// 门对**任何正常裸文件名都不可达**，而 resolver 的任务工件解析 bug 就藏在这个
	// 盲点后面两个任务周期。
	//
	// 放行裸文件名不会把裸域名变成误报：无 `/` 的 token 要过 `specBareExt`，
	// `golang.org` / `example.com` 的后缀 `.org` / `.com` 都不在文档后缀表内，仍被
	// 滤掉；而 `.md` 这类真后缀本就该走检查（R6 的反向验证就是靠这一点）。
	domainLeadRe = regexp.MustCompile(`(?i)^[a-z0-9-]+\.[a-z]{2,}/`)
	// Go 标识符：判定「这是一个包名而不是一个文件名片段」
	goIdentRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// 环境变量前缀（$XDG_DATA_HOME、%APPDATA%）：机器本地路径的起点
	envLeadRe = regexp.MustCompile(`^(\$[A-Za-z_][A-Za-z0-9_]*|%[A-Za-z_][A-Za-z0-9_]*%)`)
	// 行号锚点后缀：`file.go:12`、`file.go:139/152/168`、`a.go:10-12`。
	// 只认**纯数字与分隔符**，所以 `C:/x`（Windows 盘符）不命中。
	lineAnchorRe = regexp.MustCompile(`^\d+(?:[/-]\d+)*$`)
)

// goStdlibTop 是 Go 标准库的一级包名。
//
// 刻意**不含 internal**：本仓的 `core/internal/` 就在这个名上，把它算成标准库
// 会让 `internal/daemon` 这类**真陈旧**引用被归成示例放过。分类规则宁可漏判
// 也不能吞掉真错误——这条判据与 skipRefs 的论证同源。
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

	// 别名表缺失时 § / req: 检查整体静默跳过（§12.3）：行为权威层是可选的本仓库
	// 约定，通用项目没有它，缺失不记 problem。
	anchors, anchorsExist := loadAnchors(repoRoot)

	// gitignore 判定器只读忽略规则、不看被引用文件，所以它可以整轮只建一次；
	// 每 token 重建会把同一批 .gitignore 反复读一遍（§12.5 判据⑤）。
	ignore := newGitIgnoreChecker(repoRoot)

	// 非 nil 初始化：§12.2 契约要求无问题时输出空数组，而非 null。
	problems := []RefProblem{}
	for _, sf := range specs {
		// 显式排除的历史 / 运行期树（§12.3，R8）：防御性——ListSpecs 只走
		// .specrune/spec/**，这些树当前进不来，跳过写在这里是为了让排除成为
		// 可断言的事实而非遍历起点的副作用。
		if isGateExcluded(sf.Path) {
			continue
		}
		// index-ref：指南表是「这个层有哪些规范」的权威清单（parseIndexRefs），
		// 断链直接让清单失真，优先级最高。
		missingIndex := map[string]bool{}
		for _, ref := range sf.IndexRefs {
			if pathExists(filepath.Join(repoRoot, filepath.FromSlash(ref))) {
				continue
			}
			missingIndex[filepath.Clean(filepath.FromSlash(ref))] = true
			problems = append(problems, RefProblem{
				SpecPath: sf.Path, Kind: RefKindIndex, Ref: ref,
				Message: "index 指向的文件不存在",
			})
		}

		specDir := filepath.Dir(sf.AbsPath)
		// decisions/ 分区对 path-ref **与 anchor-ref** 一并豁免（§44.4）。决策记录是从
		// 任务 design.md 逐字提取出来的**历史文档**：它引用当时的文件名、提到当时的
		// §N，都是事实陈述而不是对当下的断言。不豁免的结果是每归档一个任务就往这里
		// 永久加几条红——功能自己制造自己最该消灭的东西。
		//
		// 两条都豁免而不是只豁免 path-ref：抽取源 design.md 通篇 §N，而 §N 只追加不
		// 重排、要新写的那一节往往在归档之后才落笔。只豁免 path-ref，会让每条提到
		// 未来 §N 的决策记录变成永久红条。
		//
		// 豁免条件只是本文件路径里的 `/decisions/` 子串（段级匹配：`decisions.md` 与
		// `mydecisions/` 都不命中），**不放宽** pathLikeToken / resolveSpecRef 的判定
		// 规则——那会影响全部规范文件。
		skipRefs := strings.Contains("/"+filepath.ToSlash(sf.Path), "/"+specDecisionsDir+"/")
		// 行为权威层是散文：反引号 token 多是描述性引用与 §12.5 的反例（`archive/2099-99/`
		// 之类**故意不存在**的示例），不参与 path-ref 校验——该内容在旧单体规格文档
		// 时代本就不在扫描面内。锚点（§N / req:）与 index 仍全量校验（§12.3）。
		proseLayer := strings.Contains("/"+filepath.ToSlash(sf.Path)+"/", "/"+DirRequirements+"/")
		for i, line := range strings.Split(sf.Content, "\n") {
			if skipRefs {
				continue
			}
			lineNo := i + 1
			if !proseLayer {
				for _, tok := range pathTokensInLine(line) {
					// index 表里已报告过的断链，正文扫描不重复报
					if missingIndex[filepath.Clean(filepath.Join(specDir, filepath.FromSlash(tok)))] {
						continue
					}
					if resolveSpecRef(repoRoot, specDir, tok) {
						continue
					}
					// 解析不出不等于写错了：占位模式、机器本地路径、Go 包路径、
					// 已核对过的行号锚点解析不出是**应该**的。归成 path-example
					// 继续逐条输出，但退出码只由 path-ref / index-ref / anchor-ref
					// 决定（§12.5）。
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
			if !anchorsExist {
				continue
			}
			for _, tok := range anchorTokensInLine(line) {
				if resolveAnchorTarget(repoRoot, anchors, tok) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: sf.Path, Line: lineNo, Kind: RefKindAnchor, Ref: "§" + tok,
					Message: fmt.Sprintf("锚点无法解析：§%s 不在 %s 中，或目标 {#slug} 不存在", tok, AnchorsFileRel),
				})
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
		}
	}

	// Go 源码注释扫描（R5 漂移根因）：活引用面不止 .specrune/spec/**。
	problems = append(problems, checkGoSourceAnchors(repoRoot, anchors, anchorsExist)...)

	sort.Slice(problems, func(i, j int) bool {
		if problems[i].SpecPath != problems[j].SpecPath {
			return problems[i].SpecPath < problems[j].SpecPath
		}
		return problems[i].Line < problems[j].Line
	})
	return problems, nil
}

// loadAnchors 读行为权威层的 §N 别名表（anchors.json）。文件缺失或不是合法
// 对象时 ok=false，§ / req: 检查整体静默跳过（§12.3）。
func loadAnchors(repoRoot string) (map[string]string, bool) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(AnchorsFileRel)))
	if err != nil {
		return nil, false
	}
	out := map[string]string{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, false
	}
	return out, true
}

// anchorTokensInLine 抽出一行里的 §N 锚点 token（不含前导 §）。
func anchorTokensInLine(line string) []string {
	var out []string
	for _, m := range anchorTokenRe.FindAllStringSubmatch(line, -1) {
		out = append(out, m[1])
	}
	return out
}

// resolveAnchorTarget 解析一个 §N token 到真实存在的 file#slug 目标。
//
// 先精确查（含 §4.3-1 这类小节内编号），查不到再逐级剥离尾段回退到上级节号。
// 回退让 §2.6（指另一份文档的节）、§4.6（指 design.md 的节）、§3-12（笔误）这类
// 旧引用只在**上级节号存在**时放行——与拆分前「只校验顶层 §N」的宽容度一致，
// 不因把校验做细而误报；精确映射留给 anchors.json 与子②的切锚脚本。
func resolveAnchorTarget(repoRoot string, anchors map[string]string, tok string) bool {
	for cand := tok; cand != ""; cand = stripAnchorTail(cand) {
		if val, ok := anchors["§"+cand]; ok {
			return anchorTargetExists(repoRoot, val)
		}
	}
	return false
}

// stripAnchorTail 去掉锚点 token 的最后一段（小节内编号 −K，或子节 .M）。
func stripAnchorTail(tok string) string {
	if i := strings.LastIndexByte(tok, '-'); i > 0 {
		return tok[:i]
	}
	if i := strings.LastIndexByte(tok, '.'); i > 0 {
		return tok[:i]
	}
	return ""
}

// anchorTargetExists 报告 <file>#<slug> 目标是否存在。裸 file-stem 按行为权威层
// `.specrune/spec/requirements/` 解析（引用规范形为 req: 前缀 + file-stem#slug）；
// 带层前缀的（`backend/injection-chain`）按 `.specrune/spec/` 跨层解析。
func anchorTargetExists(repoRoot, val string) bool {
	file, slug, ok := strings.Cut(val, "#")
	if !ok || file == "" || slug == "" {
		return false
	}
	for _, cand := range []string{
		filepath.Join(repoRoot, DirWorkflow, DirSpec, "requirements", filepath.FromSlash(file)+".md"),
		filepath.Join(repoRoot, DirWorkflow, DirSpec, filepath.FromSlash(file)+".md"),
	} {
		raw, err := os.ReadFile(cand)
		if err == nil && strings.Contains(string(raw), "{#"+slug+"}") {
			return true
		}
	}
	return false
}

// checkGoSourceAnchors 扫 core/**/*.go（含 _test.go）**注释行**里的 §N 与 req: 前缀标记。
// 只认注释行（`//` 起头）：字符串字面量里的 §N / req: 是夹具数据，不是活引用。
// §N 经 anchors.json 双认；req: 是显式机器可读标记，不在散文里找裸 #。
func checkGoSourceAnchors(repoRoot string, anchors map[string]string, anchorsExist bool) []RefProblem {
	if !anchorsExist {
		return nil
	}
	var problems []RefProblem
	_ = filepath.WalkDir(filepath.Join(repoRoot, GoSourceRootRel), func(path string, d os.DirEntry, err error) error {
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
		for i, line := range strings.Split(string(raw), "\n") {
			// 只认行注释（`//` 起头）：字符串字面量里的 §N / req: 是夹具数据，
			// 不是活引用（测试文件同属活引用面，但引用写在注释里）。
			body := goCommentLine(line)
			if body == "" {
				continue
			}
			lineNo := i + 1
			for _, tok := range anchorTokensInLine(body) {
				if resolveAnchorTarget(repoRoot, anchors, tok) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: rel, Line: lineNo, Kind: RefKindAnchor, Ref: "§" + tok,
					Message: fmt.Sprintf("锚点无法解析：§%s 不在 %s 中，或目标 {#slug} 不存在", tok, AnchorsFileRel),
				})
			}
			for _, m := range reqMarkerRe.FindAllStringSubmatch(body, -1) {
				if anchorTargetExists(repoRoot, m[1]+"#"+m[2]) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: rel, Line: lineNo, Kind: RefKindAnchor, Ref: "req:" + m[1] + "#" + m[2],
					Message: "req: 标记指向的锚点不存在",
				})
			}
		}
		return nil
	})
	return problems
}

// goCommentLine 返回该行的行注释正文（`//` 起头的行），非注释行返回空串。
func goCommentLine(line string) string {
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, "//") {
		return t
	}
	return ""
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
		add(m[1])
	}
	return out
}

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

// pathExampleReason 判定一个解析不出的 token 是否属于「文档示例」（§12.5），
// 返回值第二项为 true 时，第一项是该 token 归为示例的**具体理由**——理由必须
// 逐条可见，否则「已分类」会退化成「不可审计的豁免」。
//
// 判据刻意很窄：反引号内形如路径的 token，只有在**结构上不可能是仓库内真实引用**
// 时才算示例。判据是「含 `<` 就放过」这类宽规则时，真写错的
// `archive/2099-99/` 会被一起放过——门禁就此失去唯一的价值。五条判据各自
// 给出可证伪的反例（见 TestPathExampleRuleIsNarrow 与
// TestRuntimeArtifactRuleIsNarrow 的反向验证）。
func pathExampleReason(repoRoot, specDir, tok string, ignore *gitIgnoreChecker) (string, bool) {
	// ① 占位标记：`<YYYY-MM>`、`<taskDir>`、`<主题>`、`</workflow-state>`。
	//    占位符一旦被替换成真实名字（`archive/2026-10/`），token 立刻不再
	//    命中本判据，重新回到真错误。
	if strings.ContainsAny(tok, "<>") {
		return "文档示例：含 <> 占位标记", true
	}
	// ② 机器本地路径：`~/.claude/...`、`$XDG_DATA_HOME/...`、`%APPDATA%\...`。
	//    判据是**机器前缀**而不是「看起来像用户目录」——后者会连带放过
	//    `.specrune/config.yaml` 这类真引用。
	if strings.HasPrefix(tok, "~/") || envLeadRe.MatchString(tok) {
		return "文档示例：机器本地路径", true
	}
	// ③ Go 包路径：`os/exec`、`x/sys`。三条附加条件缺一不可，否则 `internal/daemon`
	//    这类真陈旧引用会被吞掉：
	//    - 无文件扩展名（有扩展名的 `os/exec.go` 是**文件**引用，仍是真错误）；
	//    - 末段是合法 Go 标识符（`archive/2099-99/` 的末段不是，据此回到真错误）；
	//    - 首段是标准库一级包名或 golang.org/x 简写（`internal` 刻意不在表内）。
	//    带尾斜杠的不走本判据：`archive/` 是仓库内目录形态的引用，走真错误。
	if !strings.HasSuffix(tok, "/") && filepath.Ext(tok) == "" {
		segs := strings.Split(tok, "/")
		last := segs[len(segs)-1]
		if len(segs) >= 2 && goIdentRe.MatchString(last) && (goStdlibTop[segs[0]] || segs[0] == "x") {
			return "文档示例：Go 包路径", true
		}
	}
	// ④ 行号锚点：`trellis/scaffold.go:139/152/168`。锚点形态让整条 token 不可解析，
	//    但**基路径可解析**就说明它引的是真文件——只是后面还挂着行号表。
	//    反例：基路径解析不出（`trellis/ghost.go:12`）仍是真错误。
	if base, _, ok := strings.Cut(tok, ":"); ok && lineAnchorRe.MatchString(tok[len(base)+1:]) {
		if resolveSpecRef(repoRoot, specDir, base) {
			return "行号锚点：基路径可解析", true
		}
	}
	// ⑤ 运行期产物目录引用：`.specrune/.state/`、`.specrune/.runtime/`。
	//    规格里这些 token 描述的是「工具运行时写在哪」，形态合法、路径真实，
	//    只是**尚未被创建**——在只跑过注入的机器上它们存在，在新鲜 clone 上不存在。
	//    判据是**读出来的 gitignore 规则 + 当前磁盘上不存在**，两个条件缺一不可：
	//    - 缺「当前不存在」：gitignored 但本该存在的路径（被误加进 `.gitignore`
	//      的源文件、被删掉的 `.developer`）会被一并放过，那才是门禁该抓的东西。
	//    - 缺 gitignore 读取：判据退化成硬编码 `.state` 字面量，以后新加的
	//      运行期目录漏掉——而新加目录正是最需要豁免的。
	//
	//    **只认目录型规则**（尾斜杠）命中的路径：`.state/`、`.runtime/` 是
	//    「整片运行时命名空间」，而 `.developer` / `.current-task` 这类文件型规则
	//    圈的是单个文件，缺失时必须报真错误。
	if reason, ok := runtimeArtifactReason(repoRoot, specDir, tok, ignore); ok {
		return reason, true
	}
	return "", false
}

// runtimeArtifactReason 判定 token 是否是「gitignored 且当前不存在」的运行期产物引用。
//
// **必须按 resolveSpecRef 的基准链逐个试**：规格作者写 `.state/` 时以 `.specrune/`
// 为基准（基准链的最后一环），写 `.specrune/.state/` 时以仓库根为基准。只试仓库根
// 会漏掉前一种写法，而那正是 directory-structure.md 里的写法。
func runtimeArtifactReason(repoRoot, specDir, tok string, ignore *gitIgnoreChecker) (string, bool) {
	if ignore == nil {
		return "", false
	}
	// **「当前不存在」这一半必须单独走一遍，且不能提前返回。**
	//
	// 原来的写法把存在性检查与 gitignore 检查合在一个循环里，找到第一个
	// 「被忽略的基准」就返回。那会误判：`.specrune/.state/` 存在时，以
	// `.specrune/` 为基准的候选是 `.specrune/.specrune/.state`——它不存在，
	// 又被无锚点的 `.state/` 规则圈住，于是判据误命中，把一个**真实存在**
	// 的目录引用归成示例。
	//
	// 语义上「当前不存在」是**整条基准链的合取**：只要有一个基准下存在，
	// 这就是一条真引用，与哪条 gitignore 规则恰好圈住另一个候选无关。
	bases := refBases(repoRoot, specDir)
	for _, base := range bases {
		if pathExists(filepath.Join(base, filepath.FromSlash(tok))) {
			return "", false
		}
	}
	// 目录型规则只圈目录。token 带尾斜杠（写成 `foo/`）才说明规格引的是目录
	// 本身；不带尾斜杠的同名项可能是文件，git 也不会拿目录型规则去圈它。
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

// refBases 是 §12.3 的解析基准链，**resolveSpecRef 与判据⑤共用同一份**。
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

// resolveSpecRef 按 §12.3 的基准链解析 token：
// 规格所在目录 → 仓库根 → core/ → core/internal/ → .specrune/。
// 规格作者的路径习惯是以 core/internal/ 为基准（如 ipc/frame.go），
// 所以它必须是基准链的一员。命中文件或目录都算存在。
func resolveSpecRef(repoRoot, specDir, tok string) bool {
	for _, base := range refBases(repoRoot, specDir) {
		if pathExists(filepath.Join(base, filepath.FromSlash(tok))) {
			return true
		}
	}
	// 任务工件（prd.md / implement.jsonl 等）按任务逐目录存在，
	// 静态解析只能确认「至少有一个任务里有它」。
	//
	// **必须同时覆盖归档任务**：活跃在 `tasks/<任务>/`（深度 1），归档在
	// `tasks/archive/<YYYY-MM>/<任务>/`（深度 3）。原先只 glob 活跃那一层，于是
	// 「活跃任务数为 0」的时段里这个 glob 恒为空，全部任务工件引用一条都解析不了。
	// 那时它坏着但看不出来——裸文件盲点（R1 之前的 domainLeadRe）把所有裸文件名
	// 都提前跳过了，这条分支从来没被执行过。两个缺陷叠在一起才形成「恒绿」。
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
// task.json 在其中：每个任务目录都有它（scaffold 写入），规格引用它的频次仅次于
// prd.md，漏列会让这些引用全部变真错误。
var taskArtifactNames = map[string]bool{
	"prd.md": true, "design.md": true, "implement.md": true,
	"implement.jsonl": true, "check.jsonl": true, "task.json": true,
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
