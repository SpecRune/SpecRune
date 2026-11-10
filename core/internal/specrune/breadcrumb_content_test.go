package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// req:consistency#breadcrumb-routing 的守护：面包屑块要能驱动 step、唤醒 skill。
//
// 这些断言守护的是**块的内容**。可达性（`completed` 块渲染不渲染得出）
// 由 req:task-lifecycle#terminal-state-done-merge 的 terminal_reachable_test.go 钉住，本文件不重复——两者守护的是
// 不同东西：那是「块出不出得来」，这是「出来的东西有没有用」。

// blockRe 抓一个块的正文。捕获组 1 是起始状态名、组 2 是正文、组 3 是结束状态名。
//
// 刻意**不用反向引用** `\1` 来要求首尾同名：Go 的 regexp 走 RE2，不支持反向引用，
// MustCompile 会直接 panic。改成两组分别捕获、由 blocksFrom 比对。
var blockRe = regexp.MustCompile(`(?s)\[workflow-state:([a-z_-]+)\]\n(.*?)\n\[/workflow-state:([a-z_-]+)\]`)

// blocksFrom 解析一份 workflow.md 文本，返回 状态名 → 正文。
func blocksFrom(t *testing.T, text string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, m := range blockRe.FindAllStringSubmatch(text, -1) {
		if m[1] != m[3] {
			// 起始与结束标记不同名，说明跨越了块边界——正则贪婪到了错误的位置。
			// 这本身是模板损坏的信号，不能静默产出一个拼接出来的假块。
			t.Fatalf("块标记不匹配：起始 %q 结束 %q", m[1], m[3])
		}
		out[m[1]] = m[2]
	}
	return out
}

// normWS 折叠所有空白为单个空格，把折行差异从内容断言里抹掉。
func normWS(s string) string { return strings.Join(strings.Fields(s), " ") }

// hasNorm 断言 body 含 needle，**忽略折行**。
//
// 为什么所有内容断言都要走它：块正文是硬折行的散文，needle 只要跨过一次折行
// 就会被换行符劈成两半，于是「把同一句话重新折行」这种零信息改动会让断言误报。
// 本文件已经踩过一次这个坑（抄 delegated 块时把换行抄在 `Do` / `not invent`
// 之间，测试报「delegated 被改」，实际一字未改）。折行不是契约，逐字比对才是。
func hasNorm(body, needle string) bool { return strings.Contains(normWS(body), normWS(needle)) }

// templateBlocks 解析内置模板（生成侧真值）。
func templateBlocks(t *testing.T) map[string]string {
	t.Helper()
	return blocksFrom(t, DefaultWorkflowMD())
}

// installedBlocks 解析本仓库的安装副本 `.specrune/workflow.md`。
//
// 刻意读仓库根那份而不是另造 fixture：req:consistency#breadcrumb-routing R7 要求模板与安装副本逐字一致，
// 那是本任务唯一的双份真值关系，测试必须对着真实安装产物断言。
// core/ 是独立 module，测试工作目录是包目录（core/internal/specrune），
// 故回退三级到仓库根——两级会落在 core/ 上，那儿没有 .specrune。
func installedBlocks(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".specrune", "workflow.md"))
	if err != nil {
		t.Fatalf("读安装副本失败: %v", err)
	}
	return blocksFrom(t, string(raw))
}

