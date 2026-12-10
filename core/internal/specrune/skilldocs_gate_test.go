package specrune

import (
	"path"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// skilldocs_gate_test.go 是 skill 文档的**分发侧**闸门（任务
// 10-19-skill-spec-alignment）：官方 Agent Skills 规范把 description 长度与
// reference 布局列为作者约束，而不是用户仓库的状态，所以它们断言在这里、
// 不进 `specrune doctor`——doctor 报的是「你仓库里的东西坏了」，而 description
// 超长是升级前写进去的、用户自己改不了的错（design.md 备选方案 A）。
//
// 这三条只能证明**结构合规**：description 够短、链接不断、目录不嵌套。它们
// 证明不了「触发是否命中」——那要真模型 eval（本任务 Out of Scope）。别把绿
// 灯读成「触发面已验证」。

// skillDescriptionBudget 是宿主对 description 的硬上限。官方写 1024 characters，
// 这里取字节数：ASCII 下两者等价，非 ASCII 下更保守——多字描述先被拦是可接受的，
// 超限后静默截断或丢弃才是要防的。
const skillDescriptionBudget = 1024

// TestSkillDescriptionsFitHostBudget：每个 SKILL.md 的 description 非空、
// 不超预算、不含 XML 标签形态。
//
// 标签形态只判 `<...>` 这对出现：description 里出现标签会被宿主按 XML 解析，
// 而本仓描述全是自然语言，任何尖括号都是误入。
func TestSkillDescriptionsFitHostBudget(t *testing.T) {
	skills := assets.Skills()
	if len(skills) == 0 {
		t.Fatal("assets.Skills() 为空，闸门失去意义")
	}

	checked := 0
	for _, s := range skills {
		if s.Rel != "SKILL.md" {
			continue
		}
		checked++
		t.Run(s.Name, func(t *testing.T) {
			fm := parseSkillFrontmatter(s.Content)
			if !fm.has {
				t.Fatalf("%s/%s 缺 frontmatter（需要 `---` 包裹且含 description）", s.Name, s.Rel)
			}
			desc := strings.TrimSpace(fm.description)
			if desc == "" {
				t.Fatal("description 为空——宿主无法据此匹配技能")
			}
			if n := len(desc); n > skillDescriptionBudget {
				t.Errorf("description %d 字节，超出宿主上限 %d 字节：把「When to use」里的修饰从句删掉，保留触发词（/ 手势、中文词、NOT for 边界）", n, skillDescriptionBudget)
			}
			if strings.Contains(desc, "<") || strings.Contains(desc, ">") {
				t.Errorf("description 含尖括号（会被当作 XML 标签解析）：%q", desc)
			}
		})
	}
	if checked == 0 {
		t.Fatal("一个 SKILL.md 都没检查到——枚举或锚点失效，闸门必须失败而非跳过")
	}
}

// TestSkillReferencesResolve：SKILL.md 正文里提到的每个 `references/x.md`
// 必须在同一技能的嵌入源里真的存在。
//
// 失效形态是「拆完没落文件」：SKILL.md 指向一个不存在的 reference，读者在
// 该读细节的时候拿到 404，而正文没有别处可查。逐技能判定，避免同名文件在
// 别的技能里存在就蒙混过关。
func TestSkillReferencesResolve(t *testing.T) {
	skills := assets.Skills()

	have := map[string]bool{}
	var skillNames []string
	seen := map[string]bool{}
	for _, s := range skills {
		have[s.Name+"/"+s.Rel] = true
		if !seen[s.Name] {
			seen[s.Name] = true
			skillNames = append(skillNames, s.Name)
		}
	}

	checked := 0
	for _, name := range skillNames {
		body := skillBody(t, skills, name)
		if body == "" {
			continue
		}
		for _, ref := range referencedDocs(body) {
			checked++
			if !have[name+"/"+ref] {
				t.Errorf("%s/SKILL.md 引用 %s，但嵌入源里没有 %s/%s（拆完没落文件？）", name, ref, name, ref)
			}
		}
	}
	if checked == 0 {
		t.Log("没有任何 SKILL.md 引用 references/——新增引用时闸门仍未覆盖，检查解析是否失效")
	}
}

// TestSkillReferencesStayOneLevelDeep：`references/` 只允许一层。
//
// 官方「Keep references one level deep from SKILL.md」的理由是可发现性：深一层
// 目录里的文件，SKILL.md 既不直接点名、读到的概率就趋近于零。判据取文件系统
// 事实（references/ 之后的段数），与链接写法无关；技能附带的其他资产（如
// board 的 `assets/`）不在此闸门语义内，只约束 references/ 本身。
func TestSkillReferencesStayOneLevelDeep(t *testing.T) {
	for _, s := range assets.Skills() {
		parts := strings.Split(s.Rel, "/")
		if len(parts) < 2 || parts[0] != "references" {
			continue
		}
		if len(parts) > 2 {
			t.Errorf("%s 的 %s 深了一层以上：references 只允许一层（references/<name>.md）", s.Name, s.Rel)
		}
	}
}

// skillBodyLineBudget 是 SKILL.md 正文（不含 frontmatter）的行数上限。官方
// Agent Skills 把 progressive disclosure 的目标定在 500 行；超过就该拆到 references/。
const skillBodyLineBudget = 500

// TestSkillBodyStaysWithinLineBudget：正文短才能被完整注阅；超限就拆，
// 而不是靠删注释凑数。
func TestSkillBodyStaysWithinLineBudget(t *testing.T) {
	checked := 0
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		checked++
		body := strings.Count(stripFrontmatter(s.Content), "\n")
		if body > skillBodyLineBudget {
			t.Errorf("%s/SKILL.md 正文 %d 行，超出 %d：细节拆到 references/，正文留路由与判据", s.Name, body, skillBodyLineBudget)
		}
	}
	if checked == 0 {
		t.Fatal("一个 SKILL.md 都没检查到——闸门必须失败而非跳过")
	}
}

