package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/workflow"
)

// req:task-workflow#validate-workflow-invariant 的守护：ValidateWorkflow 自己。
//
// 为什么需要这份文件：req:consistency#breadcrumb-routing/req:workflow-surface-consistency#contract 的断言查的是**模板正文**，从头到尾没调用过
// 校验函数——「校验器自己没被校验过」（req:task-workflow#validate-workflow-background F3）。而 req:task-workflow#validate-workflow-invariant 要落地的恰恰是一条
// 关于「必做步能不能被逐轮通道驱动到」的不变量，它只在 ValidateWorkflow 里，
// 于是它的测试也只该在这里。
//
// 参数化是硬要求（req:task-workflow#validate-workflow-guard）：C4 的 D1 正是只测了一份模板漏掉的，所以下面
// 遍历 WorkflowTemplates()，而不是把同一套断言复制成两份。

// refRe 是本文件自用的「步骤引用」正则，**故意与实现里的分开写**。
//
// 共用一个正则看着更省事，但那样一来匹配器坏掉的同时，构造出来的反例也
// 跟着坏掉——测试会跟着实现的错误一起说谎，恒绿。
// 带区间捕获组，assertBlockRefs 才能原样报出 `2.1-2.2` 这样的字面量。
var refRe = regexp.MustCompile(`(?i)\bsteps?\s+(\d+)\.(\d+)(?:\s*[-–—]\s*(\d+)\.(\d+))?`)

func templateContent(t *testing.T, id string) string {
	t.Helper()
	tpl, ok := workflow.ResolveWorkflowTemplate(id)
	if !ok {
		t.Fatalf("没有内置模板 %s", id)
	}
	return tpl.Content
}

// replaceBlockBody 换掉某个状态块的正文，其余字节原样保留。
//
// 直接手写一份残缺模板会让「改的是哪一处」变得不可见；这里只动块正文，
// 于是每个用例的差异就是它宣称的那一处。
func replaceBlockBody(t *testing.T, content, name, body string) string {
	t.Helper()
	for _, blk := range workflow.FindStateBlocks(content) {
		if blk.Name != name {
			continue
		}
		return content[:blk.Start] +
			"[workflow-state:" + name + "]\n" + body + "\n[/workflow-state:" + name + "]" +
			content[blk.End:]
	}
	t.Fatalf("模板里没有 [workflow-state:%s] 块", name)
	return ""
}

// dropAllBlocks 去掉全部面包屑块（标签与正文一起）。
func dropAllBlocks(t *testing.T, content string) string {
	t.Helper()
	blocks := workflow.FindStateBlocks(content)
	if len(blocks) == 0 {
		t.Fatal("模板里本来就没有面包屑块")
	}
	var out []string
	last := 0
	for _, blk := range blocks {
		out = append(out, content[last:blk.Start])
		last = blk.End
	}
	return strings.Join(append(out, content[last:]), "\n")
}