// TestBreadcrumbBlocksNameSkillsAndSteps：R1+R2。
//
// 审计的三个 0 就在这里被钉住：块里 skill 名 0 个、step id 0 个。
func TestBreadcrumbBlocksNameSkillsAndSteps(t *testing.T) {
	blocks := templateBlocks(t)

	// R1：该点名的 skill 必须出现。
	wantSkill := map[string]string{
		"no_task":                      "specrune-brainstorm",
		"planning":                     "specrune-brainstorm",
		"planning-inline":              "specrune-brainstorm",
		"in_progress":                  "specrune-before-dev",
		"in_progress-inline":           "specrune-before-dev",
		"in_progress-implement-inline": "specrune-before-dev",
		"in_progress-check-inline":     "specrune-before-dev",
		"completed":                    "specrune-update-spec",
	}
	for name, skill := range wantSkill {
		body, ok := blocks[name]
		if !ok {
			t.Errorf("缺 %s 块", name)
			continue
		}
		if !hasNorm(body, skill) {
			t.Errorf("%s 块未点名 %s：\n%s", name, skill, body)
		}
	}

	// R2：给出 step id 与取全文命令的块，必须两样都有。
	//
	// 三块刻意豁免，各有不同理由——豁免本身是设计的一部分：
	//   delegated — 纯禁令，按设计不对应任何 step（req:consistency#breadcrumb-routing 判据 5）
	//   no_task   — 还在 Phase 1 **之前**，没有任务可对应；它给的是建任务命令本身
	//   canceled  — 已**出流程**（被放弃），没有下一步可指向
	stepRe := regexp.MustCompile(`\b[123]\.[1-5]\b`)
	exempt := map[string]string{
		"delegated": "纯禁令，不对应 step",
		"no_task":   "Phase 1 之前，没有任务可对应",
		"canceled":  "已出流程，没有下一步可指向",
	}
	for name, body := range blocks {
		if why, ok := exempt[name]; ok {
			_ = why
			continue
		}
		if !stepRe.MatchString(body) {
			t.Errorf("%s 块没有 step id，模型无法据此决定调 --step N.N：\n%s", name, body)
		}
		if !hasNorm(body, "specrune context --mode phase --step N.N") {
			t.Errorf("%s 块未给出取 step 全文的命令：\n%s", name, body)
		}
	}
}

// TestInProgressNamesThePhase3Entry：R3。
//
// req:task-lifecycle#terminal-state-done-merge 让 completed 变可达之后，task finish 是唯一的入口。块里不说它，
// Phase 3 就没有自动入口——这是 req:task-lifecycle#terminal-state-done-merge 之后仍然存在的最后一段断链。
func TestInProgressNamesThePhase3Entry(t *testing.T) {
	blocks := templateBlocks(t)
	body := blocks["in_progress"]
	if !hasNorm(body, "specrune task finish") {
		t.Errorf("in_progress 块未点名 task finish（进入 Phase 3 的唯一入口）：\n%s", body)
	}
	if !hasNorm(body, "Phase 3") {
		t.Errorf("in_progress 块未提 Phase 3：\n%s", body)
	}
}

// TestCompletedCarriesTheTwoJudgmentRules：R4。
//
// 改块之前它只有一句「Update any spec this change made stale」——照字面执行
// 等于无条件改 spec，而 3.3 正文明确禁止。**块在教一件正文禁止的事，
// 比没有块更糟。**
func TestCompletedCarriesTheTwoJudgmentRules(t *testing.T) {
	body := templateBlocks(t)["completed"]
	if !hasNorm(body, "specrune-update-spec") {
		t.Errorf("completed 块未点名 specrune-update-spec：\n%s", body)
	}
	for _, must := range []string{
		"Read the target spec", // 先读目标文件，重复小节比缺失更糟
		"typo-level changes",   // typo 级别更新
	} {
		if !hasNorm(body, must) {
			t.Errorf("completed 块丢了判断规则 %q（3.3 正文里有，块里必须有）：\n%s", must, body)
		}
	}
}

