package trellis

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// req:task-workflow#prd-skeleton-alignment：任务 prd.md 的章节骨架以 brainstorm skill 的 Artifact rules 为
// 唯一权威。骨架、两份 workflow 模板的 §1.1、以及该 skill 三处必须一致——此前
// 它们各说各话（骨架多一个 `## Notes` 又缺三个章节），导致每份新 prd.md 在
// Phase 1 被重排格式。这三个用例把三处钉在一起：任一处单独改动即红。
var prdSkeletonSections = []string{
	"Goal",
	"Confirmed Facts",
	"Requirements",
	"Acceptance Criteria",
	"Out of Scope",
	"Open Questions",
}

// prdH2Headings 收集文本里全部 `## ` 标题（去前缀与首尾空白），按出现顺序。
func prdH2Headings(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(line, "## ")))
		}
	}
	return out
}

// TestDefaultPRDContentMatchesSkeleton 钉住骨架：章节集合与顺序；description 落进
// Goal；且不再夹带旧的写作说明。
func TestDefaultPRDContentMatchesSkeleton(t *testing.T) {
	content := DefaultPRDContent("My task", "What changes for the user.")
	if got := prdH2Headings(content); !slices.Equal(got, prdSkeletonSections) {
		t.Errorf("prd.md 骨架章节 = %v, want %v", got, prdSkeletonSections)
	}
	if !strings.Contains(content, "What changes for the user.") {
		t.Error("骨架未把 description 写进 Goal")
	}
	for _, stale := range []string{
		"## Notes",
		"Keep `prd.md` focused",
		"Lightweight tasks can remain PRD-only",
	} {
		if strings.Contains(content, stale) {
			t.Errorf("骨架仍含旧写作说明 %q", stale)
		}
	}
}

// TestWorkflowTemplatesListSkeletonSections：两份模板的 §1.1 必须点名同一章节集
// （措辞可因模板不同，语义必须一致）。
func TestWorkflowTemplatesListSkeletonSections(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			body := workflowStepBody(t, tpl.Content, "1.1")
			for _, section := range prdSkeletonSections {
				if !strings.Contains(body, section) {
					t.Errorf("§1.1 未列章节 %q：\n%s", section, body)
				}
			}
		})
	}
}

// TestBrainstormSkillDeclaresSkeletonSections：权威来源。skill 的 Artifact rules
// 必须点名同一章节集（大小写不敏感）——它改了而骨架没跟，或反之，这里即红。
//
// 读包内嵌入源（assets/）而不是仓库根的安装副本：安装副本由 init/update 从嵌入
// 源写出，落位与内容一致性由 assets_install_test.go 的
// TestPlatformTemplatesCoverInstallOutputs / TestInstallPiLandsSharedAssets 守护；
// 这里要钉的是「章节契约」本身。
func TestBrainstormSkillDeclaresSkeletonSections(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "skills", "specrune-brainstorm", "SKILL.md"))
	if err != nil {
		t.Fatalf("读 brainstorm skill 失败: %v", err)
	}
	region := brainstormArtifactRules(t, string(raw))
	lower := strings.ToLower(region)
	for _, section := range prdSkeletonSections {
		if !strings.Contains(lower, strings.ToLower(section)) {
			t.Errorf("skill 的 Artifact rules 未提章节 %q：\n%s", section, region)
		}
	}
}

// workflowStepBody 取 `#### <id> ` 到下一个 `#### ` 之间的正文。
func workflowStepBody(t *testing.T, content, id string) string {
	t.Helper()
	marker := "#### " + id + " "
	idx := strings.Index(content, marker)
	if idx < 0 {
		t.Fatalf("模板缺 step %s", id)
	}
	rest := content[idx:]
	if next := strings.Index(rest, "\n#### "); next >= 0 {
		return rest[:next]
	}
	return rest
}

// brainstormArtifactRules 取 skill 里 `## Artifact rules` 到下一节之间的正文。
func brainstormArtifactRules(t *testing.T, skill string) string {
	t.Helper()
	const marker = "## Artifact rules"
	idx := strings.Index(skill, marker)
	if idx < 0 {
		t.Fatal("brainstorm skill 缺 `## Artifact rules` 小节")
	}
	rest := skill[idx:]
	if next := strings.Index(rest, "\n## "); next >= 0 {
		return rest[:next]
	}
	return rest
}
