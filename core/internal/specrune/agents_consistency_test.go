package specrune

// 五平台 specrune-research 证据卡模板的一致性护栏（req:subagents#codex-delivery-recovery / req:sessions-memory#session-record-authoritative）。
//
// Pi/OpenCode/Claude Code/DSH 的 Markdown 源与 Codex TOML 源共享证据卡
// 契约；安装副本存在时还需与源逐字节一致。Codex 的有任务写报告、无任务只返回
// 结论是宿主身份边界下的专属分支，也在此处锁住。

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// evidenceCardSection 抽 `## Evidence card` 节正文（到下一个二级标题）。
// 五份源的这一节应当逐字同构；frontmatter 与 Codex TOML 包装不比。
func evidenceCardSection(doc string) string {
	const heading = "## Evidence card"
	start := strings.Index(doc, heading)
	if start < 0 {
		return ""
	}
	rest := doc[start+len(heading):]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		return doc[start : start+len(heading)+end+1]
	}
	return doc[start:]
}

// skillReference 取某技能下某个 reference 的嵌入源内容。
func skillReference(t *testing.T, skill, rel string) string {
	t.Helper()
	for _, s := range assets.Skills() {
		if s.Name == skill && s.Rel == rel {
			return s.Content
		}
	}
	t.Fatalf("%s/%s 缺失——派发契约没有落盘", skill, rel)
	return ""
}

func TestResearchAgentEvidenceCardConsistency(t *testing.T) {
	type source struct {
		id, dir, name, body string
	}
	sources := []source{}
	for _, host := range []struct{ id, rel string }{
		{"cc", "claude/agents/specrune-research.md"},
		{"oc", "opencode/agents/specrune-research.md"},
		{"pi", "pi/agents/specrune-research.md"},
		{"dsh", "dsh/agents/specrune-research.md"},
	} {
		sources = append(sources, source{host.id, "", filepath.Base(host.rel), readPluginFile(t, host.rel)})
	}
	sources = append(sources, source{"codex", "", "specrune-research.toml", readPluginFile(t, "codex/agents/specrune-research.toml")})
	if len(sources) != 5 {
		t.Fatalf("五平台应各有 research 模板，实得 %d 份", len(sources))
	}

	// URL 示例行与 req:sessions-memory#session-record-authoritative 指引：主代理照模板派调查员，模板缺了 URL 形态，
	// 外部仓库调研就只会落相对路径卡（doctor 全报悬空，req:sessions-memory#session-record-authoritative 落空）。
	// 精确到整行的等值匹配：Contains 遇「8 空格缩进包含 6 空格锚」这类
	// 子串形态毫无防御（quality-guidelines「锁形态必须精确等值」），而
	// 缩进错了 YAML 就错位，调查员照抄出的是坏卡。
	const urlEntry = "      - path: https://github.com/<org>/<repo>/blob/<rev>/<path>"
	for _, s := range sources {
		if !slices.Contains(strings.Split(s.body, "\n"), urlEntry) {
			t.Errorf("%s 源的模板缺 req:sessions-memory#session-record-authoritative URL 示例行 %q", s.id, urlEntry)
		}
		if !strings.Contains(s.body, "http(s)://") || !strings.Contains(s.body, "req:sessions-memory#session-record-authoritative") {
			t.Errorf("%s 源的模板缺 req:sessions-memory#session-record-authoritative 指引（应同时含 http(s):// 与 req:sessions-memory#session-record-authoritative）", s.id)
		}
	}

	// Each installed role must distinguish delivered navigation from bodies.
	for _, s := range sources {
		for _, required := range []string{"## Progressive disclosure", "kind: navigation", "not preloaded", "sources the conclusions actually use"} {
			if !strings.Contains(s.body, required) {
				t.Errorf("%s missing navigation protocol %q", s.id, required)
			}
		}
		if (s.id == "cc" || s.id == "oc") && !strings.Contains(s.body, "specrune context compile --role research") {
			t.Errorf("%s has no host-supplied research block and must teach navigation self-fetch", s.id)
		}
	}

	// 五份源的 Evidence card 节同构：防「改一份漏其它宿主」。
	want := evidenceCardSection(sources[0].body)
	if want == "" {
		t.Fatal("cc 源缺 Evidence card 节，同构基准不存在")
	}
	for _, s := range sources[1:] {
		if got := evidenceCardSection(s.body); got != want {
			t.Errorf("%s 源的 Evidence card 节与 cc 不同构：\n got: %q\nwant: %q", s.id, got, want)
		}
	}

	// 安装副本与源逐字节一致：源改了、init 没跑，用户拿到的还是旧模板。
	// 安装位不存在的仓库（如上游不收录该平台的安装副本）跳过——「存在
	// 才锁」：锁的是「副本落后于源」，不是「仓库必须有哪些目录」。
	for _, s := range sources {
		if s.dir == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(s.dir), s.name))
		if os.IsNotExist(err) {
			t.Logf("%s 安装位（%s/%s）本仓不存在，跳过副本一致性", s.id, s.dir, s.name)
			continue
		}
		if err != nil {
			t.Fatalf("读 %s 安装副本失败: %v", s.id, err)
		}
		if string(raw) != s.body {
			t.Errorf("%s 安装副本（%s/%s）与嵌入源不一致，跑 specrune init --force 刷新", s.id, s.dir, s.name)
		}
	}
}

