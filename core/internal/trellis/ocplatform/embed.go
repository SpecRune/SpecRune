// Package ocplatform 存放 OpenCode v2 平台的适配资产。
//
// 与 piplatform 同一思路：这里的文件是**给 OpenCode 读的**，不是给 Go 读的，
// 以真实文件形式存放并 go:embed 打包，编辑器能给它语法高亮、能被 diff 阅读。
//
// 与 Pi 的差别：OpenCode v2 自动加载 `.opencode/plugins/` 下的全部脚本，
// 没有 settings.json 之类的挂载文件，所以本平台没有「混合所有权」文件，
// 安装就是纯落一个自有的 .ts 文件，uninstall 走清单删除即可。
package ocplatform

import _ "embed"

//go:embed plugin.ts
var pluginSource string

const (
	// PlatformDir 是 OpenCode 的仓库内配置目录。
	PlatformDir = ".opencode"
	// PluginRelPath 是插件的落盘路径（仓库内 POSIX 相对路径）。
	// v2 自动加载 `.opencode/plugins/`（复数，实测 v2.0.15）下的 *.ts/*.js。
	PluginRelPath = PlatformDir + "/plugins/specrune.ts"
	// ChildEnvVar 是「本进程是 SpecRune 派发的子代理」的标记，
	// 与 piplatform.ChildEnvVar 保持同一个名字：隔离语义不分宿主。
	ChildEnvVar = "SPECRUNE_SUBAGENT_CHILD"
)

// PluginSource 返回插件源码。
func PluginSource() string { return pluginSource }
