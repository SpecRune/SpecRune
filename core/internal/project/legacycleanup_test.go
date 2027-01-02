package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// LegacyCleanup 的行为面（10-04-import-assemble-legacy-cleanup）：
// 前缀识别（文件/目录/两种 commands 形态）、AGENTS.md 块修剪、
// restore 联动（~/ 回拷 + 装配清单移除）。
// 文件落地用既有的 writeFileT（monorepo_test.go）。

func TestLegacyCleanupPrefixFaces(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".pi/commands/"+disk.LegacyUpstreamPrefix+"-start.md", "x")
	writeFileT(t, root, ".pi/commands/"+disk.LegacyUpstreamPrefix+"/continue.md", "x")
	writeFileT(t, root, ".pi/agents/"+disk.LegacyAgentFileName("implement"), "x")
	writeFileT(t, root, ".opencode/agents/"+disk.LegacyAgentFileName("research"), "x")
	writeFileT(t, root, ".agents/skills/"+disk.LegacyUpstreamPrefix+"-channel/SKILL.md", "x")
	writeFileT(t, root, ".agents/skills/specrune-meta/SKILL.md", "x")
	writeFileT(t, root, ".pi/agents/user-own.md", "x")

	res := LegacyCleanup(root, "")

	want := []string{
		".pi/agents/" + disk.LegacyAgentFileName("implement"),
		".pi/commands/" + disk.LegacyUpstreamPrefix + "-start.md",
		".pi/commands/" + disk.LegacyUpstreamPrefix,
		".opencode/agents/" + disk.LegacyAgentFileName("research"),
		".agents/skills/" + disk.LegacyUpstreamPrefix + "-channel",
	}
	if len(res.Removed) != len(want) {
		t.Fatalf("Removed = %v，期望 %v", res.Removed, want)
	}
	for _, w := range want {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(w))); !os.IsNotExist(err) {
			t.Errorf("%s 应已删除", w)
		}
	}
	for _, keep := range []string{".pi/agents/user-own.md", ".agents/skills/specrune-meta/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(keep))); err != nil {
			t.Errorf("%s 应保留: %v", keep, err)
		}
	}
	if again := LegacyCleanup(root, ""); len(again.Removed) != 0 {
		t.Errorf("重复清理应空转，got %v", again.Removed)
	}
}

func TestTrimUpstreamBlock(t *testing.T) {
	cases := []struct {
		name, in, want string
		found          bool
	}{
		{"整块", "前\n<!-- " + disk.LegacyBlockStart + " -->\n内\n<!-- " + disk.LegacyBlockEnd + " -->\n后", "前\n后", true},
		{"无块", "普通内容", "普通内容", false},
		{"残缺块（无 END）", "前\n<!-- " + disk.LegacyBlockStart + " -->\n内\n尾巴", "前", true},
		{"保留 specrune 系内容", "<!-- " + disk.LegacyBlockStart + " -->\nA\n<!-- " + disk.LegacyBlockEnd + " -->\nkeep", "keep", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, found := trimUpstreamBlock(c.in)
			if found != c.found || got != c.want {
				t.Fatalf("got (%q,%v)，want (%q,%v)", got, found, c.want, c.found)
			}
		})
	}
}

func TestAssembledManifestUndo(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, AssembledManifestRel,
		".pi/agents/specrune-start.md\n"+
			".pi/skills/specrune-meta/SKILL.md\n"+
			"../outside.md\n"+
			"README.md\n"+
			".specrune/spec/evil.md\n")
	got := AssembledManifestUndo(root)
	if len(got) != 2 || got[0] != ".pi/agents/specrune-start.md" || got[1] != ".pi/skills/specrune-meta/SKILL.md" {
		t.Fatalf("undo 面 = %v（越权/面外行应整行丢弃）", got)
	}
}

func TestRestoreBackupHomePrefixAndManifest(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源

	// 现场：老上游已清理、specrune 装配产物在 + 清单；家目录是修剪后形态。
	writeFileT(t, root, ".pi/agents/specrune-start.md", "assembled")
	legacyCmd := ".pi/agents/" + disk.LegacyUpstreamPrefix + "-start.md"
	writeFileT(t, root, legacyCmd, "legacy")
	writeFileT(t, root, AssembledManifestRel, ".pi/agents/specrune-start.md\n")

	// 备份：导入前快照（上游原件 + ~/AGENTS.md 原文）。
	writeFileT(t, root, disk.DirWorkflow+"/.backup-2026-10-04T00-00-00/"+legacyCmd, "legacy")
	writeFileT(t, root, disk.DirWorkflow+"/.backup-2026-10-04T00-00-00/"+BackupHomePrefix+"/AGENTS.md", "原文含上游块")

	res, err := RestoreBackup(root, ".backup-2026-10-04T00-00-00", false)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "AGENTS.md")); string(b) != "原文含上游块" {
		t.Errorf("~ 前缀应回拷到家目录: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, legacyCmd)); string(b) != "legacy" {
		t.Errorf("上游原件应回拷")
	}
	if _, err := os.Stat(filepath.Join(root, ".pi/agents/specrune-start.md")); !os.IsNotExist(err) {
		t.Errorf("装配产物应随恢复移除（Removed = %v）", res.Removed)
	}
	joined := strings.Join(res.Removed, ",") + strings.Join(res.Restored, ",")
	if !strings.Contains(joined, "specrune-start.md") {
		t.Errorf("报告缺装配产物移除项: %+v", res)
	}
}
