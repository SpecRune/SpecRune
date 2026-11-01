package specrune

import (
	"os"
	"path/filepath"
	"testing"
)

// specDensity 的口径是 specs 输出「标题多、内容薄」提示的唯一依据，所以每一类
// 行的归类都要单独钉住：改了归类，提示就从「发现空壳」退化成「发现长文件」，
// 而且不会有别的测试变红。
func TestSpecDensityClassifiesLines(t *testing.T) {
	body := "# 标题（不算正文）\n" +
		"\n" +
		"## 第一节\n" +
		"这是规则一。\n" +
		"这是规则二。\n" +
		"\n" +
		"| 条件 | 结果 |\n" +
		"|---|---|\n" +
		"| a | b |\n" +
		"\n" +
		"### 第二节\n" +
		"前一段。\n" +
		"```go\n" +
		"code line 1\n" +
		"code line 2\n" +
		"\n" +
		"code line 3\n" +
		"```\n" +
		"<!-- 注释行不算 -->\n"

	lines, headings := specDensity(body)

	// 正文：规则一、规则二、前一段、围栏内 3 行非空代码（围栏内的空行不计）。
	if lines != 6 {
		t.Errorf("正文行数 = %d，期望 6", lines)
	}
	// 一级标题不参与厚度（它是文件标题），只数 ## / ### / ####。
	if headings != 2 {
		t.Errorf("标题数 = %d，期望 2（## 与 ### 各一）", headings)
	}
}

// CRLF 不能把每行都算成带尾随 \r 的「非空行」——那是所有 Windows 检出下口径
// 整体失真的唯一入口。
func TestSpecDensityNormalizesCRLF(t *testing.T) {
	lf := "## A\nalpha\nbeta\n"
	crlf := "## A\r\nalpha\r\nbeta\r\n"

	lfLines, lfHeadings := specDensity(lf)
	crlfLines, crlfHeadings := specDensity(crlf)

	if crlfLines != lfLines || crlfHeadings != lfHeadings {
		t.Errorf("CRLF 口径 (%d,%d) 与 LF (%d,%d) 不一致", crlfLines, crlfHeadings, lfLines, lfHeadings)
	}
}

// LoadSpecFile 必须把厚度挂到 SpecFile 上——字段存在但没人填是这一类改动最
// 常见的半成品形态（展示层显示成 "-"，看起来像文件为空）。
func TestLoadSpecFileCarriesDensity(t *testing.T) {
	root := t.TempDir()
	rel := ".specrune/spec/backend/density.md"
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nscope: x\n---\n# 标题\n\n## 甲\n一行。\n\n## 乙\n一行。\n"
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	sf := LoadSpecFile(root, abs)

	if sf.Headings != 2 || sf.BodyLines != 2 {
		t.Errorf("厚度 = %d/%d，期望 2 行 / 2 标题（frontmatter 不计入）", sf.BodyLines, sf.Headings)
	}
}
