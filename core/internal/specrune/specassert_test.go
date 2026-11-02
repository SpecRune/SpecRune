package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// assertFixture 造一个只含「规格 + 断言目标」的最小仓库。
//
// 只写 CheckSpecRefs 求值断言所必需的三样东西：config.yaml（LoadConfig 读它）、
// 一份规格正文、一个被断言的目标文件。不造 index.md —— 孤儿检测对无清单的层跳过，
// 这样夹具里的问题**只可能**来自断言通道，测试失败时不必先排除既有五类的噪声。
func assertFixture(t *testing.T, specBody, targetRel, targetBody string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specrune/config.yaml", "session_auto_commit: false\n")
	write(".specrune/spec/requirements/scope.md", specBody)
	if targetRel != "" {
		write(targetRel, targetBody)
	}
	return root
}

// assertProblems 只挑断言通道的问题——夹具里的其余种类若有，是本测试要抓的回归。
func assertProblems(t *testing.T, root string) []RefProblem {
	t.Helper()
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	var out []RefProblem
	for _, p := range problems {
		if p.Kind == RefKindAssertion {
			out = append(out, p)
		}
	}
	return out
}

func specWithAssert(lines ...string) string {
	return "# 行为权威\n\n## 契约 {#contract}\n\n```assert\n" +
		strings.Join(lines, "\n") + "\n```\n"
}

// 断言为真时不产出任何问题：这一条是全部正向用例的地基——它不成立时，
// 「判假」的那些用例就分不清是判假在报还是恒红。
func TestSpecAssertionPassesWhenCountMatches(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-count core/a.go {task} 2"),
		"core/a.go", "x {task} y {task} z\n")
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("计数相符时不应报问题，实际: %+v", got)
	}
}

// 判假必须报，且报出**实测与断言两个数字**。
//
// 只报「不匹配」的话，判假之后唯一的绿灯手段就是改规格——而那正是本机制要防的
// 改法。两个数字让人看出是**代码动了**（req:spec-assertion#spec-assertion-eval）。
func TestSpecAssertionRefutedReportsBothNumbers(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-count core/a.go {task} 6"),
		"core/a.go", "x {task} y {task} z\n")
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("计数不符应报 1 条，实际 %d 条: %+v", len(got), got)
	}
	p := got[0]
	if p.Ref != "core/a.go" {
		t.Errorf("Ref 应为被断言的目标路径，实际 %q", p.Ref)
	}
	if p.Line <= 0 || !strings.HasSuffix(p.SpecPath, "scope.md") {
		t.Errorf("应定位到规格文件与行号，实际 %s:%d", p.SpecPath, p.Line)
	}
	for _, want := range []string{"2", "6"} {
		if !strings.Contains(p.Message, want) {
			t.Errorf("Message 必须同时含实测值与断言值两个数字，缺 %q: %q", want, p.Message)
		}
	}
}

// 判假必须是**真错误**（IsExampleRef 不豁免），否则 CLI 退出码逻辑就得改。
// 这条用例守的是「新 kind 不碰 path-example 那个名字」这条隐式约定。
func TestSpecAssertionRefutedIsRealError(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-count core/a.go {task} 6"),
		"core/a.go", "x {task} y {task} z\n")
	for _, p := range assertProblems(t, root) {
		if IsExampleRef(p) {
			t.Fatalf("断言判假不得被归为示例（否则退出码 0，守护形同不存在）: %+v", p)
		}
	}
}

// 目标文件不存在 = 退出 1，且输出指名该路径。**不套用 path-example**：
// 那条豁免给「判不出这是不是路径引用」用，断言由人显式书写、无占位歧义。
func TestSpecAssertionMissingTargetIsRealError(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-count core/ghost.go {task} 1"), "", "")
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("目标缺失应报 1 条，实际 %d 条: %+v", len(got), got)
	}
	if !strings.Contains(got[0].Ref, "core/ghost.go") {
		t.Errorf("应指名缺失的目标路径，实际 %q", got[0].Ref)
	}
	if IsExampleRef(got[0]) {
		t.Errorf("目标缺失不得归为示例: %+v", got[0])
	}
}