// TestCanceledBlockExists：R5。
//
// req:task-lifecycle#terminal-state-done-merge 把 done 并入 completed 之后，canceled 是唯一无块的状态，会落
// genericBreadcrumbBody 那句零信息兜底。这块的首要职责是阻止模型对已放弃的
// 任务跑 finish。
func TestCanceledBlockExists(t *testing.T) {
	blocks := templateBlocks(t)
	body, ok := blocks["canceled"]
	if !ok {
		t.Fatal("缺 canceled 块")
	}
	if strings.TrimSpace(body) == "" {
		t.Error("canceled 块正文为空")
	}
	if !hasNorm(body, "must not be flipped back to completed") {
		t.Errorf("canceled 块未禁止翻回 completed：\n%s", body)
	}
	for _, cmd := range []string{"specrune task show", "specrune task start", "specrune task set-status"} {
		if !hasNorm(body, cmd) {
			t.Errorf("canceled 块缺命令 %q：\n%s", cmd, body)
		}
	}
	// 「重新捡起」现在只要一条命令：req:task-workflow#task-start-revives-canceled 让 `task start` 直接把 canceled 翻成
	// in_progress 并留痕。此前只写 start 的块会把用户送进一条死路——start 保留
	// canceled，随后 task finish 按 req:task-lifecycle#task-cancel-and-setmeta 把它挡死。
	if !hasNorm(body, "specrune task start <task>") {
		t.Errorf("canceled 块未给出捡回用的 task start:\n%s", body)
	}
	// 反向断言：旧的「需要两条命令、任一顺序」指引在 req:task-workflow#task-start-revives-canceled 之后**主动有害**——
	// 它把用户领去执行一条多余的命令。
	for _, stale := range []string{"you need both", "either order", "set-status <task> in_progress\n  specrune task start"} {
		if strings.Contains(body, stale) {
			t.Errorf("canceled 块仍要求两条命令（req:task-workflow#task-start-revives-canceled 后多余且有害）%q：\n%s", stale, body)
		}
	}
	// 翻回只改状态，不知道 Phase 内进度——必须提示用 --note 补，否则捡回
	// 就是静默从 Phase 起点重走（R3）。
	if !hasNorm(body, `--note`) {
		t.Errorf("canceled 块未提示用 --note 说明进度（req:task-workflow#task-start-revives-canceled R3）：\n%s", body)
	}
	// 刻意豁免：canceled 不对应任何 step，不该有 step id。
	if stepRe := regexp.MustCompile(`\b[123]\.[1-5]\b`); stepRe.MatchString(body) {
		t.Errorf("canceled 块不该有 step id（它不对应任何 step）：\n%s", body)
	}
}

// TestInProgressInlineKeepsCheckManifest：审计确认的缺陷——
// inline 变体把 2.2 唯一的锚点 check.jsonl 整个删掉了，
// 于是 inline 模式下 check 阶段失去存在依据。
func TestInProgressInlineKeepsCheckManifest(t *testing.T) {
	body := templateBlocks(t)["in_progress-inline"]
	if !hasNorm(body, "check.jsonl") {
		t.Errorf("in_progress-inline 块丢了 check.jsonl（2.2 唯一锚点）：\n%s", body)
	}
}

// TestInProgressBlocksCarryReviewLoop：Phase 2 的四个 native 变体都必须表达
// fresh check → fix → repeat。只写「dispatch check and fix」会让模型停在单轮，
// 而 review 闭环没有硬闸门，文案丢了就静默退回旧行为。
func TestInProgressBlocksCarryReviewLoop(t *testing.T) {
	blocks := templateBlocks(t)
	for _, name := range []string{
		"in_progress", "in_progress-inline",
		"in_progress-implement-inline", "in_progress-check-inline",
	} {
		body, ok := blocks[name]
		if !ok {
			t.Errorf("缺 %s 块", name)
			continue
		}
		for _, must := range []string{
			"review.md", "fresh", "green", "no new blocker/major",
			"closed", "specrune task finish",
		} {
			if !containsFold(body, must) {
				t.Errorf("%s 块缺 %q（review 闭环在逐轮通道里丢了）：\n%s", name, must, body)
			}
		}
	}
}

