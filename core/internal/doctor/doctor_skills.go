package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"specrune/internal/install"
	"specrune/internal/install/assets"
)

// doctor_skills.go 是 doctor 的「安装物」校验组（req:codex-host#codex-scope-assets 之外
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

// doctorInstalledSkills 校验技能安装物：项目 / 全局两个 scope 的共享根
// frontmatter、清单文件完整性、额外落点的链接/副本状态，以及同一技能多处安装。
//
// 没有清单、也没有项目 .agents/skills 时静默跳过：非 SpecRune 管辖面不制造噪音。
func doctorInstalledSkills(repoRoot string, res *DoctorResult) {
	projectSkillsDir := filepath.Join(repoRoot, filepath.FromSlash(install.SharedSkillDir))
	doctorSkillFrontmatters(projectSkillsDir, install.SharedSkillDir, res)

	projectManifestPath := install.ProjectSkillsManifestPath(repoRoot)
	projectManifest, projectOK, projectErr := install.LoadSkillsManifest(projectManifestPath)
	if projectErr != nil {
		res.Errors = append(res.Errors, fmt.Sprintf("%s: 读取失败: %v", manifestDisplayPath(repoRoot, projectManifestPath), projectErr))
	} else if projectOK {
		if len(projectManifest.Files) > 0 {
			res.SkillsScopes = append(res.SkillsScopes, install.SkillsScopeProject)
		}
		doctorSkillsManifest(repoRoot, projectManifest, install.SharedSkillDir, res)
	}

	managedGlobalRoots := map[string]bool{}
	for _, adapter := range install.SkillsAdapters {
		globalRoot, gerr := install.SkillsGlobalRootForAdapter(adapter)
		if gerr != nil {
			continue
		}
		globalManifestPath := filepath.Join(globalRoot, install.GlobalSkillsManifestName)
		manifest, ok, merr := install.LoadSkillsManifest(globalManifestPath)
		if merr != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 读取失败: %v", manifestDisplayPath(repoRoot, globalManifestPath), merr))
		} else if ok {
			managedGlobalRoots[filepath.Clean(globalRoot)] = true
			if len(manifest.Files) > 0 {
				res.SkillsScopes = append(res.SkillsScopes, install.SkillsScopeGlobal)
			}
			doctorSkillsManifest(globalRoot, manifest, "", res)
			auth := skillFrontmatterAuthorities()
			globalPrefix := skillRelPrefix(globalRoot)
			for _, name := range install.ManifestSkillNames(manifest, "") {
				doctorSkillFrontmatter(globalRoot, globalPrefix, name, auth, res)
			}
		}
	}

	res.Warnings = append(res.Warnings, install.DuplicateSkillsWarning(repoRoot)...)
	doctorPrivateSkillRoots(projectManifest, managedGlobalRoots, res)
	doctorLegacyBootstrapCopies(repoRoot, res)
}

// doctorLegacyBootstrapCopies 报告旧技能副本 specrune-spec-bootstrap。
//
// 旧版 init 会把它写进项目 `.pi/skills`；技能已更名为
// specrune-setup。update 的 rename-dir 迁移会清理未改动的副本（目标已存在时只删
// 源），改过的保留并报告；同名目录可能是用户自己保留的定制副本，doctor 只告警。
func doctorLegacyBootstrapCopies(repoRoot string, res *DoctorResult) {
	roots := []string{
		filepath.Join(repoRoot, ".pi", "skills"),
	}
	for _, root := range roots {
		target := filepath.Join(root, "specrune-spec-bootstrap")
		info, err := install.LstatIfPresent(target)
		if err != nil || info == nil {
			continue
		}
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("%s: 旧技能副本（已更名为 specrune-setup；update 只清理未改动的副本，改过的需确认后手工清理）",
				filepath.ToSlash(target)))
	}
}

// doctorSkillFrontmatters 校验 skillsDir/*/SKILL.md 的宿主发现契约面。
func doctorSkillFrontmatters(skillsDir, relPrefix string, res *DoctorResult) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return
	}
	auth := skillFrontmatterAuthorities()
	prefix := skillRelPrefix(relPrefix)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		doctorSkillFrontmatter(skillsDir, prefix, e.Name(), auth, res)
	}
}

