package specrune

// 复杂任务拆分机制的判据与查询（req:task-decomposition#task-decomposition-contract）。
//
// 这里锁的是「不报错的错法」：阈值算错不会抛异常，只会让闸门该拦的没拦；
// 依赖判据把 canceled 当满足不会报错，只会让后继任务在放弃的切片上开工；
// 脏依赖不告警不会报错，只会让 agent 在错误的树上取活。三条都只能靠断言钉住。

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePRD(t *testing.T, dir, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, FilePRD)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// 明确的验收清单在启动提示和 Goal 预览中必须同数，包含已勾选项。
func TestTaskComplexityGoalAcceptance(t *testing.T) {
	raw, err := os.ReadFile("testdata/goal-acceptance.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string `json:"name"`
		PRD   string `json:"prd"`
		Count int    `json:"count"`
	}
	if err := jsonv2.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			dir := writeTaskForDecompose(t, t.TempDir(), "10-25-acceptance", "", nil)
			writePRD(t, dir, tc.PRD)
			task, err := LoadTask(dir)
			if err != nil || task == nil {
				t.Fatalf("LoadTask: %v", err)
			}
			got := TaskComplexityFor(task)
			if got.Acceptance != tc.Count || got.Over != (tc.Count > DefaultAcceptanceThreshold) {
				t.Fatalf("验收应为 %d 条，实际 %+v", tc.Count, got)
			}
			items, err := GoalCriteria(tc.PRD)
			if err != nil || items == nil || len(items) != tc.Count {
				t.Fatalf("Goal 应为 %d 条，实际 %q, %v", tc.Count, items, err)
			}
		})
	}
}

// TestTaskComplexityCountsStructure：两个信号各自按规定的语法计数。
func TestTaskComplexityCountsStructure(t *testing.T) {
	dir := t.TempDir()
	path := writePRD(t, dir, `# 任务

## 验收标准

- [ ] 第一条
- [x] 第二条（已完成同样算一条）
- 没有 checkbox 的普通列表不算
- [ ] 第三条

## 交付物

- 甲
- 乙

1. 丙
2. 丁

## 其他

- [ ] 不在两个标题下，不算
`)
	got := TaskComplexity(path)
	if got.Acceptance != 3 {
		t.Errorf("Acceptance = %d, want 3（只数 checkbox 行）", got.Acceptance)
	}
	if got.Deliverables != 4 {
		t.Errorf("Deliverables = %d, want 4（无序与有序列表都算）", got.Deliverables)
	}
	if got.Over {
		t.Errorf("3/4 不应超阈值（5/3 里的交付物 4 > 3 应当超）：Reasons=%v", got.Reasons)
	}
}

// TestTaskComplexityMissingHeadingCountsZero：标题缺失或内容不是列表 → 0，不报错。
//
// 这条是「闸门不能因为 PRD 格式自由就误拦」的守护：解析失败必须是**静默的 0**，
// 而不是一个 error——否则老仓库里所有写法随意的 PRD 都会把 start 挡住。
func TestTaskComplexityMissingHeadingCountsZero(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"没有任何二级标题", "# 任务\n\n随便写点什么。\n"},
		{"标题拼错", "# 任务\n\n## Acceptance\n\n- [ ] a\n- [ ] b\n"},
		{"章节正文不是列表", "# 任务\n\n## 验收标准\n\n一段话，不是列表。\n"},
		{"空文件", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writePRD(t, t.TempDir(), tc.body)
			got := TaskComplexity(path)
			if got.Acceptance != 0 || got.Deliverables != 0 {
				t.Fatalf("解析失败应计 0，得到 %d/%d", got.Acceptance, got.Deliverables)
			}
			if got.Over {
				t.Fatal("解析失败不得判超阈值")
			}
		})
	}

	// prd.md 根本不存在同样计 0，不 panic。
	got := TaskComplexity(filepath.Join(t.TempDir(), "nope", FilePRD))
	if got.Acceptance != 0 || got.Over {
		t.Fatalf("缺 prd.md 应计 0 且不超阈值，得到 %+v", got)
	}
}

// TestTaskComplexityEnglishHeadings：英文别名与中文等价。
func TestTaskComplexityEnglishHeadings(t *testing.T) {
	path := writePRD(t, t.TempDir(), `# Task

## Acceptance Criteria

- [ ] one
- [ ] two

## Deliverables

- a
`)
	got := TaskComplexity(path)
	if got.Acceptance != 2 || got.Deliverables != 1 {
		t.Fatalf("英文标题应等价于中文，得到 %d/%d", got.Acceptance, got.Deliverables)
	}
}

// TestTaskComplexityThresholdOverride：meta.decompose_threshold 覆盖缺省阈值。
func TestTaskComplexityThresholdOverride(t *testing.T) {
	root := t.TempDir()
	dir := writeTaskForDecompose(t, root, "10-25-dth", "", map[string]any{
		"decompose_threshold": "2/1",
	})
	writePRD(t, dir, `# 任务

## 验收标准

- [ ] a
- [ ] b
- [ ] c

## 交付物

- 甲
`)
	task, err := LoadTask(dir)
	if err != nil || task == nil {
		t.Fatalf("LoadTask: %v", err)
	}
	got := TaskComplexityFor(task)
	if got.ThresholdAcc != 2 || got.ThresholdDel != 1 {
		t.Fatalf("阈值覆盖未生效：%d/%d", got.ThresholdAcc, got.ThresholdDel)
	}
	if !got.Over {
		t.Fatalf("3 > 2 且 1 不 > 1，应判超阈值：%+v", got)
	}
	if len(got.Reasons) != 1 || !strings.Contains(got.Reasons[0], "验收标准 3 条") {
		t.Fatalf("Reasons 应点名超出的信号与阈值，得到 %v", got.Reasons)
	}
}

