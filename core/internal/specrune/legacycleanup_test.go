package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LegacyCleanup 的行为面（10-04-import-assemble-legacy-cleanup）：
// 前缀识别（文件/目录/两种 commands 形态）、settings 键级摘除、AGENTS.md
// 块修剪、restore 联动（~/ 回拷 + 装配清单移除）。
// 文件落地用既有的 writeFileT（monorepo_test.go）。

func TestLegacyCleanupPrefixFaces(t *testing.T) {
	root := t.TempDir()
	// 两种 commands 形态（`<前缀>-*.md` 与 `<前缀>/` 目录）+ agents + skills
	// + 一份非上游文件（必须保留）。
	writeFileT(t, root, ".claude/commands/"+LegacyUpstreamPrefix+"-start.md", "x")
	writeFileT(t, root, ".claude/commands/"+LegacyUpstreamPrefix+"/continue.md", "x")
	writeFileT(t, root, ".claude/agents/"+legacyAgentFileName("check"), "x")
	writeFileT(t, root, ".claude/skills/"+LegacyUpstreamPrefix+"-meta/SKILL.md", "x")
	writeFileT(t, root, ".claude/commands/user-own.md", "x")
	writeFileT(t, root, ".pi/agents/"+legacyAgentFileName("implement"), "x")
	writeFileT(t, root, ".opencode/agents/"+legacyAgentFileName("research"), "x")
	writeFileT(t, root, ".agents/skills/"+LegacyUpstreamPrefix+"-channel/SKILL.md", "x")
	writeFileT(t, root, ".agents/skills/specrune-meta/SKILL.md", "x")

	res := LegacyCleanup(root, "")

	want := []string{
		".claude/commands/" + LegacyUpstreamPrefix + "-start.md",
		".claude/commands/" + LegacyUpstreamPrefix,
		".claude/agents/" + legacyAgentFileName("check"),
		".claude/skills/" + LegacyUpstreamPrefix + "-meta",
		".pi/agents/" + legacyAgentFileName("implement"),
		".opencode/agents/" + legacyAgentFileName("research"),
		".agents/skills/" + LegacyUpstreamPrefix + "-channel",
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
	if again := LegacyCleanup(root, ""); len(again.Removed) != 0 {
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
  "statusLine": {"command": "`+LegacyBinaryName+` statusline"}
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
	if strings.Contains(out, LegacyUpstreamPrefix) || strings.Contains(out, "session-start.py") || strings.Contains(out, "inject-workflow-state.py") {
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

// TestPruneLegacyClaudeSettingsToleratesMalformedArrayElements 是老装配清理
// 路径的对抗性矩阵：内层数组里混入非对象元素时 e.(map[string]any) 是单值
// 断言，`[null]` / `["str"]` / `[42]` 任意一种都会 panic——而这条路径在
// import 流里跑，崩的是用户机器。
//
// 三件套断言：①不 panic（跑到断言即成立）；②老条目照常摘净（判定动过、
// 被引用脚本仍回收）；③非对象元素按「不是老条目」原样保留（逐元素比对）。
func TestPruneLegacyClaudeSettingsToleratesMalformedArrayElements(t *testing.T) {
	cases := map[string]struct {
		in      string
		kept    []string // 必须逐个保留的非对象元素
		pruned  bool     // 期望判定动过
		dropped bool     // 期望老条目被摘净
	}{
		"内层数组里的 null": {
			in:   `{"hooks":{"SessionStart":[{"hooks":[null]}]}}`,
			kept: []string{"null"},
		},
		"内层数组里的字符串": {
			in:   `{"hooks":{"SessionStart":[{"hooks":["str"]}]}}`,
			kept: []string{`"str"`},
		},
		"内层数组里的数字": {
			in:   `{"hooks":{"SessionStart":[{"hooks":[42]}]}}`,
			kept: []string{"42"},
		},
		"畸形元素与老条目同数组": {
			in: `{"hooks":{"SessionStart":[{"hooks":[` +
				`{"type":"command","command":"python3 .claude/hooks/session-start.py"},` +
				`null,"x",42]}]}}`,
			kept:    []string{"null", `"x"`, "42"},
			pruned:  true,
			dropped: true,
		},
		"畸形元素与整组混合": {
			in: `{"hooks":{"SessionStart":[null,{"hooks":[` +
				`{"type":"command","command":"python3 .claude/hooks/session-start.py"}]},42]}}`,
			kept:    []string{"null", "42"},
			pruned:  true,
			dropped: true,
		},
		"分组本身是非对象元素": {
			in:   `{"hooks":{"SessionStart":[null,"keep"]}}`,
			kept: []string{"null", `"keep"`},
		},
		// prd 验收第 2 条的逐字形态：没有老条目 → pruned=false → 落到
		// 「整份文件逐字节不动」那档断言上，分组 `{"hooks":[null]}` 的
		// 存亡一并被它看着。
		"prd 验收形态且无老条目": {
			in:   `{"hooks":{"SessionStart":[null,"x",{"hooks":[null]}]}}`,
			kept: []string{"null", `"x"`},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			rel := ".claude/settings.json"
			writeFileT(t, root, rel, tc.in)
			if tc.dropped {
				writeFileT(t, root, ".claude/hooks/session-start.py", "# old")
			}

			scripts, pruned := pruneLegacyClaudeSettings(root)

			if pruned != tc.pruned {
				t.Errorf("pruned = %v，期望 %v", pruned, tc.pruned)
			}
			if tc.dropped {
				if len(scripts) != 1 || scripts[0] != ".claude/hooks/session-start.py" {
					t.Fatalf("被引用脚本 = %v，期望老脚本仍被回收", scripts)
				}
			} else if len(scripts) != 0 {
				t.Errorf("无老条目时不应回收脚本，got %v", scripts)
			}
			// pruned=false 时整份文件逐字节不动（最强的一档「未动」断言）。
			if !pruned {
				if got := readFile(t, filepath.Join(root, rel)); got != tc.in {
					t.Errorf("未判定动过时文件应逐字节不变:\n got %s\nwant %s", got, tc.in)
				}
				return
			}
			out := readFile(t, filepath.Join(root, rel))
			if strings.Contains(out, "session-start.py") {
				t.Errorf("老条目应摘净:\n%s", out)
			}
			if !containsAllLiterals(t, out, tc.kept) {
				t.Errorf("非对象元素未逐个保留 %v，实际:\n%s", tc.kept, out)
			}
		})
	}
}

func TestTrimUpstreamBlock(t *testing.T) {
	cases := []struct {
		name, in, want string
		found          bool
	}{
		{"整块", "前\n<!-- " + LegacyBlockStart + " -->\n内\n<!-- " + LegacyBlockEnd + " -->\n后", "前\n后", true},
		{"无块", "普通内容", "普通内容", false},
		{"残缺块（无 END）", "前\n<!-- " + LegacyBlockStart + " -->\n内\n尾巴", "前", true},
		{"保留 specrune 系内容", "<!-- " + LegacyBlockStart + " -->\nA\n<!-- " + LegacyBlockEnd + " -->\nkeep", "keep", true},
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

	// 现场：老上游已清理、specrune 装配产物在 + 清单；家目录是修剪后形态。
	writeFileT(t, root, ".claude/commands/specrune-start.md", "assembled")
	legacyCmd := ".claude/commands/" + LegacyUpstreamPrefix + "-start.md"
	writeFileT(t, root, legacyCmd, "legacy")
	writeFileT(t, root, AssembledManifestRel, ".claude/commands/specrune-start.md\n")

	// 备份：导入前快照（上游原件 + ~/AGENTS.md 原文）。
	writeFileT(t, root, DirWorkflow+"/.backup-2026-10-04T00-00-00/"+legacyCmd, "legacy")
	writeFileT(t, root, DirWorkflow+"/.backup-2026-10-04T00-00-00/"+BackupHomePrefix+"/AGENTS.md", "原文含上游块")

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
	if _, err := os.Stat(filepath.Join(root, ".claude/commands/specrune-start.md")); !os.IsNotExist(err) {
		t.Errorf("装配产物应随恢复移除（Removed = %v）", res.Removed)
	}
	joined := strings.Join(res.Removed, ",") + strings.Join(res.Restored, ",")
	if !strings.Contains(joined, "specrune-start.md") {
		t.Errorf("报告缺装配产物移除项: %+v", res)
	}
}

// TestIsLegacyHookCommandIgnoresUpstreamNamedDirs 校验判据收紧到命令位：
// 存量上游项目常住在带上游前缀的目录里（~/code/<前缀>-app），用户
// hook 的绝对路径含这串字——裸子串判据会把它当老痕迹摘除，连带引用的
// 用户脚本被删。
func TestIsLegacyHookCommandIgnoresUpstreamNamedDirs(t *testing.T) {
	for _, cmd := range []string{
		"bash /home/u/" + LegacyUpstreamPrefix + "-app/.claude/hooks/mine.sh",
		"python3 /home/u/my-" + LegacyUpstreamPrefix + "/scripts/run.py",
	} {
		if isLegacyHookCommand(cmd) {
			t.Errorf("路径穿过带上游前缀的目录不得误判: %s", cmd)
		}
	}
	for _, cmd := range []string{
		LegacyBinaryName + " inject --prompt x",
		"/usr/local/bin/" + LegacyBinaryName + " hook-event",
		"python3 .claude/hooks/session-start.py",
	} {
		if !isLegacyHookCommand(cmd) {
			t.Errorf("老上游痕迹应命中: %s", cmd)
		}
	}
}

func containsAllLiterals(t *testing.T, text string, literals []string) bool {
	t.Helper()
	for _, l := range literals {
		if !strings.Contains(text, l) {
			return false
		}
	}
	return true
}
