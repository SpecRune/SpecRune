package specrune

// 本文件锁住附录切分的形状契约（design「切分规则」「输出形状」）。
//
// 失效的后果不是「注入多了点」：切错位置会把正文当附录丢掉，而丢掉的是契约本身——
// 没有报错、没有告警，子代理只会照着半份规范干活。所以每种边界形态都要钉住。

import (
	"strings"
	"testing"
)

func TestSplitAppendixShapes(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		wantBody  string
		wantStart int
		wantEnd   int
		wantWarn  string
	}{
		{
			name:      "中文标题",
			in:        "# 规范\n\n正文\n\n## 附录\n\n参考文献\n",
			wantBody:  "# 规范\n\n正文\n\n",
			wantStart: 5,
			wantEnd:   7,
		},
		{
			name:      "英文别名大小写不敏感",
			in:        "# Spec\n\nbody\n\n## APPENDIX\n\nnotes\n",
			wantBody:  "# Spec\n\nbody\n\n",
			wantStart: 5,
			wantEnd:   7,
		},
		{
			name:      "标题带 anchor",
			in:        "# 规范\n\n正文\n\n## 附录 {#appendix}\n\n史料\n",
			wantBody:  "# 规范\n\n正文\n\n",
			wantStart: 5,
			wantEnd:   7,
		},
		{
			name:      "附录内有 ### 子标题不算终止",
			in:        "# 规范\n\n正文\n\n## 附录\n\n### 术语\n\n词条\n",
			wantBody:  "# 规范\n\n正文\n\n",
			wantStart: 5,
			wantEnd:   9,
		},
		{
			name:      "中段附录不切分",
			in:        "# 规范\n\n正文\n\n## 附录\n\n史料\n\n## 后续\n\n更重要\n",
			wantBody:  "# 规范\n\n正文\n\n## 附录\n\n史料\n\n## 后续\n\n更重要\n",
			wantStart: 0,
			wantEnd:   0,
			wantWarn:  "appendix-not-trailing",
		},
		{
			name:     "无附录",
			in:       "# 规范\n\n正文\n",
			wantBody: "# 规范\n\n正文\n",
		},
		{
			name:      "附录即全文",
			in:        "## 附录\n\n只剩附录\n",
			wantBody:  "",
			wantStart: 1,
			wantEnd:   3,
		},
		{
			name:      "CRLF 文件",
			in:        "# 规范\r\n\r\n正文\r\n\r\n## 附录\r\n\r\n史料\r\n",
			wantBody:  "# 规范\r\n\r\n正文\r\n\r\n",
			wantStart: 5,
			wantEnd:   7,
		},
		{
			name:      "带 frontmatter 的行号是全文行号",
			in:        "---\ntitle: x\n---\n\n# 规范\n\n正文\n\n## 附录\n\n史料\n",
			wantBody:  "---\ntitle: x\n---\n\n# 规范\n\n正文\n\n",
			wantStart: 9,
			wantEnd:   11,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, ref, warning := splitAppendix([]byte(tc.in))
			if string(body) != tc.wantBody {
				t.Fatalf("正文不符\n得到 %q\n期望 %q", string(body), tc.wantBody)
			}
			// 正文必须是原文的字节前缀：任何拼行/规范化都会让 cache 与既有 golden 漂移。
			if !strings.HasPrefix(tc.in, string(body)) {
				t.Fatalf("正文不是原文前缀：%q", string(body))
			}
			if warning != tc.wantWarn {
				t.Fatalf("告警不符：得到 %q，期望 %q", warning, tc.wantWarn)
			}
			if tc.wantWarn == "appendix-not-trailing" || tc.wantStart == 0 {
				if ref != nil {
					t.Fatalf("未切分时不应给出段级事实：%+v", ref)
				}
				return
			}
			if ref == nil {
				t.Fatalf("应切出附录，实际无（body=%q）", string(body))
			}
			if ref.StartLine != tc.wantStart || ref.EndLine != tc.wantEnd {
				t.Fatalf("行号不符：得到 %d-%d，期望 %d-%d", ref.StartLine, ref.EndLine, tc.wantStart, tc.wantEnd)
			}
			if ref.Bytes != len(tc.in)-len(body) {
				t.Fatalf("字节数应等于被切走的长度：得到 %d，期望 %d", ref.Bytes, len(tc.in)-len(body))
			}
			if ref.Reason != appendixDeferred {
				t.Fatalf("账本原因应为 %q，得到 %q", appendixDeferred, ref.Reason)
			}
		})
	}
}

