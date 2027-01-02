package specrune

// design.md 备选章节闸门（B 侧）的用例。
//
// 判据的方向比判据本身更要紧：宁可漏过一节，也不要把合规写法判红。本仓
// design.md 一律带章节编号，硬要求裸标题会把自家写法判红——那会让人立刻
// 学会绕过它。所以下面四条放宽（编号前缀、大小写）各有用例，反例也不省：
// `## 备选方案与风险` 与 `### 备选方案` 都必须判红，否则判据已经变回模糊匹配。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

func newAlternativesRepo(t *testing.T, name string) (root, taskDir string) {
	t.Helper()
	root = t.TempDir()
	writeFile(t, filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD), workflow.DefaultWorkflowMD())
	taskDir = filepath.Join(disk.TasksDir(root), name)
	writeFile(t, filepath.Join(taskDir, disk.FileTaskJSON),
		`{"title":"留痕","description":"d","status":"planning"}`)
	return root, taskDir
}

// alternativesProblems 只留备选章节相关的问题。
//
// ValidateProject 会连 workflow 一并检查，那是 validate_workflow_test.go 的
// 守护范围；这里按**逐字相等**筛而不是按子串——workflow 那些问题不该混进本用例
// 的判定，而它们与备选章节问题的措辞并不相交。
//
// 注意它比的是与**生产函数**相等，所以它只能钉住「报没报」，钉不住「文案对不对」：
// 两边一起漂移它照样绿。文案由 CLI 层测试的**独立字面量**守住（那里刻意不复用
// 生产符号），别把这个用例当成文案的防线。
func alternativesProblems(problems []string) []string {
	var out []string
	for _, p := range problems {
		if p == task.DesignAlternativesProblem() {
			out = append(out, p)
		}
	}
	return out
}

// TestValidateProject_FlagsDesignWithoutAlternatives：核心命中。
func TestValidateProject_FlagsDesignWithoutAlternatives(t *testing.T) {
	root, taskDir := newAlternativesRepo(t, "10-05-noalt")
	writeFile(t, filepath.Join(taskDir, disk.FileDesign),
		"# design\n\n## 1. 边界\n\n做了 A，也做了 B。\n\n## 2. 实现\n\n细节。\n")

	got := ValidateProject(root, "10-05-noalt", "")
	if n := len(alternativesProblems(got)); n != 1 {
		t.Fatalf("有 design.md 却缺备选章节时应有 1 条该问题，实际 %d 条: %v", n, got)
	}
}

// TestValidateProject_AcceptsAlternativesAliases：反例缺一不可。
func TestValidateProject_AcceptsAlternativesAliases(t *testing.T) {
	cases := []struct {
		name   string
		design string // 空表示**根本没有** design.md
	}{
		{"中文别名", "## 备选方案\n\n否决 A，用 B。\n"},
		{"中文别名带章节编号", "## 6. 备选方案\n\n否决 A，用 B。\n"},
		{"多级编号", "## 2.3. 备选方案\n\n否决 A，用 B。\n"},
		{"英文别名", "## Alternatives considered\n\nRejected A, went with B.\n"},
		{"英文别名全小写变体", "## alternatives considered\n\nRejected A, went with B.\n"},
		{"英文别名标题式变体", "## Alternatives Considered\n\nRejected A, went with B.\n"},
		{"双语双锚：中文锚 + 英文注记", "## 备选方案 (Alternatives considered)\n\n否决 A，用 B。\n"},
		{"双语双锚：英文锚 + 中文注记（全角括号、反序）", "## Alternatives considered（备选方案）\n\nRejected A.\n"},
		{"双语双锚叠加章节编号与大小写", "## 6. 备选方案 (Alternatives Considered)\n\n否决 A，用 B。\n"},
		{"根本没有 design.md", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, taskDir := newAlternativesRepo(t, "10-05-ok")
			if c.design != "" {
				writeFile(t, filepath.Join(taskDir, disk.FileDesign), c.design)
			}
			if got := alternativesProblems(ValidateProject(root, "10-05-ok", "")); len(got) != 0 {
				t.Errorf("不该报备选章节问题，实际: %v", got)
			}
		})
	}
}