func TestCodexResearchTaskReportContract(t *testing.T) {
	body := readPluginFile(t, "codex/agents/specrune-research.toml")
	if body == "" {
		t.Fatal("Codex research 模板缺失")
	}
	for _, line := range []string{
		"When the Hook's Active task or the parent's explicit path confirms a task:",
		"`<task-dir>/research/<slug>.md`",
		"If no task can be confirmed but the delegated question is self-contained",
		"Do not infer the parent's task from your child session's `specrune task current`",
		"do not repeat coordinator dispatch steps or spawn another agent",
	} {
		if !strings.Contains(body, line) {
			t.Errorf("Codex research 模板缺少任务报告/身份边界: %q", line)
		}
	}
	if strings.Contains(body, "Do not edit files") {
		t.Error("Codex research 不得保留禁止写报告的全局指令")
	}
}

func TestCodexResearchStrictDispatchContract(t *testing.T) {
	body := readPluginFile(t, "codex/agents/specrune-research.toml")
	for _, required := range []string{
		"expected task path for a strict Codex dispatch",
		"compare its resolved task directory with the Hook's Active task",
		"stop task-dependent work before reading task artifacts or writing a report",
		"never let an explicit path override a different Hook task",
		"Do not change a session binding or use the parent's context key",
	} {
		if !strings.Contains(body, required) {
			t.Errorf("Codex research 缺少同任务核对契约: %s", required)
		}
	}
	if strings.Contains(body, "--dispatch <dispatch>") || strings.Contains(body, "verified explicit task takes precedence") {
		t.Error("不得保留跨任务交接或显式任务覆盖 Hook 的规则")
	}
	var skill string
	for _, s := range assets.Skills() {
		if s.Name == "specrune-brainstorm" && s.Rel == "SKILL.md" {
			skill = s.Content
		}
	}
	// SKILL.md 只留指针：Codex 专属规则进 reference，其它平台不为它付 token。
	for _, required := range []string{
		"On a Codex host, read",
		"references/codex-dispatch.md",
	} {
		if !strings.Contains(skill, required) {
			t.Errorf("Codex 协调指引缺少派发 reference 指针: %s", required)
		}
	}
	for _, forbidden := range []string{"dispatch <slug> --codex", "binds **and activates**"} {
		if strings.Contains(skill, forbidden) {
			t.Errorf("Codex 专属规则必须在 references/codex-dispatch.md，不得留在 SKILL.md: %q", forbidden)
		}
	}
	ref := skillReference(t, "specrune-brainstorm", "references/codex-dispatch.md")
	for _, required := range []string{
		"`specrune dispatch <slug> --codex [--task <ref>]`",
		"Launch the research agent only after dispatch succeeds",
		"confirmed",
		"expected task path",
		"Do not rebind the parent session before the child's startup check",
		"may advance a planning or",
	} {
		if !strings.Contains(ref, required) {
			t.Errorf("Codex 派发 reference 缺少同任务派发规则: %s", required)
		}
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".agents", "skills", "specrune-brainstorm", "SKILL.md"))
	if err != nil || string(raw) != skill {
		t.Fatalf("brainstorm 安装副本与嵌入源不一致: %v", err)
	}
}