// 最末一个附录标题才算数：前面提到过附录（例如引用写法示例）不能把后面整段正文切走。
func TestSplitAppendixUsesLastHeading(t *testing.T) {
	in := "# 规范\n\n## 附录\n\n这只是举例\n\n## 正文 {#body}\n\n内容\n\n## Appendix\n\n真附录\n"
	body, ref, warning := splitAppendix([]byte(in))
	if warning != "" {
		t.Fatalf("末段是真附录，不该告警：%q", warning)
	}
	if ref == nil || ref.StartLine != 11 || ref.EndLine != 13 {
		t.Fatalf("应切出最后一段附录（11-13），实际 %+v", ref)
	}
	if got := string(body); got != "# 规范\n\n## 附录\n\n这只是举例\n\n## 正文 {#body}\n\n内容\n\n" {
		t.Fatalf("正文不符：%q", got)
	}
}

// 围栏里的 `## 附录` 是示例，不是真附录。规范要教「附录长什么样」时就会写这种块。
func TestSplitAppendixIgnoresFencedHeading(t *testing.T) {
	in := "# 规范\n\n正文\n\n```markdown\n## 附录\n示例\n```\n"
	body, ref, warning := splitAppendix([]byte(in))
	if warning != "" || ref != nil {
		t.Fatalf("围栏内的标题不该被当真：ref=%+v warning=%q", ref, warning)
	}
	if string(body) != in {
		t.Fatalf("正文应原样返回：%q", string(body))
	}
}

// 附录里贴一段含 `## ` 的示例，不能把真附录误判成「不在末尾」。
func TestSplitAppendixIgnoresFencedHeadingInAppendix(t *testing.T) {
	in := "# 规范\n\n正文\n\n## 附录\n\n```text\n## 不是标题\n```\n\n尾注\n"
	body, ref, warning := splitAppendix([]byte(in))
	if warning != "" {
		t.Fatalf("不该告警：%q", warning)
	}
	if ref == nil || ref.StartLine != 5 || ref.EndLine != 11 {
		t.Fatalf("应切出 5-11 行，实际 %+v", ref)
	}
	if string(body) != "# 规范\n\n正文\n\n" {
		t.Fatalf("正文不符：%q", string(body))
	}
}

// 「附录」下面分类写是自然写法，子标题与 anchor 都要认。
func TestSplitAppendixAcceptsSubtitle(t *testing.T) {
	for _, head := range []string{"## 附录：命令清单", "## 附录: 字段表 {#appendix-fields}", "## Appendix: commands"} {
		in := "# 规范\n\n正文\n\n" + head + "\n\n内容\n"
		body, ref, warning := splitAppendix([]byte(in))
		if warning != "" || ref == nil {
			t.Fatalf("%q 应被认为是附录：ref=%+v warning=%q", head, ref, warning)
		}
		if string(body) != "# 规范\n\n正文\n\n" {
			t.Fatalf("%q 的正文不符：%q", head, string(body))
		}
	}
	// 没有分隔符的正文标题不算附录。
	in := "# 规范\n\n## 附录怎么用\n\n正文\n"
	if _, ref, warning := splitAppendix([]byte(in)); ref != nil || warning != "" {
		t.Fatalf("「附录怎么用」不是附录：ref=%+v warning=%q", ref, warning)
	}
}

