package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/piplatform"
)

// doctor_pilegacy_test.go 钉住项目级旧 Pi 文件的迁移判据：
// 自有文件与旧模板一致才删，改过就留；settings.json 只擦本工具挂载。
// Node e2e 走完整安装器 + CLI，这里补一份不依赖 Node 的 Go 侧回归。
func TestDoctorLegacyPi(t *testing.T) {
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

	templates := legacyPiTemplates()
	for rel, content := range templates {
		write(rel, content)
	}
	// 旧文件可能是从 Windows 工作区拷来的 CRLF。哈希必须与 LF 同口径，
	// 否则 doctor 会把整份旧扩展判成「用户改过」而永不清理。
	for rel, content := range templates {
		if strings.HasSuffix(rel, "/index.ts") {
			lf := strings.ReplaceAll(content, "\r\n", "\n")
			write(rel, strings.ReplaceAll(lf, "\n", "\r\n"))
		}
	}
	// 用户自己的同名文件不在模板清单里，任何情况下都不该被碰。
	userFile := ".pi/agents/my-own-agent.md"
	write(userFile, "user content")

	modified := ".pi/agents/specrune-check.md"
	write(modified, "<!-- user edit -->")

	// settings 是混合所有权文件：本工具挂载与用户键共存。
	write(".pi/settings.json", `{
  "extensions": ["./extensions/specrune/index.ts"],
  "prompts": ["./prompts"],
  "model": "opus"
}`)
	// 用户自己的 prompt 不在清理清单里。
	write(".pi/prompts/my-own.md", "user prompt")

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if got := len(res.LegacyPlugins); got != len(templates)+1 {
		t.Fatalf("LegacyPlugins = %d 条，want %d：%v", got, len(templates)+1, res.LegacyPlugins)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "found"); got != len(templates)-1+1 {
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
	if len(res.Fixed) != len(templates) {
		t.Fatalf("Fixed = %v，want %d 条", res.Fixed, len(templates))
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
	// settings 擦完只剩用户键。
	raw, err := os.ReadFile(filepath.Join(root, ".pi", "settings.json"))
	if err != nil {
		t.Fatalf("settings.json 应保留用户键: %v", err)
	}
	if strings.Contains(string(raw), "extensions/specrune") || strings.Contains(string(raw), `"prompts"`) {
		t.Fatalf("本工具挂载应被擦除:\n%s", raw)
	}
	if !strings.Contains(string(raw), "opus") {
		t.Fatalf("用户键必须保留:\n%s", raw)
	}
	for _, rel := range []string{userFile, ".pi/prompts/my-own.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("用户自己的文件不应被删除: %s: %v", rel, err)
		}
	}
}

// TestDoctorLegacyPiSettingsBadJSON 锁定非法 JSON 的保守路径：
// 不改文件、保留并告警；原文里出现本工具扩展路径时仍要报告（否则彻底隐身）。
func TestDoctorLegacyPiSettingsBadJSON(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, ".pi", "settings.json")
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	const broken = `{"extensions": ["./extensions/specrune/index.ts"], broken`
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

// TestDoctorLegacyPiKeepsUserPromptsMountWithOurExtension 锁定混合场景：
// 扩展挂载确实是我们的（可以删），但 prompts 目录里没有本工具的 specrune-*.md，
// 那条 `./prompts` 是用户的，必须保留。
func TestDoctorLegacyPiKeepsUserPromptsMountWithOurExtension(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	ext := filepath.Join(root, filepath.FromSlash(piplatform.ExtensionPath))
	if err := os.MkdirAll(filepath.Dir(ext), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ext, []byte(legacyPiTemplates()[piplatform.ExtensionPath]), 0o644); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(root, ".pi", "settings.json")
	const content = `{
  "extensions": ["./extensions/specrune/index.ts"],
  "prompts": ["./prompts"],
  "model": "opus"
}`
	if err := os.WriteFile(settings, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if _, statErr := os.Stat(ext); !os.IsNotExist(statErr) {
		t.Fatalf("扩展与旧模板一致，应被删除: %v", statErr)
	}
	raw, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("settings.json 应保留: %v", err)
	}
	if strings.Contains(string(raw), "extensions/specrune") {
		t.Fatalf("本工具扩展挂载应被擦除:\n%s", raw)
	}
	if !strings.Contains(string(raw), `"./prompts"`) || !strings.Contains(string(raw), "opus") {
		t.Fatalf("用户的 prompts 挂载与其它键必须保留:\n%s", raw)
	}
	for _, entry := range res.LegacyPlugins {
		if entry.Path == ".pi/settings.json" && entry.Status != "removed" {
			t.Fatalf("settings 的扩展挂载已擦除，状态应为 removed: %v", entry)
		}
	}
}

// TestDoctorLegacyPiNormalizedMountsAreScrubbed 锁定归一化比较：
// 检测侧认 `extensions/specrune/index.ts` 与 `./...` 是同一挂载，擦除侧必须
// 也用同一口径，否则会报「结构不可控」而永远清不掉重复加载。
func TestDoctorLegacyPiNormalizedMountsAreScrubbed(t *testing.T) {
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
	for rel, content := range legacyPiTemplates() {
		if strings.HasPrefix(rel, piplatform.CommandDir+"/specrune-") {
			write(rel, content)
		}
	}
	write(".pi/settings.json", `{
  "extensions": ["extensions/specrune/index.ts"],
  "prompts": ["prompts"],
  "model": "opus"
}`)

	if _, err := Doctor(root, true); err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".pi", "settings.json"))
	if err != nil {
		t.Fatalf("settings.json 应保留: %v", err)
	}
	for _, needle := range []string{"specrune/index.ts", `"prompts"`} {
		if strings.Contains(string(raw), needle) {
			t.Fatalf("%s 应被归一化擦除，实际:\n%s", needle, raw)
		}
	}
	if !strings.Contains(string(raw), "opus") {
		t.Fatalf("用户键必须保留:\n%s", raw)
	}
}

// TestDoctorLegacyPiIgnoresUserPromptsMount 锁定 prompts 挂载的归属判据：
// 用户自己挂 `./prompts`、但项目里没有本工具的 specrune-*.md 时，那是用户的
// 目录，不是本工具的足迹，doctor 不得擦除。
func TestDoctorLegacyPiIgnoresUserPromptsMount(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, ".pi", "settings.json")
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	const content = `{"prompts": ["./prompts"], "model": "opus"}`
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if len(res.LegacyPlugins) != 0 {
		t.Fatalf("用户的 prompts 挂载不应被报告: %v", res.LegacyPlugins)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != content {
		t.Fatalf("用户的 prompts 挂载不得被擦除:\n%s", raw)
	}
}