// 目标是目录（存在但不是普通文件）同样判假——规格作者写错形态不该蒙混过关。
func TestSpecAssertionTargetMustBeRegularFile(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-count core {task} 1"),
		"core/a.go", "package a\n")
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("目标是目录时应报 1 条，实际 %d 条: %+v", len(got), got)
	}
}

// 未知 kind 必须报错而非跳过。跳过的后果是「守护看起来在、实际不存在且退出 0」。
func TestSpecAssertionUnknownKindIsReported(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-foo core/a.go {task} 1"),
		"core/a.go", "x {task} z\n")
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("未知 kind 应报 1 条，实际 %d 条: %+v", len(got), got)
	}
	if !strings.Contains(got[0].Message, "has-foo") {
		t.Errorf("报错必须点名未知 kind，实际 %q", got[0].Message)
	}
	if IsExampleRef(got[0]) {
		t.Errorf("未知 kind 不得归为示例: %+v", got[0])
	}
}

// 写法错误逐条分支：每种都必须报出一条，且带行号可定位。
// 少一种分支就会多一条「写得再离谱也不报」的静默路径。
func TestSpecAssertionWriteErrors(t *testing.T) {
	cases := []struct {
		name    string
		spec    string
		wantSub string
	}{
		{"围栏未闭合",
			"# 行为权威\n\n## 契约 {#contract}\n\n```assert\nhas-count core/a.go {task} 1\n",
			"未闭合"},
		{"围栏标签错拼",
			"# 行为权威\n\n## 契约 {#contract}\n\n```assertion\nhas-count core/a.go {task} 1\n```\n",
			"未知围栏标签"},
		{"围栏标签大小写错",
			"# 行为权威\n\n## 契约 {#contract}\n\n```Assert\nhas-count core/a.go {task} 1\n```\n",
			"未知围栏标签"},
		{"字段数不足",
			specWithAssert("has-count core/a.go {task}"), "字段数"},
		{"字段数过多",
			specWithAssert("has-count core/a.go {task} 1 extra"), "字段数"},
		{"字段间多空格",
			specWithAssert("has-count  core/a.go {task} 1"), "恰为一个空格"},
		{"行尾空白",
			specWithAssert("has-count core/a.go {task} 1 "), "行尾"},
		{"字面量为空",
			specWithAssert("has-count core/a.go  1"), "字面量为空"},
		{"期望次数非整数",
			specWithAssert("has-count core/a.go {task} 六"), "十进制"},
		{"期望次数为负",
			specWithAssert("has-count core/a.go {task} -1"), "十进制"},
		{"未知 kind",
			specWithAssert("has-whatever core/a.go Foo 1"), "未知 kind"},
		{"引号字面量",
			specWithAssert(`has-count core/a.go "{task}" 1`), "引号"},
		{"路径为空",
			specWithAssert("has-count  {task} 1"), "目标路径为空"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := assertFixture(t, tc.spec, "core/a.go", "x {task} z\n")
			got := assertProblems(t, root)
			if len(got) == 0 {
				t.Fatalf("写法错误必须报出问题（静默放过 = 守护不存在）")
			}
			if !strings.Contains(got[0].Message, tc.wantSub) {
				t.Errorf("报错应含 %q，实际 %q", tc.wantSub, got[0].Message)
			}
			if got[0].Line <= 0 {
				t.Errorf("写法错误必须能定位到行，实际 line=%d", got[0].Line)
			}
			if IsExampleRef(got[0]) {
				t.Errorf("写法错误不得归为示例: %+v", got[0])
			}
		})
	}
}

// 计数口径是**非重叠**出现次数。重叠计数会让 `aaaa` 里的 `aa` 算成 3 次，
// 而规格作者心里的数是 2——口径错了，断言就是稳定地错。
func TestSpecAssertionCountsNonOverlapping(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-count core/a.go aa 2"),
		"core/a.go", "aaaa\n")
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("aaaa 里的 aa 应算 2 次（非重叠），实际报出: %+v", got)
	}
}

