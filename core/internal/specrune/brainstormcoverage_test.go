package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/install"
	"specrune/internal/task"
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

// TestBrainstormSkillDeclaresCoverageTaxonomy 钉住 brainstorm skill 的两个检查清单：
// 覆盖分类学与隐式需求扫描。它们已按 progressive disclosure 外置到
// `references/coverage-checklists.md`（任务 10-19-skill-spec-alignment），故读取面
// 是「SKILL.md + 它引用的 reference」拼接——外层仍须有一句指向，清单正文在 reference
// 里逐字保留。与六章节骨架契约（prdskeleton_test.go）互不干扰。
func TestBrainstormSkillDeclaresCoverageTaxonomy(t *testing.T) {
	skill := readBrainstormCoverage(t)

	for _, heading := range []string{"## Coverage taxonomy", "## Implicit requirements sweep"} {
		if !strings.Contains(skill, heading) {
			t.Errorf("skill 缺小节 %q", heading)
		}
	}

	region := skillSection(t, skill, "## Coverage taxonomy")
	for _, class := range brainstormCoverageClasses {
		if !strings.Contains(region, class) {
			t.Errorf("Coverage taxonomy 未列类目 %q：\n%s", class, region)
		}
	}
}

// readBrainstormCoverage：SKILL.md 与它引用的 references 拼在一起，供覆盖清单断言。
//
// 外置不等于可以藏起来：SKILL.md 必须直接链接 reference（下面的引用检查），否则
// 拼接后的文本里就只有一份没人能读到的清单。
//
// 拼接顺序是「reference 在前、SKILL.md 在后」：`skillSection` 取的是首个
// `## <heading>` 之后的正文，而 SKILL.md 正文里会**在句中**提到 `## Coverage
// taxonomy`（收敛门与流程步骤），若 SKILL.md 在前，取到的就是该段句而不是清单本身。
// reference 里的标题是真正的二级标题，先出现即被取到。
func readBrainstormCoverage(t *testing.T) string {
	t.Helper()
	skill := readBrainstormSkill(t)
	text := ""
	linked := false
	for _, ref := range referencedDocs(skill) {
		raw, err := os.ReadFile(filepath.Join("..", "install", "assets", "skills", "specrune-brainstorm", filepath.FromSlash(ref)))
		if err != nil {
			t.Fatalf("SKILL.md 引用的 %s 读不到（拆分后没落文件？）: %v", ref, err)
		}
		linked = true
		text += string(raw) + "\n"
	}
	if !linked {
		t.Fatal("SKILL.md 没引用任何 references/*.md——外置的检查清单已无处可读")
	}
	return text + skill
}

// TestBrainstormConvergenceGatesAccountForCoverage 钉住收敛门新增的三条：taxonomy 未覆盖项
// 显式记账、隐式需求逐行走过无静默留空、anti-goals 显式。
func TestBrainstormConvergenceGatesAccountForCoverage(t *testing.T) {
	region := skillSection(t, readBrainstormSkill(t), "## Convergence gates")

	for _, marker := range []string{"anti-goals", "deferred", "Open Questions", "Out of Scope", "not-applying"} {
		if !strings.Contains(region, marker) {
			t.Errorf("Convergence gates 缺标记 %q：\n%s", marker, region)
		}
	}
}

// TestBrainstormQuestionRulesAskIntentOpenEnded 钉住提问规则：意图类问题开放式问，
// 不把「推荐 + 选项」当默认形态。
func TestBrainstormQuestionRulesAskIntentOpenEnded(t *testing.T) {
	region := skillSection(t, readBrainstormSkill(t), "## Question rules")
	if !strings.Contains(region, "open-ended") {
		t.Errorf("Question rules 未要求意图类问题开放式：\n%s", region)
	}
}

