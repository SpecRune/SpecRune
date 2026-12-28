package specrune

import (
	"slices"
	"strings"
	"testing"
)

func TestGoalCriteriaParagraphs(t *testing.T) {
	prd := strings.Join([]string{
		"\uFEFF  ##\t1.2) 验收<!--note-->标准（第一期） ###",
		"1. [ ] 写入", "   `result.txt`。",
		"   - 普通子清单", "     续行",
		"   - [x] 新增", "     `app/(user)/[id]/User  Guide.md`。 <!-- 暂不考虑", "     `extra.md` -->",
		"", "   回到父项。", "   <!--", "   ## Other", "   -->",
		"   ~~~md", "   - [ ] 示例", "   ~~~", "", "       缩进代码",
		"", "顶层说明", "", "## Acceptance CRITERIA (release)\u3000",
		"- [X] Document", "the change in `changelog.md`.\u00a0",
		"- [ ] 保留 `<!-- example -->`", "      和 \\<!--\u2028",
		"## Other", "- [ ] 忽略",
	}, "\r\n")
	checkGoalCriteria(t, prd, "写入 `result.txt`。\n普通子清单 续行\n回到父项。", "新增 `app/(user)/[id]/User  Guide.md`。",
		"Document the change in `changelog.md`.", "保留 `<!-- example -->` 和 \\<!--")
}

func checkGoalCriteria(t *testing.T, prd string, want ...string) {
	t.Helper()
	items, err := GoalCriteria(prd)
	if err != nil || items == nil || !slices.Equal(items, want) {
		t.Errorf("GoalCriteria(%q) = %q, %v, want %q", prd, items, err, want)
	}
	if n := countAcceptanceCriteria(prd); n != len(want) {
		t.Errorf("countAcceptanceCriteria(%q) = %d, want %d", prd, n, len(want))
	}
}

func TestGoalCriteriaExamples(t *testing.T) {
	const start = "## 验收标准\n- [ ] One\n\n"
	const end = "\n- [x] Two"
	for _, sample := range []string{
		"<!--\n## Example\n- [ ] Sample\n-->",
		"<![CDATA[\n## Example\n- [ ] Sample\n]]>",
		"<?example\n## Example\n- [ ] Sample\n?>",
		"<!DOCTYPE html\n## Example\n- [ ] Sample\n>",
		"> Note\n<code title='a > b'>\n## Example\n</code>\n",
		"| A \\| B | C |\n| --- | :---: |\na | b\n<custom-tag x=1>\n## Example\n",
		"Note\nA | B\nC \\| D\n<span>",
		"-\n\n   ~~~md\n## Example\n~~~",
		"---\n<code>\n## Example\n",
		"<div>\n<span title='</span>'>\n- [ ] Sample\n</div>\n",
		"<pre title='first\nsecond\nthird'>\n## Example\n</pre>",
		"<pre title='</pre>'>\n## Example\n说明\n1. [x] Sample\n</code></pre>",
		"<ſcript>",          // 名称中的长 s 不是 HTML 的 ASCII s。
		"Paragraph\n<span>", // 行内标签不能打断普通段落。
	} {
		checkGoalCriteria(t, start+sample+end, "One", "Two")
	}
	for _, tag := range []string{"pre", "script", "style", "textarea"} {
		// 原样块只认连续的结束标记，允许不同的结束标签名。
		sample := "<" + tag + ">\n</" + tag + " >\n</ſcript>\n## Example\n- [ ] Sample\n</ScRiPt>"
		checkGoalCriteria(t, start+sample+end, "One", "Two")
	}
	for _, fence := range []string{"~~~~", "````"} {
		for _, suffix := range []string{"\u3000", "\u00a0", "\u2003", "\u2028", "\u2029", "\uFEFF", " note"} {
			sample := fence + "md\n" + fence + suffix + "\n## Example\n- [ ] Sample\n" + fence + "\t"
			checkGoalCriteria(t, start+sample+end, "One", "Two")
		}
	}
	checkGoalCriteria(t, "# Legacy\nWrite OK")
	checkGoalCriteria(t, "## 验收标准\r- [ ] \uFEFF内容\u0085", "内容\u0085")
}