// 期望次数允许 0：断言「这个字面量已从模板里彻底移除」是真实用例。
func TestSpecAssertionAcceptsZero(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-count core/a.go {ghost} 0"),
		"core/a.go", "x {task} z\n")
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("期望 0 且实际 0 时不应报问题，实际: %+v", got)
	}
}

// 行首缩进合法：规格正文有缩进习惯，缩进的断言行不该被判成写法错误。
func TestSpecAssertionAllowsLeadingIndent(t *testing.T) {
	body := "# 行为权威\n\n## 契约 {#contract}\n\n- 要点：\n\n  ```assert\n  has-count core/a.go {task} 1\n  ```\n"
	root := assertFixture(t, body, "core/a.go", "x {task} z\n")
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("缩进的断言行应被接受，实际: %+v", got)
	}
}

// CRLF 文件必须照常求值。**反向验证**：不归一化的话每条断言都带尾随 \r，
// 「行尾有多余空白」会把它们逐条判红——写文件的是 Windows 上人的编辑器，
// 判红的是跨平台仓库，这是最容易只在本机复现不出的一类假红。
func TestSpecAssertionCRLFIsNotFlagged(t *testing.T) {
	// 绿侧：CRLF 规格 + 计数相符 ⇒ 零问题。不归一化的话这里会被「行尾有多余空白」判红。
	crlf := strings.ReplaceAll(specWithAssert("has-count core/a.go {task} 1"), "\n", "\r\n")
	root := assertFixture(t, crlf, "core/a.go", "x {task} z\n")
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("CRLF 规格文件不该被判成写法错误，实际: %+v", got)
	}
	// 红侧：归一化不能只做到「不误报」——计数仍须真判，否则上面那条是恒绿的摆设。
	bad := assertFixture(t,
		strings.ReplaceAll(specWithAssert("has-count core/a.go {task} 6"), "\n", "\r\n"),
		"core/a.go", "x {task} y {task} z\n")
	got := assertProblems(t, bad)
	if len(got) != 1 {
		t.Fatalf("CRLF 文件里判假的断言仍须报出 1 条，实际 %d 条: %+v", len(got), got)
	}
	if strings.Contains(got[0].Message, "空白") {
		t.Errorf("报的应是判假而非行尾空白，实际 %q", got[0].Message)
	}
}

// 断言总数是**分母**：含判假的、也含判为真的（req:spec-assertion#spec-assertion-reporting）。
// 审计「断言被批量删除以消除红」只能靠这个数——problems 数组里没有通过的断言。
func TestCountSpecAssertionsCountsAllAssertions(t *testing.T) {
	root := assertFixture(t, specWithAssert(
		"has-count core/a.go {task} 1", // 判真
		"has-count core/a.go {task} 6", // 判假
	), "core/a.go", "x {task} z\n")
	if got := CountSpecAssertions(root); got != 2 {
		t.Fatalf("断言总数应为 2（判真 + 判假都数），实际 %d", got)
	}
	// 写法错误不是一条断言——它连字面量都还没解析出来，不该进分母。
	bad := assertFixture(t, specWithAssert("has-foo core/a.go {task} 1"),
		"core/a.go", "x {task} z\n")
	if got := CountSpecAssertions(bad); got != 0 {
		t.Fatalf("写法错误不应计入断言总数，实际 %d", got)
	}
}

// 显式排除的历史 / 运行期树里的 assert 围栏不进闸门（R8 历史冻结），
// 与其余四类共用同一份排除清单，不另起口径。
func TestSpecAssertionSkipsExcludedTrees(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specrune/config.yaml", "session_auto_commit: false\n")
	write(".specrune/spec/requirements/scope.md", "# 行为权威\n\n## 契约 {#contract}\n")
	write("core/a.go", "package a\n")
	write(".specrune/tasks/t1/scratch.md",
		"# 历史\n\n```assert\nhas-count core/ghost.go {task} 1\n```\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		if p.Kind == RefKindAssertion {
			t.Fatalf("被排除树里的 assert 围栏不应进闸门: %+v", p)
		}
	}
}

