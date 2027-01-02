package specrune

// req:breadcrumb-task-placeholder#breadcrumb-task-placeholder 的守护：块正文里的 `{task}` 是模板槽位，渲染时必须被填成
// 真实的活跃任务引用。
//
// 为什么「渲染后不含 `{task}`」这条断言要**逐状态逐块**跑而不能只跑一个：
// 八个块（native）与六个块（tdd）是同族形态，只测其中一条时，其余几条
// 漏改必然绿——只测一个正是本仓台账 N15 记的成因（同族形态只测一个成员，其余成员漏改必然全绿）。
// 故本文件的每条用例都逐块列举，没有一行只覆盖「流程状态」这一个成员。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

// taskSlotBlock 是「块名 → 该块里必须逐字保留的槽位行」的一张表。
//
// 刻意连整行一起钉而不只钉 `{task}` 三个字：R2 的要求是**模板一个字都不动**
// （删掉 `Active task: {task}` 那一行同样能消掉占位符，但会让模板偏离上游那份
// 22 平台共用的 workflow.md）。只钉 `{task}` 的话，把整行删掉再在别处补一个字
// 面量就能骗过它。
//
// `want` 是该块里带占位符的行原文，逐条钉住。
//
// 两种占位符形态要分清，否则会把计数与条目一起数错：**R1 只填 `{task}`**，
// 而 `completed` / `canceled` 块里另有 `<task>` 形态的命令示例引用
// （各 1 处与 4 处，三处副本同形）——那是上游写给人看的读法，不是渲染槽位，
// 本任务一个字不动。所以每块 `{task}` 恰好 1 处，`{task}` 的总处数
// （8 / 6 / 8）**不含** `<task>`。
//
// `<task>` 行也列进 `want`，是为了让它们跟 `{task}` 行一样被逐字钉住：
// 真要动它们是另一个裁决，不该被顺手改掉时只留下痕迹。
type taskSlotBlock struct {
	// name 是块在模板里的名字。
	name string
	// status 是传给 BuildBreadcrumb 的基础状态（路由前的 task status）。
	status string
	// config 是选中该块所需的 dispatch 配置；nil 表示默认 auto。
	config *config.Config
	want   []string
}

func dispatchBlock(kv map[string]any) *config.Config {
	return &config.Config{Raw: map[string]any{"dispatch": kv}}
}

// nativeSlotBlocks 是 native 模板（DefaultWorkflowMD）含槽位的 8 个块。
func nativeSlotBlocks() []taskSlotBlock {
	return []taskSlotBlock{
		{name: "planning", status: task.StatusPlanning,
			want: []string{"Phase 1 — Plan. Active task: {task}"}},
		{name: "planning-inline", status: task.StatusPlanning,
			config: dispatchBlock(map[string]any{"research": "inline"}),
			want:   []string{"Phase 1 — Plan (inline mode). Active task: {task}"}},
		{name: "in_progress", status: task.StatusInProgress,
			want: []string{"Phase 2 — Execute. Active task: {task}"}},
		{name: "in_progress-inline", status: task.StatusInProgress,
			config: dispatchBlock(map[string]any{"mode": "inline"}),
			want:   []string{"Phase 2 — Execute (inline mode). Active task: {task}"}},
		{name: "in_progress-implement-inline", status: task.StatusInProgress,
			config: dispatchBlock(map[string]any{"implement": "inline"}),
			want:   []string{"Phase 2 — Execute (implement inline). Active task: {task}"}},
		{name: "in_progress-check-inline", status: task.StatusInProgress,
			config: dispatchBlock(map[string]any{"check": "inline"}),
			want:   []string{"Phase 2 — Execute (check inline). Active task: {task}"}},
		{name: "completed", status: task.StatusCompleted,
			want: []string{"Phase 3 — Finish. Active task: {task}",
				"specrune task archive <task>"}},
		{name: "canceled", status: task.StatusCanceled,
			want: []string{"Task {task} was canceled", "specrune task show <task>",
				"specrune task archive <task>", "specrune task start <task>",
				"specrune task set-status <task>"}},
	}
}

