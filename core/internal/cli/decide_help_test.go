package cli

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"specrune/internal/decisions"
)

// decidePackLabels 是每个入口在线协议里真实的标签顺序，独立于帮助用的文档表：
// 帮助漏了一个标签时这里先红。
var decidePackLabels = map[string][]string{
	"request-route":            decisions.RequestRouteLabels(),
	"review-risk":              append(decisions.ReviewRiskLabels(), decisions.ReviewFocusLabels()...),
	"review-finding":           append(decisions.ReviewFindingSeverityLabels(), decisions.ReviewFindingFixKindLabels()...),
	"spec-conflict":            decisions.SpecConflictLabels(),
	"acceptance-verifiability": decisions.AcceptanceVerifiabilityLabels(),
}

// decidePackQuestions 是每个入口真实的问题集合：题 id 与标签含义都从这里取，
// 帮助里的含义若另抄一份、迟早与问题包分叉时这里先红。
var decidePackQuestions = map[string]map[string]decisions.ChoiceQuestion{
	"request-route":            {decisions.RequestRouteQuestionID: decisions.RequestRouteQuestion()},
	"review-risk":              decisions.ReviewRiskQuestions(),
	"review-finding":           decisions.ReviewFindingQuestions(),
	"spec-conflict":            {decisions.SpecConflictQuestionID: decisions.SpecConflictQuestion()},
	"acceptance-verifiability": {decisions.AcceptanceVerifiabilityQuestionID: decisions.AcceptanceVerifiabilityQuestion()},
}

// TestDecideHelpTriggerOnlyStandaloneTokens：AC4。组级与入口级各一条规则。组级与 cmdTask
// 同构，首 token 定去留：入口位的 help/-h/--help 打印 decide --help 那一份组帮助
// （req:cli-contract#cli-discovery-non-goals），不是入口名就报未知入口并附入口清单、退出 2，
// 后面的 help 令牌不算求助。入口级只有作为旗标或唯一位置参数的 help/-h/--help 才是求助。
// 每一种求助写法都逐字节打印同一份组帮助，且先于仓库定位、必填参数校验与一切副作用——
// 用例在无仓库、无必填参数的目录下问。
func TestDecideHelpTriggerOnlyStandaloneTokens(t *testing.T) {
	clearRoutingEnvironment(t)
	group := newHelpApp(t)
	if code := group.Run([]string{"decide", "--help"}); code != 0 {
		t.Fatalf("decide --help exit=%d", code)
	}
	want := group.Stdout.(*bytes.Buffer).String()
	// 首 token 是求助：后面跟着什么都不改变结论。
	helpCases := [][]string{
		{"decide", "help"}, {"decide", "-h"},
		{"decide", "--help", "--json"}, {"decide", "help", "extra"},
	}
	for _, entry := range decideEntries {
		helpCases = append(helpCases,
			[]string{"decide", entry.name, "help"},
			[]string{"decide", entry.name, "-h"},
			append([]string{"decide", entry.name, "--help"}, entry.args...),
			append(append([]string{"decide", entry.name}, entry.args...), "-h"),
		)
	}
	for _, args := range helpCases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			app := newHelpApp(t)
			before := treeFingerprint(t, app.Cwd)
			code := app.Run(args)
			if code != 0 || app.Stderr.(*bytes.Buffer).Len() != 0 {
				t.Fatalf("specrune %v 应打印帮助并退出码 0，实际 %d stderr=%q", args, code, app.Stderr)
			}
			if out := app.Stdout.(*bytes.Buffer).String(); out != want {
				t.Fatalf("specrune %v 必须逐字节打印 decide --help 的组帮助（差 %d 字节）:\n%s", args, len(out)-len(want), out)
			}
			if treeFingerprint(t, app.Cwd) != before {
				t.Fatal("help wrote files")
			}
		})
	}
	// 首 token 不是入口：与 task、session、snapshot 一致，报未知入口并附入口清单、退出 2——
	// 后面跟 help、--help 还是 -h 都一样。
	for _, args := range [][]string{
		{"decide", "bogus"}, {"decide", "bogus", "help"}, {"decide", "bogus", "--help"}, {"decide", "bogus", "-h"},
		{"decide", "--", "help"},
	} {
		app := newHelpApp(t)
		if code := app.Run(args); code != 2 || app.Stdout.(*bytes.Buffer).Len() != 0 {
			t.Fatalf("specrune %v 应报未知入口并退出码 2，实际 %d stdout=%q stderr=%q", args, code, app.Stdout, app.Stderr)
		}
		stderr := app.Stderr.(*bytes.Buffer).String()
		for _, name := range decideSubcommands {
			if !strings.Contains(stderr, name) {
				t.Errorf("specrune %v 的报错没列出入口 %q:\n%s", args, name, stderr)
			}
		}
	}
	// 帮助词落在别处只是数据：入口后面带着别的参数、在 `--` 之后。
	for _, args := range [][]string{
		{"decide", "request-route", "help", "extra"}, {"decide", "request-route", "--", "help"},
		{"decide", "request-route", "--text-file", "-", "--", "help"},
		{"decide", "review-risk", "extra", "help"},
		{"decide", "spec-conflict", "extra", "help"},
	} {
		app := newHelpApp(t)
		if code := app.Run(args); code != 2 {
			t.Fatalf("specrune %v 里的 help 只是数据，应退出码 2，实际 %d", args, code)
		}
		if strings.Contains(app.Stdout.(*bytes.Buffer).String(), "decisions:\n") {
			t.Fatalf("specrune %v 不该打印帮助:\n%s", args, app.Stdout)
		}
	}
}

