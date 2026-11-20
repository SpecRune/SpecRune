package specrune

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// claudeCommands 读 Claude Code 插件包 commands/ 下的全部命令，返回
// 文件名（不含 .md）→ 正文。
//
// 不走 commandAsset：那个 helper 指向 opencode 模板，而本文件守护的恰恰是
// **只有 claude 才暴露**的同名双入口（issue #119）。
func claudeCommands(t *testing.T) map[string]string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "plugins", "claude", "commands")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读 claude 命令目录失败: %v", err)
	}
	cmds := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("读 claude 命令 %s 失败: %v", e.Name(), err)
		}
		cmds[strings.TrimSuffix(e.Name(), ".md")] = string(raw)
	}
	if len(cmds) == 0 {
		t.Fatal("claude 命令目录为空，守护已失去意义")
	}
	return cmds
}

// frontmatterValue 从一段 markdown 的首个 `---` 块里取 key 的值。
//
// 手写行级拆分而不是引 yaml，理由同 doctor_skills.go：宿主就是这么解析的，
// 宽松解析器会放过宿主读不出来的头。CRLF 先归一，免得 Windows 检出时
// 断言整段失效（同一处理见 parseSkillFrontmatter）。
func frontmatterValue(t *testing.T, body, key string) string {
	t.Helper()
	body = strings.ReplaceAll(body, "\r\n", "\n")
	rest, ok := strings.CutPrefix(body, "---\n")
	if !ok {
		t.Fatalf("缺少起始 `---`")
	}
	head, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		t.Fatalf("frontmatter 未闭合")
	}
	for _, ln := range strings.Split(head, "\n") {
		k, v, found := strings.Cut(ln, ":")
		if found && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	t.Fatalf("frontmatter 缺少 %s", key)
	return ""
}

// TestClaudeThinPointerCommandDescriptionsMatchSkill 守护 K11 的收尾条款：命令
// 收敛成薄指针后，与同名技能在 `/` 列表里只剩 description 这一处可见差异，
// 措辞若不同就会被读成两个动作。只约束薄指针形态的命令——仍在正文里自带
// 步骤的命令（`specrune-next`）不在本条内。
func TestClaudeThinPointerCommandDescriptionsMatchSkill(t *testing.T) {
	cmds := claudeCommands(t)
	skills := assets.Skills()

	names := make([]string, 0, len(cmds))
	for name := range cmds {
		names = append(names, name)
	}
	sort.Strings(names)

	found := 0
	for _, name := range names {
		body := cmds[name]
		// 薄指针的判据：正文指到技能文件，而不是自带步骤。
		if !strings.Contains(body, "SKILL.md") {
			continue
		}
		var skillBody string
		for _, s := range skills {
			if s.Name == name {
				skillBody = s.Content
				break
			}
		}
		if skillBody == "" {
			t.Errorf("%s 指向 SKILL.md，但没有同名技能可指", name)
			continue
		}
		found++
		got := frontmatterValue(t, body, "description")
		want := frontmatterValue(t, skillBody, "description")
		if got != want {
			t.Errorf("%s：薄指针命令与同名技能的 description 必须逐字一致\n命令: %s\n技能: %s", name, got, want)
		}
	}
	if found == 0 {
		t.Fatal("没有任何薄指针命令，守护已静默空转")
	}
}

// TestClaudeFinishWorkCommandIsThinPointer 守护 issue #119 的修复边界：命令
// 与技能各自升级会漂移，`--force` 重装还会把用户收敛过的副本覆盖回旧全文。
//
// 所以正文只留指针：加载技能、技能缺失时给安装命令、不复制步骤。
func TestClaudeFinishWorkCommandIsThinPointer(t *testing.T) {
	command, ok := claudeCommands(t)["specrune-finish-work"]
	if !ok {
		t.Fatal("claude 缺少 specrune-finish-work 命令")
	}

	// 钉住 claude 自己的技能根：`.agents/skills` 是跨宿主根，单独装 Claude 的项目
	// 里可能根本没有；命令先指 `.claude/skills`，`.agents/skills` 只作兜底出现。
	for _, want := range []string{
		"specrune-finish-work",
		".claude/skills/specrune-finish-work/SKILL.md",
		"specrune skills install --adapter claude",
	} {
		if !strings.Contains(command, want) {
			t.Errorf("命令必须指向技能正文，缺少 %q", want)
		}
	}

	// 复制正文的典型痕迹：命令自己把三步都写了一遍。
	for _, banned := range []string{"specrune context --mode record", "specrune session record", "specrune task archive"} {
		if strings.Contains(command, banned) {
			t.Errorf("命令不应复制技能步骤，出现了 %q", banned)
		}
	}
}
