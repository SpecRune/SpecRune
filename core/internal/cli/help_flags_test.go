package cli

// flag 帮助完整性守护（10-08）：AST 对账「flag 注册/消费 ↔ 帮助文本」。
//
// 三个真源、两种形态（2026-10-11 侦察定稿）：
//   - bool flag 的注册 = parseArgs(args, "a", "b", ...) 的字符串字面量变参
//   - 值 flag 无注册清单（parseArgs 通用解析任何 --x=v），存在性由读取点
//     （X.flag("name")）与帮助文本共同体现
//   - 帮助文本 = 各 *Help() 函数与根帮助 printHelp() 里的字符串字面量
//
// 对账域 = 非测试 .go 文件（cli 包按命令拆文件，文件即命令族边界）：
//   代码集（parseArgs 变参 ∪ flag 读取字面量）↔ 帮助集（Help 函数内
//   字符串中的 --<name> 词）。双向差集即漂移：
//   代码有、帮助无 → 静默生效（用户不知道有这开关）
//   帮助有、代码无 → 死声明（用户照着用会报错）
//
// AST 而非正则：注释/变量拼接不算数（与 json_style_test 的
// TestJSONCheckpointTableMatchesSource 同款理由与同款遍历模式）。
// 白名单登记制：通用项逐条给理由，禁止「先跳过再说」。

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var flagAliases = map[string]string{
	"y":   "yes",
	"dev": "developer",
}

// helpFlagExemptions 是允许「代码有、帮助无」的通用 flag（逐条给理由）。
var helpFlagExemptions = map[string]string{
	"help": "每个命令都有 --help/-h（req:cli-contract#cli-self-discovery-contract），帮助文本不自我列举",
	"h":    "同上（help 的短别名）",
}

// domainExemptions 是按对账域（文件）的豁免：静默=代码有/帮助无，
// 死声明=帮助有/代码无。逐条给理由，登记制（jsonSite 同款纪律）。
var domainExemptions = map[string]map[string][2]string{
	// cli.go：全局 helper（repoRootFrom/会话解析）消费的共享 flag，帮助
	// 散落在各命令域（specs/context 等）——存在性由那些域消化。
	"cli.go": {
		"repo":        {"静默", "全局 helper repoRootFrom 消费；各命令帮助在自家域列"},
		"context-key": {"静默", "全局会话解析 helper 消费；contextHelp 列"},
	},
	// misc.go：init 的平台 bool flag 由 platformInitFlagNames() 动态注册
	//（AST 挖不到字面量）；package 走 multi() 读取。
	"misc.go": {
		"pi":       {"死声明", "platformInitFlagNames() 动态注册（init --pi 等）"},
		"opencode": {"死声明", "同上"},
		"claude":   {"死声明", "同上"},
		"codex":    {"死声明", "同上"},
		"dsh":      {"死声明", "同上"},
		"g":        {"死声明", "帮助里的 `npm i -g` 是 npm 的全局安装旗标，不是 specrune flag"},
		"profile":  {"死声明", "帮助里的 `dsh plugin --profile <名> add` 是 DSH CLI 示例，不是 specrune flag"},
	},
	// dispatch.go：帮助里的 --role 是「context compile --role」示例引用
	//（dispatch 与 compile 同 flag 同语义，req 引用），非本域注册。
	"dispatch.go": {
		"role": {"死声明", "帮助示例引用 context compile 的 flag（同语义转发）"},
	},
	// task.go：add-context 的 reason 以位置参数为主形态，--reason 是
	// 备选通道（positional 为空才读 flag），帮助只列主形态。
	"task.go": {
		"reason": {"静默", "add-context 的位置参数备选通道，帮助只列主形态 [原因]"},
	},
	// tracker_cred.go：--token-source 的读取与校验集中在 tokenSourceFlag，
	// 帮助在拥有命令面的文件（tracker.go / tracker_pr.go / taskdoc.go / task.go）里列。
	"tracker_cred.go": {
		"token-source": {"静默", "tokenSourceFlag 是共享 helper；帮助散在各命令域"},
	},
	// init_preview.go：一屏推导读的是 cmdInit 已解析的同一组值（旗标优先于推导），	// 帮助在 misc.go:initHelp 的选项表里列——本文件不拥有命令面。
	"init_preview.go": {
		"developer": {"静默", "一屏推导的旗标优先级，帮助在 misc.go:initHelp"},
		"type":      {"静默", "同上"},
	},
	// decide.go：命令面在本文件，帮助文本是 decide_help.go 的 decideHelpText——五个入口
	// 共用的一份组帮助，由数据拼成，字面量不在本文件的 *Help() 里，AST 挖不到。
	// 同一笔账由 decide_help_test.go 的 TestDecideHelpFlagParity 对打印出来的文本双向对。
	"decide.go": {
		"has-active-task": {"静默", "帮助在 decide_help.go:decideHelpText（一份组帮助）"},
		"json":            {"静默", "同上"},
		"left-file":       {"静默", "同上"},
		"right-file":      {"静默", "同上"},
		"text-file":       {"静默", "同上"},
	},
}

var helpFlagNameRe = regexp.MustCompile(`--[a-z][a-z0-9-]*`)

// 短旗标（单字母单横线，如 -n）：行内词边界形态，防 x-opt 误伤。
var helpShortFlagRe = regexp.MustCompile(`(?:^|\s)-([a-z])(?:\s|$)`)