// tddSlotBlocks 是 tdd 模板含槽位的 6 个块。
//
// tdd 只有 check 侧的两个 inline 变体（`in_progress-inline` /
// `in_progress-check-inline`）：2.1-2.3 本来由主会话执行，Phase 1 没有
// research 派发，所以没有 implement / planning 的 inline 块。
func tddSlotBlocks() []taskSlotBlock {
	return []taskSlotBlock{
		{name: "planning", status: task.StatusPlanning,
			want: []string{"Phase 1 — Plan. Active task: {task}"}},
		{name: "in_progress", status: task.StatusInProgress,
			want: []string{"Phase 2 — Execute (TDD). Active task: {task}"}},
		{name: "in_progress-inline", status: task.StatusInProgress,
			config: dispatchBlock(map[string]any{"mode": "inline"}),
			want:   []string{"Phase 2 — Execute (TDD, inline mode). Active task: {task}"}},
		{name: "in_progress-check-inline", status: task.StatusInProgress,
			config: dispatchBlock(map[string]any{"check": "inline"}),
			want:   []string{"Phase 2 — Execute (TDD, check inline). Active task: {task}"}},
		{name: "completed", status: task.StatusCompleted,
			want: []string{"Phase 3 — Finish. Active task: {task}",
				"specrune task archive <task>"}},
		{name: "canceled", status: task.StatusCanceled,
			want: []string{"Task {task} was canceled", "specrune task show <task>",
				"specrune task archive <task>", "specrune task start <task>",
				"specrune task set-status <task>"}},
	}
}

// writeSlotWorkflowMD 把一份 workflow.md 落进临时仓库，返回仓库根与读回的 Workflow。
//
// 刻意把 root 一起返回而不是让调用方从 w.Path 反推：那条路要么少一层
// Dir（落在 .specrune/ 上）要么多一层（跑到临时目录的父目录上），而本文件
// 有一处要拿 root 建真任务——错了就是「用例看着绿、其实在别处建了仓库」。
func writeSlotWorkflowMD(t *testing.T, content string) (string, *workflow.Workflow) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	path := filepath.Join(root, ".specrune", "workflow.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写 workflow.md 失败: %v", err)
	}
	w, err := workflow.LoadWorkflow(root)
	if err != nil {
		t.Fatalf("LoadWorkflow: %v", err)
	}
	return root, w
}

// TestTemplatesKeepTaskSlotLiteralsVerbatim 是 R2 的回归断言：
// 三处副本共 22 处字面量**逐字未变**。
//
// 钉的是「模板里槽位还在」而不是「渲染后没有槽位」——后者由
// TestBreadcrumbFillsTaskSlot 负责。这条钉住的是**另一条**可能的修法：
// 把 `Active task: {task}` 那一行删掉同样能让渲染产物干净，但会让模板偏离
// 上游那份 22 平台共用的 workflow.md，本仓库对上游的逐字对齐承诺就不成立了。
// 有了这条断言，那种修法会当场变红而不是静悄悄地改掉模板。
func TestTemplatesKeepTaskSlotLiteralsVerbatim(t *testing.T) {
	copies := []struct {
		name    string
		content string
		blocks  []taskSlotBlock
		want    int
	}{
		{"native", workflow.DefaultWorkflowMD(), nativeSlotBlocks(), 8},
		{"tdd", workflow.TDDWorkflowMD(), tddSlotBlocks(), 6},
		{"安装副本", installedWorkflowMD(t), nativeSlotBlocks(), 8},
	}
	for _, c := range copies {
		t.Run(c.name, func(t *testing.T) {
			blocks := blocksFrom(t, c.content)

			// 逐块钉住槽位行原文。少一块就是漏测——只测一个成员正是本任务
			// 要防的失效方式。
			for _, b := range c.blocks {
				body, ok := blocks[b.name]
				if !ok {
					t.Errorf("缺 %s 块", b.name)
					continue
				}
				for _, line := range b.want {
					if !strings.Contains(body, line) {
						t.Errorf("%s 块的槽位行被改了（应为逐字 %q）：\n%s", b.name, line, body)
					}
				}
			}

			// 总处数：三处副本加起来是 22。少一处说明有人删了行或多处被并掉。
			if n := strings.Count(c.content, "{task}"); n != c.want {
				t.Errorf("`{task}` 字面量 %d 处，want %d。\n"+
					"少了一处说明有人删了模板里的槽位行（R2：模板一个字都不动）；\n"+
					"多出一处说明新加了未登记的槽位。", n, c.want)
			}
		})
	}
}

