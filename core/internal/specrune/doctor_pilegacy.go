package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/piplatform"
)

// doctor_pilegacy.go 是 Pi 版的项目级旧装配检测。
//
// 为什么需要它：Pi 同时加载全局（`~/.pi/agent/`）与项目级（`.pi/`）扩展，
// 同一个扩展两处都在会重复挂 hook、每轮注入两次。全局安装器不能替用户跨仓库
// 删文件，清理只能由项目内的 doctor 完成。
//
// 判据与 OpenCode 相同：**与当前 Go embed 模板的哈希比较**。P2 阶段 embed 仍是
// 旧 CLI 的模板，因此它天然就是 legacy 基准；P5 删除 embed 后，基准改为插件包
// 自带的 legacy 清单，判据本身不变：一致才删，改过就留。
func doctorLegacyPi(repoRoot string, fix bool, res *DoctorResult) {
	templates := legacyPiTemplates()
	existing, removed := doctorLegacyGeneratedFiles(repoRoot, "Pi", templates, fix, res)

	// prompts 挂载 `./prompts` 是 Pi 的约定俗成名，用户手工挂自己的 prompts
	// 目录完全可能写成同一个值。只有「我方 specrune-*.md 真的在该目录里出现过」
	// 时，这个挂载才算本工具的证据——否则擦除会误删用户的目录挂载。
	promptEvidence := false
	for rel := range existing {
		if strings.HasPrefix(rel, piplatform.CommandDir+"/specrune-") {
			promptEvidence = true
			break
		}
	}
	removed = doctorLegacyPiSettings(repoRoot, fix, promptEvidence, res) || removed
	if fix && removed {
		pruneLegacyPiDirs(repoRoot)
	}
}

// legacyPiTemplates 是「本工具写过的项目级 Pi 文件」清单。
//
// 只登记路径与文件名都由本工具决定的四类自有落位；`.pi/` 下的其它内容一律
// 不碰——用户自己的代理、prompts 与扩展也住在那儿。
//
// 扩展用冻结的 legacy 副本而不是当前 embed：P2 之后新 CLI 不再写项目级扩展，
// 项目里出现的只可能是旧模板；当前扩展已经加入全局 agent 目录回退，拿它当
// 旧哈希基准会让真实旧文件永远判成「被用户改过」。
func legacyPiTemplates() map[string]string {
	out := map[string]string{
		piplatform.ExtensionPath: piplatform.LegacyExtensionSource(),
	}
	for _, a := range piplatform.Agents() {
		out[piplatform.AgentDir+"/"+a.Name] = a.Content
	}
	for _, c := range assets.Commands() {
		out[piplatform.CommandDir+"/specrune-"+c.Name+".md"] = c.Content
	}
	return out
}

// doctorLegacyPiSettings 报告并（在 fix 时）擦除 `.pi/settings.json` 里的本工具挂载。
//
// 它不走「整文件哈希」判据：settings 是混合所有权文件，用户往往在里面还有自己的
// 键。只摘本工具的两条挂载，其余原样保留；非法 JSON 或结构不可控时不动文件。
//
// 返回是否真的改写了文件（调用方据此决定要不要清空目录）。
func doctorLegacyPiSettings(repoRoot string, fix, promptEvidence bool, res *DoctorResult) bool {
	rel := piplatform.SettingsPath
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	raw, err := os.ReadFile(abs)
	if err != nil {
		if !os.IsNotExist(err) {
			res.Warnings = append(res.Warnings, rel+": 读取失败: "+err.Error())
		}
		return false
	}

	hasExtension, hasPrompts := piSettingsMounts(string(raw))
	if !hasExtension && !hasPrompts {
		// JSON 解析失败时上面恒为 false。原文里出现本工具独占的扩展路径，
		// 就足以说明这份坏 JSON 曾由我们写过——否则它会永远隐身，而它偏偏
		// 是「重复加载」最需要告警的一种状态。
		if strings.Contains(strings.ReplaceAll(string(raw), "\\", "/"), strings.TrimPrefix(piplatform.ExtensionMount, "./")) {
			hasExtension = true
		}
	}
	if !hasExtension && !(hasPrompts && promptEvidence) {
		return false
	}

	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "modified"})
		res.Warnings = append(res.Warnings,
			rel+": 不是合法 JSON，无法自动擦除本工具挂载；已保留原文件未改动")
		return false
	}

	if !fix {
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "found"})
		res.Warnings = append(res.Warnings,
			rel+": 仍挂载项目级旧 Pi 扩展，会与全局插件重复加载（`specrune doctor --fix` 可擦除）")
		return false
	}

	// promptEvidence 决定 prompts 挂载的归属：没有本工具的 specrune-*.md 时，
	// `./prompts` 可能是用户自己的目录挂载，擦掉它就是丢配置。
	scrubbed := scrubPiSettings(string(raw), promptEvidence)
	if scrubbed.FullyEmpty {
		if rerr := os.Remove(abs); rerr != nil {
			res.Warnings = append(res.Warnings, rel+": 删除失败: "+rerr.Error())
			return false
		}
	} else if scrubbed.Content == string(raw) {
		// 解析得了 JSON、也有我们的挂载，但擦除器什么都没摘掉：多半是
		// extensions / prompts 不是数组（结构不可控），或挂载写法在擦除清单
		// 之外。保留是唯一安全方向。
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "modified"})
		res.Warnings = append(res.Warnings,
			rel+": 挂载结构不可控，保留原文件（请手工移除 "+piplatform.ExtensionMount+"）")
		return false
	} else if werr := WriteFileAtomic(abs, []byte(scrubbed.Content), 0o644); werr != nil {
		res.Warnings = append(res.Warnings, rel+": 写入失败: "+werr.Error())
		return false
	}
	res.Fixed = append(res.Fixed, rel)
	res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "removed"})
	return true
}

// piSettingsMounts 读出 settings 里是否带着本工具的两条挂载。
// 解析失败按「没有」处理：调用方会在后面单独判非法 JSON。
func piSettingsMounts(content string) (hasExtension, hasPrompts bool) {
	var doc map[string]any
	if json.Unmarshal([]byte(content), &doc) != nil || doc == nil {
		return false, false
	}
	if arr, ok := doc["extensions"].([]any); ok {
		for _, item := range arr {
			if s, isStr := item.(string); isStr && sameExtensionMount(s, piplatform.ExtensionMount) {
				hasExtension = true
				break
			}
		}
	}
	if arr, ok := doc["prompts"].([]any); ok {
		for _, item := range arr {
			if s, isStr := item.(string); isStr && sameExtensionMount(s, PromptsMount) {
				hasPrompts = true
				break
			}
		}
	}
	return hasExtension, hasPrompts
}

// pruneLegacyPiDirs 删除清理后变空的目录。
//
// 顺序从深到浅：非空目录 os.Remove 会失败，失败即说明那里还有用户内容。
// `.pi/` 本身也只在完全空时才消失。
func pruneLegacyPiDirs(repoRoot string) {
	for _, rel := range []string{
		piplatform.CommandDir,
		piplatform.AgentDir,
		".pi/extensions/specrune",
		".pi/extensions",
		".pi",
	} {
		_ = os.Remove(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	}
}