// readBrainstormSkill 读包内嵌入源（assets/），与
// TestBrainstormSkillDeclaresSkeletonSections 同锚点：安装副本的一致性由
// TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 守护，这里钉行为契约本身。
func readBrainstormSkill(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "install", "assets", "skills", "specrune-brainstorm", "SKILL.md"))
	if err != nil {
		t.Fatalf("读 brainstorm skill 失败: %v", err)
	}
	return string(raw)
}

// brainstormDesignBullet 取 skill 的 `## Artifact rules` 里 `design.md` 那一条（含折行）。
func brainstormDesignBullet(t *testing.T, skill string) string {
	t.Helper()
	region := skillSection(t, skill, "## Artifact rules")
	idx := strings.Index(region, "- `design.md`")
	if idx < 0 {
		t.Fatalf("Artifact rules 里没有 design.md 条目:\n%s", region)
	}
	bullet := region[idx:]
	if next := strings.Index(bullet, "\n- "); next >= 0 {
		bullet = bullet[:next]
	}
	return bullet
}

// declaredHeadingsIn 取一段文本里反引号括起的二级标题字面量。
//
// 先折行再取：skill 里的标题可能被换行拆开（`## Alternatives\n  considered`），
// 按行取会把半截标题喂给闸门，那是假红——门该判的是标题形态，不是排版。
func declaredHeadingsIn(text string) []string {
	flat := strings.Join(strings.Fields(text), " ")
	var out []string
	// 反引号把文本切成「外 / 内 / 外 / 内…」，奇数下标即行内代码内容。
	for i, part := range strings.Split(flat, "`") {
		if i%2 == 1 {
			if h := strings.TrimSpace(part); strings.HasPrefix(h, "## ") {
				out = append(out, h)
			}
		}
	}
	return out
}

// TestBrainstormSkillDesignHeadingPassesGate：skill 点名的标题必须能过闸。
//
// skill 是写入侧的唯一权威（req:task-workflow#design-alternatives-write-side）：规划 agent
// 照它写 design.md，闸门照 headingIsAlternatives 判。两处一旦分家，照权威写出来的标题
// 会被判红——「自己发明 → 被拒 → 改写成裸标题 → 下个任务重来一遍」的往复正是这么来的。
// 断言取 skill 声明里的标题**字面量**喂给闸门，不快照字串：要守的是两处一致这条关系。
func TestBrainstormSkillDesignHeadingPassesGate(t *testing.T) {
	bullet := brainstormDesignBullet(t, readBrainstormSkill(t))

	declared := declaredHeadingsIn(bullet)
	if len(declared) == 0 {
		t.Fatalf("design.md 条目没声明任何标题字面量，写入侧又变回无指引:\n%s", bullet)
	}
	for _, h := range declared {
		if !task.HasAlternativesSection("# design\n\n" + h + "\n\n否决了 B。\n") {
			t.Errorf("skill 声明的标题 %q 过不了闸，照权威写仍被判红:\n%s", h, bullet)
		}
	}
}

func TestBrainstormDesignDecisionSummaryContract(t *testing.T) {
	skill := readBrainstormSkill(t)
	bullet := brainstormDesignBullet(t, skill)
	for _, field := range []string{"选择", "原因", "代价/权衡", "影响范围", "重新评估条件"} {
		if !strings.Contains(bullet, field) {
			t.Errorf("design.md 写作约定缺决策摘要字段 %q：\n%s", field, bullet)
		}
	}
	if !strings.Contains(bullet, "## 备选方案") && !strings.Contains(bullet, "## Alternatives considered") {
		t.Errorf("design.md 写作约定缺备选方案锚点：\n%s", bullet)
	}
}

func TestDecisionPromotionProcedureBoundary(t *testing.T) {
	skill := skillAsset(t, "specrune-update-spec")
	for _, want := range []string{
		"Read the target spec",
		"rg -n '<decision token>' .specrune/spec/",
		"specrune session log --grep '<decision token>'",
		"four gates",
		"smallest contract patch",
		"取代：req:<file>#<slug>",
		"Never copy or filter the whole design",
		"session/mem",
		"not block finish/archive",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("update-spec 受控提升流程缺 %q", want)
		}
	}
}