// TestBreadcrumbFillsTaskSlot 钉 R1 + R6 的正面：逐块断言渲染产物里
// **不含** `{task}`，且正文里的任务引用就是传入的那个值。
//
// 两个模板各跑一遍：native 有 8 个含槽位的块，tdd 有 6 个。逐块列举而不是
// 只跑一个状态——同族形态只测一条时，其余几条漏改必然绿。
func TestBreadcrumbFillsTaskSlot(t *testing.T) {
	const taskID = "10-05-slot-demo"

	copies := []struct {
		name    string
		content string
		blocks  []taskSlotBlock
	}{
		{"native", workflow.DefaultWorkflowMD(), nativeSlotBlocks()},
		{"tdd", workflow.TDDWorkflowMD(), tddSlotBlocks()},
	}
	for _, c := range copies {
		t.Run(c.name, func(t *testing.T) {
			_, w := writeSlotWorkflowMD(t, c.content)
			for _, b := range c.blocks {
				// 变体块靠 dispatch 配置路由得到，所以这一行的 cfg 不是
				// 可有可无的装饰。platform 留空：块选择已与宿主无关。
				t.Run(b.name, func(t *testing.T) {
					crumb, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{
						TaskID: taskID,
						Status: b.status,
					}, b.config)
					if !ok {
						t.Fatal("BuildBreadcrumb 未产出")
					}
					// 本缺陷的直接反面：注入产物里不该再出现花括号槽位。
					if strings.Contains(crumb, "{task}") {
						t.Errorf("渲染产物仍含 `{task}` 占位符：\n%s", crumb)
					}
					// 只「不含」不够：可能整行被删了，那同样是模板偏离。
					// 正文里必须真的带上传入的任务引用。
					if !strings.Contains(crumb, taskID) {
						t.Errorf("渲染产物未带出任务引用 %q：\n%s", taskID, crumb)
					}
					// 槽位行必须还在，只是被填了值——R2 在渲染侧的对应形态。
					for _, line := range b.want {
						if strings.Contains(line, "{task}") {
							filled := strings.ReplaceAll(line, "{task}", taskID)
							if !strings.Contains(crumb, filled) {
								t.Errorf("槽位行未被填成 %q：\n%s", filled, crumb)
							}
						}
					}
				})
			}
		})
	}
}

// TestBreadcrumbKeepsSlotWhenTaskIDEmpty 钉 R3：空 TaskID 时原样保留 `{task}`。
//
// 独立用例，不靠「正常路径测不到」蒙混：`no_task` / `delegated` 两块本身不含
// 槽位，正常路径确实走不到「空 TaskID + 含槽位正文」，但用户自定义 workflow.md
// 完全可以写出这个组合，存量仓库里就可能有。
//
// 选「保留槽位」而不是填空串：填空串会产出 `Active task: `（尾部一个空格、
// 读起来像渲染坏了），而本仓库的降级哲学是「刻意让降级可见、不猜内容、
// 不静默跳过」（workflow.go 的 genericBreadcrumbBody 同款）。留着槽位让它自己
// 显形，用户看得见「这个块没填上」并去修 workflow.md。
func TestBreadcrumbKeepsSlotWhenTaskIDEmpty(t *testing.T) {
	_, w := writeSlotWorkflowMD(t, workflow.DefaultWorkflowMD())

	crumb, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{
		TaskID: "",
		Status: task.StatusInProgress,
	}, nil)
	if !ok {
		t.Fatal("BuildBreadcrumb 未产出")
	}
	if !strings.Contains(crumb, "Active task: {task}") {
		t.Errorf("空 TaskID 时槽位被替换掉了（应原样保留，让降级可见）：\n%s", crumb)
	}
	// 反向断言：不能是空串填空。那会产出 `Active task: `——尾部一个空格，
	// 读起来像渲染坏了。
	if strings.Contains(crumb, "Active task: \n") || strings.Contains(crumb, "Active task: \r\n") {
		t.Errorf("空 TaskID 被填成了空串（产出「Active task: 」）：\n%q", crumb)
	}
}

