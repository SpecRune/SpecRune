package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune/codexplatform"
)

// doctor_codexlegacy.go 是 Codex 版的项目级旧装配检测。
//
// 为什么需要它：旧版 `specrune init --codex` 会把 hooks 与子代理写进项目
// `.codex/`；安装已迁到 `plugins/codex` 后，旧文件只能由项目内的 doctor
// 清理。判据与 OpenCode / Pi / Claude 相同：**与当前 Go embed 模板的哈希
// 比较**——迁移期 embed 仍是旧 CLI 的模板，天然就是 legacy 基准；P5 删除
// embed 后改为插件包自带的 legacy 清单，判据本身不变：一致才删，改过就留。
//
// 两个例外：
//   - 新插件写的是连字符文件名（specrune-implement.toml），旧 CLI 写的是
//     下划线（specrune_implement.toml）。这里只登记旧下划线落位，插件当前
//     安装永远不会被当成 legacy。
//   - hooks.json 是同一个路径，新旧安装都会写。项目已有插件状态文件或连字符
//     agents 时，hooks 归插件所有，doctor 不得擦除，否则 `--fix` 会把刚装好
//     的集成拆掉。
func doctorLegacyCodex(repoRoot string, fix bool, res *DoctorResult) {
	templates := legacyCodexTemplates()
	_, removed := doctorLegacyGeneratedFiles(repoRoot, "Codex", templates, fix, res)
	if !codexPluginManaged(repoRoot) && doctorLegacyCodexHooks(repoRoot, fix, res) {
		removed = true
	}
	if fix && removed {
		pruneLegacyCodexDirs(repoRoot)
	}
}

// legacyCodexTemplates 是旧 CLI 写过的项目级 Codex 自有文件清单。
//
// 路径与文件名都由旧模板决定：`.codex/agents/specrune_*.toml`。`.codex/` 下的
// 其它内容一律不碰——用户自己的子代理也住在那儿。hooks.json 不进清单：它是
// 混合所有权文件，走键级擦除而不是整文件删除。
func legacyCodexTemplates() map[string]string {
	out := map[string]string{}
	for _, a := range codexplatform.Agents() {
		out[codexplatform.AgentDir+"/"+a.Name] = a.Content
	}
	return out
}

// codexPluginManaged 判断项目是否已由 `plugins/codex` 接管。
//
// 状态文件是最强证据；安装器异常退出、状态丢失时，连字符 agents 仍在磁盘上，
// 同样说明 hooks 是插件写的。只看 hooks 内容不行——新旧模板逐字节相同。
func codexPluginManaged(repoRoot string) bool {
	statePath := filepath.Join(repoRoot, DirWorkflow, ".state", "plugins", "codex.json")
	if fileExists(statePath) {
		return true
	}
	entries, err := os.ReadDir(filepath.Join(repoRoot, filepath.FromSlash(codexplatform.AgentDir)))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, "specrune-") && strings.HasSuffix(name, ".toml") {
			return true
		}
	}
	return false
}

// doctorLegacyCodexHooks 报告并（在 fix 时）擦除 `.codex/hooks.json` 里的
// 本工具 hook 组。只摘 `specrune codex-hook` 命令；用户分组、事件与顶层键
// 原样保留；非法 JSON 或结构不可控时不动文件。
//
// 返回是否真的改写了/删除了文件（调用方据此决定要不要清空目录）。
func doctorLegacyCodexHooks(repoRoot string, fix bool, res *DoctorResult) bool {
	rel := codexplatform.HooksPath
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	raw, err := os.ReadFile(abs)
	if err != nil {
		if !os.IsNotExist(err) {
			res.Warnings = append(res.Warnings, rel+": 读取失败: "+err.Error())
		}
		return false
	}

	content := string(raw)
	hasHook := hasSpecRuneCodexHook(raw)
	if !hasHook && strings.Contains(strings.ReplaceAll(content, "\\", "/"), "specrune codex-hook") {
		// JSON 解析失败或结构不可控时上面恒为 false。原文里出现本工具独占
		// 的命令，就足以说明这份坏文件曾由我们写过——否则它会永远隐身，
		// 而它偏偏是「重复加载」最需要告警的一种状态。
		hasHook = true
	}
	if !hasHook {
		return false
	}

	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "modified"})
		res.Warnings = append(res.Warnings,
			rel+": 不是合法 JSON，无法自动擦除本工具条目；已保留原文件未改动")
		return false
	}

	if !fix {
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "found"})
		res.Warnings = append(res.Warnings,
			rel+": 仍挂载项目级旧 Codex hook（`specrune doctor --fix` 可擦除）")
		return false
	}

	scrubbed := ScrubCodexHooks(content)
	if scrubbed.FullyEmpty {
		if rerr := os.Remove(abs); rerr != nil {
			res.Warnings = append(res.Warnings, rel+": 删除失败: "+rerr.Error())
			return false
		}
	} else if strings.Contains(scrubbed.Content, "specrune codex-hook") ||
		scrubbed.Content == content {
		// 解析得了 JSON、也有我们的 hook，但擦除器没摘掉命令：多半是 hooks
		// 结构不是可识别的数组形态。不能拿「序列化结果不同」当改动证据——
		// 那只是格式归一化，写回去等于替用户重排了文件却没解决重复加载。
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "modified"})
		res.Warnings = append(res.Warnings,
			rel+": hook 结构不可控，保留原文件（请手工移除 specrune codex-hook）")
		return false
	} else if werr := WriteFileAtomic(abs, []byte(scrubbed.Content), 0o644); werr != nil {
		res.Warnings = append(res.Warnings, rel+": 写入失败: "+werr.Error())
		return false
	}
	res.Fixed = append(res.Fixed, rel)
	res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "removed"})
	return true
}

// pruneLegacyCodexDirs 删除清理后变空的目录。非空目录 os.Remove 会失败，
// 失败即说明那里还有用户内容或新插件的连字符 agents。
func pruneLegacyCodexDirs(repoRoot string) {
	for _, rel := range []string{
		codexplatform.AgentDir,
		codexplatform.PlatformDir,
	} {
		_ = os.Remove(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	}
}
