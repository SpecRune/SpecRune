package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/ocplatform"
)

// doctor_oclegacy_test.go 钉住项目级旧 OpenCode 文件的迁移判据：
// 与旧模板一致才删，改过就留。Node e2e 走完整安装器 + CLI，这里补一份
// 不依赖 Node 的 Go 侧回归。
func TestDoctorLegacyOpencode(t *testing.T) {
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

	templates := legacyOpencodeTemplates()
	for rel, content := range templates {
		write(rel, content)
	}
	// 旧文件可能是从 Windows 工作区拷来的 CRLF。哈希必须与 LF 同口径，
	// 否则 doctor 会把整份旧插件判成「用户改过」而永不清理。
	pluginRel := ocplatform.PluginRelPath
	lf := strings.ReplaceAll(templates[pluginRel], "\r\n", "\n")
	write(pluginRel, strings.ReplaceAll(lf, "\n", "\r\n"))
	// 用户自己的同名文件不在模板清单里，任何情况下都不该被碰。
	userFile := ocplatform.AgentDir + "/my-own-agent.md"
	write(userFile, "user content")

	modified := ocplatform.AgentDir + "/specrune-check.md"
	write(modified, "<!-- user edit -->")

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if len(res.LegacyPlugins) != len(templates) {
		t.Fatalf("LegacyPlugins = %d 条，want %d", len(res.LegacyPlugins), len(templates))
	}
	if got := countLegacyStatus(res.LegacyPlugins, "found"); got != len(templates)-1 {
		t.Fatalf("found = %d，want %d：%v", got, len(templates)-1, res.LegacyPlugins)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "modified"); got != 1 {
		t.Fatalf("modified = %d，want 1：%v", got, res.LegacyPlugins)
	}

	res, err = Doctor(root, true)
	if err != nil {
		t.Fatalf("Doctor --fix: %v", err)
	}
	if got := countLegacyStatus(res.LegacyPlugins, "removed"); got != len(templates)-1 {
		t.Fatalf("removed = %d，want %d：%v", got, len(templates)-1, res.LegacyPlugins)
	}
	if len(res.Fixed) != len(templates)-1 {
		t.Fatalf("Fixed = %v，want %d 条", res.Fixed, len(templates)-1)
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
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(userFile))); err != nil {
		t.Fatalf("用户自己的代理文件不应被删除: %v", err)
	}
}

func countLegacyStatus(files []LegacyPluginFile, status string) int {
	n := 0
	for _, f := range files {
		if f.Status == status {
			n++
		}
	}
	return n
}
