package specrune

import (
	"os"
	"path/filepath"
	"sort"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/ocplatform"
)

// LegacyPluginFile 是项目级旧宿主文件的一条诊断。
//
// Status 取值：
//   - found    存在但未加 --fix；文件仍会与全局插件重复加载
//   - removed  --fix 已删除（内容与旧模板一致）
//   - modified 内容被用户改过，保留并告警
//
// 它是 doctor --json 的新增字段；旧消费方忽略即可（协议只加不改）。
type LegacyPluginFile struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

// doctorLegacyOpencode 报告并（在 fix 时）清理项目级旧 OpenCode 装配物。
//
// 为什么需要它：OpenCode 同时发现全局与项目级插件，同一个插件两处都在会重复
// 挂 hook。全局安装器不能替用户跨仓库删文件，清理只能由项目内的 doctor 完成。
//
// 判据是**与当前 Go embed 模板的哈希比较**。P1 阶段 embed 仍是旧 CLI 的模板，
// 因此它天然就是 legacy 基准；P5 删除 embed 后，基准改为插件包自带的
// legacy 清单，判据本身不变：一致才删，改过就留。
func doctorLegacyOpencode(repoRoot string, fix bool, res *DoctorResult) {
	templates := legacyOpencodeTemplates()
	_, removed := doctorLegacyGeneratedFiles(repoRoot, "OpenCode", templates, fix, res)
	if removed {
		pruneLegacyOpencodeDirs(repoRoot)
	}
}

// doctorLegacyGeneratedFiles 把一批「本工具写过的项目级自有文件」对照旧模板检查。
//
// 判据与 OpenCode / Pi 共用：内容与旧模板一致才删（--fix），改过或本来就不是
// 我们的文件一律保留并告警。host 只用于告警文案，不参与判定。
//
// 返回检查开始前就存在的相对路径集合（Pi 的 settings.json 判据要据此判断
// 「prompts 挂载」是不是本工具留下的，见 doctorLegacyPiSettings），以及本次是否
// 真的删过文件（调用方据此决定要不要清空目录）。
func doctorLegacyGeneratedFiles(repoRoot, host string, templates map[string]string, fix bool, res *DoctorResult) (map[string]bool, bool) {
	paths := make([]string, 0, len(templates))
	for rel := range templates {
		paths = append(paths, rel)
	}
	sort.Strings(paths)

	existing := make(map[string]bool, len(paths))
	removed := false
	for _, rel := range paths {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			if !os.IsNotExist(err) {
				res.Warnings = append(res.Warnings, rel+": 读取失败: "+err.Error())
			}
			continue
		}
		existing[rel] = true
		if ComputeHash(string(raw)) == ComputeHash(templates[rel]) {
			if !fix {
				res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "found"})
				res.Warnings = append(res.Warnings,
					rel+": 项目级旧 "+host+" 文件会与全局插件重复加载（`specrune doctor --fix` 可删除）")
				continue
			}
			if rerr := os.Remove(abs); rerr != nil {
				res.Warnings = append(res.Warnings, rel+": 删除失败: "+rerr.Error())
				continue
			}
			res.Fixed = append(res.Fixed, rel)
			res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "removed"})
			removed = true
			continue
		}
		// 哈希不一致说明用户改过它，或者这本来就是用户自己的同名文件。
		// 保留是唯一安全的方向：删错一次就是用户数据丢失。
		res.LegacyPlugins = append(res.LegacyPlugins, LegacyPluginFile{Path: rel, Status: "modified"})
		res.Warnings = append(res.Warnings,
			rel+": 内容与旧模板不同，保留原文件（确认不再需要后手动删除）")
	}
	return existing, removed
}

// legacyOpencodeTemplates 是「本工具写过的项目级 OpenCode 文件」清单。
//
// 只登记路径固定、文件名由本工具决定的三类自有文件；`.opencode/` 下的其它
// 内容一律不碰——用户自己的代理与命令也住在那儿。
func legacyOpencodeTemplates() map[string]string {
	out := map[string]string{
		ocplatform.PluginRelPath: ocplatform.PluginSource(),
	}
	for _, a := range ocplatform.Agents() {
		out[ocplatform.AgentDir+"/"+a.Name] = a.Content
	}
	for _, c := range assets.Commands() {
		out[ocplatform.CommandDir+"/"+c.Name+".md"] = c.Content
	}
	return out
}

// pruneLegacyOpencodeDirs 删除清理后变空的目录。
//
// 顺序从深到浅：非空目录 os.Remove 会失败，失败即说明那里还有用户内容，
// 忽略即可。`.opencode/` 本身也只在完全空时才消失。
func pruneLegacyOpencodeDirs(repoRoot string) {
	for _, rel := range []string{
		ocplatform.CommandDir,
		ocplatform.PlatformDir + "/commands",
		ocplatform.AgentDir,
		ocplatform.PlatformDir + "/plugins",
		ocplatform.PlatformDir,
	} {
		_ = os.Remove(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	}
}
