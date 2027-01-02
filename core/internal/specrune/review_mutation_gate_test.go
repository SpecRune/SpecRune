package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/spec"
	"specrune/internal/specrune/assets"
	"specrune/internal/workflow"
)

// review_mutation_gate_test.go 把「行为类 blocker/major 的修复要有 Proof: 行才能 verified」钉在
// 它的每一个落点上（req:phase2-review#phase2-review-contract R7）。
//
// 这条规则同时活在技能（SKILL.md 与 references）、规范、两套 workflow 模板的 review 与 fix 步骤、
// 以及本仓库的 workflow 安装副本里。任一面落回「fresh 轮确认即可」，或重新引入 `(prose)` 这类
// 新终态词，修复方、check 子代理与主会话就会各按一套边界行事，而代码里没有任何硬闸门会报错。
//
// 只锁规则里不可替换的 token，不锁逐字措辞——reword 不该假红。技能是下发给任何仓库的产品，
// 刻意不点名本仓的契约锚点，所以由本测试把两侧钉在一起；手法同
// TestSpecCheckGateWriteTimeConflictConventionMatchesSkill。
func TestReviewVerifiedNeedsProofEverywhere(t *testing.T) {
	root := repoRootT(t)

	// strip 去掉反引号与强调符并折叠空白：token 可以跨硬折行，也可以被 `**` 包住。
	strip := func(s string) string {
		return normWS(strings.ToLower(strings.NewReplacer("`", "", "*", "").Replace(s)))
	}
	has := func(label, body string, tokens ...string) {
		t.Helper()
		norm := strip(body)
		for _, tok := range tokens {
			if !strings.Contains(norm, strip(tok)) {
				t.Errorf("%s 缺 %q——verified 的证据规则在这一面失守", label, tok)
			}
		}
	}
	forbid := func(label, body string, tokens ...string) {
		t.Helper()
		norm := strip(body)
		for _, tok := range tokens {
			if strings.Contains(norm, strip(tok)) {
				t.Errorf("%s 仍含 %q——终态枚举不因此新增", label, tok)
			}
		}
	}

	// 技能源：SKILL.md 必须自足；细则与 Cloud mirror 必须已下沉，否则 SKILL.md 装不进
	// agent 文本的单文件预算（TestAgentTextBudgets）。
	var skill, proofRef, cloudRef string
	for _, s := range assets.Skills() {
		if s.Name != "specrune-review" {
			continue
		}
		switch s.Rel {
		case "SKILL.md":
			skill = s.Content
		case "references/mutation-proof.md":
			proofRef = s.Content
		case "references/cloud-mirror.md":
			cloudRef = s.Content
		}
	}
	if skill == "" {
		t.Fatal("嵌入源缺 specrune-review/SKILL.md——锚点失效，闸门必须失败而非跳过")
	}
	if proofRef == "" {
		t.Fatal("嵌入源缺 specrune-review/references/mutation-proof.md——细则没有下沉")
	}
	if cloudRef == "" {
		t.Fatal("嵌入源缺 specrune-review/references/cloud-mirror.md——Cloud mirror 没有下沉")
	}
	has("specrune-review/SKILL.md", skill,
		"needs the fixer's Proof: line", "red on an assertion", "build does not count", "file:line",
		"evidence to check", "references/mutation-proof.md", "references/cloud-mirror.md", "Proof: mutation")
	has("specrune-review/references/mutation-proof.md", proofRef,
		"red on an assertion", "build does not count", "byte-for-byte", "Proof:", "file:line", "git stash")
	has("specrune-review/references/cloud-mirror.md", cloudRef, "main session", "per round")
	// 判据必须写进技能本身：技能装进任何仓库，本仓的 testing-guidelines 在下游不存在。
	forbid("specrune-review/SKILL.md", skill, "testing-guidelines", "(prose)")
	forbid("specrune-review/references/mutation-proof.md", proofRef, "testing-guidelines", "(prose)")

	read := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("读 %s 失败（仓库布局变了？闸门必须失败而非跳过）: %v", rel, err)
		}
		return string(raw)
	}

	// 规范是权威。token 取各面独有的短语：泛词（R7、逐字节、Proof:）在同一文件里本就另有出现，
	// 删掉规则本体也不会红。
	contract := read(spec.RequirementsDirRel + "/phase2-review.md")
	has(".specrune/spec/phase2-review.md", contract, "R7 变异证据", "变异前逐字节一致", "file:line", "Proof:", "不重做变异")
	forbid(".specrune/spec/phase2-review.md", contract, "(prose)")
	subagents := read(spec.RequirementsDirRel + "/subagents.md")
	has(".specrune/spec/subagents.md", subagents, "不重做变异", "Proof:")
	forbid(".specrune/spec/subagents.md", subagents, "(prose)")

	// 两套模板：review 步骤写「有 Proof: 才能 verified」，fix 步骤写「修复方记 Proof:（先红或变异）」。
	steps := map[string]struct{ review, fix string }{
		workflow.NativeWorkflowID: {review: "2.2", fix: "2.3"},
		"tdd":                     {review: "2.4", fix: "2.5"},
	}
	for _, tpl := range allTemplates(t) {
		spec, ok := steps[tpl.ID]
		if !ok {
			t.Fatalf("模板 %s 没有登记 review/fix 步骤；新增模板时同步本测试", tpl.ID)
		}
		review := stepBodyText(t, tpl.Content, spec.review)
		fix := stepBodyText(t, tpl.Content, spec.fix)
		has(tpl.ID+" review 步骤 "+spec.review, review, "only when its proof: line is there")
		has(tpl.ID+" fix 步骤 "+spec.fix, fix, "a mutation", "proof: line")
		forbid(tpl.ID+" review 步骤 "+spec.review, review, "(prose)")
		forbid(tpl.ID+" fix 步骤 "+spec.fix, fix, "(prose)")
	}

	// 本仓库的 workflow 安装副本是「模板 + 本仓定制」，没有逐字节测试，单独锁那两处。
	installed := read(disk.DirWorkflow + "/workflow.md")
	has(".specrune/workflow.md", installed, "only when its proof: line is there", "a mutation")
	forbid(".specrune/workflow.md", installed, "(prose)")
}
