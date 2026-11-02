// scrub_claude 测试 —— fork 自有（从 lifecycle_test.go 迁出，原文件回归上游）。

package specrune

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestScrubClaudeSettingsKeepsUserKeys(t *testing.T) {
	content := `{
  "model": "opus",
  "env": {"CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR": "1", "MY_KEY": "x"},
  "hooks": {
    "SessionStart": [
      {"matcher": "startup", "hooks": [{"type": "command", "command": "specrune hook-claude", "timeout": 30}, {"type": "command", "command": "echo hi"}]},
      {"matcher": "resume", "hooks": [{"type": "command", "command": "echo resume"}]}
    ],
    "Stop": [
      {"hooks": [{"type": "command", "command": "echo stop"}]}
    ]
  }
}`
	got := ScrubClaudeSettings(content)
	if got.FullyEmpty {
		t.Fatal("还有用户键时不该判成全空")
	}
	// 我们的 hook 条目与 env 键必须消失。
	if strings.Contains(got.Content, "specrune hook-claude") {
		t.Errorf("hook 条目应当被擦掉，实际内容:\n%s", got.Content)
	}
	if strings.Contains(got.Content, "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR") {
		t.Errorf("env 键应当被擦掉，实际内容:\n%s", got.Content)
	}
	// SessionStart 里只剥我们的条目；分组里只剩用户条目时保留整个分组。
	for _, needle := range []string{`echo hi`, `echo resume`, `echo stop`, `"model": "opus"`, "MY_KEY"} {
		if !strings.Contains(got.Content, needle) {
			t.Errorf("%s 必须保留，实际内容:\n%s", needle, got.Content)
		}
	}
}

func TestScrubClaudeSettingsFullyEmpty(t *testing.T) {
	// 剥掉 hooks 与 env 后什么都不剩 → 全空（全新安装后直接卸载的路径）。
	got := ScrubClaudeSettings(`{"env": {"CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR": "1"}, "hooks": {"UserPromptSubmit": [{"hooks": [{"type": "command", "command": "specrune hook-claude", "timeout": 15}]}]}}`)
	if !got.FullyEmpty {
		t.Fatalf("剥掉本工具内容后什么都不剩时应判为全空，实际:\n%s", got.Content)
	}
}

func TestScrubClaudeSettingsMalformedIsUntouched(t *testing.T) {
	got := ScrubClaudeSettings("{ not json")
	if got.FullyEmpty || got.Content != "{ not json" {
		t.Fatalf("非法 JSON 必须原样返回: %#v", got)
	}
}

func TestScrubClaudeSettingsKeepsUserEnvValue(t *testing.T) {
	// 用户把 env 键改成别的值是他们的决定，卸载不得动它。
	got := ScrubClaudeSettings(`{"env": {"CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR": "0"}}`)
	if !strings.Contains(got.Content, `"CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR": "0"`) {
		t.Errorf("用户改过的 env 值必须保留，实际:\n%s", got.Content)
	}
}

// TestScrubClaudeSettingsToleratesMalformedArrayElements 是擦除路径的对抗性
// 矩阵：内层数组里混入非对象元素时，e.(map[string]any) 是单值断言——`[null]`、
// `["str"]`、`[42]` 任意一种都会 panic，而这条路径在 uninstall 里跑，崩的是
// 用户机器。
//
// 三件套断言：①不 panic（跑到断言即成立）；②我方条目照常摘除（命中即 continue）；
// ③非对象元素按「不是我们的条目」原样保留（逐元素 DeepEqual，比字符串包含严格）。
func TestScrubClaudeSettingsToleratesMalformedArrayElements(t *testing.T) {
	cases := map[string]struct {
		in      string
		kept    []string // 必须逐个保留的非对象元素（序列化后的字面量）
		dropped bool     // 期望我方条目被摘掉
	}{
		"事件数组里的 null": {
			in:   `{"hooks":{"SessionStart":[null]}}`,
			kept: []string{"null"},
		},
		"事件数组里的字符串": {
			in:   `{"hooks":{"SessionStart":["str"]}}`,
			kept: []string{`"str"`},
		},
		"事件数组里的数字": {
			in:   `{"hooks":{"SessionStart":[42]}}`,
			kept: []string{"42"},
		},
		"分组内 hooks 数组里的 null": {
			in:   `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[null]}]}}`,
			kept: []string{"null"},
		},
		"畸形元素与我方条目同数组": {
			in: `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[` +
				`{"type":"command","command":"specrune hook-claude"},null,"x",42]}]}}`,
			kept:    []string{"null", `"x"`, "42"},
			dropped: true,
		},
		"分组本身是非对象元素": {
			in:   `{"hooks":{"SessionStart":[null,"keep"]}}`,
			kept: []string{"null", `"keep"`},
		},
		"畸形元素与整个分组混合": {
			in: `{"hooks":{"SessionStart":[null,{"hooks":[` +
				`{"type":"command","command":"specrune hook-claude"}]},42]}}`,
			kept:    []string{"null", "42"},
			dropped: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := ScrubClaudeSettings(tc.in)

			if tc.dropped && strings.Contains(got.Content, claudeHookCommand) {
				t.Errorf("我方条目应当被摘掉，实际内容:\n%s", got.Content)
			}
			// 非对象元素原样保留：重新解析后逐个比对，比字符串包含严格
			// （后者无法区分「保留了」与「恰好匹配到别处」）。
			if !containsAllLiterals(t, got.Content, tc.kept) {
				t.Errorf("非对象元素未逐个保留 %v，实际内容:\n%s", tc.kept, got.Content)
			}
			// 这些文档都还留着用户元素，不该判成全空。
			if got.FullyEmpty {
				t.Errorf("还有用户元素时不该判成全空，实际:\n%s", got.Content)
			}
		})
	}
}

