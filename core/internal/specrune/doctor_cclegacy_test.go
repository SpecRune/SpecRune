package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/ccplatform"
)

// doctor_cclegacy_test.go 钉住项目级旧 Claude Code 文件的迁移判据：
// 自有文件与旧模板一致才删，改过就留；settings.json 只擦本工具条目。
// Node e2e 走完整安装器 + CLI，这里补一份不依赖 Node 的 Go 侧回归。
func TestDoctorLegacyClaude(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}

	write := func(rel, content string) {
		t.Helper()
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	templates := legacyClaudeTemplates()
	// 先钉住清单本身的形状：下面的断言都以它为期望值，清单若退化成空表，
	// 「没有文件要删」会让整个测试变成空断言。数量 = 3 agents + 3 commands +
	// 29 skills 文件。
	if len(templates) != 35 {
		t.Fatalf("legacyClaudeTemplates() = %d 个，want 35（3 agents + 3 commands + 29 skills）", len(templates))
	}
	for _, rel := range []string{
		".claude/agents/specrune-check.md",
		".claude/commands/specrune-start.md",
		".claude/skills/specrune-next/SKILL.md",
	} {
		if _, ok := templates[rel]; !ok {
			t.Fatalf("模板清单缺 %s", rel)
		}
	}
	for rel, content := range templates {
		write(rel, content)
	}
	// 旧文件可能是从 Windows 工作区拷来的 CRLF。哈希必须与 LF 同口径，
	// 否则 doctor 会把整份旧文件判成「用户改过」而永不清理。
	for rel, content := range templates {
		if strings.HasSuffix(rel, "/SKILL.md") && strings.Contains(rel, "specrune-board") {
			lf := strings.ReplaceAll(content, "\r\n", "\n")
			write(rel, strings.ReplaceAll(lf, "\n", "\r\n"))
		}
	}
	// 用户自己的同名文件不在模板清单里，任何情况下都不该被碰。
	userFile := ".claude/agents/my-own-agent.md"
	write(userFile, "user content")

	modified := ".claude/agents/specrune-check.md"
	write(modified, "<!-- user edit -->")

	// settings 是混合所有权文件：本工具条目与用户键 / 用户 hook 共存。
	var doc map[string]any
	if err := json.Unmarshal([]byte(ccplatform.SettingsJSON()), &doc); err != nil {
		t.Fatal(err)
	}
	doc["model"] = "opus"
	hooks := doc["hooks"].(map[string]any)
	hooks["Stop"] = []any{
		map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "echo stop"}}},
	}
	settingsRaw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(ccplatform.SettingsPath, string(append(settingsRaw, '\n')))

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if got := len(res.LegacyPlugins); got != len(templates)+1 {
		t.Fatalf("LegacyPlugins = %d 条，want %d：%v", got, len(templates)+1, res.LegacyPlugins)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "found"); got != len(templates) {
		t.Fatalf("found = %d，want %d：%v", got, len(templates), res.LegacyPlugins)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "modified"); got != 1 {
		t.Fatalf("modified = %d，want 1：%v", got, res.LegacyPlugins)
	}

	res, err = Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "removed"); got != len(templates) {
		t.Fatalf("removed = %d，want %d：%v", got, len(templates), res.LegacyPlugins)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "modified"); got != 1 {
		t.Fatalf("modified = %d，want 1：%v", got, res.LegacyPlugins)
	}
	for rel := range templates {
		_, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		if rel == modified {
			if statErr != nil {
				t.Fatalf("改过的文件应保留: %v", statErr)
			}
			continue
		}
		if !os.IsNotExist(statErr) {
			t.Fatalf("%s 应被删除，stat err = %v", rel, statErr)
		}
	}
	// settings 擦完只剩用户键与用户 hook。
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ccplatform.SettingsPath)))
	if err != nil {
		t.Fatalf("settings.json 应保留用户键: %v", err)
	}
	if strings.Contains(string(raw), ccplatform.HookCommand) {
		t.Fatalf("本工具 hook 条目应被擦除:\n%s", raw)
	}
	for _, needle := range []string{"opus", "echo stop"} {
		if !strings.Contains(string(raw), needle) {
			t.Fatalf("用户内容必须保留 %q:\n%s", needle, raw)
		}
	}
	for _, rel := range []string{userFile} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("用户自己的文件不应被删除: %s: %v", rel, err)
		}
	}
	// 技能目录应全部清空（没有被改过的文件）。
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(ccplatform.SkillsDir))); !os.IsNotExist(err) {
		t.Errorf("skills/ 应清理，stat err = %v", err)
	}
}

// TestDoctorLegacyClaudeSettingsBadJSON 锁定非法 JSON 的保守路径：
// 不改文件、保留并告警；原文里出现本工具命令时仍要报告（否则彻底隐身）。
func TestDoctorLegacyClaudeSettingsBadJSON(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, filepath.FromSlash(ccplatform.SettingsPath))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	broken := `{"hooks": {"SessionStart": [{"hooks": [{"command": "` + ccplatform.HookCommand + `"}]}], broken`
	if err := os.WriteFile(abs, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "modified"); got != 1 {
		t.Fatalf("modified = %d，want 1：%v", got, res.LegacyPlugins)
	}
	if len(res.Fixed) != 0 {
		t.Fatalf("非法 JSON 不应被写入: %v", res.Fixed)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != broken {
		t.Fatalf("非法 JSON 必须原样保留:\n%s", raw)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "不是合法 JSON") {
		t.Fatalf("应给出告警: %v", res.Warnings)
	}
}

// TestDoctorLegacyClaudeIgnoresUserSettings 锁定归属判据：
// 用户自己的 .claude/settings.json（无本工具命令）不该被报告或改写。
func TestDoctorLegacyClaudeIgnoresUserSettings(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, filepath.FromSlash(ccplatform.SettingsPath))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"model": "opus", "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "echo stop"}]}]}}`
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if len(res.LegacyPlugins) != 0 {
		t.Fatalf("用户自己的 settings 不应被报告: %v", res.LegacyPlugins)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != content {
		t.Fatalf("用户 settings 不得被改写:\n%s", raw)
	}
}

// TestDoctorLegacyClaudeUncontrollableHookShape 锁定结构不可控的保守路径：
// 解析得了 JSON、原文含本工具命令，但 hooks 不是可识别的数组形态时，
// 保留文件并告警，不得猜测删除。
func TestDoctorLegacyClaudeUncontrollableHookShape(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, filepath.FromSlash(ccplatform.SettingsPath))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"model": "opus", "hooks": {"SessionStart": {"command": "` + ccplatform.HookCommand + `"}}}`
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "modified"); got != 1 {
		t.Fatalf("modified = %d，want 1：%v", got, res.LegacyPlugins)
	}
	if len(res.Fixed) != 0 {
		t.Fatalf("结构不可控时不应写盘: %v", res.Fixed)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != content {
		t.Fatalf("结构不可控的文件必须原样保留:\n%s", raw)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "结构不可控") {
		t.Fatalf("应给出结构不可控告警: %v", res.Warnings)
	}
}