// TestSubagentTemplatesLoadRoleSkill 守护五平台 implement / check 模板在行动前
// 点名加载各自角色技能（req:subagents#subagent-skill-loading）。模板里的
// "Your context has copies" 只在 curated context 完整时成立；技能必须由子代理
// 主动加载，不能靠父会话继承。
func TestSubagentTemplatesLoadRoleSkill(t *testing.T) {
	roles := []struct {
		name  string
		skill string
		paths []string
	}{
		{
			name:  "implement",
			skill: "specrune-before-dev",
			paths: []string{
				"pi/agents/specrune-implement.md",
				"opencode/agents/specrune-implement.md",
				"claude/agents/specrune-implement.md",
				"dsh/agents/specrune-implement.md",
				"codex/agents/specrune-implement.toml",
			},
		},
		{
			name:  "check",
			skill: "specrune-review",
			paths: []string{
				"pi/agents/specrune-check.md",
				"opencode/agents/specrune-check.md",
				"claude/agents/specrune-check.md",
				"dsh/agents/specrune-check.md",
				"codex/agents/specrune-check.toml",
			},
		},
	}
	for _, role := range roles {
		for _, path := range role.paths {
			body := readPluginFile(t, path)
			for _, want := range []string{role.skill, ".agents/skills/", "skill unavailable", "named in your dispatch prompt"} {
				if !strings.Contains(body, want) {
					t.Errorf("%s 缺 %q——%s 子代理没有主动加载 %s", path, want, role.name, role.skill)
				}
			}
		}
	}
}

// TestReviewSkillSupportsCheckSubagent 锁 review 技能的 description 与 check
// 子代理边界（req:subagents#subagent-skill-loading）。旧描述 "main session only"
// 会让 check 子代理回避加载。
func TestReviewSkillSupportsCheckSubagent(t *testing.T) {
	body := readPluginFile(t, "claude/skills/specrune-review/SKILL.md")
	desc := ""
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "description:") {
			desc = line
			break
		}
	}
	if desc == "" {
		t.Fatal("specrune-review 缺 description——宿主无法发现技能")
	}
	if strings.Contains(desc, "main session only") {
		t.Errorf("specrune-review description 仍排除 check 子代理: %q", desc)
	}
	for _, want := range []string{"specrune-check", "sub-agent"} {
		if !strings.Contains(desc, want) {
			t.Errorf("specrune-review description 缺 %q，check 子代理不会主动加载: %q", want, desc)
		}
	}
	for _, want := range []string{
		"## Sub-agent boundaries",
		"If you are the dispatched `specrune-check` sub-agent",
		"Do not create, start, finish, or archive tasks; do not commit.",
		"For design or judgment calls, report the evidence and stop.",
		"## Dispatch note",
		"pass `skills` to `specrune_subagent`",
		"## Review rounds and the ledger",
		"review.md",
		"fresh check",
		"no new blocker/major",
		"permitted write is `review.md`",
		"Candidate: green|red",
		"final `Verdict`",
		"specrune task finish",
		"never declares the task green or finished",
		"3 review rounds",
		"does not close findings",
		"open",
		"fixed",
		"verified",
		"rejected",
		"deferred",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("specrune-review 缺 check 子代理边界 %q", want)
		}
	}
	for _, stale := range []string{"never declare green after editing files", "The round edited no files"} {
		if strings.Contains(body, stale) {
			t.Errorf("specrune-review 仍保留旧的无豁免文案 %q", stale)
		}
	}
}