// TestScrubClaudeSettingsMalformedOnlyIsNotEmpty 锁「畸形 ≠ 空」：整份文档只剩
// 非对象元素时仍必须判成非空，否则卸载会把用户的文件删掉。
func TestScrubClaudeSettingsMalformedOnlyIsNotEmpty(t *testing.T) {
	got := ScrubClaudeSettings(`{"hooks":{"SessionStart":[null,"x",42]}}`)
	if got.FullyEmpty {
		t.Fatal("只剩非对象元素时不该判成全空（那会删掉用户的文件）")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(got.Content), &doc); err != nil {
		t.Fatalf("擦除结果不是合法 JSON: %v", err)
	}
	groups, ok := doc["hooks"].(map[string]any)["SessionStart"].([]any)
	if !ok {
		t.Fatalf("SessionStart 应当还是数组: %s", got.Content)
	}
	want := []any{nil, "x", float64(42)}
	if !reflect.DeepEqual(groups, want) {
		t.Errorf("非对象元素应逐个原样保留:\n got %#v\nwant %#v", groups, want)
	}
}

// TestScrubClaudeSettingsPreservesMalformedShapeVerbatim 是 prd 验收第 1 条的
// 逐字形态。这里必须用 DeepEqual 而不是「含某个字面量」：prd 要求
// `{"hooks":[null]}` **这个分组本身**原样保留，而按字面量包含判定时，
// 分组被整组摘掉与分组被保留会给出同样的结果——那是一条恒真断言。
// 文档里没有我方条目，擦除器的正确输出就是「什么都不改」。
func TestScrubClaudeSettingsPreservesMalformedShapeVerbatim(t *testing.T) {
	in := `{"hooks":{"SessionStart":[null,"x",{"hooks":[null]}]}}`
	got := ScrubClaudeSettings(in)

	if got.FullyEmpty {
		t.Fatal("全是用户内容时不该判成全空")
	}
	var doc, want map[string]any
	if err := json.Unmarshal([]byte(got.Content), &doc); err != nil {
		t.Fatalf("擦除结果不是合法 JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(in), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc, want) {
		t.Errorf("无我方条目时不得改写任何结构:\n got %#v\nwant %#v", doc, want)
	}
}

// containsAllLiterals 校验序列化后的 JSON 里含每个字面量。
//
// 按反序列化后的值比对而不是子串包含：后者会把 "42" 匹配到 420、把 "x"
// 匹配到任何含 x 的命令——那是恒真断言，等于没测。
func containsAllLiterals(t *testing.T, content string, literals []string) bool {
	t.Helper()
	var doc any
	if err := json.Unmarshal([]byte(content), &doc); err != nil {
		t.Fatalf("实际内容不是合法 JSON: %v", err)
	}
	scalars := map[string]bool{}
	collectScalars(doc, scalars)
	for _, lit := range literals {
		var want any
		if err := json.Unmarshal([]byte(lit), &want); err != nil {
			t.Fatalf("用例数据 %q 不是合法 JSON: %v", lit, err)
		}
		if !scalars[fmt.Sprintf("%v", want)] {
			t.Errorf("元素 %s 未保留", lit)
			return false
		}
	}
	return true
}

// collectScalars 收集文档里全部标量值，用于按值判定元素是否保留。
func collectScalars(v any, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for _, vv := range x {
			collectScalars(vv, out)
		}
	case []any:
		for _, vv := range x {
			collectScalars(vv, out)
		}
	default:
		out[fmt.Sprintf("%v", x)] = true
	}
}

func TestPlatformOfTemplateClaude(t *testing.T) {
	for rel, want := range map[string]string{
		".claude/settings.json":                       "claude",
		".claude/agents/specrune-implement.md":        "claude",
		".claude/commands/specrune-start.md":          "claude",
		".claude/skills/specrune-brainstorm/SKILL.md": "claude",
		".pi/settings.json":                           "pi",
		".opencode/plugins/specrune.ts":               "opencode",
		".agents/skills/specrune-meta/SKILL.md":       "shared",
	} {
		if got := PlatformOfTemplate(rel); got != want {
			t.Errorf("PlatformOfTemplate(%q) = %q, want %q", rel, got, want)
		}
	}
}

func TestStructuredFileSpecsIncludeClaude(t *testing.T) {
	specs := BuildStructuredFileSpecs()
	spec, ok := specs[".claude/settings.json"]
	if !ok {
		t.Fatalf(".claude/settings.json 未注册为结构化擦除条目: %v", specs)
	}
	if spec.Scrub == nil {
		t.Error("擦除函数不能为空")
	}
}