// TestWorkflowDecisionPromotionGuidanceConsistent：受控提升的闸门在模板与四份技能里必须是同一句话。
//
// 判据分散在写侧（brainstorm 的 design.md 约定）、检查侧（review / finish-work）、执行侧
// （update-spec）与逐轮面包屑（两份模板）：任一处单独换措辞，另外几处就成了另一套规则，
// 而模型只读得到手上那一段。四项闸门是这些表面唯一共享的判据，所以钉它。
func TestWorkflowDecisionPromotionGuidanceConsistent(t *testing.T) {
	surfaces := map[string]string{
		"native 面包屑":           blocksFrom(t, templateByID(t, "native").Content)["completed"],
		"tdd 面包屑":              blocksFrom(t, templateByID(t, "tdd").Content)["completed"],
		"specrune-brainstorm":  skillAsset(t, "specrune-brainstorm"),
		"specrune-review":      skillAsset(t, "specrune-review"),
		"specrune-finish-work": skillAsset(t, "specrune-finish-work"),
		"specrune-update-spec": skillAsset(t, "specrune-update-spec"),
	}
	for name, text := range surfaces {
		for _, want := range []string{"cross-task, long-lived, verifiable", "session record"} {
			if !hasNorm(text, want) {
				t.Errorf("%s 缺受控提升判据 %q（各表面必须同一套闸门）", name, want)
			}
		}
	}
}

// TestFinishDecisionPromotionChecklist：finish 的 Step 3 必须写清提升的交接点。
//
// review 只把候选写进 review.md——写 spec 会让那一轮变红（review 技能的 Green 条件 2），
// 所以 finish 是唯一执行提升的地方：它得知道候选从哪来、经哪条流程写、失败不阻断归档。
func TestFinishDecisionPromotionChecklist(t *testing.T) {
	step3 := skillSection(t, skillAsset(t, "specrune-finish-work"), "## Step 3:")
	for _, want := range []string{
		"review.md",
		"specrune-update-spec",
		"cross-task, long-lived, verifiable",
		"取代：req:<file>#<slug>",
		"must not block finish or archive",
	} {
		if !hasNorm(step3, want) {
			t.Errorf("finish-work Step 3 缺 %q（提升的交接点没写清）:\n%s", want, step3)
		}
	}
}

// TestBrainstormSkillEmbeddedSourceMatchesInstalledCopy：两份 skill 必须逐字节一致。
//
// 嵌入源在 module 内，安装副本在仓库根 `.agents/skills`——同一份契约的两个落位，而写
// 作者读到的通常只有副本；只改一份就是明暗两套指引。与
// TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 刻意重叠：那条以
// PlatformTemplates() 表为准（表一改覆盖面就变），本条钉的是契约点名的这一对文件，
// 两条互为兜底。
func TestBrainstormSkillEmbeddedSourceMatchesInstalledCopy(t *testing.T) {
	// 仓库根路径与 TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 同一写法。
	installed := filepath.Join("..", "..", "..",
		filepath.FromSlash(install.SharedSkillDir), "specrune-brainstorm", "SKILL.md")

	raw, err := os.ReadFile(installed)
	if err != nil {
		t.Fatalf("读安装副本 %s 失败（锚点被破坏应当失败而非跳过）: %v", installed, err)
	}
	if string(raw) != readBrainstormSkill(t) {
		t.Errorf("安装副本 %s 与嵌入源 assets/skills/specrune-brainstorm/SKILL.md 内容不一致：改一份必须同批改另一份", installed)
	}
}

// skillSection 取技能里 `## <heading>` 到下一个二级标题之间的正文。
func skillSection(t *testing.T, skill, heading string) string {
	t.Helper()
	idx := strings.Index(skill, heading)
	if idx < 0 {
		t.Fatalf("技能缺 %q 小节", heading)
	}
	rest := skill[idx:]
	if before, _, ok := strings.Cut(rest, "\n## "); ok {
		return before
	}
	return rest
}
