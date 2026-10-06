// scrub_claude 测试 —— fork 自有（从 lifecycle_test.go 迁出，原文件回归上游）。

package trellis

import (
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