// TestDecideHelpTokensAsValuesAreData：AC4。--text-file help、--text-file=--help、
// --left-file=-h 读的是同名文件，内容原样进入请求的 state。
func TestDecideHelpTokensAsValuesAreData(t *testing.T) {
	probs := map[string]float64{"answer": 0.9, "continue_task": 0.05, "new_task_or_brainstorm": 0.05}
	cases := []struct {
		name  string
		args  []string
		file  string
		state string
		body  []byte
	}{
		{"space separated", []string{"decide", "request-route", "--text-file", "help", "--json"}, "help", "user_message",
			decideTestResponse("jev-1.16.0", decisions.RequestRouteLabelAnswer, probs, 0.9)},
		{"equals form", []string{"decide", "request-route", "--text-file=--help", "--json"}, "--help", "user_message",
			decideTestResponse("jev-1.16.0", decisions.RequestRouteLabelAnswer, probs, 0.9)},
		{"short flag as value", []string{"decide", "spec-conflict", "--left-file=-h", "--right-file", "right.txt", "--json"}, "-h", "left_excerpt",
			followupSpecConflictBody(t, decisions.SpecConflictLabelContradiction, 0.9, 0.9)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const content = "file named like a help token"
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
			writeDecideSpecFiles(t, root)
			if err := os.WriteFile(filepath.Join(root, tc.file), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			srv, log := newFollowupCaptureServer(t, 200, tc.body)
			decideUseServer(app, srv)

			if code := app.Run(tc.args); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			if out := stdout.String(); out == decideHelpText() || strings.Contains(out, "decisions:\n") {
				t.Fatalf("a help token used as a value must not print help:\n%s", out)
			}
			reqs := log.all()
			if len(reqs) != 1 {
				t.Fatalf("calls=%d want 1", len(reqs))
			}
			var payload struct {
				State map[string]json.RawMessage `json:"state"`
			}
			if err := json.Unmarshal(reqs[0].Body, &payload); err != nil {
				t.Fatal(err)
			}
			var got string
			if err := json.Unmarshal(payload.State[tc.state], &got); err != nil || got != content {
				t.Fatalf("state.%s = %q, want the file content", tc.state, payload.State[tc.state])
			}
			if out := decodeDecideJSON(t, stdout); out.Outcome != decisions.OutcomeAccepted {
				t.Fatalf("the file should be judged like any other input, got %+v", out)
			}
		})
	}
}

// TestDecideHelpCoversProductionEntries：帮助里的入口表就是生产的入口清单，按同一顺序；
// 少一个入口或命令行，组帮助就不再覆盖 decide 的全部用法。
func TestDecideHelpCoversProductionEntries(t *testing.T) {
	var names []string
	for _, doc := range decideEntryDocs {
		names = append(names, doc.name)
	}
	if !slices.Equal(names, decideSubcommands) {
		t.Fatalf("帮助里的入口 %v 与 decideSubcommands %v 不一致", names, decideSubcommands)
	}
	if len(decideEntryUsage) != len(decideSubcommands) {
		t.Fatalf("decideEntryUsage 有 %d 条命令行，want %d", len(decideEntryUsage), len(decideSubcommands))
	}
	for _, name := range decideSubcommands {
		if line := decideCommandLine(name); !strings.HasPrefix(line, "specrune decide "+name+" ") {
			t.Errorf("decide %s 的命令行是 %q", name, line)
		}
	}
}

