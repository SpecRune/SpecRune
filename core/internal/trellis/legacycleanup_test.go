package trellis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LegacyTrellisCleanup 的行为面（10-04-import-assemble-legacy-cleanup）：
// 前缀识别（文件/目录/两种 commands 形态）、settings 键级摘除、AGENTS.md
// 块修剪、restore 联动（~/ 回拷 + 装配清单移除）。
// 文件落地用既有的 writeFileT（monorepo_test.go）。

func TestLegacyTrellisCleanupPrefixFaces(t *testing.T) {
	root := t.TempDir()
	// 两种 commands 形态（trellis-*.md 与 trellis/ 目录）+ agents + skills
	// + 一份非 trellis 文件（必须保留）。
	writeFileT(t, root, ".claude/commands/trellis-start.md", "x")
	writeFileT(t, root, ".claude/commands/trellis/continue.md", "x")
	writeFileT(t, root, ".claude/agents/trellis-check.md", "x")
	writeFileT(t, root, ".claude/skills/trellis-meta/SKILL.md", "x")
	writeFileT(t, root, ".claude/commands/user-own.md", "x")
	writeFileT(t, root, ".pi/agents/trellis-implement.md", "x")
	writeFileT(t, root, ".opencode/agents/trellis-research.md", "x")
	writeFileT(t, root, ".agents/skills/trellis-channel/SKILL.md", "x")
	writeFileT(t, root, ".agents/skills/specrune-meta/SKILL.md", "x")

	res := LegacyTrellisCleanup(root, "")

	want := []string{
		".claude/commands/trellis-start.md",
		".claude/commands/trellis",
		".claude/agents/trellis-check.md",
		".claude/skills/trellis-meta",
		".pi/agents/trellis-implement.md",
		".opencode/agents/trellis-research.md",
		".agents/skills/trellis-channel",
	}
	if len(res.Removed) != len(want) {
		t.Fatalf("Removed = %v，期望 %v", res.Removed, want)
	}
	for _, w := range want {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(w))); !os.IsNotExist(err) {
			t.Errorf("%s 应已删除", w)
		}
	}
	for _, keep := range []string{".claude/commands/user-own.md", ".agents/skills/specrune-meta/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(keep))); err != nil {
			t.Errorf("%s 应保留: %v", keep, err)
		}
	}
	// 幂等：再跑一遍零动作。
	if again := LegacyTrellisCleanup(root, ""); len(again.Removed) != 0 {
		t.Errorf("重复清理应空转，got %v", again.Removed)
	}
}

func TestPruneLegacyClaudeSettings(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".claude/hooks/session-start.py", "# old")
	writeFileT(t, root, ".claude/hooks/inject-workflow-state.py", "# old")
	writeFileT(t, root, ".claude/hooks/user-own.py", "# user")
	writeFileT(t, root, ".claude/settings.json", `{
  "env": {"CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR": "1"},
  "hooks": {
    "SessionStart": [
      {"matcher": "startup", "hooks": [
        {"type": "command", "command": "python3 .claude/hooks/session-start.py"},
        {"type": "command", "command": "specrune hook-claude"},
        {"type": "command", "command": "python3 .claude/hooks/user-own.py"}
      ]}
    ],
    "UserPromptSubmit": [
      {"hooks": [{"type": "command", "command": "python3 .claude/hooks/inject-workflow-state.py"}]}
    ]
  },
  "statusLine": {"command": "trellis statusline"}
}`)

	scripts, pruned := pruneLegacyClaudeSettings(root)
	if !pruned {
		t.Fatal("应判定动过")
	}
	if len(scripts) != 2 || scripts[0] != ".claude/hooks/inject-workflow-state.py" || scripts[1] != ".claude/hooks/session-start.py" {
		t.Fatalf("被引用脚本 = %v", scripts)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".claude/settings.json"))
	out := string(raw)
	if strings.Contains(out, "trellis") || strings.Contains(out, "session-start.py") || strings.Contains(out, "inject-workflow-state.py") {
		t.Errorf("老痕迹未摘净:\n%s", out)
	}
	if !strings.Contains(out, "specrune hook-claude") || !strings.Contains(out, "user-own.py") {
		t.Errorf("specrune/用户条目被误摘:\n%s", out)
	}
	if !strings.Contains(out, "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR") {
		t.Errorf("env 键不应被动")
	}
	for _, s := range scripts {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(s))); !os.IsNotExist(err) {
			t.Errorf("老脚本 %s 应已删除", s)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".claude/hooks/user-own.py")); err != nil {
		t.Errorf("用户脚本应保留: %v", err)
	}
}