// TestValidateProject_RejectsNonExactHeading：判据不模糊。
//
// 两个反例各对应一条判据：正文必须**相等**而非包含；只认二级标题，`###`
// 更深层不算顶层章节——把它算进来会把子节误判成顶层章节。
//
// 末四条是双语双锚分支自己的反例：注记不是别名（`（补充）`）、注记不在末尾、
// 基础部分被括号切开、同一锚点重复——前三种放宽过头会滑回 2026-10-05 堵掉的
// 模糊匹配，末一种把「另一个别名」这条字面要求钉住。
func TestValidateProject_RejectsNonExactHeading(t *testing.T) {
	for _, heading := range []string{
		"## 备选方案与风险",
		"## 备选方案 / 权衡",
		"## 关于备选方案的说明",
		"### 备选方案",
		"## 备选方案（补充）",
		"## 备选方案 (Alternatives considered) 与风险",
		"## 备选方案 (X) (Alternatives considered)",
		"## 备选方案 (备选方案)",
	} {
		t.Run(heading, func(t *testing.T) {
			root, taskDir := newAlternativesRepo(t, "10-05-fuzzy")
			writeFile(t, filepath.Join(taskDir, disk.FileDesign),
				"# design\n\n"+heading+"\n\n正文。\n")
			if got := alternativesProblems(ValidateProject(root, "10-05-fuzzy", "")); len(got) != 1 {
				t.Errorf("%q 应判红（非相等 / 非二级标题），实际 %d 条: %v", heading, len(got), got)
			}
		})
	}
}

// TestValidateProject_FlagsDesignWithoutAnyHeading：整篇只有一级标题也算缺。
//
// 容易误以为「没有二级标题」等于「无从判起」，于是放过——但 design.md 存在
// 本身就是一个声明：有真实技术决策要记录。一个连二级标题都没有的 design.md
// 同样什么都没留下，必须判红。
func TestValidateProject_FlagsDesignWithoutAnyHeading(t *testing.T) {
	root, taskDir := newAlternativesRepo(t, "10-05-flat")
	writeFile(t, filepath.Join(taskDir, disk.FileDesign), "# design\n\n正文，无任何二级标题。\n")
	if got := alternativesProblems(ValidateProject(root, "10-05-flat", "")); len(got) != 1 {
		t.Errorf("有 design.md 却无备选章节时应有 1 条问题，实际 %d 条: %v", len(got), got)
	}
}

// TestValidateProject_ExemptsArchivedTasks：archive/ 下的 design.md 豁免。
//
// 为一个月前的决策补写「当时否掉了什么」是编造。这一条由 IsWithinTasksDir
// 内建，**零新增代码**——所以用例本身就是「豁免没被后来的人收窄」的护栏。
func TestValidateProject_ExemptsArchivedTasks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD), workflow.DefaultWorkflowMD())
	archived := filepath.Join(disk.ArchiveDir(root), "2026-10", "10-05-old")
	writeFile(t, filepath.Join(archived, disk.FileTaskJSON),
		`{"title":"旧任务","description":"d","status":"completed"}`)
	writeFile(t, filepath.Join(archived, disk.FileDesign), "# design\n\n## 1. 权衡\n\n当年的取舍。\n")

	ref := disk.DirWorkflow + "/" + disk.DirTasks + "/" + disk.DirArchive + "/2026-10/10-05-old"
	if got := alternativesProblems(ValidateProject(root, ref, "")); len(got) != 0 {
		t.Errorf("archive/ 下的 design.md 应豁免，实际: %v", got)
	}
}