// stepBodyRange 返回某步骤正文的行区间 [start, end)，不含标题行。
func stepBodyRange(t *testing.T, lines []string, stepID string) (int, int) {
	t.Helper()
	start := -1
	for i, line := range lines {
		if m := headingRe.FindStringSubmatch(line); m != nil && m[1]+"."+m[2] == stepID {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("模板里没有步骤 %s", stepID)
	}
	for j := start + 1; j < len(lines); j++ {
		line := lines[j]
		if strings.HasPrefix(line, "#### ") || strings.HasPrefix(line, "## ") || strings.TrimSpace(line) == "---" {
			return start + 1, j
		}
	}
	return start + 1, len(lines)
}

// blankStateBlocks 把若干状态块的正文换成一句无关文本。
//
// 可达性用例需要「这几个块都不再提任何 step」；逐个手写 replaceBlockBody 会让
// 新增变体（如 dispatch 混合块）漏抹，测试就退化成恒绿。
func blankStateBlocks(t *testing.T, content string, names ...string) string {
	t.Helper()
	for _, name := range names {
		content = replaceBlockBody(t, content, name, "Nothing here yet.")
	}
	return content
}

func dropLinesInStep(t *testing.T, content, stepID, substr string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	from, to := stepBodyRange(t, lines, stepID)
	var kept []string
	for i, line := range lines {
		if i >= from && i < to && strings.Contains(line, substr) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// TestValidateProject_SurfacesReachabilityEndToEnd：端到端护栏。
//
// 为什么必须走 `ValidateProject` 而不是只测 `ValidateWorkflow`：req:task-workflow#validate-workflow-background 立论说
// 「`ValidateWorkflow` / `ValidateProject` 零覆盖」，而本文件的用例全在
// `ValidateWorkflow` 这一层。若接线断了——新检查算出来了、却没被带进用户实际
// 看到的输出——上面全部用例照样绿。`specrune task validate` 的唯一内容来源
// 就是 `ValidateProject`，所以这条断言的价值在**接线**，不在算法。
//
// 覆盖范围刻意只有 workflow 那一支：清单、title/description 那几项需要真实任务
// 目录，各有它们的守护文件，不在这里重造。
func TestValidateProject_SurfacesReachabilityEndToEnd(t *testing.T) {
	cases := []struct {
		name       string
		workflow   string
		wantSilent bool
	}{
		{
			name:       "干净的模板不该报出任何 workflow 问题",
			workflow:   workflow.DefaultWorkflowMD(),
			wantSilent: true,
		},
		{
			name: "Phase 2 引用被删光——必做步在逐轮通道里无人引用",
			// 四个 Phase 2 块的内容一起换掉：base、全 inline 与两个混合变体
			// 都要处理，否则任意一块的引用仍然兜住（正是 C5 修过的那处偶然耦合）。
			workflow: blankStateBlocks(t, workflow.DefaultWorkflowMD(),
				"in_progress", "in_progress-inline",
				"in_progress-implement-inline", "in_progress-check-inline"),
			wantSilent: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, ".specrune")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatalf("建 .specrune 失败: %v", err)
			}
			if err := os.WriteFile(filepath.Join(dir, disk.FileWorkflowMD), []byte(c.workflow), 0o600); err != nil {
				t.Fatalf("写 workflow.md 失败: %v", err)
			}

			// 前置条件自证：改写确实生效，否则 wantSilent 会在断言另一件事。
			if c.wantSilent != (len(reportedSteps(workflow.ValidateWorkflow(&workflow.Workflow{Text: c.workflow}))) == 0) {
				t.Fatalf("前置条件不成立：ValidateWorkflow 层的结论与用例声明相反")
			}

			// taskRef 留空：没有会话也没有任务时它会提前返回，
			// 但 workflow 那一支**已经跑完了**——这正是本用例要验的接线。
			got := ValidateProject(root, "", "")
			reported := reportedSteps(got)
			if c.wantSilent {
				if len(got) != 0 {
					t.Errorf("干净模板不该报出问题，实际：%v", got)
				}
				return
			}
			if len(reported) == 0 {
				t.Errorf("ValidateProject 的输出里没有必做步可达性问题，接线可能断了。实际输出：%v", got)
			}
		})
	}
}

// dropLineContaining 删掉第一条含 substr 的行。
func dropLineContaining(content, substr string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.Contains(line, substr) {
			return strings.Join(append(append([]string{}, lines[:i]...), lines[i+1:]...), "\n")
		}
	}
	return content
}

func reportedSteps(issues []string) map[string]bool {
	out := map[string]bool{}
	for _, issue := range issues {
		for _, m := range regexp.MustCompile(`步骤 (\d+\.\d+)`).FindAllStringSubmatch(issue, -1) {
			out[m[1]] = true
		}
	}
	return out
}

// TestValidateWorkflow_CleanOnEveryShippedWorkflow：两份内置模板 + 仓库里安装的那份
// 都不能被自己的校验器判为有问题。
//
// 安装副本也查：`specrune task validate` 跑的是 LoadWorkflow 读盘的那份
// （ops.go 的 ValidateProject），只测编译期内置模板等于绕开了真实消费方。
func TestValidateWorkflow_CleanOnEveryShippedWorkflow(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			if issues := workflow.ValidateWorkflow(&workflow.Workflow{Text: tpl.Content}); len(issues) > 0 {
				t.Errorf("内置模板 %s 被自己的校验器判为有问题：\n  %s",
					tpl.ID, strings.Join(issues, "\n  "))
			}
		})
	}
	t.Run("installed", func(t *testing.T) {
		w := &workflow.Workflow{Text: installedWorkflowMD(t)}
		if issues := workflow.ValidateWorkflow(w); len(issues) > 0 {
			t.Errorf("安装副本 .specrune/workflow.md 被判为有问题：\n  %s",
				strings.Join(issues, "\n  "))
		}
	})
}

