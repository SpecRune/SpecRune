package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/codexplatform"
)

// doctor_codexlegacy_test.go 钉住项目级旧 Codex 文件的迁移判据：
// 旧下划线 agents 与旧模板一致才删，改过就留；hooks.json 只擦本工具组。
// Node e2e 走完整安装器 + CLI，这里补一份不依赖 Node 的 Go 侧回归。
func TestDoctorLegacyCodex(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}

	templates := legacyCodexTemplates()
	if len(templates) != 3 {
		t.Fatalf("legacyCodexTemplates() = %d 个，want 3", len(templates))
	}
	for rel, content := range templates {
		writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
	}
	modified := codexplatform.AgentDir + "/specrune_check.toml"
	writeFile(t, filepath.Join(root, filepath.FromSlash(modified)), "# user edit")

	// hooks 是混合所有权文件：本工具条目与用户键 / 用户 hook 共存。
	var doc map[string]any
	if err := json.Unmarshal([]byte(codexplatform.HooksJSON()), &doc); err != nil {
		t.Fatal(err)
	}
	doc["description"] = "mine"
	doc["hooks"].(map[string]any)["Stop"] = []any{
		map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "echo stop"}}},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath)), string(append(raw, '\n')))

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

	// hooks 擦完只剩用户键与用户 hook。
	hooksRaw := readFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath)))
	if strings.Contains(hooksRaw, "specrune codex-hook") {
		t.Fatalf("本工具 hook 条目应被擦除:\n%s", hooksRaw)
	}
	for _, needle := range []string{"mine", "echo stop"} {
		if !strings.Contains(hooksRaw, needle) {
			t.Fatalf("用户内容必须保留 %q:\n%s", needle, hooksRaw)
		}
	}
}

// TestDoctorLegacyCodexSkipsPluginManagedHooks 锁住新插件安装的保护：
// 插件写连字符 agents 并留下状态文件时，同一路径的 hooks 归插件所有，
// doctor --fix 不得把它当旧 CLI 落位擦掉。
func TestDoctorLegacyCodexSkipsPluginManagedHooks(t *testing.T) {
	root := t.TempDir()
	pluginRoot := filepath.Join(root, DirWorkflow, ".state", "plugins")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(pluginRoot, "codex.json"), `{"protocol":1,"version":"test","files":[]}`)
	writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath)), codexplatform.HooksJSON())

	agent := codexplatform.Agents()[0]
	writeFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.AgentDir), "specrune-implement.toml"), agent.Content)

	res, err := Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if len(res.LegacyPlugins) != 0 {
		t.Fatalf("插件管理的项目不应报告旧 Codex 文件: %v", res.LegacyPlugins)
	}
	if got := readFile(t, filepath.Join(root, filepath.FromSlash(codexplatform.HooksPath))); got != codexplatform.HooksJSON() {
		t.Fatalf("插件管理的 hooks 不得被擦除:\n%s", got)
	}
}