// TestValidateProject_StartTaskRejectSameAsValidate：两侧同进同退。
//
// 文案只有一句来源，而 `task start` 的报错把用户导向 `task validate`；
// 两边判定分叉就会让用户按指引去验证一个「通过」的任务。
func TestValidateProject_StartTaskRejectSameAsValidate(t *testing.T) {
	root, taskDir := newAlternativesRepo(t, "10-05-both")
	writeFile(t, filepath.Join(taskDir, disk.FileDesign), "# design\n\n## 1. 边界\n\n做了 A。\n")

	if _, err := StartTask(root, "10-05-both", "ctx-1", "test", false); err == nil {
		t.Fatalf("task start 应被备选章节闸门拒绝")
	} else if !strings.Contains(err.Error(), task.DesignAlternativesProblem()) {
		t.Errorf("start 报错与 validate 的文案不同源: %v", err)
	}
	if got := alternativesProblems(ValidateProject(root, "10-05-both", "")); len(got) != 1 {
		t.Errorf("同一个任务应在 validate 侧同样判红，实际 %d 条: %v", len(got), got)
	}

	// 补上章节后两侧都要放行——只验拒绝那一侧的话，一份「永远拒绝」
	// 的实现也能让上面全绿。
	writeFile(t, filepath.Join(taskDir, disk.FileDesign), "# design\n\n## 1. 边界\n\n做了 A。\n\n## 备选方案\n\n否决了 B。\n")
	if got := alternativesProblems(ValidateProject(root, "10-05-both", "")); len(got) != 0 {
		t.Errorf("补上章节后 validate 应通过，实际: %v", got)
	}
	if _, err := StartTask(root, "10-05-both", "ctx-1", "test", false); err != nil {
		t.Fatalf("补上章节后 task start 应放行: %v", err)
	}
}

// TestValidateProject_StartTaskAllowsMissingDesign：没有 design.md 的任务照常启动。
//
// 门只拦「有 design.md 却缺备选段」。PRD-only 的轻量任务完全合法，
// 被它拦下就等于强制所有任务写设计文档。
func TestValidateProject_StartTaskAllowsMissingDesign(t *testing.T) {
	root, _ := newAlternativesRepo(t, "10-05-prdonly")
	if _, err := StartTask(root, "10-05-prdonly", "ctx-1", "test", false); err != nil {
		t.Fatalf("无 design.md 的任务不该被拒: %v", err)
	}
}

// TestStartTask_GateHasNoSideEffect：拒绝时必须零副作用。
//
// 这三项是物证：status 仍 planning、branch 仍 null、SessionsDir 为空。
// 它们不是「顺手断言」——闸门一旦被插到 recordStartState / RunTaskHooks /
// SetActiveTask 之后，这三项会各自变样，而退出码仍然是 1，看起来一切正常。
func TestStartTask_GateHasNoSideEffect(t *testing.T) {
	root, taskDir := newAlternativesRepo(t, "10-05-zero")
	writeFile(t, filepath.Join(taskDir, disk.FileDesign), "# design\n\n## 1. 边界\n\n做了 A。\n")

	if _, err := StartTask(root, "10-05-zero", "ctx-1", "test", false); err == nil {
		t.Fatalf("task start 应被备选章节闸门拒绝")
	}

	data, err := disk.ReadJSONMap(filepath.Join(taskDir, disk.FileTaskJSON))
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	if got := str(data["status"]); got != task.StatusPlanning {
		t.Errorf("被拒后 status = %q, want %q（闸门必须早于 recordStartState）", got, task.StatusPlanning)
	}
	if v, ok := data["branch"]; ok && v != nil && str(v) != "" {
		t.Errorf("被拒后 branch = %v, want null（闸门必须早于 recordStartState）", v)
	}
	if entries, serr := os.ReadDir(disk.SessionsDir(root)); serr == nil && len(entries) > 0 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("被拒后 SessionsDir 应为空，实际: %v", names)
	}
}