// TestValidateWorkflow_ReportsTheFourStructuralDefects：既有 4 项检查各一条用例。
//
// 4 项是独立分支（缺章节 / 没块 / 缺 1.0 步 / 空块），所以逐项一行——
// 只测其中一项，删掉另外三项照样绿。
func TestValidateWorkflow_ReportsTheFourStructuralDefects(t *testing.T) {
	native := templateContent(t, "native")
	cases := []struct {
		name string
		text string
		want string // 期望出现的问题里含这段文字
	}{
		{
			name: "缺 Phase Index 章节",
			// 全换：正文末尾「Customizing the Workflow」一节把
			// `## Phase Index` 当成「parser 依赖的结构」又提了一次，
			// 只换第一处等于没换。
			text: strings.ReplaceAll(native, "## Phase Index", "## Overview"),
			want: "Phase Index",
		},
		{
			name: "没有任何面包屑块",
			text: dropAllBlocks(t, native),
			want: "workflow-state",
		},
		{
			name: "缺 #### 1.0 步骤",
			text: dropLineContaining(native, "#### 1.0 Create task"),
			want: "1.0",
		},
		{
			name: "块正文为空",
			text: replaceBlockBody(t, native, "canceled", " "),
			want: "内容为空",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			issues := workflow.ValidateWorkflow(&workflow.Workflow{Text: c.text})
			for _, issue := range issues {
				if strings.Contains(issue, c.want) {
					return
				}
			}
			t.Errorf("改坏 workflow.md（%s）后没有报出含 %q 的问题，实际报出：\n  %s",
				c.name, c.want, strings.Join(issues, "\n  "))
		})
	}
}

