package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var removedWorkflowCommandRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])/specrune-(?:start|next|finish-work)\b|(?:^|[^A-Za-z0-9_.-])/specrune/(?:start|next|finish-work)\b`)

func TestHostPackagesDoNotShipWorkflowCommands(t *testing.T) {
	hosts := []struct {
		name      string
		forbidden string
	}{
		{name: "opencode", forbidden: "commands"},
		{name: "pi", forbidden: "prompts"},
	}
	for _, host := range hosts {
		t.Run(host.name, func(t *testing.T) {
			pkgDir := filepath.Join(pluginSourceDir, host.name)
			if _, err := os.Stat(filepath.Join(pkgDir, host.forbidden)); !os.IsNotExist(err) {
				t.Errorf("%s 不应再携带 %s 资产目录", host.name, host.forbidden)
			}
			raw, err := os.ReadFile(filepath.Join(pkgDir, "package.json"))
			if err != nil {
				t.Fatalf("读 %s package.json 失败: %v", host.name, err)
			}
			var pkg struct {
				Files []string `json:"files"`
			}
			if err := json.Unmarshal(raw, &pkg); err != nil {
				t.Fatalf("解析 %s package.json 失败: %v", host.name, err)
			}
			if slices.Contains(pkg.Files, host.forbidden) {
				t.Errorf("%s package.json 的 files 不应再登记 %s", host.name, host.forbidden)
			}
		})
	}

	root := repoRootT(t)
	for _, rel := range []string{".opencode/commands/specrune", ".pi/prompts"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("仓库安装副本 %s 应已移除", rel)
		}
	}

	opencodeInstall := readPluginFile(t, "opencode/src/install.mjs")
	for _, forbidden := range []string{"commands/specrune", "COMMANDS_SRC", "COMMANDS_REL"} {
		if strings.Contains(opencodeInstall, forbidden) {
			t.Errorf("OpenCode 安装器不应再引用命令资产 %q", forbidden)
		}
	}
	piInstall := readPluginFile(t, "pi/src/install.mjs")
	for _, forbidden := range []string{"PROMPTS_REL", "listMarkdown(PROMPTS"} {
		if strings.Contains(piInstall, forbidden) {
			t.Errorf("Pi 安装器不应再扫描 prompts 模板 %q", forbidden)
		}
	}
}

func TestDSHDoesNotRegisterWorkflowCommands(t *testing.T) {
	source := readPluginFile(t, "dsh/plugin.js")
	for _, forbidden := range []string{
		"SPECRUNE_COMMANDS",
		"commands.register",
		`ctx.inject?.(["commands"]`,
	} {
		if strings.Contains(source, forbidden) {
			t.Errorf("DSH 插件不应再注册工作流命令：仍含 %q", forbidden)
		}
	}
	commandNameRe := regexp.MustCompile(`name:\s*"specrune-(?:start|next|finish-work)"`)
	if match := commandNameRe.FindString(source); match != "" {
		t.Errorf("DSH 插件不应再声明工作流命令：%s", match)
	}
	for _, retained := range []string{
		`export const inject = ["systemPrompt"]`,
		"specrune:stable",
		"skills.register(",
		`name: "specrune-goal"`,
		"subagent/start",
	} {
		if !strings.Contains(source, retained) {
			t.Errorf("DSH 插件应保留桥与技能注册：缺 %q", retained)
		}
	}
}

func TestActiveDocsDoNotAdvertiseRemovedWorkflowCommands(t *testing.T) {
	root := repoRootT(t)
	docs := classDocs(t, root, []string{
		"README.md",
		"core/internal/specrune/assets/skills",
		".agents/skills",
		"plugins/opencode/README.md",
		"plugins/pi/README.md",
		"plugins/dsh/README.md",
		".specrune/spec",
	})
	checked := 0
	for _, doc := range docs {
		checked++
		for _, match := range removedWorkflowCommandRe.FindAllString(doc.Content, -1) {
			t.Errorf("%s 仍在宣传已移除的工作流命令 %q", doc.Rel, strings.TrimSpace(match))
		}
	}
	if checked == 0 {
		t.Fatal("没有扫描到任何文档，守护已空转")
	}
}
