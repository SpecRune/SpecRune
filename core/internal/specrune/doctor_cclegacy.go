package specrune

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/ccplatform"
)

// doctor_cclegacy.go 是 Claude Code 版的项目级旧装配检测。
//
// 为什么需要它：Claude Code 同时加载全局（`~/.claude/`）与项目级
// （`.claude/`）配置，同一个适配两处都在会重复挂 hook、每轮注入两次。
// 全局安装器不能替用户跨仓库删文件，清理只能由项目内的 doctor 完成。
//
// 判据与 OpenCode / Pi 相同：**与当前 Go embed 模板的哈希比较**。迁移期
// embed 仍是旧 CLI 的模板，因此它天然就是 legacy 基准；P5 删除 embed 后，
// 基准改为插件包自带的 legacy 清单，判据本身不变：一致才删，改过就留。
func doctorLegacyClaude(repoRoot string, fix bool, res *DoctorResult) {
	templates := legacyClaudeTemplates()
	_, removed := doctorLegacyGeneratedFiles(repoRoot, "Claude Code", templates, fix, res)
	if doctorLegacyClaudeSettings(repoRoot, fix, res) {
		removed = true
	}
	if fix && removed {
		pruneLegacyClaudeDirs(repoRoot)
	}
}

// legacyClaudeTemplates 是「本工具写过的项目级 Claude Code 文件」清单。
//
// 只登记路径与文件名都由本工具决定的四类自有落位；`.claude/` 下的其它内容
// 一律不碰——用户自己的代理、命令与技能也住在那儿。settings.json 不进清单：
// 它是混合所有权文件，走键级擦除而不是整文件删除。
func legacyClaudeTemplates() map[string]string {
	out := map[string]string{}
	for _, a := range ccplatform.Agents() {
		out[ccplatform.AgentDir+"/"+a.Name] = a.Content
	}
	for _, c := range assets.Commands() {
		out[ccplatform.CommandDir+"/specrune-"+c.Name+".md"] = ccplatform.CommandFile(c.Name, c.Content)
	}
	for _, s := range assets.Skills() {
		out[ccplatform.SkillsDir+"/"+s.Name+"/"+s.Rel] = s.Content
	}
	return out
}

// doctorLegacyClaudeSettings 报告并（在 fix 时）擦除 `.claude/settings.json`
// 里的本工具 hook 条目与 env 键。
//
// 它不走「整文件哈希」判据：settings 是混合所有权文件，用户往往在里面还有
// 自己的键。只摘本工具条目，其余原样保留；非法 JSON 或结构不可控时不动文件。
//
// 返回是否真的改写了/删除了文件（调用方据此决定要不要清空目录）。
func doctorLegacyClaudeSettings(repoRoot string, fix bool, res *DoctorResult) bool {
	rel := ccplatform.SettingsPath
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	raw, err := os.ReadFile(abs)
	if err != nil {
		if !os.IsNotExist(err) {
			res.Warnings = append(res.Warnings, rel+": 读取失败: "+err.Error())
		}
		return false
	}

	content := string(raw)
	hasHook := claudeSettingsHasOurHook(content)
	if !hasHook && strings.Contains(strings.ReplaceAll(content, "\\", "/"), ccplatform.HookCommand) {
		// JSON 解析失败时上面恒为 false。原文里出现本工具独占的命令，就足以
		// 说明这份坏 JSON 曾由我们写过——否则它会永远隐身，而它偏偏是
		// 「重复加载」最需要告警的一种状态。
		hasHook = true
	}
	if !hasHook {
		return false
	}

	var doc map[string]any
	if json.Unmarshal([]byte(content), &doc) != nil || doc == nil {
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "modified"})
		res.Warnings = append(res.Warnings,
			rel+": 不是合法 JSON，无法自动擦除本工具条目；已保留原文件未改动")
		return false
	}

	if !fix {
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "found"})
		res.Warnings = append(res.Warnings,
			rel+": 仍挂载项目级 Claude Code hook，会与全局安装重复加载（`specrune doctor --fix` 可擦除）")
		return false
	}

	scrubbed := ScrubClaudeSettings(content)
	if scrubbed.FullyEmpty {
		if rerr := os.Remove(abs); rerr != nil {
			res.Warnings = append(res.Warnings, rel+": 删除失败: "+rerr.Error())
			return false
		}
	} else if strings.Contains(scrubbed.Content, ccplatform.HookCommand) {
		// 解析得了 JSON、也有我们的 hook，但擦除器没摘掉命令：多半是 hooks
		// 结构不是可识别的数组形态。不能拿「序列化结果不同」当改动证据——
		// 那只是格式归一化，写回去等于替用户重排了文件却没解决重复加载。
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "modified"})
		res.Warnings = append(res.Warnings,
			rel+": hook 结构不可控，保留原文件（请手工移除 "+ccplatform.HookCommand+"）")
		return false
	} else if werr := WriteFileAtomic(abs, []byte(scrubbed.Content), 0o644); werr != nil {
		res.Warnings = append(res.Warnings, rel+": 写入失败: "+werr.Error())
		return false
	}
	res.Fixed = append(res.Fixed, rel)
	res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "removed"})
	return true
}

// claudeSettingsHasOurHook 判断 settings 里是否带着本工具的 hook 条目。
// 解析失败按「没有」处理：调用方会另判非法 JSON 的原文痕迹。
func claudeSettingsHasOurHook(content string) bool {
	var doc map[string]any
	if json.Unmarshal([]byte(content), &doc) != nil || doc == nil {
		return false
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		return false
	}
	for _, value := range hooks {
		groups, _ := value.([]any)
		if slices.ContainsFunc(groups, hasHookCommand) {
			return true
		}
	}
	return false
}

// pruneLegacyClaudeDirs 删除清理后变空的目录。
//
// 顺序从深到浅：非空目录 os.Remove 会失败，失败即说明那里还有用户内容。
// 技能树有两层以上目录，必须遍历后按长度倒序删，否则父目录先试会被
// 非空的子目录挡住，整个 skills/ 永远消失不了。
func pruneLegacyClaudeDirs(repoRoot string) {
	_ = os.Remove(filepath.Join(repoRoot, filepath.FromSlash(ccplatform.CommandDir)))
	_ = os.Remove(filepath.Join(repoRoot, filepath.FromSlash(ccplatform.AgentDir)))

	skillsAbs := filepath.Join(repoRoot, filepath.FromSlash(ccplatform.SkillsDir))
	var dirs []string
	_ = filepath.WalkDir(skillsAbs, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != skillsAbs {
			dirs = append(dirs, path)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, dir := range dirs {
		_ = os.Remove(dir)
	}
	_ = os.Remove(skillsAbs)
	_ = os.Remove(filepath.Join(repoRoot, filepath.FromSlash(ccplatform.PlatformDir)))
}