// TestInProgressBlocksTrackWithHostTodoTool：逐轮注入的 todo 跟踪指令行
// 与 review 闭环文案同类——没有硬断言就会静默丢。in_progress 是唯一该出现
// 它的状态：planning / 终态 / delegated（子代理态）出现即是泄漏。
//
// 两份模板源各自断言：native 4 个 in_progress 变体、tdd 3 个（tdd 没有
// implement-inline 变体）。安装副本由 TestTemplateAndInstalledCopiesMatch
// 逐字钉住，此处不重复。
func TestInProgressBlocksTrackWithHostTodoTool(t *testing.T) {
	sources := []struct {
		name     string
		text     string
		withTodo []string
	}{
		{"DefaultWorkflowMD", DefaultWorkflowMD(), []string{
			StatusInProgress, StatusInProgressInline,
			StatusInProgressImplementInline, StatusInProgressCheckInline,
		}},
		{"tddWorkflowMD", tddWorkflowMD(), []string{
			StatusInProgress, StatusInProgressInline, StatusInProgressCheckInline,
		}},
	}
	// 非 in_progress 块一律不该有 todo 指令；tdd 缺的块（planning-inline 等）
	// 跳过——它缺哪些块由 tdd_dispatch_test.go 的模板形状断言钉住。
	banned := []string{
		StatusNoTask, StatusPlanning, StatusPlanningInline,
		StatusCompleted, StatusCanceled, StatusDelegated,
	}

	for _, src := range sources {
		blocks := blocksFrom(t, src.text)
		for _, name := range src.withTodo {
			body, ok := blocks[name]
			if !ok {
				t.Errorf("%s: 缺 %s 块", src.name, name)
				continue
			}
			if !hasNorm(body, "todo tool when it has one") {
				t.Errorf("%s: %s 块丢了 todo 跟踪指令（逐轮通道里静默退回旧行为）：\n%s", src.name, name, body)
			}
		}
		for _, name := range banned {
			body, ok := blocks[name]
			if !ok {
				continue
			}
			if strings.Contains(body, "todo tool") {
				t.Errorf("%s: %s 块不该出现 todo 指令（todo 跟踪只属于 in_progress）：\n%s", src.name, name, body)
			}
		}
	}
}

// TestImplementInlineBlockFixesInSession：dispatch.implement=inline 时 2.3 的
// fix 轮必须由主会话执行——该变体存在的意义就是不派发 implement 子代理。
// 只锁 review.md/fresh/green 关键词的守护看不出执行者矛盾（F2）。
func TestImplementInlineBlockFixesInSession(t *testing.T) {
	body, ok := templateBlocks(t)["in_progress-implement-inline"]
	if !ok {
		t.Fatal("缺 in_progress-implement-inline 块")
	}
	if !hasNorm(body, "implement in this session") {
		t.Errorf("implement-inline 块未声明 2.1 由本会话执行：\n%s", body)
	}
	if !hasNorm(body, "Step 2.3 fix open findings yourself") {
		t.Errorf("implement-inline 块的 2.3 未把 fix 交给主会话：\n%s", body)
	}
	if hasNorm(body, "dispatch specrune-implement") {
		t.Errorf("implement-inline 块仍要求派发 implement 子代理（与 2.1 自相矛盾）：\n%s", body)
	}
}

// TestBreadcrumbBlocksStayShort：R6。
//
// 块是逐轮注入的，每块每轮都付成本。塞满等于把 start.md 的整张路由表搬进上下文。
// 上限 6 行：200 tok 的逐轮预算里，面包屑自己最多占一半。
func TestBreadcrumbBlocksStayShort(t *testing.T) {
	for name, body := range templateBlocks(t) {
		if n := len(strings.Split(body, "\n")); n > 6 {
			t.Errorf("%s 块 %d 行，超过 6 行上限：\n%s", name, n, body)
		}
	}
}

// delegatedBlockUnchanged 是 req:consistency#breadcrumb-routing 判据 5 的刻意豁免项。
//
// delegated 是纯禁令，按设计不对应任何 step，也不该出现 skill 名——硬塞编号
// 是造假。本测试是**绊线**：防止后续有人「顺手统一风格」把它改成带 step 的块。
// 真要改它，必须先想清楚子代理该不该看到 step 指引，并同步删掉这条断言。
//
// 这段常量是块正文的**手工转抄**，比较时按 normWS 归一化空白：折行位置不是
// 契约，一个词一个字没动却因为重新折行而报「被改了」是纯噪声（本文件已经吃过
// 一次这种亏）。任何**词句**改动仍然会被抓到，那才是判据 5 要防的事。
const delegatedBlockUnchanged = `You are a subagent session: your task context arrives in the curated prompt,
not via a session pointer. Do not create, start, finish, or set the status of
tasks - that belongs to the main session. If reality contradicts this block,
report the mismatch to the main session and continue your assigned work. Do
not invent a task to fix it.`