// TestValidateWorkflow_RequiredStepReachability：req:task-workflow#validate-workflow-contract R1/R2/R3 的行为契约。
//
// 每行只改一处（删一处引用 / 把引用挪到错误阶段的块 / 改一个区间端点），
// 于是每一行都能单独说出「为什么该这么报」：
//
//   - wantReported：必须被报出来的步骤
//   - wantSilent：必须**不**被报出来的步骤（豁免、区间展开都靠它钉住）
//
// 只有报出的用例、没有不报的用例，测试就是恒真的：把整个检查删掉它照样绿。
func TestValidateWorkflow_RequiredStepReachability(t *testing.T) {
	native := templateContent(t, "native")
	tdd := templateContent(t, "tdd")

	// 抹掉块正文里的步骤引用，只留一句无关正文。
	stripRefs := func(t *testing.T, content, block string) string {
		t.Helper()
		return replaceBlockBody(t, content, block, "Nothing here yet.")
	}

	cases := []struct {
		name         string
		text         string
		wantReported []string
		wantSilent   []string
		// wantRefs 是改动后该块**实际**被引用到的步骤；nil 表示这一行不查。
		// 用它证「字符串替换真的替换到了」，否则写错的用例会以误导性的绿收场。
		wantRefs []string
	}{
		{
			// 豁免（R2）：1.0 是建任务步——它执行时任务还不存在，逐轮通道给的是
			// no_task 块，所以两个 Phase 1 变体都不提它。把它报成缺陷就是
			// 对**每一份**模板的假阳性，于是豁免一被「顺手删掉」，校验立刻变成
			// 一条永远报错的噪音。
			name: "Phase 1 引用被删光：建任务步豁免，其余必报",
			text: stripRefs(t, stripRefs(t, native, "planning"), "planning-inline"),
			// planning 与 planning-inline 是同一阶段的两个变体，两个都得抹，
			// 抹一个不够——留着的那个仍然算「有块提到它」。
			wantReported: []string{"1.1", "1.3", "1.4"},
			wantSilent:   []string{"1.0"},
		},
		{
			// 同一条豁免在 tdd 上也要成立（req:task-workflow#validate-workflow-contract R5 明写「两份模板」）。只测 native
			// 会漏掉一种失效方式：豁免判据被改成依赖 native 才有的东西（planning-inline
			// 之类），tdd 就悄悄退化成硬编码编号 1.0。
			//
			// tdd 没有 `planning-inline`，所以只抹一块就够——多抹一次会 t.Fatal。
			name:         "tdd 的建任务步同样豁免",
			text:         stripRefs(t, tdd, "planning"),
			wantReported: []string{"1.1", "1.2", "1.3"},
			wantSilent:   []string{"1.0"},
		},
		{
			name: "Phase 2 引用被删光",
			text: blankStateBlocks(t, native,
				"in_progress", "in_progress-inline",
				"in_progress-implement-inline", "in_progress-check-inline"),
			wantReported: []string{"2.1", "2.2", "2.3"},
		},
		{
			name:         "Phase 3 引用被删光",
			text:         stripRefs(t, native, "completed"),
			wantReported: []string{"3.2", "3.3"},
		},
		{
			// R1 第 2 条：提到不等于算数，**被哪个块提到**才算。Phase 1 的两个
			// 变体里 1.1 的引用被抹掉，转而在 in_progress（Phase 2 的状态）里
			// 加上一条——引用存在，Phase 1 的通道却依然驱动不到它。
			//
			// 这里只**追加**一句而不重写整个块：重写会把 2.1/2.2 的引用一起
			// 抹掉，于是 wantSilent 变成在断言另一件事。
			name: "引用只在错误阶段的块里",
			text: replaceBlockBody(t,
				stripRefs(t, stripRefs(t, native, "planning"), "planning-inline"),
				"in_progress", blockBodyOf(t, native, "in_progress")+"\nStep 1.1 lives over here."),
			wantReported: []string{"1.1"},
			wantSilent:   []string{"2.1", "2.2", "3.2", "3.3"},
		},
		{
			// 区间端点必须展开：tdd 写 `Steps 2.1-2.3`，把上界收到 2.2 后
			// 2.2 仍被覆盖。
			//
			// tdd 的三个 in_progress 变体都引用 2.1-2.3；只改基础块会留下
			// 其余变体的引用，2.2 于是仍然「有人提到」，用例失去判别力。
			name: "区间上界覆盖 2.2",
			text: replaceBlockBody(t,
				stripRefs(t, stripRefs(t, tdd, "in_progress-inline"), "in_progress-check-inline"),
				"in_progress",
				strings.Replace(blockBodyOf(t, tdd, "in_progress"), "Steps 2.1-2.3", "Steps 2.1-2.2", 1)),
			wantSilent: []string{"2.1", "2.2"},
			wantRefs:   []string{"2.1-2.2", "2.4", "2.5"},
		},
		{
			// 同一处改动的反面：区间不覆盖 2.2 就必须报。两条合起来才证明
			// 「展开」真的发生了，而不是这条检查压根不报 Phase 2。
			//
			// wantRefs 是这条用例的另一半证据：块里实际只剩 2.1 / 2.4，
			// 于是「报了 2.2」不可能来自「2.2 其实还被别处提到」。
			name: "区间跳过 2.2",
			text: replaceBlockBody(t,
				stripRefs(t, stripRefs(t, tdd, "in_progress-inline"), "in_progress-check-inline"),
				"in_progress",
				strings.Replace(blockBodyOf(t, tdd, "in_progress"), "Steps 2.1-2.3", "Steps 2.1-2.1", 1)),
			wantReported: []string{"2.2"},
			wantSilent:   []string{"2.1"},
			wantRefs:     []string{"2.1-2.1", "2.4", "2.5"},
		},
		{
			// R2 的判据是**内容**不是编号：把建任务命令从 1.0 正文里拿掉，
			// 它就退化成普通的「Phase 1 必做步且无人引用」，必须被报出来。
			// 写成「编号 == 1.0 就豁免」的实现会在这里露馅。
			name:         "建任务命令不在正文里：1.0 不再豁免",
			text:         dropLinesInStep(t, native, "1.0", "specrune task create"),
			wantReported: []string{"1.0"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// 先证改动真的生效了：绿了的第一嫌疑是变更没落到被测对象上。
			// 写坏的用例会以「报出了我以为删掉的那条引用」的形式给出**误导性
			// 的绿**，而不是变红——那比红更贵。
			if want := c.wantRefs; want != nil {
				assertBlockRefs(t, c.text, "in_progress", want)
			}
			got := reportedSteps(workflow.ValidateWorkflow(&workflow.Workflow{Text: c.text}))
			for _, id := range c.wantReported {
				if !got[id] {
					t.Errorf("步骤 %s 应被报出（必做步在逐轮通道里无人引用 / 被引用的块状态与阶段不符），实际报出：%v",
						id, keysOf(got))
				}
			}
			for _, id := range c.wantSilent {
				if got[id] {
					t.Errorf("步骤 %s 不该被报出，实际报出：%v", id, keysOf(got))
				}
			}
		})
	}
}

