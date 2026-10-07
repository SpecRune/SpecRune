package trellis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis/assets"
	"specrune/internal/trellis/ccplatform"
)

// TestInstallClaudeLandsAssets 校验全新落盘：agents / commands（带
// frontmatter）/ skills 副本 / settings.json，以及清单登记。
func TestInstallClaudeLandsAssets(t *testing.T) {
	root := t.TempDir()
	res, err := InstallClaudePlatform(root, false, NewWriteRecorder())
	if err != nil {
		t.Fatalf("InstallClaudePlatform 失败: %v", err)
	}
	created := map[string]bool{}
	for _, c := range res.Created {
		created[c] = true
	}

	for _, a := range ccplatform.Agents() {
		rel := ccplatform.AgentDir + "/" + a.Name
		if !created[rel] {
			t.Errorf("代理未落盘 %s", rel)
		}
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil || string(raw) != a.Content {
			t.Errorf("%s 内容与内嵌资产不一致", rel)
		}
	}
	// 命令必须带 description frontmatter（落盘与模板同走 CommandFile）。
	for _, name := range []string{"start", "continue", "finish-work"} {
		rel := ccplatform.CommandDir + "/specrune-" + name + ".md"
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("命令未落盘 %s: %v", rel, rerr)
		}
		if !strings.HasPrefix(string(raw), "---\ndescription: ") {
			t.Errorf("%s 缺 description frontmatter", rel)
		}
	}
	// 技能副本：每个技能的每个文件都在 .claude/skills/ 下，内容与共享根同源。
	skillFiles := 0
	for _, s := range skillsAll(t) {
		rel := ccplatform.SkillsDir + "/" + s.Name + "/" + s.Rel
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("技能副本未落盘 %s: %v", rel, rerr)
		}
		if string(raw) != s.Content {
			t.Errorf("%s 内容与 assets 单源不一致", rel)
		}
		skillFiles++
	}
	if skillFiles < 8 {
		t.Errorf("技能文件数 %d 异常偏少（8 个技能至少各一份 SKILL.md）", skillFiles)
	}

	// settings.json：全新安装等于默认模板。
	raw, err := os.ReadFile(filepath.Join(root, ccplatform.SettingsPath))
	if err != nil {
		t.Fatalf("settings.json 未落盘: %v", err)
	}
	if string(raw) != ccplatform.SettingsJSON() {
		t.Error("全新安装的 settings.json 应等于默认模板")
	}
}

// TestInstallClaudeSettingsMergePreservesUser 校验合并三态：已有用户
// hooks / env 的 settings 上安装，用户条目保留、我们的条目补齐。
func TestInstallClaudeSettingsMergePreservesUser(t *testing.T) {
	root := t.TempDir()
	setting := filepath.Join(root, ccplatform.SettingsPath)
	user := `{
  "model": "opus",
  "env": {"MY_KEY": "x"},
  "hooks": {
    "SessionStart": [
      {"matcher": "startup", "hooks": [{"type": "command", "command": "echo hi"}]}
    ],
    "Stop": [
      {"hooks": [{"type": "command", "command": "echo stop"}]}
    ]
  }
}`
	if err := os.MkdirAll(filepath.Dir(setting), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(setting, []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallClaudePlatform 失败: %v", err)
	}
	raw, err := os.ReadFile(setting)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("合并后 settings 不是合法 JSON: %v", err)
	}
	if doc["model"] != "opus" {
		t.Error("用户顶层键 model 被丢")
	}
	env := doc["env"].(map[string]any)
	if env["MY_KEY"] != "x" {
		t.Error("用户 env 键被丢")
	}
	if env["CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR"] != "1" {
		t.Error("env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR 未补")
	}
	hooks := doc["hooks"].(map[string]any)
	// Stop 事件是用户的，必须原样保留。
	stop := hooks["Stop"].([]any)
	if len(stop) != 1 || !strings.Contains(marshal(t, stop[0]), "echo stop") {
		t.Errorf("用户 Stop hooks 被动了: %v", stop)
	}
	// SessionStart 的 startup 分组：用户条目 + 我们的条目并存。
	session := hooks["SessionStart"].([]any)
	startup := findMatcherGroup(t, session, "startup")
	inner := startup["hooks"].([]any)
	if len(inner) != 2 {
		t.Errorf("startup 分组应有用户+specrune 两条，got %d", len(inner))
	}
	// clear / compact 分组补齐。
	findMatcherGroup(t, session, "clear")
	findMatcherGroup(t, session, "compact")
	if _, ok := hooks["UserPromptSubmit"].([]any); !ok {
		t.Error("UserPromptSubmit 未补")
	}
}

// TestInstallClaudeSettingsIdempotent 校验幂等：二次安装不叠加条目。
func TestInstallClaudeSettingsIdempotent(t *testing.T) {
	root := t.TempDir()
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ccplatform.SettingsPath))
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	hooks := doc["hooks"].(map[string]any)
	count := 0
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if c, _ := x["command"].(string); c == ccplatform.HookCommand {
				count++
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
	if count != 4 { // startup + clear + compact + UserPromptSubmit
		t.Errorf("二次安装后我们的 hook 条目数 = %d，want 4（幂等失败）", count)
	}
}

