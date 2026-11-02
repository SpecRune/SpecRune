// Package dshplatform 存放 DSH 桌面宿主加载的项目内资产。
//
// 布局对齐 ocplatform / codexplatform：本包是纯资产包（embed + 只读出口），
// 安装逻辑在同包外层的 dshplatform_install.go（specrune 包）。
//
// 权威源约定（design D1）：core 资产是 canonical，项目内 `.dsh/` 是生成物。
// DSH 的插件与代理定义只此一份源，各项目副本由 init/update 铺出——
// 「读项目现有 .dsh/ 当安装源」会让各项目副本漂移，被 design 明确否决。
package dshplatform

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
)

//go:embed plugin.js agents/*.md
var assets embed.FS

const (
	// PlatformDir 是仓库内的 DSH 配置目录。
	PlatformDir = ".dsh"
	// PluginRelPath 是插件本体落位（profile managed 块挂的就是这个绝对路径）。
	PluginRelPath = PlatformDir + "/plugin.js"
	// AgentDir 是 DSH 子代理定义目录。DSH 没有代理目录扫描机制，
	// plugin.js 从这里逐文件读（specrune-<role>.md），见其 MODULE_DIR 解析。
	AgentDir = PlatformDir + "/agents"
)

// AgentFile 是一个子代理定义文件。
type AgentFile struct {
	Name    string
	Content string
}

// PluginSource 返回插件源码。
func PluginSource() string { return readAsset("plugin.js") }

// Agents 返回全部子代理定义，按文件名排序（init 输出 diff 稳定）。
func Agents() []AgentFile {
	entries, err := fs.ReadDir(assets, "agents")
	if err != nil {
		panic("dshplatform: agents 资产目录缺失: " + err.Error())
	}
	out := make([]AgentFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		out = append(out, AgentFile{entry.Name(), readAsset("agents/" + entry.Name())})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readAsset(name string) string {
	raw, err := assets.ReadFile(name)
	if err != nil {
		panic("dshplatform: 内嵌资产缺失 " + name + ": " + err.Error())
	}
	return string(raw)
}
