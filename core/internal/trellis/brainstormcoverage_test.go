package trellis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// brainstormCoverageClasses 是 `## Coverage taxonomy` 必须逐类点名的最小类目集。
// 取稳定的类目标记词（非整句），改措辞不该假红，漏类目该真红。
var brainstormCoverageClasses = []string{
	"Goal & scope",
	"Domain & data",
	"Interaction & states",
	"Non-functional quality",
	"Integration & dependencies",
	"Edge cases & failure handling",
	"Constraints & trade-offs",
	"Completion signals",
}

// TestBrainstormSkillDeclaresCoverageTaxonomy 钉住 brainstorm skill 的两个新小节：
// 覆盖分类学与隐式需求扫描。它们插在 `## Artifact rules` 之前，故与六章节骨架契约
// （prdskeleton_test.go）互不干扰。
func TestBrainstormSkillDeclaresCoverageTaxonomy(t *testing.T) {
	skill := readBrainstormSkill(t)

	for _, heading := range []string{"## Coverage taxonomy", "## Implicit requirements sweep"} {
		if !strings.Contains(skill, heading) {
			t.Errorf("skill 缺小节 %q", heading)
		}
	}

	region := brainstormSection(t, skill, "## Coverage taxonomy")
	for _, class := range brainstormCoverageClasses {
		if !strings.Contains(region, class) {
			t.Errorf("Coverage taxonomy 未列类目 %q：\n%s", class, region)
		}
	}
}

// TestBrainstormConvergenceGatesAccountForCoverage 钉住收敛门新增的三条：taxonomy 未覆盖项
// 显式记账、隐式需求逐行走过无静默留空、anti-goals 显式。
func TestBrainstormConvergenceGatesAccountForCoverage(t *testing.T) {
	region := brainstormSection(t, readBrainstormSkill(t), "## Convergence gates")

	for _, marker := range []string{"anti-goals", "deferred", "Open Questions", "Out of Scope", "not-applying"} {
		if !strings.Contains(region, marker) {
			t.Errorf("Convergence gates 缺标记 %q：\n%s", marker, region)
		}
	}
}

// TestBrainstormQuestionRulesAskIntentOpenEnded 钉住提问规则：意图类问题开放式问，
// 不把「推荐 + 选项」当默认形态。
func TestBrainstormQuestionRulesAskIntentOpenEnded(t *testing.T) {
	region := brainstormSection(t, readBrainstormSkill(t), "## Question rules")
	if !strings.Contains(region, "open-ended") {
		t.Errorf("Question rules 未要求意图类问题开放式：\n%s", region)
	}
}

// readBrainstormSkill 读包内嵌入源（assets/），与
// TestBrainstormSkillDeclaresSkeletonSections 同锚点：安装副本的一致性由
// TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 守护，这里钉行为契约本身。
func readBrainstormSkill(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("assets", "skills", "specrune-brainstorm", "SKILL.md"))
	if err != nil {
		t.Fatalf("读 brainstorm skill 失败: %v", err)
	}
	return string(raw)
}

// brainstormSection 取 skill 里 `## <heading>` 到下一个二级标题之间的正文。
func brainstormSection(t *testing.T, skill, heading string) string {
	t.Helper()
	idx := strings.Index(skill, heading)
	if idx < 0 {
		t.Fatalf("brainstorm skill 缺 %q 小节", heading)
	}
	rest := skill[idx:]
	if next := strings.Index(rest, "\n## "); next >= 0 {
		return rest[:next]
	}
	return rest
}
