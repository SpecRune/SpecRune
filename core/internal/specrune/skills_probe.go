package specrune

import (
	"path/filepath"
	"sort"
	"strings"
)

// InstalledSkillsAdapters 返回「已经装了技能」的宿主适配器清单（已排序去重）。
//
// 它只读两个清单：项目的 `.specrune/.state/skills.json` 与全局的
// `~/.agents/skills/.specrune-managed.json`，取两处 Adapters 的并集。任一处
// 读失败（不存在、坏 JSON、家目录不可得）只忽略该 scope——技能状态是展示信息，
// 不是 init 的失败条件，一个坏清单不该让 init 退出非零。
//
// 调用方（init 预览屏）据此显示「这个宿主的技能装没装」，**不触发任何安装**：
// 技能安装归属 `specrune skills install --adapter <宿主>`，宿主插件归属
// `npm i -g specrune-<host>`，init 两者都不写。
// 放在 specrune 层而不是 cli：清单路径与合并规则属于磁盘布局，cli 不该自己拼
// `~/.agents/skills`。
func InstalledSkillsAdapters(projectRoot string) []string {
	seen := map[string]bool{}
	var out []string
	collect := func(manifestPath string) {
		m, ok, err := LoadSkillsManifest(manifestPath)
		if err != nil || !ok || m == nil {
			return
		}
		for _, a := range m.Adapters {
			a = strings.ToLower(strings.TrimSpace(a))
			if a == "" || seen[a] {
				continue
			}
			seen[a] = true
			out = append(out, a)
		}
	}

	collect(ProjectSkillsManifestPath(projectRoot))
	for _, adapter := range SkillsAdapters {
		if root, err := skillsGlobalRootForAdapter(adapter); err == nil {
			collect(filepath.Join(root, GlobalSkillsManifestName))
		}
	}
	sort.Strings(out)
	return out
}
