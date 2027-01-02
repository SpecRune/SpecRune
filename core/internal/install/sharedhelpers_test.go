package install

// 本文件是 install 侧测试自备的小夹具（不建 testutil 包，各包按需自持）：
// skillBody / stripFrontmatter 从 doctor 侧测试复制，行为与来源一致。

import (
	"strings"
	"testing"

	"specrune/internal/install/assets"
)

func skillBody(t *testing.T, skills []assets.SkillFile, name string) string {
	t.Helper()
	for _, s := range skills {
		if s.Name == name && s.Rel == "SKILL.md" {
			return stripFrontmatter(s.Content)
		}
	}
	t.Fatalf("%s 缺 SKILL.md——枚举失效，闸门必须失败而非跳过", name)
	return ""
}

func stripFrontmatter(content string) string {
	content = strings.TrimPrefix(content, "\uFEFF")
	if !strings.HasPrefix(content, "---\n") && !strings.HasPrefix(content, "---\r\n") {
		return content
	}
	body := strings.TrimPrefix(strings.TrimPrefix(content, "---\n"), "---\r\n")
	lines := strings.Split(body, "\n")
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return body
}
