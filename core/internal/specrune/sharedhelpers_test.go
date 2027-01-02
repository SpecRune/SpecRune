package specrune

// 本文件是 specrune 侧跨切面测试自备的小夹具（不建 testutil 包，各包按需自持）：
// 从 project / install 侧测试复制过来的同源助手，行为与来源一致。

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/workflow"
)

func allTemplates(t *testing.T) []workflow.WorkflowTemplate {
	t.Helper()
	tpls := workflow.WorkflowTemplates()
	if len(tpls) == 0 {
		t.Fatal("没有内置模板")
	}
	return tpls
}

// containsFold 是大小写与折行都不敏感的子串断言：模板与技能对同一概念的大小写
// 写法可以不同，块正文又是硬折行的散文，断言不该因为这两点误报。
func containsFold(body, needle string) bool {
	return strings.Contains(normWS(strings.ToLower(body)), normWS(strings.ToLower(needle)))
}

// headingRe 抓一个 `#### N.M Title` 步骤标题。
var headingRe = regexp.MustCompile(`(?m)^#### (\d)\.(\d+) (.+)$`)

func installedWorkflowMD(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".specrune", "workflow.md"))
	if err != nil {
		t.Fatalf("读安装副本失败: %v", err)
	}
	return string(raw)
}

// mustSymlink 造一个符号链接；造不出来就跳过并写明原因。
//
// 前提必须探测而不是假设：Windows 未开开发者模式、也不是管理员运行时，
// os.Symlink 直接失败（"A required privilege is not held by the client"）。
// 这说明该平台当前根本表达不了这个场景，跳过并留原因，
// 而不是让整条用例红掉或假装覆盖。
func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("当前平台无法创建符号链接，跳过符号链接用例: %v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读文件失败 %s: %v", path, err)
	}
	return string(raw)
}

// 被拆出来的路径统一是 ASCII 且不含空白，故按分隔符切词再判定即可，不必引
// 正则：`[references/foo.md](references/foo.md)` 里的两处会归并成一条。
func referencedDocs(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, field := range strings.FieldsFunc(body, func(r rune) bool {
		switch r {
		case '(', ')', '[', ']', '`', '"', '\'', ',', ';', ':', '<', '>', '\n', '\r', '\t', ' ':
			return true
		}
		return false
	}) {
		if !strings.HasPrefix(field, "references/") || !strings.HasSuffix(field, ".md") {
			continue
		}
		if seen[field] {
			continue
		}
		seen[field] = true
		out = append(out, path.Clean(field))
	}
	return out
}

// skillAsset 读一个技能的 SKILL.md。
//
// 读真实文件而不是编译期副本：要守护的恰恰是**文件内容本身**，它会被装到
// 用户的宿主目录里。流程、闸门与提交边界的唯一正文都在技能，命令侧只做薄
// 指针（10-20 去重、11-21 三平台统一），所以本文件的断言一律读技能，读命令
// 会静默空转。
func skillAsset(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "install", "assets", "skills", name, "SKILL.md"))
	if err != nil {
		t.Fatalf("读技能模板 %s 失败: %v", name, err)
	}
	return string(raw)
}

// stepBodyText 返回某步骤的正文（不含标题行）。
func stepBodyText(t *testing.T, content, id string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	from, to := stepBodyRange(t, lines, id)
	return strings.Join(lines[from:to], "\n")
}

// templateByID 取单个内置模板；按 ID 点名模板的断言用它，避免位置索引。
func templateByID(t *testing.T, id string) workflow.WorkflowTemplate {
	t.Helper()
	for _, tpl := range allTemplates(t) {
		if tpl.ID == id {
			return tpl
		}
	}
	t.Fatalf("没有内置模板 %s", id)
	return workflow.WorkflowTemplate{}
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
