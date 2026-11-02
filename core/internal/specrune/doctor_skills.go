package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"specrune/internal/specrune/assets"
)

// doctor_skills.go 是 doctor 的「安装物」校验组（req:subagents#codex-host-integration 之外
// 新增车道，任务 10-16-doctor-installed-artifacts）：把宿主静默丢弃类缺陷从
// 运行期发现提前到一跑即知。范本是 2026-10-15 实录——`.agents/skills/` 里
// SKILL.md 的 description 含未加引号 `": "`，DSH 宿主极简 YAML 解析整个丢弃
// 该技能，无日志无报错，目录就是不出现。
//
// 与 research 车道同原则：--fix 只报不修（内容性错误是人的判断）。

// skillNamePattern 是宿主发现面允许的技能名（目录名 / frontmatter name）。
var skillNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// skillFrontmatter 是 SKILL.md 头部里 doctor 关心的两个键。解析刻意手写、
// 行级 `key: value` 拆分——复现宿主（dsh-skill-filesystem parseFrontmatter）
// 的极简解析行为，不引 go-yaml：宿主不用它，我们通过≠宿主能读，引了反而
// 制造「校验通过、宿主仍丢弃」的假阴性。
type skillFrontmatter struct {
	has         bool
	name        string
	description string
}

// parseSkillFrontmatter 按宿主行为解析：首个 `---` 到闭合 `---` 之间，逐行按
// 第一个 `:` 拆 key/value。键集外的行忽略。
func parseSkillFrontmatter(content string) skillFrontmatter {
	var fm skillFrontmatter
	content = strings.TrimPrefix(content, "\uFEFF")
	if !strings.HasPrefix(content, "---\n") && !strings.HasPrefix(content, "---\r\n") {
		return fm
	}
	body := strings.TrimPrefix(strings.TrimPrefix(content, "---\n"), "---\r\n")
	lines := strings.Split(body, "\n")
	end := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return fm // 未闭合：按无 frontmatter 处理，由缺键错误兜住
	}
	fm.has = true
	for _, ln := range lines[:end] {
		before, after, ok := strings.Cut(ln, ":")
		if !ok {
			continue
		}
		key := strings.TrimSpace(before)
		val := strings.TrimSpace(after)
		switch key {
		case "name":
			fm.name = val
		case "description":
			fm.description = val
		}
	}
	return fm
}

// unquotedColonTrap 判定 description 值是否踩宿主的冒号陷阱：值内再出现
// `": "` 会破坏宿主的行级 key:value 映射 → 整个技能被静默丢弃。值以引号
// 起头（`"` / `'`）视为已包裹，不算陷阱——宿主按带引号标量读出完整值。
func unquotedColonTrap(description string) bool {
	if !strings.Contains(description, ": ") {
		return false
	}
	return !strings.HasPrefix(description, `"`) && !strings.HasPrefix(description, `'`)
}

// doctorInstalledSkills 校验项目内 `.agents/skills/*/SKILL.md`。目录不存在时
// 静默跳过：`.agents` 可能早于本工具存在，也可能是 `none` 平台初始化的
// 合法空缺——非 SpecRune 管辖面不制造噪音。
func doctorInstalledSkills(repoRoot string, res *DoctorResult) {
	skillsDir := filepath.Join(repoRoot, filepath.FromSlash(SharedSkillDir))
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return
	}
	// 权威源：内嵌共享资产。漂移只比 name/description 两行（宿主发现契约面，
	// 进目录 catalog）；正文差异是合法本地定制，不报。
	auth := map[string]skillFrontmatter{}
	for _, s := range assets.Skills() {
		if s.Rel == "SKILL.md" {
			auth[s.Name] = parseSkillFrontmatter(s.Content)
		}
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		rel := SharedSkillDir + "/" + e.Name() + "/SKILL.md"
		raw, rerr := os.ReadFile(filepath.Join(skillsDir, e.Name(), "SKILL.md"))
		if rerr != nil {
			res.Errors = append(res.Errors, rel+": 缺失或不可读（宿主按目录发现技能，无 SKILL.md 即整技能不可见）")
			continue
		}
		fm := parseSkillFrontmatter(string(raw))
		if !fm.has {
			res.Errors = append(res.Errors, rel+": 缺 frontmatter（需要 `---` 包裹且含 name/description）")
			continue
		}
		if !skillNamePattern.MatchString(fm.name) {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: name %q 不匹配 ^[a-z0-9]+(?:-[a-z0-9]+)*$", rel, fm.name))
		}
		if strings.TrimSpace(fm.description) == "" {
			res.Errors = append(res.Errors, rel+": description 缺失或为空")
		}
		if unquotedColonTrap(fm.description) {
			res.Errors = append(res.Errors, rel+": description 含未加引号的 \": \"——宿主极简解析会静默丢弃整个技能；改写措辞避开冒号，或给整个值加引号（description: \"…: …\"）")
		}
		if a, ok := auth[e.Name()]; ok {
			if a.name != fm.name || a.description != fm.description {
				res.Warnings = append(res.Warnings, rel+": name/description 与共享资产权威源漂移（正文可本地定制，两键属宿主发现契约面；如非有意定制可从 "+SharedSkillDir+"/"+e.Name()+"/ 对照 core/internal/specrune/assets/skills/"+e.Name()+"/SKILL.md 校正）")
			}
		}
	}
}