// projectGateLine 是所有技能共用的项目闸门行。
const projectGateLine = "**Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`"

// projectGateExempt 是不带项目闸门的技能及其理由：它们的职责恰好在 `.specrune/`
// 不存在（setup 负责建它，next 负责路由到 setup）或刚被禁用时。
var projectGateExempt = map[string]string{
	"specrune-setup": "负责创建 .specrune/，闸门会自相矛盾",
	"specrune-next":  "无 .specrune/ 时要路由到 setup，而不是静默停下",
}

// TestSkillsCarryProjectGate：技能会被复制到不归 SpecRune 管的项目里，
// 每份 SKILL.md 必须自带「什么时候整个跳过」这一行，而不是只在文档里说一次。
func TestSkillsCarryProjectGate(t *testing.T) {
	checked := 0
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		checked++
		if _, exempt := projectGateExempt[s.Name]; exempt {
			continue
		}
		if !strings.Contains(s.Content, projectGateLine) {
			t.Errorf("%s/SKILL.md 缺项目闸门行：%q", s.Name, projectGateLine)
		}
	}
	if checked == 0 {
		t.Fatal("一个 SKILL.md 都没检查到——闸门必须失败而非跳过")
	}
	// 豁免表不得留下已删除的陈旧条目。
	for name := range projectGateExempt {
		found := false
		for _, s := range assets.Skills() {
			if s.Name == name && s.Rel == "SKILL.md" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("豁免表里的 %q 已不存在，删掉这条豁免", name)
		}
	}
}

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

// 被拆出来的路径统一是 ASCII 且不含空白，故按分隔符切词再判定即可，不必引
// 正则：`[references/foo.md](references/foo.md)` 里的两处会归并成一条。
func referencedDocs(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, field := range strings.FieldsFunc(body, func(r rune) bool {
		switch r {
		case '(', ')', '[', ']', '`', '"', '\'', ',', ';', ':', '<', '>', '\n', '\r', '\t', ' ':
			return true
		}
		return false
	}) {
		if !strings.HasPrefix(field, "references/") || !strings.HasSuffix(field, ".md") {
			continue
		}
		if seen[field] {
			continue
		}
		seen[field] = true
		out = append(out, path.Clean(field))
	}
	return out
}
