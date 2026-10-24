package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 规格断言（req:spec-assertion#spec-assertion）：契约块内的 ```assert 围栏声明
// 「规格声称的代码事实」，由 specs --check 逐条求值。断言判假是**真错误**——
// 与既有五类同权，因此 CLI 的退出码逻辑一行都不用改：IsExampleRef 只豁免
// path-example，新 kind 名不碰它即自动计入（见 RefKindAssertion 的注释）。

// assertFenceTag 是断言围栏的开围栏标签，必须**精确**匹配。只认这一个标签、
// 不认 ```assert-xxx 之类——那种多半是标签名写错，静默放过等于守护不存在。
const assertFenceTag = "```assert"

// assertionFields 是断言的字段数：kind path literal want。
const assertionFields = 4

// assertionKindHasCount 是首版唯一实现的 kind（req:spec-assertion#spec-assertion-limits）。
const assertionKindHasCount = "has-count"

// assertion 是围栏里解析出的一条断言。Line 为规格文件内的 1 基行号。
type assertion struct {
	Kind    string
	Path    string
	Literal string
	Want    int
	Line    int
}

// collectAssertions 走既有扫描面解析并逐条求值全部断言，返回问题清单与断言总数。
// 复用 CheckSpecRefs 已有的 specs 列表与 isGateExcluded 排除，不另起遍历口径。
func collectAssertions(repoRoot string, specs []SpecFile) ([]RefProblem, int) {
	problems := []RefProblem{}
	total := 0
	for _, sf := range specs {
		if isGateExcluded(sf.Path) {
			continue
		}
		asserts, bad := parseAssertFences(sf)
		problems = append(problems, bad...)
		total += len(asserts)
		for _, a := range asserts {
			if p := evaluateAssertion(repoRoot, a, sf.Path); p != nil {
				problems = append(problems, *p)
			}
		}
	}
	return problems, total
}

// countAssertions 只解析不求值，供 CountSpecAssertions 统计断言总数用。
// 读目标文件是**求值**那一步的事，统计总数不必付这个 I/O。
func countAssertions(specs []SpecFile) int {
	total := 0
	for _, sf := range specs {
		if isGateExcluded(sf.Path) {
			continue
		}
		asserts, _ := parseAssertFences(sf)
		total += len(asserts)
	}
	return total
}

// CountSpecTree 汇总规格树的体积基线（req:spec-health#spec-tree-baseline）。
// 口径与检查本身一致：走 ListSpecs、跳过显式排除的历史树，退役块用 RetiredBlockLines 数。
func CountSpecTree(repoRoot string) TreeStats {
	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return TreeStats{}
	}
	var st TreeStats
	for _, sf := range ListSpecs(repoRoot, cfg, "") {
		if isGateExcluded(sf.Path) {
			continue
		}
		st.Files++
		st.Bytes += sf.Bytes
		c := strings.ReplaceAll(sf.Content, "\r\n", "\n")
		st.Lines += len(strings.Split(c, "\n"))
		st.RetiredLines += RetiredBlockLines(sf.Content)
		if sf.Bytes > st.LargestBytes {
			st.Largest, st.LargestBytes = sf.Path, sf.Bytes
		}
	}
	return st
}

// CountSpecAssertions 返回规格树里的**断言总数**（req:spec-assertion#spec-assertion-reporting）。
//
// 与 problems 数组分开暴露的原因：那条数组只含**判假**的断言，审计「断言被批量
// 删除以消除红」要的是分母。刻意**不做**「计数不得下降」的独立闸门——那会在合法
// 删除断言时误报，只保证这个数字可读可 diff。
func CountSpecAssertions(repoRoot string) int {
	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return 0
	}
	return countAssertions(ListSpecs(repoRoot, cfg, ""))
}

// parseAssertFences 抽出一份规格正文里全部断言围栏的断言与写法错误。
//
// 换行先归一化：CRLF 文件每行都带尾随 \r，不归一化的话「行尾空白」判据会把
// 围栏里的每一条都误判成写法错误。围栏内空行跳过——空行不承载断言，
// 跳过不等于放过（"no vacuous checks" 反对的是**声明了却不校验**，不是空行）。
func parseAssertFences(sf SpecFile) ([]assertion, []RefProblem) {
	var asserts []assertion
	var problems []RefProblem
	lines := strings.Split(strings.ReplaceAll(sf.Content, "\r\n", "\n"), "\n")
	inFence := false
	fenceStart := 0
	for i, raw := range lines {
		lineNo := i + 1
		line := strings.TrimLeft(raw, " \t")
		if !inFence {
			if line == assertFenceTag {
				inFence, fenceStart = true, lineNo
				continue
			}
			// 标签错拼必须报错而非跳过（req:spec-assertion#spec-assertion-errors）：
			// ```assertion / ```Assert / ```assert␠ 全都不开围栏，作者却以为守护在，
			// 实际是**一条断言都没被求值、退出码 0**——与未知 kind 同族的「守护看起来
			// 在、实际不存在」，是最坏的失败形态。判定大小写不敏感：CommonMark 的围栏
			// 标签本身大小写不敏感，```Assert 是合法围栏而不是笔误的错拼之外的东西。
			if strings.HasPrefix(strings.ToLower(line), assertFenceTag) {
				problems = append(problems, RefProblem{
					SpecPath: sf.Path, Line: lineNo, Kind: RefKindAssertion,
					Ref: line,
					Message: fmt.Sprintf("未知围栏标签：断言围栏必须精确写成 `%s`"+
						"（错拼的标签不开围栏，里面的断言不会被求值）", assertFenceTag),
				})
			}
			continue
		}
		if strings.HasPrefix(line, "```") {
			inFence = false
			continue
		}
		if strings.TrimSpace(raw) == "" {
			continue
		}
		a, errMsg := parseAssertionLine(raw)
		if errMsg != "" {
			problems = append(problems, RefProblem{
				SpecPath: sf.Path, Line: lineNo, Kind: RefKindAssertion,
				Ref: line, Message: errMsg,
			})
			continue
		}
		a.Line = lineNo
		asserts = append(asserts, a)
	}
	if inFence {
		problems = append(problems, RefProblem{
			SpecPath: sf.Path, Line: fenceStart, Kind: RefKindAssertion,
			Ref: assertFenceTag, Message: fmt.Sprintf("`%s` 围栏未闭合", assertFenceTag),
		})
	}
	return asserts, problems
}