// TestCheckAgentsCarryReviewLoopContract 锁五宿主 check agent 的账本/轮次边界
// （req:subagents#check-review-round-boundary）。
//
// 技能是权威，agent 模板只加角色边界；但模板若只说「fix what it finds」，
// 子代理仍会返回一份没有账本的报告，主会话无从判断旧 finding 是否真的被验证。
func TestCheckAgentsCarryReviewLoopContract(t *testing.T) {
	sources := []string{
		"pi/agents/specrune-check.md",
		"opencode/agents/specrune-check.md",
		"claude/agents/specrune-check.md",
		"dsh/agents/specrune-check.md",
		"codex/agents/specrune-check.toml",
	}
	want := []string{
		"review.md", "fresh check", "open", "fixed",
		"green", "cannot be a green candidate", "do not dispatch another agent",
		"only permitted write", "candidate: green|red",
		"never record the final verdict", "never declare the task green or finished",
		"never run specrune task finish", "main session owns that call",
	}
	check := func(label, body string) {
		t.Helper()
		normalize := func(s string) string {
			return strings.ReplaceAll(normWS(strings.ToLower(s)), "`", "")
		}
		for _, needle := range want {
			if !strings.Contains(normalize(body), normalize(needle)) {
				t.Errorf("%s 缺 review 轮次契约 %q", label, needle)
			}
		}
		for _, stale := range []string{"do not declare green after editing", "edited files cannot be green"} {
			if strings.Contains(normalize(body), normalize(stale)) {
				t.Errorf("%s 仍保留旧的无豁免/弱判绿文案 %q", label, stale)
			}
		}
	}
	for _, path := range sources {
		check(path, readPluginFile(t, path))
	}
	// 安装副本也锁：只改源不重装时，用户拿到的还是旧的单轮边界。
	// 与源的逐字节一致由 TestAgentInstallCopiesMatchPluginSources 覆盖。
	root := filepath.Join("..", "..", "..")
	for _, path := range []string{
		".opencode/agents/specrune-check.md",
		".pi/agents/specrune-check.md",
		".codex/agents/specrune_check.toml",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("读安装副本 %s 失败: %v", path, err)
		}
		check(path, string(raw))
	}
	// Codex 默认只报告，不得因新增账本段落就默认放开设编辑门。
	codex := readPluginFile(t, "codex/agents/specrune-check.toml")
	for _, must := range []string{
		"reports by default",
		"return the ledger content to the parent",
		"edit no files unless the parent explicitly asks",
	} {
		if !strings.Contains(codex, must) {
			t.Errorf("Codex check 模板缺只报告默认边界 %q", must)
		}
	}
}

// TestBeforeDevSkillSupportsImplementSubagent 锁 before-dev 的 implement
// 子代理边界，避免子代理用 task current 猜父任务。
func TestBeforeDevSkillSupportsImplementSubagent(t *testing.T) {
	body := readPluginFile(t, "claude/skills/specrune-before-dev/SKILL.md")
	for _, want := range []string{
		"## Sub-agent boundaries",
		"If you are the dispatched `specrune-implement` sub-agent",
		"Do not run `task current` to discover the parent task",
		"do not commit",
		"## Dispatch note",
		"named in your dispatch prompt",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("specrune-before-dev 缺 implement 子代理边界 %q", want)
		}
	}
}

// TestSkillCopiesMatchClaudePlugin 锁嵌入源与 Claude 插件副本逐字节一致；
// 现有 TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 只锁 .agents。
func TestSkillCopiesMatchClaudePlugin(t *testing.T) {
	for _, name := range []string{"specrune-review", "specrune-before-dev"} {
		var embedded string
		for _, s := range assets.Skills() {
			if s.Name == name && s.Rel == "SKILL.md" {
				embedded = s.Content
				break
			}
		}
		if embedded == "" {
			t.Fatalf("嵌入源缺 %s/SKILL.md", name)
		}
		if got := readPluginFile(t, "claude/skills/"+name+"/SKILL.md"); got != embedded {
			t.Errorf("%s 的 Claude 插件副本与嵌入源不一致", name)
		}
	}
}