// TestValidateWorkflow_UnknownPhaseIsNotReported：假阳性护栏。
//
// `ValidateWorkflow` 跑在**用户实际的** workflow.md 上，而 workflow.md 明写着
// 「This file is yours. Everything else is prose you can rewrite」——用户随时可能
// 增删阶段。可达性检查对「映射表里没有的阶段」必须**沉默**：那个阶段该由哪个
// 状态承载根本无从判定，报出来就是一条必然的假阳性（没有任何块名能匹配空集合），
// 而假阳性会让用户学会忽略整条检查。
//
// 反过来，误报的不只是噪音：把 3.2 改成 4.2 会连带让整条告警文案里的状态列表
// 变空，输出成「没有状态为␠的面包屑块提到它」这种读不通的句子。
func TestValidateWorkflow_UnknownPhaseIsNotReported(t *testing.T) {
	text := strings.Replace(
		templateContent(t, "native"), "#### 3.2 Spec update", "#### 4.2 Spec update", 1)
	if strings.Contains(text, "#### 3.2 Spec update") {
		t.Fatal("前置条件不成立：Phase 3 的必做步没被改成 Phase 4")
	}
	// 前置条件自证：4.2 确实带 [required]，否则「没报」是因为压根没被扫到，
	// 用例就成了恒真的。
	if !strings.Contains(text, "#### 4.2 Spec update `[required · once]`") {
		t.Fatal("前置条件不成立：改后的 4.2 不再是 [required] 步骤")
	}
	if issues := workflow.ValidateWorkflow(&workflow.Workflow{Text: text}); len(issues) > 0 {
		t.Errorf("映射表里没有 Phase 4，不该对它下判据，实际报出：\n  %s",
			strings.Join(issues, "\n  "))
	}
}

// assertBlockRefs 断言某块正文里**实际**出现的引用字面量。
//
// 为什么用「字面量」而不是「展开后的步骤集合」：这里要证的只是
// 「改动真的落到文本上了」。用字面量就不用在测试里把区间再展开一遍——
// 那段逻辑正是被测对象的实现，在测试里重写它等于自己给自己作证。
// 展开是否正确由上面的 wantSilent / wantReported 断言负责。
func assertBlockRefs(t *testing.T, content, block string, want []string) {
	t.Helper()
	var got []string
	for _, m := range refRe.FindAllStringSubmatch(blockBodyOf(t, content, block), -1) {
		if m[3] != "" {
			got = append(got, m[1]+"."+m[2]+"-"+m[3]+"."+m[4])
			continue
		}
		got = append(got, m[1]+"."+m[2])
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s 块里的引用是 %v，want %v。改动没落到预期的那一处，"+
			"这条用例接下来断言的东西不是它自称的东西。", block, got, want)
	}
}