// TestTaskComplexityBadThresholdFallsBack：阈值写坏退回缺省，而不是判 0 或报错。
func TestTaskComplexityBadThresholdFallsBack(t *testing.T) {
	for _, raw := range []string{"", "5", "a/b", "5/", "-1/3", "5/-2"} {
		acc, del, ok := ParseDecomposeThreshold(raw)
		if ok {
			t.Errorf("ParseDecomposeThreshold(%q) 应判无效，得到 %d/%d", raw, acc, del)
		}
	}
	root := t.TempDir()
	dir := writeTaskForDecompose(t, root, "10-25-bad", "", map[string]any{
		"decompose_threshold": "oops",
	})
	writePRD(t, dir, "# 任务\n\n## 验收标准\n\n- [ ] a\n")
	task, _ := LoadTask(dir)
	got := TaskComplexityFor(task)
	if got.ThresholdAcc != DefaultAcceptanceThreshold || got.ThresholdDel != DefaultDeliverableThreshold {
		t.Fatalf("坏阈值应退回缺省，得到 %d/%d", got.ThresholdAcc, got.ThresholdDel)
	}
}

func writeTaskForDecompose(t *testing.T, root, name, reason string, meta map[string]any) string {
	t.Helper()
	dir := filepath.Join(TasksDir(root), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{
		"id": name, "name": name, "title": name, "description": "d", "status": StatusPlanning,
	}
	if reason != "" {
		data["decompose_reason"] = reason
	}
	if meta != nil {
		data["meta"] = meta
	}
	if err := WriteTaskJSON(filepath.Join(dir, FileTaskJSON), data); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestDepSatisfiedExcludesCanceled：终态才满足，canceled 不算。
//
// 两值必须分开断言：只测 completed 会放过「把 canceled 也算满足」的实现，
// 而那正是 req:task-decomposition#dep-satisfied 明令禁止的形态。
func TestDepSatisfiedExcludesCanceled(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		status string
		want   bool
	}{
		{StatusCompleted, true},
		{StatusDone, true}, // 读侧仍认老仓库的 done
		{StatusCanceled, false},
		{StatusPlanning, false},
		{StatusInProgress, false},
	}
	for _, tc := range cases {
		t.Run(tc.status, func(t *testing.T) {
			name := "09-01-dep-" + tc.status
			dir := filepath.Join(TasksDir(root), name)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := WriteTaskJSON(filepath.Join(dir, FileTaskJSON), map[string]any{
				"id": name, "name": name, "title": name, "status": tc.status,
			}); err != nil {
				t.Fatal(err)
			}
			if got := DepSatisfied(root, name); got != tc.want {
				t.Errorf("DepSatisfied(%s) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
	if DepSatisfied(root, "09-01-does-not-exist") {
		t.Error("不存在的依赖不得被当作满足")
	}
	if !DepSatisfied(root, "") {
		t.Error("空依赖不构成阻塞")
	}
}

// TestDepSatisfiedReadsArchived：依赖已归档时以归档里的状态为准。
func TestDepSatisfiedReadsArchived(t *testing.T) {
	root := t.TempDir()
	arch := filepath.Join(ArchiveDir(root), "2026-10", "09-01-archived-done")
	if err := os.MkdirAll(arch, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteTaskJSON(filepath.Join(arch, FileTaskJSON), map[string]any{
		"id": "archived-done", "name": "archived-done", "title": "t", "status": StatusCompleted,
	}); err != nil {
		t.Fatal(err)
	}
	if !DepSatisfied(root, "09-01-archived-done") {
		t.Error("已归档的 completed 依赖应算满足")
	}
}

// seedGraph 建一棵父任务 + 若干子任务的树。
//
// deps 是「子任务名 → 依赖名列表」，children 的顺序即 children 数组的顺序。
func seedGraph(t *testing.T, root, parent string, children []string, deps map[string][]string, statuses map[string]string) {
	t.Helper()
	pdir := filepath.Join(TasksDir(root), parent)
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteTaskJSON(filepath.Join(pdir, FileTaskJSON), map[string]any{
		"id": parent, "name": parent, "title": parent, "description": "d",
		"status": StatusInProgress, "children": refsToAny(children),
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range children {
		dir := filepath.Join(TasksDir(root), c)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		data := map[string]any{
			"id": c, "name": c, "title": "标题 " + c, "description": "d",
			"status": statusOf(statuses, c), "parent": parent,
		}
		if d := deps[c]; len(d) > 0 {
			data["depends_on"] = refsToAny(d)
		}
		if err := WriteTaskJSON(filepath.Join(dir, FileTaskJSON), data); err != nil {
			t.Fatal(err)
		}
	}
}

func statusOf(m map[string]string, k string) string {
	if s, ok := m[k]; ok {
		return s
	}
	return StatusPlanning
}

// TestNextSubtasksReadyBlockedWarnings：ready / blocked / warnings 三条路径。
func TestNextSubtasksReadyBlockedWarnings(t *testing.T) {
	root := t.TempDir()
	parent := "10-25-parent"
	children := []string{"10-25-a", "10-25-b", "10-25-c"}
	seedGraph(t, root, parent, children, map[string][]string{
		"10-25-b": {"10-25-a"},            // a 未完成 → blocked
		"10-25-c": {"10-25-a", "10-25-x"}, // x 不存在 → 该依赖告警并忽略
	}, map[string]string{
		"10-25-a": StatusInProgress,
	})

	res, err := NextSubtasks(root, parent)
	if err != nil {
		t.Fatalf("NextSubtasks: %v", err)
	}
	if res.Parent != parent {
		t.Errorf("Parent = %q", res.Parent)
	}
	// a 无依赖 → ready；c 的依赖里只有 a 有效，a 未完成 → 也 blocked。
	var ready []string
	for _, r := range res.Ready {
		ready = append(ready, r.Ref)
	}
	if strings.Join(ready, ",") != "10-25-a" {
		t.Errorf("ready = %v, want [10-25-a]", ready)
	}
	blocked := map[string][]string{}
	for _, b := range res.Blocked {
		blocked[b.Ref] = b.WaitingOn
	}
	if len(blocked["10-25-b"]) != 1 || blocked["10-25-b"][0] != "10-25-a" {
		t.Errorf("b 应被 a 挡住，得到 %v", blocked["10-25-b"])
	}
	if len(blocked["10-25-c"]) != 1 || blocked["10-25-c"][0] != "10-25-a" {
		t.Errorf("c 的有效依赖只有 a（x 悬空应被忽略），得到 %v", blocked["10-25-c"])
	}
	warn := strings.Join(res.Warnings, "\n")
	if !strings.Contains(warn, "10-25-x") || !strings.Contains(warn, "不存在") {
		t.Errorf("悬空依赖必须告警，得到: %v", res.Warnings)
	}
}

// TestNextSubtasksDependencyCompleted：依赖完成后该子任务进入 ready。
func TestNextSubtasksDependencyCompleted(t *testing.T) {
	root := t.TempDir()
	parent := "10-25-parent"
	seedGraph(t, root, parent, []string{"10-25-a", "10-25-b"}, map[string][]string{
		"10-25-b": {"10-25-a"},
	}, map[string]string{
		"10-25-a": StatusCompleted,
		"10-25-b": StatusPlanning,
	})
	res, err := NextSubtasks(root, parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Ready) != 1 || res.Ready[0].Ref != "10-25-b" {
		t.Fatalf("a 完成后 b 应可开工，得到 %+v", res.Ready)
	}
	if len(res.Blocked) != 0 {
		t.Fatalf("不应有 blocked，得到 %+v", res.Blocked)
	}
	if res.Ready[0].Title != "标题 10-25-b" {
		t.Errorf("ready 条目应带标题，得到 %q", res.Ready[0].Title)
	}
}

func TestNextSubtasksArchivedDependency(t *testing.T) {
	const parent, first, next = "10-25-parent", "10-25-first", "10-25-next"
	for _, tc := range []struct {
		status string
		warn   bool
	}{
		{StatusCompleted, false},
		{StatusDone, false},
		{StatusCanceled, true},
		{StatusInProgress, true},
		{"blocked", true},
	} {
		t.Run(tc.status, func(t *testing.T) {
			root := t.TempDir()
			seedGraph(t, root, parent, []string{first, next}, map[string][]string{next: {first}},
				map[string]string{first: tc.status})
			dir := filepath.Join(TasksDir(root), first)
			dest := ArchiveDestinationFor(dir)
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(dir, dest); err != nil {
				t.Fatal(err)
			}
			res, err := NextSubtasks(root, parent)
			if err != nil {
				t.Fatal(err)
			}
			if (len(res.Warnings) != 0) != tc.warn {
				t.Fatalf("归档状态 %s 的告警不符：%+v", tc.status, res)
			}
			if tc.warn {
				if len(res.Ready) != 0 || len(res.Blocked) != 1 || res.Blocked[0].Ref != next ||
					strings.Join(res.Blocked[0].WaitingOn, ",") != first {
					t.Fatalf("归档未完成时后继应等待，归档本身不能取活：%+v", res)
				}
			} else if len(res.Ready) != 1 || res.Ready[0].Ref != next || len(res.Blocked) != 0 {
				t.Fatalf("同父依赖完成归档后，只有后继可开工：%+v", res)
			}
			checkArchivedDependencyProblems(t, root, next, tc.warn)
		})
	}
}

func TestNextSubtasksUncertainArchive(t *testing.T) {
	const parent, first, next = "10-25-parent", "10-25-first", "10-25-next"
	const completed = `{"parent":"10-25-parent","status":"completed"}`
	for _, tc := range []struct {
		name, record, duplicate, active string
	}{
		{name: "目录已删"},
		{name: "归档缺记录", record: "-"},
		{name: "归档坏记录", record: "{"},
		{name: "归档状态缺失", record: `{"parent":"10-25-parent"}`},
		{name: "归档状态歧义", record: `{"parent":"10-25-parent","status":"canceled","status":"completed"}`},
		{name: "归档无父", record: `{"status":"completed"}`},
		{name: "归档跨父", record: `{"parent":"10-25-other","status":"completed"}`},
		{name: "同名归档", record: completed, duplicate: completed},
		{name: "同名归档缺记录", record: completed, duplicate: "-"},
		{name: "同名归档坏记录", record: completed, duplicate: "{"},
		{name: "活跃目录缺记录", record: completed, active: "-"},
		{name: "活跃记录损坏", record: completed, active: "{"},
		{name: "活跃记录换父", record: completed, active: `{"parent":"10-25-other","status":"completed"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			seedGraph(t, root, parent, []string{next}, map[string][]string{next: {first}}, nil)
			if err := WriteTaskJSON(filepath.Join(TasksDir(root), parent, FileTaskJSON), map[string]any{
				"children": []string{first, next}, "status": StatusInProgress,
			}); err != nil {
				t.Fatal(err)
			}
			for dir, body := range map[string]string{
				filepath.Join(ArchiveDir(root), "2026-10", first): tc.record,
				filepath.Join(ArchiveDir(root), "2026-11", first): tc.duplicate,
				filepath.Join(TasksDir(root), first):              tc.active,
			} {
				if body == "" {
					continue
				}
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if body != "-" {
					if err := os.WriteFile(filepath.Join(dir, FileTaskJSON), []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			res, err := NextSubtasks(root, parent)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(res.Warnings, "\n"), first) {
				t.Fatalf("无法核实 %s，仍无告警：%+v", first, res)
			}
			checkArchivedDependencyProblems(t, root, next, true)
		})
	}
}

func TestNextSubtasksUnlistedArchive(t *testing.T) {
	const parent, first, next = "10-25-parent", "10-25-first", "10-25-next"
	for _, dep := range []string{first, "first", "../" + first} {
		t.Run(dep, func(t *testing.T) {
			root := t.TempDir()
			seedGraph(t, root, parent, []string{next}, map[string][]string{next: {dep}}, nil)
			for _, month := range []string{"2026-10", "2026-11"} {
				if err := WriteTaskJSON(filepath.Join(ArchiveDir(root), month, first, FileTaskJSON), map[string]any{
					"name": "first", "parent": parent, "status": StatusCompleted,
				}); err != nil {
					t.Fatal(err)
				}
			}
			res, err := NextSubtasks(root, parent)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Warnings) == 0 {
				t.Fatalf("不能用同名或 slug 命中的归档证明依赖 %q 已完成：%+v", dep, res)
			}
			checkArchivedDependencyProblems(t, root, next, true)
		})
	}
}

func checkArchivedDependencyProblems(t *testing.T, root, name string, wantProblem bool) {
	t.Helper()
	child, err := LoadTask(filepath.Join(TasksDir(root), name))
	if err != nil || child == nil {
		t.Fatalf("加载子任务 %s 失败：%v", name, err)
	}
	if problems := dependencyProblems(root, child); (len(problems) > 0) != wantProblem {
		t.Fatalf("归档依赖校验应报问题=%v，实际 %v", wantProblem, problems)
	}
}

func TestDependencyProblemsArchivedParentList(t *testing.T) {
	const parent, first, next = "10-25-parent", "10-25-first", "10-25-next"
	root := t.TempDir()
	seedGraph(t, root, parent, []string{next}, map[string][]string{next: {first}}, nil)
	if err := WriteTaskJSON(filepath.Join(ArchiveDir(root), "2026-10", first, FileTaskJSON), map[string]any{
		"parent": parent, "status": StatusCompleted,
	}); err != nil {
		t.Fatal(err)
	}
	for _, children := range [][]string{{next}, {first}, {first, next}} {
		if err := WriteTaskJSON(filepath.Join(TasksDir(root), parent, FileTaskJSON), map[string]any{
			"children": children, "status": StatusInProgress,
		}); err != nil {
			t.Fatal(err)
		}
		checkArchivedDependencyProblems(t, root, next, len(children) != 2)
	}
}

func TestDependencyProblemsArchivedChild(t *testing.T) {
	const (
		parent = "archive/2026-12/10-25-parent"
		first  = "archive/2026-10/10-25-first"
		next   = "archive/2026-11/10-25-next"
		list   = `{"status":"completed","children":["10-25-first","10-25-next"]}`
		prior  = `{"parent":"10-25-parent","status":"completed"}`
		child  = `{"title":"next","description":"d","parent":"10-25-parent","status":"completed","depends_on":["10-25-first"]}`
	)
	for _, tc := range []struct {
		name         string
		change, body string
		active       []string
		link         string
		upper        bool
		ok           bool
	}{
		{name: "跨月归档", ok: true},
		{name: "归档根大小写别名", upper: true, ok: true},
		{name: "大小写别名不能绕过取消", upper: true, active: []string{parent, first}, change: first, body: `{"parent":"10-25-parent","status":"canceled"}`},
		{name: "旧终态", change: first, body: `{"parent":"10-25-parent","status":"done"}`, ok: true},
		{name: "历史依赖不参与环检测", change: first, body: `{"parent":"10-25-parent","status":"completed","depends_on":["10-25-next"]}`, ok: true},
		{name: "父仍活跃", active: []string{parent}, ok: true},
		{name: "父和已完成的前项仍活跃", active: []string{parent, first}, ok: true},
		{name: "活跃子不能借用归档父", active: []string{next}},
		{name: "父已归档前项仍活跃", active: []string{first}},
		{name: "活跃前项未完成", active: []string{parent, first}, change: first, body: `{"parent":"10-25-parent","status":"in_progress"}`},
		{name: "父缺失", change: parent},
		{name: "父记录损坏", change: parent, body: "{"},
		{name: "父清单歧义", change: parent, body: `{"children":[],"children":["10-25-first","10-25-next"]}`},
		{name: "活跃父清单歧义", active: []string{parent}, change: parent, body: `{"children":[],"children":["10-25-first","10-25-next"]}`},
		{name: "父清单含非字符串", change: parent, body: `{"children":[false,"10-25-first","10-25-next"]}`},
		{name: "活跃父清单含非字符串", active: []string{parent}, change: parent, body: `{"children":[false,"10-25-first","10-25-next"]}`},
		{name: "活跃前项状态歧义", active: []string{parent, first}, change: first, body: `{"status":"canceled","status":"completed","parent":"10-25-parent"}`},
		{name: "活跃前项归属歧义", active: []string{parent, first}, change: first, body: `{"status":"completed","parent":"other","parent":"10-25-parent"}`},
		{name: "依赖表含非字符串", change: next, body: strings.Replace(child, "[", "[false,", 1)},
		{name: "父未列前项", change: parent, body: `{"children":["10-25-next"]}`},
		{name: "父未列待验项", change: parent, body: `{"children":["10-25-first"]}`},
		{name: "父清单只有简称", change: parent, body: `{"children":["first","next"]}`},
		{name: "前项缺失", change: first},
		{name: "前项损坏", change: first, body: "{"},
		{name: "前项跨父", change: first, body: `{"parent":"10-25-other","status":"completed"}`},
		{name: "前项未完成", change: first, body: `{"parent":"10-25-parent","status":"in_progress"}`},
		{name: "前项取消", change: first, body: `{"parent":"10-25-parent","status":"canceled"}`},
		{name: "依赖自身", change: next, body: strings.Replace(child, "10-25-first", "10-25-next", 1)},
		{name: "父同名", change: "archive/2026-10/10-25-parent", body: list},
		{name: "前项同名", change: "archive/2026-12/10-25-first", body: prior},
		{name: "待验项同名", change: "archive/2026-12/10-25-next", body: child},
		{name: "活跃父同名", change: "10-25-parent", body: list},
		{name: "活跃父损坏", change: "10-25-parent", body: "{"},
		{name: "活跃前项同名", change: "10-25-first", body: prior},
		{name: "父仍活跃且前项同名", active: []string{parent}, change: "10-25-first", body: prior},
		{name: "活跃待验项同名", change: "10-25-next", body: child},
		{name: "父目录链接", link: parent},
		{name: "父记录链接", link: parent + "/" + FileTaskJSON},
		{name: "前项记录链接", link: first + "/" + FileTaskJSON},
		{name: "待验记录链接", link: next + "/" + FileTaskJSON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), DefaultWorkflowMD())
			files := map[string]string{parent: list, first: prior, next: child}
			if tc.change != "" {
				files[tc.change] = tc.body
			}
			ref := next
			if tc.upper {
				if !volumeCaseInsensitive(t, root) {
					t.Skip("当前卷区分大小写，无法用 ARCHIVE 访问 archive")
				}
				ref = strings.Replace(next, "archive/", "ARCHIVE/", 1)
			}
			for _, dir := range tc.active {
				files[filepath.Base(dir)] = files[dir]
				delete(files, dir)
				if dir == next {
					ref = filepath.Base(next)
				}
			}
			for dir, body := range files {
				if body != "" {
					writeFile(t, filepath.Join(TasksDir(root), dir, FileTaskJSON), body)
				}
			}
			if tc.link != "" {
				path, dest := filepath.Join(TasksDir(root), tc.link), filepath.Join(root, "outside")
				if err := os.Rename(path, dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, dest, path)
			}
			var before map[string]specFileSnap
			if tc.link == "" {
				before = snapshotSpecFiles(t, root)
			}
			problems := ValidateProject(root, filepath.Join(TasksDir(root), ref), "")
			if before != nil && !maps.Equal(before, snapshotSpecFiles(t, root)) {
				t.Fatal("校验改写了仓库文件")
			}
			if tc.ok {
				if len(problems) != 0 {
					t.Fatalf("完整的归档依赖不应报错：%v", problems)
				}
			} else if len(problems) != 1 || !strings.Contains(problems[0], "10-25-next -> ") {
				t.Fatalf("未能核实同父归档依赖时应报错：%v", problems)
			} else if ref != filepath.Base(next) && !strings.Contains(problems[0], "无法核实同父且已完成的依赖") {
				t.Fatalf("归档关系存疑时不应断言任务不存在：%v", problems)
			}
		})
	}
}

func TestDependencyProblemsArchivedEmptyList(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		ok           bool
	}{
		{"重复键不能覆盖依赖", `,"depends_on":["missing"],"depends_on":[]`, false},
		{"全部成员无效", `,"depends_on":[false]`, false},
		{"空字符串", `,"depends_on":[""]`, false},
		{"空白成员", `,"depends_on":["   "]`, false},
		{"空表", `,"depends_on":[]`, true},
		{"无依赖", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), DefaultWorkflowMD())
			dir := filepath.Join(ArchiveDir(root), "2026-11", "10-25-next")
			writeFile(t, filepath.Join(dir, FileTaskJSON), `{"title":"next","description":"d"`+tc.fields+`}`)
			problems := ValidateProject(root, dir, "")
			if tc.ok && len(problems) != 0 || !tc.ok && (len(problems) != 1 || !strings.Contains(problems[0], "依赖")) {
				t.Fatalf("归档依赖记录应通过=%v，实际问题 %v", tc.ok, problems)
			}
		})
	}
}

func TestDependencyProblemsArchiveLinks(t *testing.T) {
	const parent, first, next = "10-25-parent", "10-25-first", "10-25-next"
	const month, alias = "archive/2026-11", "archive/2026-11/10-25-alias"
	for _, tc := range []struct{ name, link, target, ref string }{
		{"归档根指回活跃树", DirArchive, ".", next},
		{"月份指向活跃树", month, ".", month + "/" + next},
		{"待验项指向活跃任务", alias, next, alias},
		{"待验项指向另一归档", alias, month + "/" + next, alias},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), DefaultWorkflowMD())
			seedGraph(t, root, parent, []string{first, next}, map[string][]string{next: {first}},
				map[string]string{first: StatusCompleted, next: StatusCompleted})
			link, target := filepath.Join(TasksDir(root), tc.link), filepath.Join(TasksDir(root), tc.target)
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.target == month+"/"+next {
				if err := os.Rename(filepath.Join(TasksDir(root), next), target); err != nil {
					t.Fatal(err)
				}
			}
			mustSymlink(t, target, link)
			problems := ValidateProject(root, tc.ref, "")
			if tc.ref == next {
				if len(problems) != 0 {
					t.Fatalf("归档根链接不应影响活跃依赖：%v", problems)
				}
			} else if len(problems) != 1 || !strings.Contains(problems[0], "依赖") {
				t.Fatalf("不能借链接目标的依赖记录通过校验：%v", problems)
			}
			if tc.ref != next {
				for _, suffix := range []string{"/", "/.", "///"} {
					ref := filepath.Join(TasksDir(root), tc.ref) + filepath.FromSlash(suffix)
					if got := ValidateProject(root, ref, ""); len(got) != 1 || !strings.Contains(got[0], "依赖") {
						t.Errorf("绝对路径尾缀 %q 不应掩盖归档链接：%v", suffix, got)
					}
					if tc.target == month+"/"+next {
						if got := ValidateProject(root, target+filepath.FromSlash(suffix), ""); len(got) != 0 {
							t.Errorf("真实归档附加尾缀 %q 后应通过：%v", suffix, got)
						}
					}
				}
			}
		})
	}
}

func TestDependencyProblemsArchiveIdentity(t *testing.T) {
	const parent, first, next = "10-25-parent", "10-25-first", "10-25-next"
	root := t.TempDir()
	writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), DefaultWorkflowMD())
	deps := map[string][]string{next: {first}}
	seedGraph(t, root, parent, []string{first, next}, deps, map[string]string{first: StatusCompleted, next: StatusCompleted})
	active := filepath.Join(TasksDir(root), next)
	month := filepath.Join(ArchiveDir(root), "2026-11")
	archived := filepath.Join(month, next)
	if err := os.MkdirAll(month, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(active, archived); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(archived, "research"), 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "checkout")
	mustSymlink(t, root, alias)
	// 保留原始写法，filepath.Join 会提前消去链接后的上级目录。
	for _, dir := range []string{archived, filepath.Join(ArchiveDir(alias), "2026-11", next)} {
		if got := ValidateProject(root, dir+filepath.FromSlash("/research/.."), ""); len(got) != 0 {
			t.Fatalf("真实目录回到原任务应通过：%v", got)
		}
	}
	mustSymlink(t, filepath.Join(archived, "research"), filepath.Join(TasksDir(root), first, "jump"))
	ref := filepath.Join(TasksDir(root), first) + filepath.FromSlash("/jump/..")
	if got := ValidateProject(root, ref, ""); len(got) != 1 || !strings.Contains(got[0], "依赖") {
		t.Errorf("整理后的活跃引用不能借实际读取的归档通过校验：%v", got)
	}

	seedGraph(t, root, parent, []string{first, next}, deps, map[string]string{first: StatusCanceled})
	if err := os.Mkdir(filepath.Join(active, "research"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, active, filepath.Join(month, "jump"))
	mustSymlink(t, filepath.Join(active, "research"), filepath.Join(archived, "jump"))
	for _, ref := range []string{archived + filepath.FromSlash("/jump/.."), month + filepath.FromSlash("/jump/../"+next)} {
		if got := ValidateProject(root, ref, ""); len(got) != 1 || !strings.Contains(got[0], "依赖") {
			t.Errorf("整理后的归档引用不能借实际读取的活跃任务通过校验：%s，实际 %v", ref, got)
		}
	}
}

func TestDepSatisfiedArchiveExactName(t *testing.T) {
	root := t.TempDir()
	const first = "10-25-first"
	dir := filepath.Join(ArchiveDir(root), "2026-10", first)
	if err := WriteTaskJSON(filepath.Join(dir, FileTaskJSON), map[string]any{
		"name": "first", "status": StatusCompleted,
	}); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"first", "../" + first, "10-25-FIRST"} {
		if DepSatisfied(root, ref) {
			t.Errorf("归档依赖不能用 %q 代替 %q", ref, first)
		}
	}
	if err := os.MkdirAll(filepath.Join(ArchiveDir(root), "2026-11", first), 0o755); err != nil {
		t.Fatal(err)
	}
	if DepSatisfied(root, first) {
		t.Error("同名归档缺少记录时不能推断唯一")
	}
}

func TestNextSubtasksArchiveLink(t *testing.T) {
	const parent, first, next = "10-25-parent", "10-25-first", "10-25-next"
	for _, link := range []string{"2026-10", "2026-10/" + first, "2026-10/" + first + "/" + FileTaskJSON} {
		t.Run(link, func(t *testing.T) {
			root := t.TempDir()
			seedGraph(t, root, parent, []string{first, next}, map[string][]string{next: {first}},
				map[string]string{first: StatusCompleted})
			dir := filepath.Join(ArchiveDir(root), "2026-10", first)
			if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(TasksDir(root), first), dir); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(ArchiveDir(root), link)
			target := filepath.Join(root, "outside")
			if err := os.Rename(path, target); err != nil {
				t.Fatal(err)
			}
			mustSymlink(t, target, path)
			res, err := NextSubtasks(root, parent)
			if err != nil || len(res.Warnings) == 0 {
				t.Fatalf("链接 %s 不能证明依赖完成：%+v, %v", link, res, err)
			}
			checkArchivedDependencyProblems(t, root, next, true)
		})
	}
}

// TestNextSubtasksCanceledDependencyBlocks：canceled 的依赖不放行后继。
func TestNextSubtasksCanceledDependencyBlocks(t *testing.T) {
	root := t.TempDir()
	parent := "10-25-parent"
	seedGraph(t, root, parent, []string{"10-25-a", "10-25-b"}, map[string][]string{
		"10-25-b": {"10-25-a"},
	}, map[string]string{
		"10-25-a": StatusCanceled,
	})
	res, err := NextSubtasks(root, parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Ready) != 0 {
		t.Fatalf("canceled 的依赖不满足，b 不该 ready：%+v", res.Ready)
	}
	if len(res.Blocked) != 1 || res.Blocked[0].Ref != "10-25-b" {
		t.Fatalf("b 应被挡住，得到 %+v", res.Blocked)
	}
}

// TestNextSubtasksCrossParentWarning：跨父依赖被忽略并告警，不让循环卡死。
func TestNextSubtasksCrossParentWarning(t *testing.T) {
	root := t.TempDir()
	seedGraph(t, root, "10-25-p1", []string{"10-25-a"}, nil, nil)
	seedGraph(t, root, "10-25-p2", []string{"10-25-b"}, map[string][]string{
		"10-25-b": {"10-25-a"}, // a 属于 p1
	}, nil)

	res, err := NextSubtasks(root, "10-25-p2")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Ready) != 1 || res.Ready[0].Ref != "10-25-b" {
		t.Fatalf("跨父依赖应被忽略，b 仍可开工：%+v", res.Ready)
	}
	warn := strings.Join(res.Warnings, "\n")
	if !strings.Contains(warn, "不是 10-25-p2 的兄弟") {
		t.Errorf("跨父依赖必须告警，得到: %v", res.Warnings)
	}
}

// TestNextSubtasksSkipsFinishedChildren：终态与非在手状态的子任务都不出现。
func TestNextSubtasksSkipsFinishedChildren(t *testing.T) {
	root := t.TempDir()
	parent := "10-25-parent"
	seedGraph(t, root, parent, []string{"10-25-a", "10-25-b", "10-25-c"}, nil, map[string]string{
		"10-25-a": StatusCompleted,
		"10-25-b": StatusCanceled,
		"10-25-c": StatusPlanning,
	})
	res, err := NextSubtasks(root, parent)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, r := range res.Ready {
		all = append(all, r.Ref)
	}
	for _, b := range res.Blocked {
		all = append(all, b.Ref)
	}
	if strings.Join(all, ",") != "10-25-c" {
		t.Fatalf("只有在手子任务该出现，得到 %v", all)
	}
}

// TestNextSubtasksParentClosed：父任务已终结时没有可开工的子任务。
func TestNextSubtasksParentClosed(t *testing.T) {
	root := t.TempDir()
	parent := "10-25-parent"
	seedGraph(t, root, parent, []string{"10-25-a"}, nil, nil)
	dir := filepath.Join(TasksDir(root), parent)
	data, err := ReadJSONMap(filepath.Join(dir, FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	data["status"] = StatusCompleted
	if err := WriteTaskJSON(filepath.Join(dir, FileTaskJSON), data); err != nil {
		t.Fatal(err)
	}

	res, err := NextSubtasks(root, parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Ready) != 0 {
		t.Fatalf("父任务已终结，不该有可开工子任务：%+v", res.Ready)
	}
	if len(res.Warnings) == 0 || !strings.Contains(strings.Join(res.Warnings, "\n"), "父任务") {
		t.Errorf("父任务终结应告警，得到 %v", res.Warnings)
	}
}

// TestNextSubtasksStableOrder：按 children 顺序输出，而不是目录名字典序。
func TestNextSubtasksStableOrder(t *testing.T) {
	root := t.TempDir()
	parent := "10-25-parent"
	children := []string{"10-25-z", "10-25-a", "10-25-m"} // 字典序 ≠ children 顺序
	seedGraph(t, root, parent, children, nil, nil)
	res, err := NextSubtasks(root, parent)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range res.Ready {
		got = append(got, r.Ref)
	}
	if strings.Join(got, ",") != strings.Join(children, ",") {
		t.Fatalf("ready 应按 children 顺序稳定排序，得到 %v", got)
	}
}

// TestFindDependencyCycle：环与无环两侧都断言。
func TestFindDependencyCycle(t *testing.T) {
	if c := FindDependencyCycle(map[string][]string{
		"a": {"b"}, "b": {"c"}, "c": {"a"},
	}); c == nil {
		t.Fatal("三元环必须被报出")
	} else if strings.Join(c, "->") != "a->b->c->a" {
		t.Errorf("环路径应为 a->b->c->a，得到 %v", c)
	}

	if c := FindDependencyCycle(map[string][]string{
		"a": {"b"}, "b": {"c"}, "c": {},
	}); c != nil {
		t.Fatalf("无环图不该报环，得到 %v", c)
	}

	// 自环
	if c := FindDependencyCycle(map[string][]string{"a": {"a"}}); c == nil {
		t.Fatal("自环必须被报出")
	}
}

// TestTaskFieldsReadAsEmptyWhenMissing：老仓库缺两个新字段 → 空值，不报错。
func TestTaskFieldsReadAsEmptyWhenMissing(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(TasksDir(root), "09-01-legacy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 故意只写老字段
	if err := os.WriteFile(filepath.Join(dir, FileTaskJSON),
		[]byte(`{"id":"legacy","name":"legacy","title":"老任务","description":"d","status":"planning"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	task, err := LoadTask(dir)
	if err != nil || task == nil {
		t.Fatalf("LoadTask: %v", err)
	}
	if len(task.DependsOn) != 0 {
		t.Errorf("缺 depends_on 应读成空，得到 %v", task.DependsOn)
	}
	if task.DecomposeReason != "" {
		t.Errorf("缺 decompose_reason 应读成空，得到 %q", task.DecomposeReason)
	}
	// validate 不因缺字段报 problem
	for _, p := range ValidateProject(root, "09-01-legacy", "") {
		if strings.Contains(p, "依赖") || strings.Contains(p, "拆分") {
			t.Errorf("老任务不该因缺新字段报 problem: %s", p)
		}
	}
}

// TestDependencyProblems：悬空 / 跨父 / 成环三条各报一条。
func TestDependencyProblems(t *testing.T) {
	t.Run("悬空", func(t *testing.T) {
		root := t.TempDir()
		seedGraph(t, root, "10-25-p", []string{"10-25-a"}, map[string][]string{
			"10-25-a": {"10-25-gone"},
		}, nil)
		got := strings.Join(ValidateProject(root, "10-25-a", ""), "\n")
		if !strings.Contains(got, "依赖指向不存在的任务") || !strings.Contains(got, "10-25-gone") {
			t.Fatalf("悬空依赖应报 problem，得到:\n%s", got)
		}
	})

	t.Run("跨父", func(t *testing.T) {
		root := t.TempDir()
		seedGraph(t, root, "10-25-p1", []string{"10-25-a"}, nil, nil)
		seedGraph(t, root, "10-25-p2", []string{"10-25-b"}, map[string][]string{
			"10-25-b": {"10-25-a"},
		}, nil)
		got := strings.Join(ValidateProject(root, "10-25-b", ""), "\n")
		if !strings.Contains(got, "不是同一父下的兄弟") {
			t.Fatalf("跨父依赖应报 problem，得到:\n%s", got)
		}
	})

	t.Run("成环", func(t *testing.T) {
		root := t.TempDir()
		seedGraph(t, root, "10-25-p", []string{"10-25-a", "10-25-b"}, map[string][]string{
			"10-25-a": {"10-25-b"},
			"10-25-b": {"10-25-a"},
		}, nil)
		got := strings.Join(ValidateProject(root, "10-25-a", ""), "\n")
		if !strings.Contains(got, "依赖成环") || !strings.Contains(got, "->") {
			t.Fatalf("成环应报 problem 并带环路径，得到:\n%s", got)
		}
	})

	t.Run("干净依赖不报", func(t *testing.T) {
		root := t.TempDir()
		// ValidateProject 会先读 workflow.md；不给它就会报那条无关的 problem。
		if err := os.MkdirAll(WorkflowDir(root), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(WorkflowDir(root), FileWorkflowMD),
			[]byte(DefaultWorkflowMD()), 0o644); err != nil {
			t.Fatal(err)
		}
		seedGraph(t, root, "10-25-p", []string{"10-25-a", "10-25-b"}, map[string][]string{
			"10-25-b": {"10-25-a"},
		}, nil)
		for _, p := range ValidateProject(root, "10-25-b", "") {
			if strings.Contains(p, "依赖") {
				t.Fatalf("干净的依赖链不该报 problem: %s", p)
			}
		}
	})
}

// TestPendingChildrenExcludesCanceledAndFinalized：finish 闸门的判据。
func TestPendingChildrenExcludesCanceledAndFinalized(t *testing.T) {
	root := t.TempDir()
	children := []string{"10-25-run", "10-25-done", "10-25-gone", "10-25-canceled"}
	seedGraph(t, root, "10-25-p", children[:1], nil, nil)
	// 手工补齐其余子任务（不挂在 children 里也能被 PendingChildren 看到）
	for _, c := range children[1:] {
		dir := filepath.Join(TasksDir(root), c)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		status := map[string]string{
			"10-25-done": StatusCompleted, "10-25-canceled": StatusCanceled, "10-25-gone": StatusPlanning,
		}[c]
		data := map[string]any{"id": c, "name": c, "title": c, "status": status}
		if err := WriteTaskJSON(filepath.Join(dir, FileTaskJSON), data); err != nil {
			t.Fatal(err)
		}
	}

	pending := PendingChildren(root, []string{"10-25-run", "10-25-done", "10-25-canceled", "10-25-gone"})
	// canceled 的切片不算做完（D3）：它仍要阻塞父任务收尾，好让人重新判定，
	// 而不是让父任务在「放弃了一块」的情况下静默宣告完成。
	// 10-25-gone 在本夹具里是 planning（存在但没开始），同样阻塞。
	if strings.Join(pending, ",") != "10-25-run,10-25-canceled,10-25-gone" {
		t.Fatalf("在手与 canceled 子任务都应阻塞（done 与已归档不算），得到 %v", pending)
	}
	if got := PendingChildren(root, nil); got != nil {
		t.Fatalf("无子任务应返回 nil，得到 %v", got)
	}
}

// TestRenameRewritesDependsOn：重命名后依赖表指向新目录名，不悬空。
//
// 这是本机制最容易漏的一处：`depends_on` 与 children 存的是同一种值（完整目录名），
// 漏掉它重命名后 validate 会报「依赖不存在」，而没有任何东西提示是重命名造成的。
func TestRenameRewritesDependsOn(t *testing.T) {
	root := t.TempDir()
	seedGraph(t, root, "10-25-p", []string{"10-25-a", "10-25-b"}, map[string][]string{
		"10-25-b": {"10-25-a"},
	}, nil)

	if _, err := RenameTask(root, RenameParams{Ref: "10-25-a", NewSlug: "a2"}); err != nil {
		t.Fatalf("RenameTask: %v", err)
	}

	dir := filepath.Join(TasksDir(root), "10-25-b")
	data, err := ReadJSONMap(filepath.Join(dir, FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	got := toStringSlice(data["depends_on"])
	if len(got) != 1 || got[0] != "10-25-a2" {
		t.Fatalf("depends_on 应跟随重命名，得到 %v", got)
	}
	if _, err := os.Stat(filepath.Join(TasksDir(root), "10-25-a2")); err != nil {
		t.Fatalf("目录未移动: %v", err)
	}
	// 依赖不再悬空
	if problems := ValidateProject(root, "10-25-b", ""); strings.Contains(strings.Join(problems, "\n"), "依赖指向不存在") {
		t.Fatalf("重命名后依赖悬空: %v", problems)
	}
}

// TestCreateWritesDependsOn：create 一次写完父子链接与依赖。
func TestCreateWritesDependsOn(t *testing.T) {
	root := t.TempDir()
	initTaskRepo(t, root)
	seedGraph(t, root, "10-25-p", []string{"10-25-a"}, nil, nil)

	res, err := CreateTask(root, CreateParams{
		Title: "子任务 b", Slug: "dep-b",
		Description: "d", Parent: "10-25-p", DependsOn: []string{"10-25-a"},
		NoStart: true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	data, err := ReadJSONMap(filepath.Join(res.TaskDir, FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	got := toStringSlice(data["depends_on"])
	if len(got) != 1 || got[0] != "10-25-a" {
		t.Fatalf("depends_on 未落盘，得到 %v", got)
	}
	if data["parent"] != "10-25-p" {
		t.Errorf("parent 未落盘: %v", data["parent"])
	}
}

// TestCreateRejectsBadDependsOn：跨父 / 无父 / 依赖父任务自己在写入前被拒。
func TestCreateRejectsBadDependsOn(t *testing.T) {
	root := t.TempDir()
	initTaskRepo(t, root)
	seedGraph(t, root, "10-25-p1", []string{"10-25-a"}, nil, nil)
	seedGraph(t, root, "10-25-p2", []string{"10-25-z"}, nil, nil)

	cases := []struct {
		name    string
		parent  string
		deps    []string
		wantSub string
	}{
		{"跨父", "10-25-p2", []string{"10-25-a"}, "不是 10-25-p2"},
		{"无父", "", []string{"10-25-a"}, "需要同时给 --parent"},
		{"依赖父任务自己", "10-25-p1", []string{"10-25-p1"}, "指向父任务自己"},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CreateTask(root, CreateParams{
				Title: "x", Slug: fmt.Sprintf("bad-%d", i), Description: "d",
				Parent: tc.parent, DependsOn: tc.deps, NoStart: true,
			})
			if err == nil {
				t.Fatal("应被拒绝")
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("报错应含 %q，得到: %v", tc.wantSub, err)
			}
			// 拒绝不得留下半成品目录
			if _, serr := os.Stat(filepath.Join(TasksDir(root), fmt.Sprintf("%s-bad-%d", DatePrefix(), i))); serr == nil {
				t.Error("被拒的 create 不得留下任务目录")
			}
		})
	}
}

// initTaskRepo 造一个最小可用的仓库根：需要 .specrune 目录与开发者身份。
func initTaskRepo(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(WorkflowDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(WorkflowDir(root), FileDeveloper), []byte("name=tester\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