// TestSubagentDispatchInjectsRoleSkill 锁派发路径的兜底注入：即使安装模板
// 落后或被用户改过，Pi/OpenCode/DSH 的派发侧仍带角色技能名与不可用兜底。
// 断言必须落在调用点——只查指令文案是否存在的话，删掉整行注入仍然全绿
// （req:backend/testing-guidelines#assertion-choice）。
// Codex 的对应行为由 TestCodexSubagentContextCarriesRoleSkill 覆盖。
func TestSubagentDispatchInjectsRoleSkill(t *testing.T) {
	for _, tc := range []struct {
		path     string
		callSite []string
	}{
		{
			path: "pi/src/extension.ts",
			callSite: []string{
				"const skillInstruction = roleSkillInstruction(role, normalizeSkillNames(input?.skills));",
				"`${SKILL_SENTINEL}\\n${skillInstruction}",
				"dispatchPrompt,\n        description,",
			},
		},
		{
			path: "opencode/src/plugin.ts",
			callSite: []string{
				"ev.system.push({ type: \"text\", text: `${INJECTION_SENTINEL}\\n${SUBAGENT_SKILL_INSTRUCTION}` });",
			},
		},
		{
			path: "dsh/plugin.js",
			callSite: []string{
				"request = prefixPromptWithRole(request, role);",
				"const prelude = [roleSkillInstruction(role), readAgentBody(role)].filter(Boolean).join(\"\\n\\n\");",
			},
		},
	} {
		body := readPluginFile(t, tc.path)
		for _, want := range []string{"specrune-before-dev", "specrune-review", ".agents/skills/", "skill unavailable", "named in your dispatch prompt"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s 缺派发时技能兜底 %q", tc.path, want)
			}
		}
		for _, want := range tc.callSite {
			if !strings.Contains(body, want) {
				t.Errorf("%s 缺技能兜底的调用点 %q——指令文案在、注入没接上", tc.path, want)
			}
		}
	}
}

// TestPiSubagentAcceptsExtraSkills 锁 Pi 派发工具把主会话技能显式交接给子代理
// （req:injection-chain#subagent-skill-loading）：参数声明、名字校验与进 prompt
// 的调用点三层都要在，缺任何一层都只是「文档里写了」。
func TestPiSubagentAcceptsExtraSkills(t *testing.T) {
	body := readPluginFile(t, "pi/src/extension.ts")
	for _, want := range []string{
		"skills?: string[]",
		"/^[A-Za-z0-9][A-Za-z0-9._-]*$/",
		"Optional skill names the sub-agent should load",
		"named in your dispatch prompt",
		"Pass skills for any main-session skill",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Pi specrune_subagent 缺额外技能交接 %q", want)
		}
	}
}

// TestAgentInstallCopiesMatchPluginSources 锁仓库内安装副本与插件源一致。
func TestAgentInstallCopiesMatchPluginSources(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	pairs := [][2]string{
		{".pi/agents/specrune-implement.md", "pi/agents/specrune-implement.md"},
		{".pi/agents/specrune-check.md", "pi/agents/specrune-check.md"},
		{".pi/extensions/specrune/index.ts", "pi/src/extension.ts"},
		{".opencode/agents/specrune-implement.md", "opencode/agents/specrune-implement.md"},
		{".opencode/agents/specrune-check.md", "opencode/agents/specrune-check.md"},
		{".opencode/plugins/specrune.ts", "opencode/src/plugin.ts"},
		{".codex/agents/specrune_implement.toml", "codex/agents/specrune-implement.toml"},
		{".codex/agents/specrune_check.toml", "codex/agents/specrune-check.toml"},
	}
	for _, pair := range pairs {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pair[0])))
		if err != nil {
			t.Fatalf("读安装副本 %s 失败: %v", pair[0], err)
		}
		if string(raw) != readPluginFile(t, pair[1]) {
			t.Errorf("%s 与插件源 %s 不一致", pair[0], pair[1])
		}
	}
}