func TestDelegatedBlockUnchanged(t *testing.T) {
	body, ok := templateBlocks(t)["delegated"]
	if !ok {
		t.Fatal("缺 delegated 块")
	}
	if normWS(strings.TrimSpace(body)) != normWS(delegatedBlockUnchanged) {
		t.Errorf("delegated 块被改了。\nreq:consistency#breadcrumb-routing 判据 5 明确豁免它（纯禁令，不对应 step）。\n"+
			"若确要改，先回答：子代理该不该看到 step 指引？然后同步删掉本测试。\n\n实际：\n%s", body)
	}
	// 判据 5 的**实质**不变量，比逐字比对更抗漂移：纯禁令里一旦出现
	// step 编号或 skill 名，就说明有人给它塞了路由信息。
	if stepRe := regexp.MustCompile(`\b[123]\.[1-5]\b`); stepRe.MatchString(body) {
		t.Errorf("delegated 块不该有 step id（纯禁令）：\n%s", body)
	}
	if skillRe := regexp.MustCompile(`specrune-[a-z]+`); skillRe.MatchString(body) {
		t.Errorf("delegated 块不该点名 skill（纯禁令）：\n%s", body)
	}
}

// TestTemplateAndInstalledCopiesMatch：R7。
//
// 新装走模板、存量走安装文件。两条路不同步 = 两种行为。
// 这是本任务唯一的双份真值关系，必须钉住。
func TestTemplateAndInstalledCopiesMatch(t *testing.T) {
	tpl := templateBlocks(t)
	inst := installedBlocks(t)

	if len(tpl) != 10 {
		t.Errorf("模板块数 = %d, want 10", len(tpl))
	}
	if len(inst) != len(tpl) {
		t.Errorf("安装副本块数 = %d, 模板 = %d", len(inst), len(tpl))
	}
	for name, want := range tpl {
		got, ok := inst[name]
		if !ok {
			t.Errorf("安装副本缺 %s 块", name)
			continue
		}
		if got != want {
			t.Errorf("%s 块两份不一致：\n模板：\n%s\n安装副本：\n%s", name, want, got)
		}
	}
	for name := range inst {
		if _, ok := tpl[name]; !ok {
			t.Errorf("安装副本多出 %s 块，模板里没有", name)
		}
	}
}

// TestBreadcrumbRendersEachBlock：实跑快照。
//
// 只测「块里有没有这个词」不够——要断言渲染出来的**产物**含它，
// 否则「块写对了但没被选中渲染」这类错会漏过去。
func TestBreadcrumbRendersEachBlock(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	path := filepath.Join(root, ".specrune", "workflow.md")
	if err := os.WriteFile(path, []byte(DefaultWorkflowMD()), 0o600); err != nil {
		t.Fatalf("写 workflow.md 失败: %v", err)
	}
	w, err := LoadWorkflow(root)
	if err != nil {
		t.Fatalf("LoadWorkflow: %v", err)
	}

	want := map[string]string{
		StatusNoTask:     "specrune-brainstorm",
		StatusPlanning:   "specrune-brainstorm",
		StatusInProgress: "specrune-before-dev",
		StatusCompleted:  "specrune-update-spec",
		StatusCanceled:   "specrune task show",
	}
	for status, must := range want {
		crumb, ok := BuildBreadcrumb(w, BreadcrumbInput{Status: status}, nil)
		if !ok {
			t.Errorf("%s: BuildBreadcrumb 未产出", status)
			continue
		}
		if !strings.Contains(crumb, must) {
			t.Errorf("%s 渲染产物缺 %q：\n%s", status, must, crumb)
		}
	}
}