// **反向验证**：走偏成「另一种 assert 标签」必须报红，而不是静默放行。
//
// 这条与上一条同源但方向相反，两者缺一不可：放得太宽（任何标签都求值）会让
// 演示语法的 ```text 块集体变红；放得太窄（只认精确的 ```assert）则让错拼标签
// 静默失效——作者写下 ```assertion 后退出码 0、守护不存在，而 CI 全程绿灯，
// 比误报危险得多。宽窄两端各钉一条，中间那条缝才关得住。
func TestSpecAssertionMisspelledFenceTagIsRed(t *testing.T) {
	for _, tag := range []string{"```assertion", "```Assert", "```assert ", "```assert-count"} {
		body := "# 行为权威\n\n## 契约 {#contract}\n\n" + tag + "\nhas-count core/a.go {task} 1\n```\n"
		root := assertFixture(t, body, "core/a.go", "x {task} z\n")
		got := assertProblems(t, root)
		if len(got) == 0 {
			t.Errorf("错拼标签 %q 必须报出问题（静默放过 = 守护不存在）", tag)
			continue
		}
		if !strings.Contains(got[0].Message, "未知围栏标签") {
			t.Errorf("错拼标签 %q 的报错应点名未知围栏标签，实际 %q", tag, got[0].Message)
		}
		if IsExampleRef(got[0]) {
			t.Errorf("错拼标签不得归为示例（否则退出码 0）: %+v", got[0])
		}
	}
}

// 非 `assert` 标签的围栏（go / text / markdown）里即便写着断言形态的行也不算数——
// 否则每份规格里演示语法的 ```text 块会集体变红。
func TestSpecAssertionIgnoresOtherFenceTags(t *testing.T) {
	body := "# 行为权威\n\n## 契约 {#contract}\n\n```text\nhas-count core/ghost.go {task} 1\n```\n"
	root := assertFixture(t, body, "core/a.go", "x {task} z\n")
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("非 assert 标签的围栏不应被求值，实际: %+v", got)
	}
}

// hasSymbolFixture 造一个含多种声明形态的 Go 目标文件：顶层函数、带方法的结构体、
// 类型、多名字 var/const，以及「方法名只在别的接收者上」这个极易被数错的负例。
const hasSymbolFixture = `package a

// Foo 只出现在注释里，不是声明。
var _ = "Foo"

type Recv struct{}

func Foo() {}

func (r *Recv) Method() {}

func (Recv) Other() {}

func (o Recv) Plain() {}

const (
	alpha = 1
	beta  = 2
)

var x, y int
`

// 符号存在 → 判真。这是全部负向用例的地基：它不成立时，「符号不存在」的用例
// 分不清是判假在报还是恒红。
func TestSpecAssertionHasSymbolPasses(t *testing.T) {
	root := assertFixture(t, specWithAssert(
		"has-symbol core/a.go Foo 1",
		"has-symbol core/a.go Recv 1",
		"has-symbol core/a.go alpha 1",
		"has-symbol core/a.go beta 1",
		"has-symbol core/a.go x 1",
		"has-symbol core/a.go y 1",
	), "core/a.go", hasSymbolFixture)
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("符号存在时不应报问题，实际: %+v", got)
	}
}

// 符号不存在 → 判假，且 message 同时含**符号名、目标路径与两个数字**。
// 一条规格里常有多个符号断言，只说数字时读者还得回头数第几行。
func TestSpecAssertionHasSymbolAbsentIsRefuted(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-symbol core/a.go Ghost 1"),
		"core/a.go", hasSymbolFixture)
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("符号不存在应报 1 条，实际 %d 条: %+v", len(got), got)
	}
	if got[0].Kind != RefKindAssertion {
		t.Errorf("Kind 应为 %s，实际 %q", RefKindAssertion, got[0].Kind)
	}
	if IsExampleRef(got[0]) {
		t.Errorf("符号判假不得归为示例（否则退出码 0，守护形同不存在）: %+v", got[0])
	}
	for _, want := range []string{"Ghost", "core/a.go", "实得 0", "断言 1"} {
		if !strings.Contains(got[0].Message, want) {
			t.Errorf("Message 必须含 %q，实际 %q", want, got[0].Message)
		}
	}
}