// 标题口径两处必须一致：识别允许制表符，终止判定也必须允许——否则 `##\t后记` 会被
// 当成附录内容静默切走（切掉的正是契约），而且一句告警都不会有。反向也要钉住：
// 四空格缩进是代码块不是标题，既不识别也不终止（否则把 `{0,3}` 改成 `{0,4}` 也绿）。
func TestSplitAppendixTerminatorSharesHeadingRule(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		want      string
		wantSplit bool
	}{
		{
			name: "制表符分隔的后续标题",
			in:   "# 规范\n\n## 附录\n\nx\n\n##\t后记\n\ny\n",
			want: "appendix-not-trailing",
		},
		{
			name: "缩进三空格的后续标题",
			in:   "# 规范\n\n## 附录\n\nx\n\n   ## 后记\n\ny\n",
			want: "appendix-not-trailing",
		},
		{
			name:      "缩进两空格的附录标题",
			in:        "# 规范\n\n正文\n\n  ## 附录\n\nx\n",
			wantSplit: true,
		},
		{
			name:      "制表符分隔的附录标题",
			in:        "# 规范\n\n正文\n\n##\t附录\n\nx\n",
			wantSplit: true,
		},
		{
			name: "四空格缩进的附录是代码块而非标题",
			in:   "# 规范\n\n    ## 附录\n\n四空格缩进是代码块\n",
		},
		{
			name:      "四空格缩进的后续标题不终止",
			in:        "# 规范\n\n## 附录\n\nx\n\n    ## 不是标题\n\ny\n",
			wantSplit: true,
		},
		{
			name:      "三级标题不算附录",
			in:        "# 规范\n\n正文\n\n### 附录\n\nx\n",
			wantSplit: false,
		},
		{
			name:      "附录后的一级标题终止切分",
			in:        "# 规范\n\n正文\n\n## 附录\n\nx\n\n# 下一份规范\n\ny\n",
			want:      "appendix-not-trailing",
			wantSplit: false,
		},
		{
			name:      "附录后的分隔线不终止",
			in:        "# 规范\n\n正文\n\n## 附录\n\nx\n\n---\n\ny\n",
			wantSplit: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body, ref, warning := splitAppendix([]byte(c.in))
			if warning != c.want {
				t.Fatalf("告警不符：得到 %q 期望 %q（ref=%+v）", warning, c.want, ref)
			}
			if !c.wantSplit {
				if ref != nil || string(body) != c.in {
					t.Fatalf("不切分时必须原样返回：body=%q ref=%+v", string(body), ref)
				}
				return
			}
			if ref == nil {
				t.Fatalf("应切出附录，实际没切：warning=%q", warning)
			}
			if c.want == "" && string(body) == c.in {
				t.Fatalf("切了但正文没变：body=%q", string(body))
			}
			if !strings.HasPrefix(string(body), "# 规范") {
				t.Fatalf("正文不符：%q", string(body))
			}
		})
	}
}

// 重复的锚点后缀也要剥干净，不能因为多写了一个 `{#b}` 就整段回到注入块。
func TestSplitAppendixStripsRepeatedAnchors(t *testing.T) {
	in := "# 规范\n\n正文\n\n## 附录 {#a} {#b}\n\nx\n"
	if _, ref, warning := splitAppendix([]byte(in)); ref == nil || warning != "" {
		t.Fatalf("多个 anchor 后缀应照常识别为附录：ref=%+v warning=%q", ref, warning)
	}
}

func TestAppendixNoticeShape(t *testing.T) {
	got := appendixNotice(".specrune/spec/backend/index.md", &SnapshotAppendix{StartLine: 120, EndLine: 260, Bytes: 8123})
	want := "[SpecRune: appendix omitted (lines 120-260, 8123 bytes) — read .specrune/spec/backend/index.md:120-260 when needed]"
	if got != want {
		t.Fatalf("指针行不符\n得到 %q\n期望 %q", got, want)
	}
}