// TestInstallClaudeSettingsBadJSONPreserved 校验坏 JSON 三态：保留原文件、
// skipped、备注可执行。
func TestInstallClaudeSettingsBadJSONPreserved(t *testing.T) {
	root := t.TempDir()
	setting := filepath.Join(root, ccplatform.SettingsPath)
	if err := os.MkdirAll(filepath.Dir(setting), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := "{ not json"
	if err := os.WriteFile(setting, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := InstallClaudePlatform(root, false, NewWriteRecorder())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(setting)
	if string(raw) != bad {
		t.Error("坏 JSON 应保留原文件未改动")
	}
	skipped := false
	for _, s := range res.Skipped {
		if s == ccplatform.SettingsPath {
			skipped = true
		}
	}
	if !skipped {
		t.Errorf("settings.json 应记 skipped，got %v", res.Skipped)
	}
	noted := false
	for _, n := range res.Notes {
		if strings.Contains(n, "不是合法 JSON") {
			noted = true
		}
	}
	if !noted {
		t.Errorf("应给出可执行备注，got %v", res.Notes)
	}
}

// TestInstallClaudeSettingsUserMatcherMoved 校验幂等判据按 matcher 分组：
// 用户把 startup 分组挪成 resume，重装只补齐自己的三个 matcher，
// resume 里那条（用户的结构）不动、也不重复追加。
func TestInstallClaudeSettingsUserMatcherMoved(t *testing.T) {
	root := t.TempDir()
	// 先正常安装一次。
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	// 用户把 startup 分组里的 specrune 条目挪进 resume 分组（或别的结构）。
	setting := filepath.Join(root, ccplatform.SettingsPath)
	raw, _ := os.ReadFile(setting)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	session := doc["hooks"].(map[string]any)["SessionStart"].([]any)
	var kept []any
	for _, g := range session {
		if m, _ := g.(map[string]any)["matcher"].(string); m == "startup" {
			g.(map[string]any)["matcher"] = "resume"
		}
		kept = append(kept, g)
	}
	doc["hooks"].(map[string]any)["SessionStart"] = kept
	out, _ := json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(setting, out, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	// resume 分组里那条是用户挪的（不动），重装补齐 startup/clear/compact
	// 三条：resume 1 + 三 matcher 3 + UserPromptSubmit 1 = 5。
	raw2, _ := os.ReadFile(setting)
	count := strings.Count(string(raw2), ccplatform.HookCommand)
	if count != 5 {
		t.Errorf("HookCommand 出现 %d 次，want 5（补齐三 matcher，不动用户结构）", count)
	}
	// 再装一次幂等：仍是 5。
	if _, err := InstallClaudePlatform(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	raw3, _ := os.ReadFile(setting)
	if count := strings.Count(string(raw3), ccplatform.HookCommand); count != 5 {
		t.Errorf("二次重装后 HookCommand 出现 %d 次，want 5（幂等失败）", count)
	}
}

func skillsAll(t *testing.T) []struct{ Name, Rel, Content string } {
	t.Helper()
	var out []struct{ Name, Rel, Content string }
	for _, s := range assets.Skills() {
		out = append(out, struct{ Name, Rel, Content string }{s.Name, s.Rel, s.Content})
	}
	return out
}

func findMatcherGroup(t *testing.T, groups []any, matcher string) map[string]any {
	t.Helper()
	for _, g := range groups {
		m, _ := g.(map[string]any)["matcher"].(string)
		if m == matcher {
			return g.(map[string]any)
		}
	}
	t.Fatalf("缺 matcher %q 分组: %v", matcher, groups)
	return nil
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestInitProjectClaudeOnly 校验 scaffold 分发：init 单选 claude 落齐
// `.claude/` 与共享技能根，且 platforms 能列出 claude。
func TestInitProjectClaudeOnly(t *testing.T) {
	root := t.TempDir()
	res, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"claude"}})
	if err != nil {
		t.Fatalf("init --claude 失败: %v", err)
	}
	// 核心落位抽查。
	for _, rel := range []string{
		".claude/settings.json",
		".claude/agents/specrune-implement.md",
		".claude/commands/specrune-start.md",
		".claude/skills/specrune-brainstorm/SKILL.md",
		SharedSkillDir + "/specrune-meta/SKILL.md", // 共享根照装
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("未落盘 %s: %v", rel, err)
		}
	}
	if len(res.Notes) > 0 {
		t.Logf("notes: %v", res.Notes)
	}
	configured := ConfiguredPlatforms(root)
	if !configured["claude"] || !configured[PlatformShared] {
		t.Errorf("ConfiguredPlatforms 应含 claude+shared，实际 %v", configured)
	}
	infos := ConfiguredPlatformInfos(root)
	if len(infos) != 1 || infos[0].ID != "claude" || infos[0].DisplayName != "Claude Code" {
		t.Errorf("platforms 展示异常: %v", infos)
	}
}

// TestInitProjectThreePlatforms 校验三平台同给：三家目录与共享根共存。
func TestInitProjectThreePlatforms(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"pi", "opencode", "claude"}}); err != nil {
		t.Fatalf("三平台 init 失败: %v", err)
	}
	for _, dir := range []string{".pi", ".opencode", ".claude", ".agents/skills"} {
		if fi, err := os.Stat(filepath.Join(root, dir)); err != nil || !fi.IsDir() {
			t.Errorf("目录缺失 %s: %v", dir, err)
		}
	}
}

// TestInitProjectUnknownPlatformStillRejected 校验未知平台照旧报错。
func TestInitProjectUnknownPlatformStillRejected(t *testing.T) {
	root := t.TempDir()
	_, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"unknown-platform"}})
	if err == nil || !strings.Contains(err.Error(), "claude / codex / opencode / pi / none") {
		t.Fatalf("未知平台应报错并提示新清单（ID 字典序），got: %v", err)
	}
}