func TestTrimTrellisBlock(t *testing.T) {
	cases := []struct {
		name, in, want string
		found          bool
	}{
		{"整块", "前\n<!-- TRELLIS:START -->\n内\n<!-- TRELLIS:END -->\n后", "前\n后", true},
		{"无块", "普通内容", "普通内容", false},
		{"残缺块（无 END）", "前\n<!-- TRELLIS:START -->\n内\n尾巴", "前", true},
		{"保留 specrune 系内容", "<!-- TRELLIS:START -->\nA\n<!-- TRELLIS:END -->\nkeep", "keep", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, found := trimTrellisBlock(c.in)
			if found != c.found || got != c.want {
				t.Fatalf("got (%q,%v)，want (%q,%v)", got, found, c.want, c.found)
			}
		})
	}
}

func TestAssembledManifestUndo(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, AssembledManifestRel,
		".claude/commands/specrune-start.md\n"+
			".claude/settings.json\n"+
			"../outside.md\n"+
			"README.md\n"+
			".specrune/spec/evil.md\n")
	got := AssembledManifestUndo(root)
	if len(got) != 2 || got[0] != ".claude/commands/specrune-start.md" || got[1] != ".claude/settings.json" {
		t.Fatalf("undo 面 = %v（越权/面外行应整行丢弃）", got)
	}
}

func TestRestoreBackupHomePrefixAndManifest(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源

	// 现场：老 trellis 已清理、specrune 装配产物在 + 清单；家目录是修剪后形态。
	writeFileT(t, root, ".claude/commands/specrune-start.md", "assembled")
	writeFileT(t, root, ".claude/commands/trellis-start.md", "legacy")
	writeFileT(t, root, AssembledManifestRel, ".claude/commands/specrune-start.md\n")

	// 备份：导入前快照（trellis 原件 + ~/AGENTS.md 原文）。
	writeFileT(t, root, DirWorkflow+"/.backup-2026-10-04T00-00-00/.claude/commands/trellis-start.md", "legacy")
	writeFileT(t, root, DirWorkflow+"/.backup-2026-10-04T00-00-00/"+BackupHomePrefix+"/AGENTS.md", "原文含 TRELLIS 块")

	res, err := RestoreBackup(root, ".backup-2026-10-04T00-00-00", false)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "AGENTS.md")); string(b) != "原文含 TRELLIS 块" {
		t.Errorf("~ 前缀应回拷到家目录: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".claude/commands/trellis-start.md")); string(b) != "legacy" {
		t.Errorf("trellis 原件应回拷")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude/commands/specrune-start.md")); !os.IsNotExist(err) {
		t.Errorf("装配产物应随恢复移除（Removed = %v）", res.Removed)
	}
	joined := strings.Join(res.Removed, ",") + strings.Join(res.Restored, ",")
	if !strings.Contains(joined, "specrune-start.md") {
		t.Errorf("报告缺装配产物移除项: %+v", res)
	}
}

// TestIsLegacyHookCommandIgnoresTrellisNamedDirs 校验判据收紧到命令位：
// 存量 Trellis 项目常住在叫 trellis 的目录里（~/code/trellis-app），用户
// hook 的绝对路径含这串字——裸子串判据会把它当老痕迹摘除，连带引用的
// 用户脚本被删。
func TestIsLegacyHookCommandIgnoresTrellisNamedDirs(t *testing.T) {
	for _, cmd := range []string{
		"bash /home/u/trellis-app/.claude/hooks/mine.sh",
		"python3 /home/u/my-trellis/scripts/run.py",
	} {
		if isLegacyHookCommand(cmd) {
			t.Errorf("路径穿过叫 trellis 的目录不得误判: %s", cmd)
		}
	}
	for _, cmd := range []string{
		"trellis inject --prompt x",
		"/usr/local/bin/trellis hook-event",
		"python3 .claude/hooks/session-start.py",
	} {
		if !isLegacyHookCommand(cmd) {
			t.Errorf("老 trellis 痕迹应命中: %s", cmd)
		}
	}
}
