package project

// 本文件是 project 侧测试自备的小夹具（不建 testutil 包，各包按需自持）：
// 从 specrune / install 侧测试复制过来的同源助手，行为与来源一致。

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
)

// blockRe 抓一个块的正文。捕获组 1 是起始状态名、组 2 是正文、组 3 是结束状态名。
var blockRe = regexp.MustCompile(`(?s)\[workflow-state:([a-z_-]+)\]\n(.*?)\n\[/workflow-state:([a-z_-]+)\]`)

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

// hasNorm 断言 body 含 needle，**忽略折行**。
//
// 为什么所有内容断言都要走它：块正文是硬折行的散文，needle 只要跨过一次折行
// 就会被换行符劈成两半，于是「把同一句话重新折行」这种零信息改动会让断言误报。
// 本文件已经踩过一次这个坑（抄 delegated 块时把换行抄在 `Do` / `not invent`
// 之间，测试报「delegated 被改」，实际一字未改）。折行不是契约，逐字比对才是。
func hasNorm(body, needle string) bool { return strings.Contains(normWS(body), normWS(needle)) }

// installedBlocks 解析本仓库的安装副本 `.specrune/workflow.md`。
//
// 刻意读仓库根那份而不是另造 fixture：req:consistency#breadcrumb-routing R7 要求模板与安装副本逐字一致，
// 那是本任务唯一的双份真值关系，测试必须对着真实安装产物断言。
// core/ 是独立 module，测试工作目录是包目录（core/internal/project），
// 故回退三级到仓库根——两级会落在 core/ 上，那儿没有 .specrune。
func installedBlocks(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".specrune", "workflow.md"))
	if err != nil {
		t.Fatalf("读安装副本失败: %v", err)
	}
	return blocksFrom(t, string(raw))
}

// normWS 折叠所有空白为单个空格，把折行差异从内容断言里抹掉。
func normWS(s string) string { return strings.Join(strings.Fields(s), " ") }

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读文件失败 %s: %v", path, err)
	}
	return string(raw)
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

// timelineEntry 按 generateSessionContent 的真实形状拼一条 journal 条目。
//
// 用真实形状而不是随手编的简写：解析器要是对标题行、字段锚或段落边界有误解，
// 只有喂真实形状的用例才拦得住。
func timelineEntry(num int, title, date, task, branch, status string, commits []string, next []string) string {
	var b strings.Builder
	b.WriteString("\n## Session " + strconv.Itoa(num) + ": " + title + "\n")
	b.WriteString("<!-- " + disk.LegacyJournalMarker + " v=2 fp=deadbeefdeadbeef -->\n\n")
	b.WriteString("**Date**: " + date + "\n")
	b.WriteString("**Task**: " + task + "\n")
	if branch != "" {
		b.WriteString("**Branch**: `" + branch + "`\n")
	}
	b.WriteString("\n### Summary\n\n摘要正文。\n\n")
	b.WriteString("### Git Commits\n\n")
	if len(commits) == 0 {
		b.WriteString("(No commits - planning session)\n")
	} else {
		b.WriteString("| Hash | Message |\n|------|---------|\n")
		for _, c := range commits {
			b.WriteString("| `" + c + "` | 提交 " + c + " |\n")
		}
	}
	b.WriteString("\n### Status\n\n[OK] **" + status + "**\n")
	if len(next) > 0 {
		b.WriteString("\n### Next Steps\n\n")
		for _, n := range next {
			b.WriteString("- " + n + "\n")
		}
	}
	return b.String()
}

// timelineFixture 建一个带开发者身份的临时仓库，返回仓库根。
func timelineFixture(t *testing.T, dev string) string {
	t.Helper()
	// Developer() 的第一顺位是环境变量，测试机若恰好设了它就会盖掉 .developer
	// 文件，让用例读到别人的身份。显式清空把优先级压回文件路径。
	t.Setenv(disk.EnvDeveloper, "")
	root := t.TempDir()
	dir := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, dev)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "name=" + dev + "\ninitialized_at=2026-09-24T00:00:00\n"
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败 %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败 %s: %v", path, err)
	}
}

func writeJournalFile(t *testing.T, root, dev, name, body string) {
	t.Helper()
	dir := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, dev)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeSessionRecord 按真实渲染路径把一条记录落进会话目录。
func writeSessionRecord(t *testing.T, root string, rec session.SessionRecord) {
	t.Helper()
	dir := session.SessionRecordsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, rec.ID+".md"),
		[]byte(session.RenderSessionRecord(rec)), 0o644); err != nil {
		t.Fatal(err)
	}
}