// 方法按 `Recv.Method` 计：同名方法挂在别的接收者上是**另一个符号**。
// 这条守的是「正则数方法名」那条错路——它会给出 A.Foo 与 B.Foo 合并后的次数。
func TestSpecAssertionHasSymbolMethodIsReceiverQualified(t *testing.T) {
	root := assertFixture(t, specWithAssert(
		"has-symbol core/a.go Recv.Method 1", // 指针接收者也归到类型名下
		"has-symbol core/a.go Recv.Other 1",
		"has-symbol core/a.go Recv.Plain 1",
		// 裸写方法名不命中：它不是顶层声明名。
		"has-symbol core/a.go Method 0",
	), "core/a.go", hasSymbolFixture)
	if got := assertProblems(t, root); len(got) != 0 {
		t.Fatalf("接收者限定名应能命中且裸方法名不计，实际: %+v", got)
	}
	// 反向：把方法记到别的接收者上是判假，不是命中。
	bad := assertFixture(t, specWithAssert("has-symbol core/a.go Other.Method 1"),
		"core/a.go", hasSymbolFixture)
	got := assertProblems(t, bad)
	if len(got) != 1 {
		t.Fatalf("错误的接收者限定名应判假 1 条，实际 %d 条: %+v", len(got), got)
	}
}

// 目标文件不存在 = 退出 1（与 has-count 同一前置），且报的是「文件不存在」而非判假——
// 两种情形的处置相同，但输出必须能区分，否则读者分不清「改错路径」与「改错符号」。
func TestSpecAssertionHasSymbolMissingTarget(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-symbol core/ghost.go Foo 1"), "", "")
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("目标缺失应报 1 条，实际 %d 条: %+v", len(got), got)
	}
	if !strings.Contains(got[0].Message, "不存在") {
		t.Errorf("目标缺失的报错应说明文件不存在，实际 %q", got[0].Message)
	}
	if IsExampleRef(got[0]) {
		t.Errorf("目标缺失不得归为示例: %+v", got[0])
	}
}

// 符号存在但重数不符 = 判假，且两个数字都在。断言 2 而实际 1 是「加了一个同名声明」
// 或「删了一个」的现场，与「符号整个没了」必须给出同族的输出。
func TestSpecAssertionHasSymbolCountMismatch(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-symbol core/a.go Foo 2"),
		"core/a.go", hasSymbolFixture)
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("重数不符应报 1 条，实际 %d 条: %+v", len(got), got)
	}
	for _, want := range []string{"Foo", "实得 1", "断言 2"} {
		if !strings.Contains(got[0].Message, want) {
			t.Errorf("Message 必须含 %q，实际 %q", want, got[0].Message)
		}
	}
}

// 目标解析不出 Go 源码 → 报错而非跳过。跳过等于把「路径指错」的断言变成绿灯，
// 与未知 kind 同族的失败形态：守护看起来在、实际不存在。
func TestSpecAssertionHasSymbolUnparsableTargetIsReported(t *testing.T) {
	root := assertFixture(t, specWithAssert("has-symbol core/a.json Foo 1"),
		"core/a.json", `{"Foo": 1}`)
	got := assertProblems(t, root)
	if len(got) != 1 {
		t.Fatalf("解析不出应报 1 条，实际 %d 条: %+v", len(got), got)
	}
	if !strings.Contains(got[0].Message, "解析") {
		t.Errorf("报错应说明解析失败，实际 %q", got[0].Message)
	}
	if IsExampleRef(got[0]) {
		t.Errorf("解析失败不得归为示例: %+v", got[0])
	}
}

// has-symbol 也进断言分母：审计「断言被批量删除」数的是全部 kind。
func TestCountSpecAssertionsCountsHasSymbol(t *testing.T) {
	root := assertFixture(t, specWithAssert(
		"has-count core/a.go package 1",
		"has-symbol core/a.go Foo 1",
	), "core/a.go", hasSymbolFixture)
	if got := CountSpecAssertions(root); got != 2 {
		t.Fatalf("两种 kind 都应计入断言总数，实际 %d", got)
	}
}