type flagDomain struct {
	file      string   // 相对路径
	codeFlags []string // parseArgs 变参 ∪ flag/boolFlag 读取字面量（排序去重）
	helpFlags []string // Help 函数字符串里的 --<name>（排序去重）
	helpSpans []string // 帮助片段锚（file:line，报错指向用）
}

// scanFlagDomains AST 扫描 cli 包全部非测试 .go，逐文件产出对账域。
func scanFlagDomains(t *testing.T) []flagDomain {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var out []flagDomain
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s: %v", name, err)
		}
		d := flagDomain{file: name}
		code := map[string]bool{}
		help := map[string]bool{}
		isHelpFn := func(fn *ast.FuncDecl) bool {
			n := fn.Name.Name
			return strings.HasSuffix(n, "Help") || n == "printHelp" || n == "memPrintHelp"
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			helpFn := isHelpFn(fn)
			if helpFn {
				start := fset.Position(fn.Pos())
				d.helpSpans = append(d.helpSpans, d.file+":"+strconv.Itoa(start.Line))
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						for _, m := range helpFlagNameRe.FindAllString(lit.Value, -1) {
							help[strings.TrimPrefix(m, "--")] = true
						}
						for _, m := range helpShortFlagRe.FindAllStringSubmatch(lit.Value, -1) {
							help[m[1]] = true
						}
					}
					return true
				})
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				var fnName string
				switch se := call.Fun.(type) {
				case *ast.Ident:
					fnName = se.Name
				case *ast.SelectorExpr:
					fnName = se.Sel.Name
				}
				switch fnName {
				case "parseArgs":
					for _, a := range call.Args[1:] { // args 之后全是 bool 名变参
						if lit, ok := a.(*ast.BasicLit); ok && lit.Kind == token.STRING {
							code[unquoteBasic(t, lit)] = true
						}
					}
				case "flag", "boolFlag", "multi", "raw":
					if len(call.Args) > 0 {
						if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							code[unquoteBasic(t, lit)] = true
						}
					}
				case "parseCountFlag": // 本包包装器：args[1] 是 flag 名
					if len(call.Args) > 1 {
						if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							code[unquoteBasic(t, lit)] = true
						}
					}
				}
				return true
			})
		}
		if len(code) == 0 && len(help) == 0 {
			continue // 无 flag 面的文件不进对账
		}
		d.codeFlags = setToSorted(code)
		d.helpFlags = setToSorted(help)
		out = append(out, d)
	}
	return out
}

func unquoteBasic(t *testing.T, lit *ast.BasicLit) string {
	t.Helper()
	v := lit.Value
	if len(v) >= 2 && v[0] == '`' {
		return strings.Trim(v, "`")
	}
	return strings.Trim(v, `"`)
}

func setToSorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestFlagHelpParity 锁「flag 注册/消费 ↔ 帮助文本」不分叉。
func TestFlagHelpParity(t *testing.T) {
	domains := scanFlagDomains(t)
	// 全包代码集（别名归一后并集）：死声明判全局存在性——帮助列了但
	// 全仓无任何注册/读取才是真死；本域没有、别域有 = 共享 flag
	//（--repo 等由 cli.go 全局 helper 消费，各命令帮助在自家域列）。
	globalCode := map[string]bool{}
	for _, d := range domains {
		for _, f := range normalizeAliases(d.codeFlags) {
			globalCode[f] = true
		}
	}
	for _, d := range domains {
		codeN := normalizeAliases(d.codeFlags)
		helpN := normalizeAliases(d.helpFlags)
		ex := domainExemptions[d.file]
		excuse := func(f, kind string) bool {
			if v, ok := helpFlagExemptions[f]; ok && kind != "静默" {
				_ = v
				return false // help/h 只豁免静默方向
			}
			if _, ok := helpFlagExemptions[f]; ok {
				return true
			}
			if e, ok := ex[f]; ok && e[0] == kind {
				return true
			}
			return false
		}
		var silent []string
		for _, f := range codeN {
			if !contains(helpN, f) && !excuse(f, "静默") {
				silent = append(silent, f)
			}
		}
		var dead []string
		for _, f := range helpN {
			if !globalCode[f] && !excuse(f, "死声明") {
				dead = append(dead, f)
			}
		}
		if len(silent) > 0 || len(dead) > 0 {
			t.Errorf("%s：\n  静默生效（代码有/帮助无）: %v\n  死声明（帮助有/代码无）: %v\n  帮助锚: %v",
				d.file, silent, dead, d.helpSpans)
		}
	}
}

// TestRootHelpFlagsAreReal 锁根帮助（printHelp）提到的每个 --flag 至少在
// 某个域真实存在（根帮助是全命令概览，不做逐域对账，做全局存在性）。
func TestRootHelpFlagsAreReal(t *testing.T) {
	all := map[string]bool{}
	for _, d := range scanFlagDomains(t) {
		for _, f := range d.codeFlags {
			all[f] = true
		}
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "cli.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ghost []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "printHelp" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				for _, m := range helpFlagNameRe.FindAllString(lit.Value, -1) {
					name := strings.TrimPrefix(m, "--")
					if !all[name] {
						ghost = append(ghost, name)
					}
				}
			}
			return true
		})
	}
	sort.Strings(ghost)
	if len(ghost) > 0 {
		t.Errorf("根帮助提到但全仓无注册/读取的 flag（死声明）: %v", ghost)
	}
}

func normalizeAliases(xs []string) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		if main, ok := flagAliases[x]; ok {
			x = main
		}
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}

func contains(xs []string, v string) bool {
	return slices.Contains(xs, v)
}
