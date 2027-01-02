package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/install"
	"specrune/internal/install/assets"
)

// setupskill_test.go 是 specrune-setup 的 explicit-only 与幂等契约闸门。
//
// 这个技能是唯一的初始化入口：它可以运行在没有 `.specrune/` 的仓库里，
// 因此不适用执行型技能的项目门禁。它同时承担规范 bootstrap/refresh，
// 二次调用必须只做 refresh，不能重复建任务或覆盖用户内容。

func setupSkillContent(t *testing.T) string {
	t.Helper()
	for _, s := range assets.Skills() {
		if s.Name == "specrune-setup" && s.Rel == "SKILL.md" {
			return s.Content
		}
	}
	t.Fatal("嵌入源缺 specrune-setup/SKILL.md——锚点失效，闸门必须失败而非跳过")
	return ""
}

// TestSetupSkillIsExplicitOnly 锁住「只能用户显式调用」的三层载体：
// frontmatter 的 disable-model-invocation、description 不写自动触发词、
// 正文首行的 explicit-only 规则。
func TestSetupSkillIsExplicitOnly(t *testing.T) {
	content := setupSkillContent(t)
	fm := parseSkillFrontmatter(content)
	if !fm.has {
		t.Fatal("specrune-setup/SKILL.md 缺 frontmatter")
	}
	if fm.name != "specrune-setup" {
		t.Errorf("frontmatter name = %q, 期望 specrune-setup", fm.name)
	}
	if !strings.Contains(content, "disable-model-invocation: true") {
		t.Error("specrune-setup 缺 frontmatter disable-model-invocation: true")
	}
	for _, trigger := range []string{"Use when", "Use on", "when asked", "当用户"} {
		if strings.Contains(fm.description, trigger) {
			t.Errorf("description 不得含自动触发词 %q：%q", trigger, fm.description)
		}
	}

	const explicitOnly = "Only run when the user explicitly asks to initialize SpecRune or refresh its spec; never auto-start."
	body := strings.TrimLeft(stripFrontmatter(content), "\r\n")
	if !strings.HasPrefix(body, explicitOnly) {
		t.Errorf("正文首行必须是 explicit-only 规则 %q，实际开头 %q", explicitOnly, firstLine(body))
	}

	// 初始化入口不能带执行型技能的项目门禁，否则没有 `.specrune/` 时它自己也停了。
	if strings.Contains(body, projectGateRule) {
		t.Error("specrune-setup 是初始化入口，不得包含执行型技能的项目门禁")
	}
}

// TestSetupSkillDescriptionCoversBothModes 锁住 description 的两个触发面：
// 新项目初始化与规范 bootstrap/refresh，并写明可安全重跑。改名时最容易丢掉
// 其中一个面——丢了模型就不知道 setup 也能刷新已有项目。
func TestSetupSkillDescriptionCoversBothModes(t *testing.T) {
	fm := parseSkillFrontmatter(setupSkillContent(t))
	desc := strings.ToLower(fm.description)
	for _, want := range []string{"initialize", "refresh", "re-run"} {
		if !strings.Contains(desc, want) {
			t.Errorf("description 缺契约词 %q（需覆盖初始化 + 规范刷新 + safe to re-run）：%q", want, fm.description)
		}
	}
}

// TestSetupSkillHasCodexPolicy 锁住 Codex 的 explicit-only 元数据。
//
// Codex 不读 frontmatter 的 disable-model-invocation，只认技能目录里的
// agents/openai.yaml；缺这个文件时 Codex 仍会把 setup 当自动候选。
func TestSetupSkillHasCodexPolicy(t *testing.T) {
	var found bool
	for _, s := range assets.Skills() {
		if s.Name != "specrune-setup" || s.Rel != "agents/openai.yaml" {
			continue
		}
		found = true
		if !strings.Contains(s.Content, "allow_implicit_invocation: false") {
			t.Errorf("agents/openai.yaml 缺 allow_implicit_invocation: false：%q", s.Content)
		}
	}
	if !found {
		t.Fatal("嵌入源缺 specrune-setup/agents/openai.yaml")
	}

	// 两处副本的一致性由 TestSkillCopiesMatchEmbeddedSourceEverywhere 覆盖；
	// 这里额外确认文件本身真的落到了安装副本里，避免资产枚举失效时静默跳过。
	root := filepath.Join("..", "..", "..")
	for _, rel := range []string{
		install.SharedSkillDir + "/specrune-setup/agents/openai.yaml",
	} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Errorf("副本 %s 缺失: %v", filepath.ToSlash(rel), err)
			continue
		}
		if !strings.Contains(string(raw), "allow_implicit_invocation: false") {
			t.Errorf("副本 %s 内容不含 allow_implicit_invocation: false", filepath.ToSlash(rel))
		}
	}
}