// TestDecideGroupHelpStructure：组帮助是按固定顺序的一份完整契约——一句话定位、五条命令行、
// 启用方式与配置示例、「宿主不要读配置文件判断启用」、共用规则、宿主处理、边界、五个入口各一节。
func TestDecideGroupHelpStructure(t *testing.T) {
	help := decideHelpText()
	t.Logf("decide group help: %d bytes", len(help))
	lines := strings.Split(help, "\n")
	if lines[0] != "specrune decide 给出可选的语义判断建议：默认关闭，只提示，不改任务状态、规范或门禁。" {
		t.Errorf("第一行应是一句话定位，得到 %q", lines[0])
	}
	headings := []string{
		"用法:",
		"启用（用户配置目录下的 specrune/config.yaml：Linux 为 ~/.config/specrune/config.yaml，Windows 为 %AppData%\\specrune\\config.yaml；enabled 缺省 false，只有显式 true 才可能联网）:",
		"共用规则:", "  输入：", "  判定：", "  输出与审计：", "  宿主处理：", "  边界：",
	}
	for _, name := range decideSubcommands {
		headings = append(headings, "入口 "+name+":", "  用途：", "  命令：", "  发出的 state 字段（只有这些）：",
			"  标签与含义：", "  判定规则：", "  边界：")
	}
	cursor := len(lines[0]) // 第一行是定位句，标题从它之后开始按顺序出现。
	for _, heading := range headings {
		i := strings.Index(help[cursor:], "\n"+heading)
		if i < 0 {
			t.Fatalf("标题 %q 没有按顺序出现（从偏移 %d 起）:\n%s", heading, cursor, help)
		}
		cursor += i + 1
	}
	// 用法块紧跟五条命令行，与各入口节里的命令行同源。
	var usage []string
	for _, line := range lines[3:] {
		if line == "" {
			break
		}
		usage = append(usage, strings.TrimSpace(line))
	}
	var want []string
	for _, name := range decideSubcommands {
		want = append(want, decideCommandLine(name))
	}
	if !slices.Equal(usage, want) {
		t.Errorf("用法块是 %v，want %v", usage, want)
	}
	for _, want := range []string{
		"\n  decisions:\n", "    enabled: true\n", "    api_key: \"<密钥>\"\n", "    thresholds:\n",
		"默认模型 jev-1.16.0 是 TypeSafe Jev，走 System One 接口",
		"宿主不要读这个文件判断是否启用（文件里有 api_key）：直接调用命令",
		"fallback（含 disabled）就当作未启用",
		"原文须是有效 UTF-8、≤16384 字节、非空且不全是空白", "stdin（-）最多给一侧",
		"--repo <路径>：指定仓库根，审计写到它的 .specrune/.state/decisions/；默认从当前目录向上寻找。\n",
		"\n    accepted   ", "\n    escalated  ", "\n    fallback   ",
		"answers 仅供诊断，不得绕过顶层 outcome 消费半套建议",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("decide --help 缺少 %q", want)
		}
	}
	for _, banned := range []string{"decisions.jev", "decisions:\n  jev", "decide <入口>"} {
		if strings.Contains(help, banned) {
			t.Errorf("decide --help 仍有不该出现的写法 %q", banned)
		}
	}
}

// TestDecideHelpFlagParity：help_flags_test.go 的对账域按文件划分，decide 的命令面却在
// decide.go、帮助文本在 decide_help.go 且由数据拼成——那份 AST 对账挖不到，只能为
// decide.go 登记豁免。这里补上同一笔账，对账对象换成真正打印出来的文本：
// decide.go 读的每个旗标都在帮助里，帮助里的每个 --旗标 decide.go 都读；
// 经全局 helper 读的那几个由 decideSharedFlagReads 归还给 decide.go。
func TestDecideHelpFlagParity(t *testing.T) {
	var code []string
	for _, d := range scanFlagDomains(t) {
		if d.file == "decide.go" {
			code = d.codeFlags
			break
		}
	}
	if len(code) == 0 {
		t.Fatal("没扫到 decide.go 的旗标读取点，对账域失配")
	}
	code = append(code, decideSharedFlags(t)...)
	declared := map[string]bool{}
	for _, m := range helpFlagNameRe.FindAllString(decideHelpText(), -1) {
		declared[strings.TrimPrefix(m, "--")] = true
	}
	for _, flag := range code {
		if _, generic := helpFlagExemptions[flag]; !generic && !declared[flag] {
			t.Errorf("decide.go 读了 --%s，帮助里没有登记", flag)
		}
	}
	for flag := range declared {
		if _, generic := helpFlagExemptions[flag]; !generic && !slices.Contains(code, flag) {
			t.Errorf("帮助登记了 --%s，decide.go 却不读它", flag)
		}
	}
}