func doctorSkillFrontmatter(skillsDir, prefix, name string, auth map[string]skillFrontmatter, res *DoctorResult) {
	rel := prefix + name + "/SKILL.md"
	raw, rerr := os.ReadFile(filepath.Join(skillsDir, name, "SKILL.md"))
	if rerr != nil {
		res.Errors = append(res.Errors, rel+": 缺失或不可读（宿主按目录发现技能，无 SKILL.md 即整技能不可见）")
		return
	}
	fm := parseSkillFrontmatter(string(raw))
	if !fm.has {
		res.Errors = append(res.Errors, rel+": 缺 frontmatter（需要 `---` 包裹且含 name/description）")
		return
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
	if a, ok := auth[name]; ok {
		if a.name != fm.name || a.description != fm.description {
			res.Warnings = append(res.Warnings, rel+": name/description 与内置权威源漂移（正文可本地定制，两键属宿主发现契约面；如非有意定制，可用 `specrune update` 恢复内置版本，或检查 "+filepath.ToSlash(filepath.Join(prefix, name))+"/SKILL.md 的 name/description）")
		}
	}
}

func skillRelPrefix(relPrefix string) string {
	prefix := strings.TrimSuffix(filepath.ToSlash(relPrefix), "/")
	if prefix != "" {
		prefix += "/"
	}
	return prefix
}

func skillFrontmatterAuthorities() map[string]skillFrontmatter {
	auth := map[string]skillFrontmatter{}
	for _, s := range assets.Skills() {
		if s.Rel == "SKILL.md" {
			auth[s.Name] = parseSkillFrontmatter(s.Content)
		}
	}
	return auth
}

// doctorSkillsManifest 校验一份技能清单的文件与额外落点。
//
// baseDir 是清单相对路径的基准：项目清单相对项目根，全局清单相对共享根。
// relPrefix 用来从清单键里取技能名（项目键带 .agents/skills 前缀）。
func doctorSkillsManifest(baseDir string, manifest *install.SkillsManifest, relPrefix string, res *DoctorResult) {
	for _, f := range manifest.Files {
		if err := install.ValidateManagedRelativePath(f.Path); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", f.Path, err))
			continue
		}
		if relPrefix != "" && !strings.HasPrefix(f.Path, install.SharedSkillDir+"/") {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 技能清单键不在 %s/ 下", f.Path, install.SharedSkillDir))
			continue
		}
		abs := filepath.Join(baseDir, filepath.FromSlash(f.Path))
		info, err := install.LstatIfPresent(abs)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 读取失败: %v", f.Path, err))
			continue
		}
		if info == nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 技能清单里的文件缺失", f.Path))
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 不是普通技能文件（目录或链接）", f.Path))
			continue
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 读取失败: %v", f.Path, rerr))
			continue
		}
		if install.ComputeHash(string(raw)) != f.SHA256 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: 副本哈希漂移（用户改动或版本不一致）", f.Path))
		}
	}

	names := install.ManifestSkillNames(manifest, relPrefix)
	for _, extra := range manifest.Extras {
		for _, name := range names {
			shared := filepath.Join(baseDir, filepath.FromSlash(relPrefix), name)
			target := filepath.Join(extra.Root, name)
			mode, valid, behind, detail := install.InspectSkillInstallWithBaseline(shared, target, install.SkillExtraFilesFor(extra.Files, name))
			if valid {
				continue
			}
			msg := fmt.Sprintf("%s: 额外落点 %s（adapter %s）不可用: %s", target, extra.Root, extra.Adapter, detail)
			if behind {
				// 只是落后不是不可用：技能照常可用，给出刷新出路即可。
				msg = fmt.Sprintf("%s: 额外落点 %s（adapter %s）%s", target, extra.Root, extra.Adapter, detail)
			}
			switch {
			case mode == install.SkillsModeCopy:
				res.Warnings = append(res.Warnings, msg)
			case mode == install.SkillsModeSymlink && strings.Contains(detail, "指向其它"):
				res.Warnings = append(res.Warnings, msg)
			default:
				res.Errors = append(res.Errors, msg)
			}
		}
	}
}

// doctorPrivateSkillRoots 报告宿主私有技能目录里的同名旧副本。
//
// 这些目录不归 CLI 管，只告警、绝不自动删；清单里的额外落点不算私有目录。
func doctorPrivateSkillRoots(projectManifest *install.SkillsManifest, managed map[string]bool, res *DoctorResult) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return
	}
	if projectManifest != nil {
		for _, ex := range projectManifest.Extras {
			managed[filepath.Clean(ex.Root)] = true
		}
	}
	roots := []string{
		filepath.Join(home, ".codex", "skills"),
		filepath.Join(home, ".pi", "agent", "skills"),
		filepath.Join(home, ".config", "opencode", "skills"),
		filepath.Join(home, ".dsh", "skills"),
	}
	// DSH 的实际数据根可由 DSH_HOME 覆盖；doctor 与 skills 子命令用同一来源。
	if dshHome := strings.TrimSpace(os.Getenv("DSH_HOME")); dshHome != "" {
		roots = append(roots, filepath.Join(dshHome, "skills"))
	}
	for _, root := range roots {
		if managed[filepath.Clean(root)] {
			continue
		}
		entries, rerr := os.ReadDir(root)
		if rerr != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || !strings.HasPrefix(e.Name(), "specrune-") {
				continue
			}
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("%s: 宿主私有技能目录里存在 %s 旧副本（不自动删除；确认不再需要后手工清理）",
					filepath.ToSlash(filepath.Join(root, e.Name())), e.Name()))
		}
	}
}

// manifestDisplayPath 把清单路径缩成项目相对路径（项目内）或原样（全局）。
func manifestDisplayPath(repoRoot, manifestPath string) string {
	if rel, err := filepath.Rel(repoRoot, manifestPath); err == nil &&
		rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(manifestPath)
}