// TestSetupSkillStateMachineAndIdempotency 锁住正文里的状态机、交互式补全与幂等承诺。
//
// 这些是分发给外部项目的指令，不是本仓的实现细节；测试断言稳定 token，
// 不锁逐字措辞，reword 不应变成假红。
func TestSetupSkillStateMachineAndIdempotency(t *testing.T) {
	body := stripFrontmatter(setupSkillContent(t))
	for _, want := range []string{
		// 首次调用：无 `.specrune/` 时确认后调用 init，并收集 developer。
		"`.specrune/` is missing",
		"`specrune init --developer <name>`",
		"`git config user.name`",
		// 交互式补全：先读盘推导，只问缺失项、一次一问，答案立即落盘。
		"## Interactive setup",
		"Ask one question per message",
		"fill only missing or empty",
		"resumes at the first missing fact",
		"If it exists empty,",
		"delete it before init.",
		"collect 1–2 before running",
		"--type <type>",
		"`--package <name>=<path>`",
		"monorepo",
		// 可选的 Jev 用户级配置：先问是否设定，是则按 reference 引导。
		"## Jev decisions",
		"references/jev-setup.md",
		"`decisions.enabled`",
		// 已有项目：跳过 init 引导，只补缺失事实并刷新规范。
		"Skip `specrune init`",
		// 禁用标记：只提示，不擅自删除。
		"`.specrune-disabled` exists",
		"Leave the marker in place",
		// 幂等：不建引导任务、先读后改、不覆盖 config 用户段落。
		"Never create a bootstrap task",
		"`specrune init` creates no task",
		"never replace a user-written spec wholesale",
		"`.specrune/config.yaml`",
		"A second run is a refresh",
		// 任务归属：判据是有无顶格 external_tracker 段，落盘只走 task tracker init，
		// setup 只落配置不探测连通性（token 是机器级凭证）。
		"`external_tracker:`",
		"specrune task tracker init --type github --owner <owner> --project <repo> --no-probe",
		"`--no-probe` is deliberate",
		"specrune init --tracker-type <type> --tracker-owner <owner> --tracker-project <project>",
		"`specrune init --tracker local` or",
		"`specrune init --tracker online`",
		// 无人可问时不猜平台。
		"With nobody to ask",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("specrune-setup 正文缺契约 token %q", want)
		}
	}
}

// TestSetupSkillRenameMigration 锁住旧目录的 rename-dir 迁移：登记存在（三个技能根）、
// 分类为 Auto、执行后旧目录不残留，下一轮剪枝清掉旧清单键。
func TestSetupSkillRenameMigration(t *testing.T) {
	var item install.MigrationItem
	for _, m := range install.AllMigrations() {
		if m.Type == install.MigrationRenameDir &&
			m.From == ".agents/skills/specrune-spec-bootstrap" &&
			m.To == ".agents/skills/specrune-setup" {
			item = m
			break
		}
	}
	if item.From == "" {
		t.Fatal("缺旧技能目录的 rename-dir 迁移（.agents/skills/specrune-spec-bootstrap → .agents/skills/specrune-setup）")
	}

	// 旧技能目录不得再作为资产分发；否则迁移会与当前分发打架。
	for _, s := range assets.Skills() {
		if s.Name == "specrune-spec-bootstrap" {
			t.Fatal("旧技能 specrune-spec-bootstrap 仍在嵌入资产里")
		}
	}

	dir := t.TempDir()
	oldFile := ".agents/skills/specrune-spec-bootstrap/SKILL.md"
	newFile := ".agents/skills/specrune-setup/SKILL.md"
	writeFile(t, filepath.Join(dir, filepath.FromSlash(oldFile)), "legacy")
	hashes := install.TemplateHashes{oldFile: install.ComputeHash("legacy")}
	if err := install.SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}
	// 项目 scope 清单让 update 把当前技能资产纳入模板集合，才能验证旧清单键
	// 会被当作孤儿剪掉而不是永久留在清单里。
	if err := install.SaveSkillsManifest(install.ProjectSkillsManifestPath(dir), &install.SkillsManifest{
		Version: install.SkillsManifestVersion,
		Scope:   install.SkillsScopeProject,
	}); err != nil {
		t.Fatal(err)
	}

	classified := install.ClassifyMigrations([]install.MigrationItem{item}, dir, hashes, map[string]string{})
	if len(classified.Auto) != 1 {
		t.Fatalf("未改动的旧技能目录应自动迁移，分类结果 %#v", classified)
	}
	if _, err := install.ExecuteMigrations(classified, dir, map[string]string{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(newFile))); err != nil {
		t.Fatalf("迁移后新文件不存在: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "specrune-spec-bootstrap")); !os.IsNotExist(err) {
		t.Error("迁移后旧技能目录不得残留")
	}

	// 旧目录已消失，旧清单键不再有任何写入来源；update 的剪枝必须收掉它，
	// 否则差集报告会一直把一条已迁移的旧路径当孤儿。
	persist := false
	pruned, err := install.PruneOrphanManifestKeys(dir, install.LoadHashes(dir), install.PruneOptions{Persist: &persist})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pruned.Hashes[oldFile]; ok {
		t.Error("迁移后旧清单键不得残留（update 会把它当孤儿）")
	}
}

func firstLine(s string) string {
	if before, _, ok := strings.Cut(s, "\n"); ok {
		return before
	}
	return s
}