// decideSharedFlagReads 是 decide.go 经 cli.go 全局 helper 读取的旗标（helper 名 → 旗标名）。
// AST 对账把这类读点记在 helper 所在的 cli.go 名下，decide.go 的对账域看不见它们；
// 登记在这里的旗标由 decideSharedFlags 并回 decide.go 的对账域。
var decideSharedFlagReads = map[string]string{
	"requireRepo": "repo",
}

// decideSharedFlags 返回 decide.go 经全局 helper 实际读到的旗标名。登记了却已不再调用的
// helper 直接报错：登记若只靠注释守，迟早与代码分叉。
func decideSharedFlags(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "decide.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	called := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				called[sel.Sel.Name] = true
			}
		}
		return true
	})
	var out []string
	for helper, flag := range decideSharedFlagReads {
		if !called[helper] {
			t.Errorf("decide.go 已不调用 %s，decideSharedFlagReads 里 --%s 的登记失效", helper, flag)
			continue
		}
		out = append(out, flag)
	}
	return out
}

// TestDecideGroupHelpListsEveryEntryContract：AC4。一份组帮助里，每个入口都有自己的一节：
// 用途、命令、发出的 state 字段、全部标签及其取自问题包的含义、阈值、证据不足（有该标签的入口）
// 与专属规则和边界（按字面量在入口自己那一节里断言）；三种 outcome 的处理与配置示例所有入口共用。
func TestDecideGroupHelpListsEveryEntryContract(t *testing.T) {
	help := decideHelpText()
	// 专属规则与边界用字面量，不取自 decideEntryDocs：数据里删掉一条，这里仍然要它。
	// 同一句话在兄弟入口那一节里出现不算数，所以按入口逐节断言。
	entryOwnRules := map[string][]string{
		"request-route":            {"选 continue_task 且 --has-active-task 为 false：escalated/" + decisions.ReasonContextConflict},
		"review-risk":              {decideTwoQuestionRule},
		"review-finding":           {decideTwoQuestionRule},
		"spec-conflict":            {"no_issue 只说明这两段摘录里没发现候选问题，不是规范正确的证明"},
		"acceptance-verifiability": {"只评估文字可验证性，不代表验收项已满足，也不改验收标准"},
	}
	for i, doc := range decideEntryDocs {
		section := help[strings.Index(help, "\n入口 "+doc.name+":\n")+1:]
		if i+1 < len(decideEntryDocs) {
			section = section[:strings.Index(section, "\n入口 "+decideEntryDocs[i+1].name+":\n")+1]
		}
		for _, want := range []string{
			"用途：" + doc.purpose + "\n",
			"命令：" + decideCommandLine(doc.name) + "\n",
			"阈值 thresholds." + doc.threshold + "（缺省 0.80）。\n",
			"\n  边界：\n    " + doc.bounds[0] + "\n",
		} {
			if !strings.Contains(section, want) {
				t.Errorf("decide %s 一节缺少 %q:\n%s", doc.name, want, section)
			}
		}
		for _, field := range doc.state {
			if !strings.Contains(section, "\n    "+field+"\n") {
				t.Errorf("decide %s 一节缺少 state 字段 %q", doc.name, field)
			}
		}
		for id, question := range decidePackQuestions[doc.name] {
			if !strings.Contains(section, "\n    问题 "+id+"\n") {
				t.Errorf("decide %s 一节缺少题 id %q", doc.name, id)
			}
			for label, meaning := range question.Criteria {
				// 每个标签一行：标签在前、含义就是问题包的 criteria，不得另抄。
				if !strings.Contains(section, "\n      "+label+"："+meaning+"\n") {
					t.Errorf("decide %s 的题 %s 缺少标签 %q 与它在问题包里的含义", doc.name, id, label)
				}
			}
		}
		// 标签行数恰好等于问题包的标签数：没有多写，也没有漏写。
		if got := strings.Count(section, "\n      "); got != len(decidePackLabels[doc.name]) {
			t.Errorf("decide %s 列出了 %d 个标签，问题包有 %d 个", doc.name, got, len(decidePackLabels[doc.name]))
		}
		wantInsufficient := slices.Contains(decidePackLabels[doc.name], decideInsufficientLabel)
		if got := strings.Contains(section, "选 "+decideInsufficientLabel+" 一律 escalated/"+decisions.ReasonInsufficientEvidence); got != wantInsufficient {
			t.Errorf("decide %s 讲证据不足=%v，问题包含该标签=%v", doc.name, got, wantInsufficient)
		}
		if got := strings.Contains(section, "阈值"); !got {
			t.Errorf("decide %s 一节没有讲阈值", doc.name)
		}
		for _, want := range entryOwnRules[doc.name] {
			if !strings.Contains(section, want) {
				t.Errorf("decide %s 一节缺少专属规则或边界 %q", doc.name, want)
			}
		}
	}
}