// TestBreadcrumbBodyCarriesRealBreadcrumbID 钉 AC1 的后半句：正文里的任务引用
// 是**真实的** `active.BreadcrumbID(root)` 值，而不是调用方随便传的字符串。
//
// 从磁盘出发：建真任务、绑指针、解析活跃任务，再拿 `BreadcrumbID(root)` 去渲染。
// 上面几条用例传的是字面量，那种写法分不清「传进来的值」与「该传的值」——
// 一条把 `active.TaskRef` 误当 TaskID 的接线照样绿。
//
// 这条用例有真实判别力：`CreateTask` 把 `task.json` 的 `id` 写成**裸 slug**，
// 而 `TaskRef` 是带日期前缀与 `.specrune/tasks/` 前缀的目录引用。两者字面不同，
// 所以「正文填的是哪个」能被断言区分开。frontmatter 里的 `id` 若被改回目录名
// （或反过来），这条会当场变红。
func TestBreadcrumbBodyCarriesRealBreadcrumbID(t *testing.T) {
	// SPECRUNE_REPO 会盖过 repoRoot（定位顺序 `--repo` → 环境变量 → CWD 向上找），
	// 开发机上恰好设了它就会让用例读到真实仓库。
	t.Setenv("SPECRUNE_REPO", "")
	t.Setenv(disk.EnvDeveloper, "")

	const key = "ws-slot-e2e"
	const slug = "slote2e"

	root, w := writeSlotWorkflowMD(t, workflow.DefaultWorkflowMD())

	res, err := CreateTask(root, task.CreateParams{
		Title:       "槽位填值端到端",
		Description: "d",
		Slug:        slug,
		Assignee:    "Tester",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := session.SetActiveTask(root, res.TaskRef, session.ResolveOptions{ContextKeyOverride: key}); err != nil {
		t.Fatalf("SetActiveTask: %v", err)
	}
	taskDir := filepath.Join(root, filepath.FromSlash(res.TaskRef))
	if _, err := SetTaskStatus(root, taskDir, task.StatusInProgress, ""); err != nil {
		t.Fatalf("置 in_progress: %v", err)
	}

	active := session.ResolveActiveTaskFull(root, session.ResolveOptions{ContextKeyOverride: key})
	status := session.DeriveWorkflowStatus(active)
	if status != task.StatusInProgress {
		t.Fatalf("前置不成立：workflow status = %q, want in_progress", status)
	}
	taskID := active.BreadcrumbID(root)

	// 前置自证：判别力来自 BreadcrumbID 与 TaskRef 的字面差异。两者若相等，
	// 下面的「填的是 BreadcrumbID 而不是 TaskRef」就无从断言了。
	if taskID != slug {
		t.Fatalf("前置不成立：BreadcrumbID = %q, want %q（task.json 的 id 是裸 slug）", taskID, slug)
	}
	if taskID == active.TaskRef {
		t.Fatalf("前置不成立：BreadcrumbID 与 TaskRef 同为 %q，本用例失去判别力", taskID)
	}

	crumb, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{
		TaskID: active.BreadcrumbID(root),
		Status: status,
	}, nil)
	if !ok {
		t.Fatal("BuildBreadcrumb 未产出")
	}
	if !strings.Contains(crumb, "Active task: "+slug) {
		t.Errorf("正文未带出真实的 BreadcrumbID %q：\n%s", slug, crumb)
	}
	if strings.Contains(crumb, "{task}") {
		t.Errorf("渲染产物仍含 `{task}` 占位符：\n%s", crumb)
	}
	if strings.Contains(crumb, active.TaskRef) {
		t.Errorf("正文填的是 TaskRef %q 而非 BreadcrumbID %q：\n%s", active.TaskRef, slug, crumb)
	}
}

// TestSlotlessBlocksRenderUnchanged 钉 AC 的反向一条：`no_task` 与 `delegated`
// 两块不含槽位，整块渲染产物必须**逐字**等于「首行 + 模板块正文」。
//
// 刻意传一个**非空** TaskID：这两块与任务无关，替换逻辑若写错（例如无条件往
// 正文里插任务引用），只有在这个组合下才现形。断言整块逐字相等而不是
// 「不含某个词」——后者对「整行被删」这类失效是绿的。
//
// 首行本来就带 `Task: <id> (<status>)`（req:breadcrumb-task-placeholder#breadcrumb-task-placeholder 明确接受这处与首行的冗余），
// 所以逐字基准里必须把它算进去；TaskID 是否落进**正文**由下面单独断言。
func TestSlotlessBlocksRenderUnchanged(t *testing.T) {
	_, w := writeSlotWorkflowMD(t, workflow.DefaultWorkflowMD())
	const taskID = "10-05-slot-demo"

	for _, status := range []string{workflow.StatusNoTask, workflow.StatusDelegated} {
		t.Run(status, func(t *testing.T) {
			crumb, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{
				TaskID: taskID,
				Status: status,
			}, nil)
			if !ok {
				t.Fatal("BuildBreadcrumb 未产出")
			}
			body := w.StateBlockText(status)
			if body == "" {
				t.Fatalf("%s 块不存在，前置不成立", status)
			}
			// 前置：这两块的模板正文里本来就没有槽位，否则本用例测不到东西。
			if strings.Contains(body, "{task}") {
				t.Fatalf("前置不成立：%s 模板块里竟含 `{task}`，本用例的「逐字未变」无从谈起", status)
			}

			want := "<workflow-state>\nTask: " + taskID + " (" + status + ")\n" +
				body + "\n</workflow-state>"
			if crumb != want {
				t.Errorf("%s 渲染产物不是逐字未变。\n期望：\n%s\n实际：\n%s", status, want, crumb)
			}

			// TaskID 只允许出现在首行，不得进正文——这两块与任务无关。
			if strings.Contains(body, taskID) {
				t.Errorf("%s 块正文被注入了任务引用（该块与任务无关）：\n%s", status, body)
			}
		})
	}
}
