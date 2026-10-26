package ccplatform

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAgentsComplete 锁资产齐备：三个代理、按名排序、frontmatter 带平台
// 要求的字段与工具名。
//
// 工具名大小写不是风格问题：Claude Code 按 Read/Write/Edit/Bash/Glob/Grep
// 精确匹配，写成小写会被当成不认识的工具名，子代理拿到的是空工具集。
func TestAgentsComplete(t *testing.T) {
	agents := Agents()
	want := []string{"specrune-check.md", "specrune-implement.md", "specrune-research.md"}
	if len(agents) != len(want) {
		t.Fatalf("代理数 = %d，want %d（%v）", len(agents), len(want), names(agents))
	}
	for i, a := range agents {
		if a.Name != want[i] {
			t.Errorf("agents[%d].Name = %q, want %q（排序或集合不符）", i, a.Name, want[i])
		}
		if !strings.Contains(a.Content, "name: specrune-") {
			t.Errorf("%s frontmatter 缺 name 字段", a.Name)
		}
		if !strings.Contains(a.Content, "description:") {
			t.Errorf("%s frontmatter 缺 description 字段", a.Name)
		}
		if !strings.Contains(a.Content, "tools: ") {
			t.Errorf("%s frontmatter 缺 tools 字段", a.Name)
		}
		for _, lower := range []string{"read,", "write,", "edit,"} {
			if strings.Contains(a.Content, "tools: "+lower) {
				t.Errorf("%s tools 含小写工具名 %q（Claude Code 按大小写精确匹配）", a.Name, lower)
			}
		}
	}
}

// TestImplementCheckPullLadder 锁 pull 指令在位：implement / check 的正文
// 必须教子代理自取上下文与兜底阶梯（prd D9）；research 的导航自取由跨宿主一致性测试覆盖。
func TestImplementCheckPullLadder(t *testing.T) {
	for _, a := range Agents() {
		if a.Name == "specrune-research.md" {
			continue
		}
		role := strings.TrimSuffix(strings.TrimPrefix(a.Name, "specrune-"), ".md")
		if !strings.Contains(a.Content, "specrune context compile --role "+role) {
			t.Errorf("%s 缺自取上下文指令 `specrune context compile --role %s`", a.Name, role)
		}
		if !strings.Contains(a.Content, "--task <ref>") {
			t.Errorf("%s 缺兜底阶梯的 --task 重试", a.Name)
		}
	}
}

// TestSettingsJSONContract 锁默认 settings 的结构契约：env 键、两事件、
// SessionStart 三 matcher（不配 resume——resume 时上下文已带注入，重注会
// 重复）与 timeout 分档。
func TestSettingsJSONContract(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(SettingsJSON()), &doc); err != nil {
		t.Fatalf("SettingsJSON 不是合法 JSON: %v", err)
	}
	env, ok := doc["env"].(map[string]any)
	if !ok || env["CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR"] != "1" {
		t.Errorf("env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR 缺失或不是 \"1\": %v", doc["env"])
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		t.Fatalf("hooks 键缺失或不是对象: %v", doc["hooks"])
	}
	session, ok := hooks["SessionStart"].([]any)
	if !ok {
		t.Fatalf("hooks.SessionStart 缺失或不是数组: %v", hooks["SessionStart"])
	}
	matchers := map[string]bool{}
	for _, entry := range session {
		m, _ := entry.(map[string]any)["matcher"].(string)
		matchers[m] = true
	}
	for _, want := range []string{"startup", "clear", "compact"} {
		if !matchers[want] {
			t.Errorf("hooks.SessionStart 缺 matcher %q（实际 %v）", want, matchers)
		}
	}
	if matchers["resume"] {
		t.Error("hooks.SessionStart 不应配 resume（上下文已带注入，重注会重复）")
	}
	if _, ok := hooks["UserPromptSubmit"].([]any); !ok {
		t.Error("hooks.UserPromptSubmit 缺失或不是数组")
	}
	// 全部 hook 条目的 command 必须是 HookCommand（幂等与摘除的判据）。
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if c, isStr := x["command"].(string); isStr && c != HookCommand {
				t.Errorf("hook 条目 command = %q, want %q", c, HookCommand)
			}
			for _, vv := range x {
				walk(vv)
			}
		case []any:
			for _, vv := range x {
				walk(vv)
			}
		}
	}
	walk(hooks)
	if !strings.Contains(SettingsJSON(), HookCommand) {
		t.Errorf("SettingsJSON 不含 HookCommand %q", HookCommand)
	}
}

// TestCommandFileWrapsFrontmatter 锁命令包装：登记过的命令带 description
// frontmatter，未登记的原样返回（frontmatter 可选，命令仍可用）。
func TestCommandFileWrapsFrontmatter(t *testing.T) {
	for name, body := range map[string]string{
		"start":       "# Start\n\n正文",
		"continue":    "# Continue\n\n正文",
		"finish-work": "# Finish\n\n正文",
	} {
		out := CommandFile(name, body)
		if !strings.HasPrefix(out, "---\ndescription: ") {
			t.Errorf("CommandFile(%q) 缺 description frontmatter: %q", name, head(out, 40))
		}
		if !strings.Contains(out, body) {
			t.Errorf("CommandFile(%q) 丢失正文", name)
		}
	}
	if got := CommandFile("unknown", "body"); got != "body" {
		t.Errorf("CommandFile 未登记名应原样返回正文，got %q", head(got, 40))
	}
}

func names(agents []AgentFile) []string {
	out := make([]string, 0, len(agents))
	for _, a := range agents {
		out = append(out, a.Name)
	}
	return out
}

func head(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
