package specrune

import "testing"

// ListTerms 只认标题行上的术语锚点，并从块体里取 Avoid 行。
// 围栏内的示例块不算定义——这是 `specs --terms` 与正则近似的第一处分歧。
func TestListTermsProjectsBlocksAndAvoidLines(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/spec/core/ledger.md", `# 账本

## 账本 {#term-ledger}

**触发**：代码、规范、注释或任务文本里指代这个实体。

**避用**（`+"`Avoid`"+`）：台账、流水、book、journal——本项目统一叫账本。

**约束**
- 同一实体只有一个名字。

## 记账 {#term-posting}

没有 Avoid 行的术语块也是术语。

`+"```markdown"+`
## 示例 {#term-example}
`+"```"+`
`)

	terms := ListTerms(root, nil, "")
	if len(terms) != 2 {
		t.Fatalf("want 2 terms, got %d: %+v", len(terms), terms)
	}
	if terms[0].Slug != "term-ledger" || terms[0].Heading != "账本" {
		t.Errorf("first term = %+v", terms[0])
	}
	if terms[0].Line != 3 {
		t.Errorf("line = %d, want 3", terms[0].Line)
	}
	if terms[0].Avoid != "台账、流水、book、journal——本项目统一叫账本。" {
		t.Errorf("avoid = %q", terms[0].Avoid)
	}
	if terms[1].Slug != "term-posting" || terms[1].Avoid != "" {
		t.Errorf("second term = %+v", terms[1])
	}
}

// term- 只是约定前缀，不是保留命名空间：普通锚点用了同一个前缀就会被当成术语。
// 这条测试把已知代价钉住，避免文档悄悄承诺「不会被误收」。
func TestListTermsTakesPrefixLiterally(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/spec/core/limits.md", "## 条款 {#term-limits}\n")

	terms := ListTerms(root, nil, "")
	if len(terms) != 1 || terms[0].Slug != "term-limits" {
		t.Fatalf("want the prefixed anchor to be read as a term, got %+v", terms)
	}
}

func TestListTermsEmptyTree(t *testing.T) {
	if terms := ListTerms(t.TempDir(), nil, ""); len(terms) != 0 {
		t.Fatalf("want no terms, got %+v", terms)
	}
}