// TestValidateProject_UnknownBareSlugIsNotGreen：裸 slug 拼错不再恒绿。
//
// ResolveTaskRef 对裸名只做字面拼接，而 LoadTask 对「目录不在」返回
// (nil, nil) 被当成「没问题」——两个静默叠起来就是恒绿。
func TestValidateProject_UnknownBareSlugIsNotGreen(t *testing.T) {
	root, _ := newAlternativesRepo(t, "10-05-real")

	got := ValidateProject(root, "my-task", "")
	if len(got) == 0 {
		t.Fatalf("校验一个不存在的任务不应返回零问题")
	}
	found := false
	for _, p := range got {
		if strings.Contains(p, "找不到任务") {
			found = true
		}
	}
	if !found {
		t.Errorf("报错未说明找不到任务: %v", got)
	}
	// 真实任务仍然要过，否则这道门就成了「一律判红」。
	if got := ValidateProject(root, "10-05-real", ""); len(got) != 0 {
		t.Errorf("真实任务应校验通过，实际: %v", got)
	}
}

// TestAlternativesGuidanceHeadingPassesGate：修复指引给的标题自己必须过闸。
//
// 「照着指引写仍然被判红」是这道门唯一真正恼人的失败模式：指引一度把说明塞进
// 标题括号（`## 备选方案（否决了哪些做法 + 为什么）`），而尾部括号的唯一放宽是
// 「注记本身也是另一个别名」，于是照抄 → 判红 → 改写成裸标题 → 下一个人从指引
// 抄回括号形态，标题在两种写法之间来回翻。
//
// 断言取指引里出现的**每一个二级标题字面量**喂给 hasAlternativesSection，不快照
// 文案——要守住的是「指引与判据不冲突」这条关系，不是某几个字。
func TestAlternativesGuidanceHeadingPassesGate(t *testing.T) {
	guidance := task.DesignAlternativesGuidance("10-05-guide")

	var headings []string
	for line := range strings.SplitSeq(guidance, "\n") {
		// 标题未必独占一行（「加一节 ## 备选方案」），所以从 `## ` 起取到行尾。
		if i := strings.Index(line, "## "); i >= 0 {
			headings = append(headings, strings.TrimSpace(line[i:]))
		}
	}
	if len(headings) == 0 {
		t.Fatalf("修复指引没给出任何标题字面量:\n%s", guidance)
	}
	for _, h := range headings {
		if !task.HasAlternativesSection("# design\n\n" + h + "\n\n否决了 B。\n") {
			t.Errorf("指引给的标题 %q 过不了闸，照着写仍被判红:\n%s", h, guidance)
		}
	}
}

// TestAlternativesGuidanceTitleEntryHasNoParenthetical：承载标题的那一段不许留可抄的括号。
//
// 「指引里每个 `##` 字面量必须过闸」只保证标题本身合法，挡不住括号留在旁边的说明里：
// 它照样是可抄的内容，只是换个地方出现——折进标题（更早的形态，闸门判红后又被改写成
// 裸标题），或抄进备选段正文成了空句（归档里多篇 design.md 的正文行就是
// `（否决了哪些做法 + 为什么）`，2026-10-14 第三次撞见）。所以断言从 `## ` 起取到**指引
// 末尾**而不止行尾：4eec1f2 恰恰是把括号从标题那行挪到下一行，只看标题这一行就漏掉了
// 它搬家之后的位置。
func TestAlternativesGuidanceTitleEntryHasNoParenthetical(t *testing.T) {
	guidance := task.DesignAlternativesGuidance("10-05-guide")

	i := strings.Index(guidance, "## ")
	if i < 0 {
		t.Fatalf("修复指引没给出任何标题字面量:\n%s", guidance)
	}
	tail := guidance[i:]
	if strings.ContainsAny(tail, "（(") {
		t.Errorf("修复指引在标题之后夹带了括号注记（会被抄进标题或正文）:\n%s", tail)
	}
}