// parseAssertionLine 解析一条断言，第二个返回值非空时是写法错误信息。
//
// 词法只有四个字段按**单个空格**切：字符串活不出来，得逐条拒首尾空白与多空格
// （req:spec-assertion#spec-assertion-syntax）。行首缩进合法——规格正文有缩进习惯。
func parseAssertionLine(raw string) (assertion, string) {
	var a assertion
	// 行首缩进合法（规格正文有缩进习惯），行尾空白一律拒；字段间空白由下面的
	// 按单空格切分逐条拒——strings.Fields 会把多空格与前后空白一起吞掉，
	// 那样「写法错误」就永远不会被报出来（req:spec-assertion#spec-assertion-syntax）。
	line := strings.TrimLeft(raw, " \t")
	if strings.TrimRight(line, " \t") != line {
		return assertion{}, "行尾有多余空白"
	}
	// 引号单列一条：作者写引号是想表达含空格的字面量，首版不支持就必须说清楚，
	// 否则作者以为断言生效了（实际它是一条永远判不出来的语法错误）。
	if strings.ContainsAny(line, `"'`) {
		return a, "首版不支持引号：字面量原样取用，无法表达含空格的字面量"
	}
	fields := strings.Split(line, " ")
	if len(fields) != assertionFields {
		for _, f := range fields {
			if f == "" {
				return a, fmt.Sprintf("字段间空白必须恰为一个空格（要求 %d 个字段）", assertionFields)
			}
		}
		return a, fmt.Sprintf("字段数 %d，要求恰好 %d（kind path literal want）", len(fields), assertionFields)
	}
	a.Kind, a.Path, a.Literal = fields[0], fields[1], fields[2]
	// **未知 kind 必须报错而非跳过**：跳过的后果是「守护看起来在、实际不存在且
	// 退出 0」，是最坏的失败形态。kind 是开集，新增 kind 只加分支不改旧语义。
	if a.Kind != assertionKindHasCount {
		return assertion{}, fmt.Sprintf("未知 kind %q（首版只实现 %s）", a.Kind, assertionKindHasCount)
	}
	if a.Path == "" {
		return assertion{}, "目标路径为空"
	}
	if a.Literal == "" {
		return assertion{}, "字面量为空"
	}
	if !isDecimalCount(fields[3]) {
		return assertion{}, fmt.Sprintf("期望次数 %q 不是十进制非负整数", fields[3])
	}
	a.Want, _ = strconv.Atoi(fields[3])
	return a, ""
}

// isDecimalCount 报告 s 是否只由十进制数字组成（允许 "0"，拒绝空串与正负号）。
func isDecimalCount(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// evaluateAssertion 求值一条断言：目标文件的全部字节里，字面量出现 got 次。
// 相等返回 nil，否则返回一条 RefKindAssertion 问题。
func evaluateAssertion(repoRoot string, a assertion, specPath string) *RefProblem {
	abs := filepath.Join(repoRoot, filepath.FromSlash(a.Path))
	// 目标不存在 / 不是普通文件 = 退出 1（req:spec-assertion#spec-assertion-errors）：
	// 等价于既有 path-ref 悬空。**不套用 path-example** —— 那条豁免是给「判不出
	// 这是不是路径引用」用的（占位模式、机器本地路径），而断言由人显式书写、
	// 不存在占位歧义，语义是「判定为假」。
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return &RefProblem{
			SpecPath: specPath, Line: a.Line, Kind: RefKindAssertion, Ref: a.Path,
			Message: "断言的目标文件不存在或不是普通文件",
		}
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return &RefProblem{
			SpecPath: specPath, Line: a.Line, Kind: RefKindAssertion, Ref: a.Path,
			Message: fmt.Sprintf("断言的目标文件读不出: %v", err),
		}
	}
	// strings.Count 数的是**非重叠**出现次数，正是契约口径。
	got := strings.Count(string(raw), a.Literal)
	if got == a.Want {
		return nil
	}
	// Message **必须同时含 got 与 want 两个数字**（req:spec-assertion#spec-assertion-eval）：
	// 让人看出是**代码动了**而非**规格错了**——只写「不匹配」的话，判假之后的
	// 唯一绿灯手段就是改规格，而那正是本机制要防的改法。
	return &RefProblem{
		SpecPath: specPath, Line: a.Line, Kind: RefKindAssertion, Ref: a.Path,
		Message: fmt.Sprintf("断言判假：实得 %d，断言 %d（非重叠出现次数）", got, a.Want),
	}
}
