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
	"specrune/internal/specrune/ccplatform"
	"specrune/internal/specrune/codexplatform"
	"specrune/internal/specrune/dshplatform"
	"specrune/internal/specrune/ocplatform"
	"specrune/internal/specrune/piplatform"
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
	const name = "specrune-research.md"
	type source struct {
		id, dir, name, body string
	}
	sources := []source{}
	for _, a := range ccplatform.Agents() {
		if a.Name == name {
			sources = append(sources, source{"cc", ccplatform.AgentDir, a.Name, a.Content})
		}
	}
	for _, a := range ocplatform.Agents() {
		if a.Name == name {
			sources = append(sources, source{"oc", ocplatform.AgentDir, a.Name, a.Content})
		}
	}
	for _, a := range piplatform.Agents() {
		if a.Name == name {
			sources = append(sources, source{"pi", piplatform.AgentDir, a.Name, a.Content})
		}
	}
	for _, a := range dshplatform.Agents() {
		if a.Name == name {
			// DSH 的安装位置在机器级目录，不从本仓测试读取安装副本。
			sources = append(sources, source{"dsh", "", a.Name, a.Content})
		}
	}
	for _, a := range codexplatform.Agents() {
		if a.Name == "specrune_research.toml" {
			sources = append(sources, source{"codex", codexplatform.AgentDir, a.Name, a.Content})
		}
	}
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
	var body string
	for _, a := range codexplatform.Agents() {
		if a.Name == "specrune_research.toml" {
			body = a.Content
		}
	}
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
	var body string
	for _, a := range codexplatform.Agents() {
		if a.Name == "specrune_research.toml" {
			body = a.Content
		}
	}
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
