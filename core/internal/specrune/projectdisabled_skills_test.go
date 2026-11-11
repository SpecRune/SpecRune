package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// projectdisabled_skills_test.go 是技能侧软禁用的分发闸门。
//
// 宿主无法按项目隐藏全局技能目录，所以执行型技能正文承担停止规则；三处副本
// （嵌入源、仓库根 .agents/skills、Claude 包内 skills）必须逐字节一致，否则
// 用户从不同入口拿到两套互相矛盾的纪律。

// projectGateRule 是除 specrune-setup 外全部执行型技能的统一起始门禁。
// 改动措辞必须同批改 9 个技能与三处副本。
const projectGateRule = "> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill."

func TestProjectDisableSkillGate(t *testing.T) {
	executionSkills := []string{
		"specrune-before-dev",
		"specrune-board",
		"specrune-brainstorm",
		"specrune-break-loop",
		"specrune-finish-work",
		"specrune-meta",
		"specrune-review",
		"specrune-spec-health",
		"specrune-update-spec",
	}
	for _, name := range executionSkills {
		body := skillBody(t, assets.Skills(), name)
		if !strings.Contains(body, projectGateRule) {
			t.Errorf("%s/SKILL.md 缺项目门禁停止规则（9 个执行型技能必须一致）", name)
		}
	}

	// next 是高频入口，只加一行指路，不复制 setup 的完整流程。
	next := skillBody(t, assets.Skills(), "specrune-next")
	if !strings.Contains(next, "specrune-setup") {
		t.Error("specrune-next/SKILL.md 缺未初始化时的指路（specrune-setup）")
	}
	if strings.Contains(next, projectGateRule) {
		t.Error("specrune-next 只加一行指路，不应复制完整停止规则")
	}

	// goal 驱动段的存在性闸门（req:task-workflow#in-progress-goal-driver）：
	// 删掉整段不会有别的测试变红，技能与契约就悄悄脱节。
	if !strings.Contains(next, "req:task-workflow#in-progress-goal-driver") {
		t.Error("specrune-next/SKILL.md 缺 goal 驱动契约指引（req:task-workflow#in-progress-goal-driver）")
	}

	// setup 是初始化入口：它必须在没有 .specrune/ 时也能运行。
	setup := skillBody(t, assets.Skills(), "specrune-setup")
	if strings.Contains(setup, projectGateRule) {
		t.Error("specrune-setup 是初始化入口，不受停止规则限制")
	}
}

// 2026-11-10 事故：新会话在收尾路由时把 session log 里的「推送+开 PR」历史模式
// 当成流程外推，未经授权开了上游 PR。护栏必须同时覆盖 specrune-next（无任务路由）
// 与 specrune-finish-work（收尾技能）两条路径——只护一边，模型走另一边就绕过。
// TestSkillCopiesMatchEmbeddedSourceEverywhere 覆盖三处副本的逐字节一致性。
//
// TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 已锁 `.agents/skills`；
// 本测试补 Claude 包内副本，避免「嵌入源改了、插件包里的副本还是旧纪律」。
func TestSkillCopiesMatchEmbeddedSourceEverywhere(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	copyRoots := []string{
		SharedSkillDir,
		filepath.Join("plugins", "claude", "skills"),
	}

	checked := 0
	for _, s := range assets.Skills() {
		for _, copyRoot := range copyRoots {
			rel := filepath.Join(copyRoot, s.Name, filepath.FromSlash(s.Rel))
			raw, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				t.Errorf("副本 %s 缺失（跑技能安装/同步后重试）: %v", filepath.ToSlash(rel), err)
				continue
			}
			checked++
			if string(raw) != s.Content {
				t.Errorf("副本 %s 与嵌入源不一致：改一份必须同批改三处", filepath.ToSlash(rel))
			}
		}
	}
	if checked == 0 {
		t.Fatal("一个副本都没校验到——枚举或锚点失效，闸门必须失败而非跳过")
	}
}