func TestGoalCriteriaListBoundaries(t *testing.T) {
	const start = "## Acceptance Criteria\n"
	for _, marker := range []string{"0. More", "2. More", "02) More", "+", "*", "1."} {
		checkGoalCriteria(t, start+"Note\n"+marker+"\n   ~~~md\n## Example\n~~~\n- [ ] One", "One")
	}
	for _, indent := range []string{"  ", "   ", "\t"} {
		checkGoalCriteria(t, start+"- [ ] 1. Write\n"+indent+"2) [x] Child", "1. Write", "Child")
	}
	for _, opener := range []string{"~~~md", "```md", "<pre>", "<!--", "> Note", "### Heading", "[^n]: Text", "***", "1. Text", "- [ ] Text"} {
		prd := start + "1. - [X]\t" + opener + "\n\n        - [ ] Child"
		if items, err := GoalCriteria(prd); items != nil || err == nil || !strings.Contains(err.Error(), "复选框") {
			t.Errorf("GoalCriteria(%q) = %q, %v, want ambiguous task error", prd, items, err)
		}
	}
}

func TestGoalCriteriaAmbiguity(t *testing.T) {
	// 即使后文有歧义，普通任务仍按结构计数，自动执行不得获得部分清单。
	for _, tc := range []struct {
		body, hint string
		count      int
	}{
		{"1. [ ]", "没有正文", 2},
		{"- [ ]Missing space", "格式不明", 1},
		{"> - [ ] Quote", "格式不明", 1},
		{"- [ ] <!-- comment -->", "复选框", 2},
		{"Note\n2. [ ] No break", "打断普通段落", 1},
		{"Note\n-", "单横线", 1},
		{"> Note\nParagraph\n2. More\n   ~~~md\n## Example\n~~~\n\n- [ ] Two", "列表与续行边界", 2},
		{"- [^note]: Text\nParagraph\n\n  - ~~~\n  ## Example\n    ~~~", "续行归属", 1},
		{"- [ ] 1. Write\ncontinued\n      - [ ] Nested", "复选框", 2},
		{"<!--\n- [ ] Hidden", "闭合", 1},
		{"- <!--\n- [ ] Hidden\n  -->", "闭合", 1},
		{"<pre>\n</pre >\n- [ ] Hidden", "闭合", 1},
		{"<div>\n</div>\n- [ ] Hidden", "加空行", 1},
		{"<code title='a > b>\n## Example\n</code>", "标签不完整", 1},
		{"<pre>\n<code title='</pre>>", "标签不完整", 1},
		{"> Quote\ncontinued\n<code>\n## Example\n</code>\n\n- [ ] Two", "标签与段落", 1},
		{"- Note\ncontinued\n<code>\n## Example\n</code>", "标签与段落", 1},
		{"A | B\n-- | -- | --\n<code>", "标签与段落", 1},
		{"<pre title='</PRE>'>\n- [ ] Hidden\n</pre>", "属性", 1},
		{"<pre title='</PRE>'>\n## 验收标准\n</pre>", "属性", 1},
		{"<pre title='</PRE>'>\n<!-- </pre> -->", "属性", 1},
		{"<style>\n<span title='text\n</script>'>\n## Example\n</style>", "属性", 1},
		{"<pre title='</pre>'>\n~~~\n## Example\n~~~\n- [ ] Hidden\n</pre>", "属性", 1},
		{"<pre title='</pre>'>\n</pre>\n## Example\n\n- [ ] Hidden", "属性", 1},
	} {
		prd := "## 验收标准\n- [ ] One\n\n" + tc.body
		items, err := GoalCriteria(prd)
		if items != nil || err == nil || !strings.Contains(err.Error(), tc.hint) {
			t.Errorf("GoalCriteria(%q) = %q, %v, want error containing %q", tc.body, items, err, tc.hint)
		}
		if n := countAcceptanceCriteria(prd); n != tc.count {
			t.Errorf("countAcceptanceCriteria(%q) = %d, want %d", tc.body, n, tc.count)
		}
	}
}
