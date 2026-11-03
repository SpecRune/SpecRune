// Package piplatform 存放 Pi Agent 平台的适配资产。
//
// 这些文件是**给 Pi 读的**，不是给 Go 读的，所以它们以原样文件形式存放
// 在这里并用 go:embed 打包，而不是变成 Go 源码里的字符串常量。理由是
// 很实际的：一段几百行的 TypeScript 埋在字符串常量里，编辑器不会给它
// 语法高亮，改错一个引号只能靠运行时才发现；而作为真实文件，它至少能
// 被类型检查、被 diff 阅读、被单独打开。
//
// 本项目深度适配两个平台：Pi（本包——扩展 + 代理/命令资产落盘）与
// OpenCode v2（ocplatform 包——插件、代理与命令落盘）。技能正文平台无关，
// 由 assets 包统一提供、specrune.InstallSharedSkills 落共享根，不属本包。
// 上游为 24 个平台各自维护一套安装/升级/迁移矩阵（`init.ts` 2079 行 +
// `update.ts` 2924 行只做这件事），把每个平台做到可靠，比把 24 个做到
// 「大概能装」更有价值。
package piplatform

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
)

//go:embed extension.ts settings.json agents/*.md
var assets embed.FS

// legacyExtension 是 P2 之前 CLI 写入项目级 `.pi/extensions/specrune/index.ts`
// 的冻结副本。它只服务迁移判据：新 CLI 不再写这个文件，项目里出现的只可能是
// 旧模板；当前扩展已经变了（全局 agent 目录回退），不能再用它当旧哈希基准。
//
//go:embed legacy/extension-v1.ts
var legacyExtension string

const (
	// AgentDir 是代理定义的落盘目录（仓库内 POSIX 相对路径）。
	AgentDir = ".pi/agents"
	// CommandDir 是命令模板（Pi prompts）的落盘目录。
	//
	// Pi 按 settings.json 的 `prompts` 数组挂载该目录，文件名即命令名
	// （`/specrune-<name>` 由 `specrune-` 前缀决定）。
	CommandDir = ".pi/prompts"
	// ExtensionPath 是扩展的落盘路径。
	ExtensionPath = ".pi/extensions/specrune/index.ts"
	// SettingsPath 是 Pi 的配置文件路径。
	SettingsPath = ".pi/settings.json"
	// ExtensionMount 是 settings.json 里要挂载的扩展路径。
	//
	// 它必须与 ExtensionPath 指向同一个文件。写成相对 `./` 形式是因为
	// Pi 按相对配置文件所在目录解析，绝对路径在仓库被移动后会失效。
	ExtensionMount = "./extensions/specrune/index.ts"
	// BinEnvVar 让用户覆盖 specrune 可执行文件的路径。
	BinEnvVar = "SPECRUNE_BIN"
)

// ExtensionSource 返回扩展源码。
func ExtensionSource() string {
	return readAsset("extension.ts")
}

// LegacyExtensionSource 返回 P2 之前的扩展源码，只用于项目级旧文件的迁移判据。
// 当前扩展已加入全局 agent 目录回退，不能再用它当旧模板的哈希基准。
func LegacyExtensionSource() string { return legacyExtension }

// SettingsJSON 返回默认的 settings.json 内容。
func SettingsJSON() string {
	return readAsset("settings.json")
}

// AgentFile 是一个代理定义文件。
type AgentFile struct {
	// Name 是文件名，例如 `specrune-implement.md`。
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
		// 这时静默返回空串会让 init 落下一堆空文件，比直接 panic 难查得多。
		panic("piplatform: 内嵌资产缺失 " + name + ": " + err.Error())
	}
	return string(b)
}