// TestCitesStepRecognizesEveryCitationForm：引用形态的独立守护。
//
// 为什么不并进上面的可达性用例：那份用例靠**两份模板恰好都绿**兜底，而两份模板
// 的引用写法恰好互补——base `in_progress` 块单独写 `Step 2.1` / `Step 2.2`，
// inline 块写 `steps 2.1 and 2.2`。删掉 base 块那两句、只留 inline 块时，
// 旧实现认不出并列的第二项，**两份模板一起变红**——但只在有人动了 base 块之后
// 才会暴露，那时已经晚了一轮。
//
// 这类「当前恰好没事」正是 req:workflow-surface-consistency#contract D1 的形状：块之间互相矛盾，只是被另一处
// 无意中兜住了。守护引用形态本身，才不依赖那处巧合。
func TestCitesStepRecognizesEveryCitationForm(t *testing.T) {
	cases := []struct {
		name string
		text string
		step string
		want bool
	}{
		// 三种写法对应两份模板各自的实际形态。
		{"native base 块：小写单点", "Step 2.2 dispatch the check agent", "2.2", true},
		{"native inline 块：并列（workflow.md:182 的真实写法）", "do steps 2.1 and 2.2 yourself", "2.2", true},
		{"tdd 块：区间", "Steps 2.1-2.3, for each requirement", "2.2", true},
		{"单点自身", "Step 2.1", "2.1", true},
		// 逗号并列与 then 并列。两条正则的**分隔符集合必须一致**：捕获组装不下
		// 的写法，切分时也无从谈起——只加一边会让 `Steps 2.1 then 2.2` 悄悄只认
		// 第一项，把 2.2 报成「无人引用」。
		{"逗号并列的第二项", "steps 2.1, 2.2 and 2.3", "2.3", true},
		{"then 并列的第二项", "Steps 2.1 then 2.2", "2.2", true},

		{"区间下界", "Steps 2.1-2.3", "2.1", true},
		{"区间上界", "Steps 2.1-2.3", "2.3", true},
		{"区间外的邻近号不误判", "Steps 2.1-2.3", "2.4", false},
		{"倒序区间不误判", "Steps 2.3-2.1", "2.0", false},

		// 跨阶段区间：拒绝**插值**，但端点是明写的编号，按字面计入。
		// 「块状态与阶段是否相符」是 stepReferencedInPhase 的职责，不在这里判——
		// 那是另一个函数、另一层断言，混进来会让两层一起被改坏却看不出来。
		{"跨阶段区间：拒绝凭空插值出 2.2", "Steps 2.1-3.1", "2.2", false},
		{"跨阶段区间：明写的下端仍算", "Steps 2.1-3.1", "2.1", true},
		{"跨阶段区间：明写的上端仍算", "Steps 2.1-3.1", "3.1", true},

		{"另一阶段的号", "Step 3.2 update the specs", "2.2", false},
		{"裸编号（无 step 前缀）不算引用", "see also 2.2 for details", "2.2", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := workflow.CitesStep(c.text, c.step); got != c.want {
				t.Errorf("citesStep(%q, %q) = %v, want %v", c.text, c.step, got, c.want)
			}
		})
	}
}

// TestCitationFormsSurviveWithoutTheRescuingBlock：回归护栏。
//
// 构造一份只靠 inline 块（并列写法）引用 Phase 2 的 workflow.md，确认
// 不变量不会把 2.2 报成「无人引用」。这正是旧实现的失败形态：base 块那句
// `Step 2.2` 一旦没了，并列写法立刻变成假缺陷。
func TestCitationFormsSurviveWithoutTheRescuingBlock(t *testing.T) {
	// 其余三个 Phase 2 变体都换成无关正文，只留 in_progress-inline 的并列写法。
	text := blankStateBlocks(t, workflow.DefaultWorkflowMD(),
		"in_progress", "in_progress-implement-inline", "in_progress-check-inline")
	if workflow.CitesStep(blockBodyOf(t, text, "in_progress"), "2.2") {
		t.Fatal("前置条件不成立：base in_progress 块仍引用 2.2")
	}
	// 前置条件自证：inline 块确实只剩并列写法这一处 Phase 2 引用。
	if !workflow.CitesStep(blockBodyOf(t, text, "in_progress-inline"), "2.2") {
		t.Fatal("前置条件不成立：inline 块的并列写法没能引用到 2.2")
	}
	if got := reportedSteps(workflow.ValidateWorkflow(&workflow.Workflow{Text: text})); got["2.2"] {
		t.Errorf("步骤 2.2 被误报成「无人引用」——并列写法没被认出来。报出：%v", keysOf(got))
	}
}

// blockBodyOf 取某状态块当前正文（用于在保留其余文字的前提下做局部替换）。
func blockBodyOf(t *testing.T, content, name string) string {
	t.Helper()
	for _, blk := range workflow.FindStateBlocks(content) {
		if blk.Name == name {
			return strings.Trim(blk.Body, "\n")
		}
	}
	t.Fatalf("模板里没有 [workflow-state:%s] 块", name)
	return ""
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
