// Package ocplatform 存放 OpenCode v2 平台的适配资产。
//
// 与 piplatform 同一思路：这里的文件是**给 OpenCode 读的**，不是给 Go 读的，
// 以真实文件形式存放并 go:embed 打包，编辑器能给它语法高亮、能被 diff 阅读。
//
// 与 Pi 的差别：OpenCode v2 自动加载 `.opencode/plugins/` 下的全部脚本，
// 没有 settings.json 之类的挂载文件，所以本平台没有「混合所有权」文件，
// 安装就是落自有文件 + 共享资产拷贝，uninstall 走清单删除即可。
package ocplatform

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
)

//go:embed plugin.ts agents/*.md
var assets embed.FS

const (
	// PlatformDir 是 OpenCode 的仓库内配置目录。
	PlatformDir = ".opencode"
	// PluginRelPath 是插件的落盘路径（仓库内 POSIX 相对路径）。
	// v2 自动加载 `.opencode/plugins/`（复数，实测 v2.0.15）下的 *.ts/*.js。
	PluginRelPath = PlatformDir + "/plugins/specrune.ts"
	// AgentDir 是代理定义的落盘目录。
	//
	// 文件名即代理名（`trellis-implement.md` → `trellis-implement`），
	// 与 Pi 侧按名匹配的约定保持一致——子代理按名派发，两个平台的名字
	// 必须相同，否则同一句「dispatch trellis-check」在一边能跑、另一边落空。
	AgentDir = PlatformDir + "/agents"
	// SkillDir 是技能的落盘目录。
	//
	// OpenCode 只认自己的配置目录，不共享 `.agents/`，所以技能内容虽与
	// Pi 同源（assets 包），落位各自独立。
	SkillDir = PlatformDir + "/skills"
	// CommandDir 是命令模板的落盘目录。
	//
	// v2 把该目录下的 *.md 注册为命令：`.opencode/commands/specrune/start.md`
	// → `/specrune/start`。子目录名即命令组前缀。
	CommandDir = PlatformDir + "/commands/specrune"
	// ChildEnvVar 是「本进程是 SpecRune 派发的子代理」的标记，
	// 与 piplatform.ChildEnvVar 保持同一个名字：隔离语义不分宿主。
	ChildEnvVar = "SPECRUNE_SUBAGENT_CHILD"
)

// PluginSource 返回插件源码。
func PluginSource() string { return readAsset("plugin.ts") }

// AgentFile 是一个代理定义文件。
type AgentFile struct {
	// Name 是文件名，例如 `trellis-implement.md`。
	Name string
	// Content 是文件正文。
	Content string
}

// Agents 返回全部代理定义，按文件名排序。
//
// 排序是为了让 init 的输出稳定：一个每次跑都给出不同创建顺序的命令，
// 会让「这次 init 到底改了什么」变得没法用 diff 看。
func Agents() []AgentFile {
	entries, err := fs.ReadDir(assets, "agents")
	if err != nil {
		return nil
	}
	out := make([]AgentFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		out = append(out, AgentFile{
			Name:    e.Name(),
			Content: readAsset("agents/" + e.Name()),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readAsset(name string) string {
	b, err := assets.ReadFile(name)
	if err != nil {
		// 资产是编译期嵌进来的，读不到只可能是 embed 指令写错了。
		// 静默返回空串会让 init 落下一堆空文件，比直接 panic 难查得多。
		panic("ocplatform: 内嵌资产缺失 " + name + ": " + err.Error())
	}
	return string(b)
}
