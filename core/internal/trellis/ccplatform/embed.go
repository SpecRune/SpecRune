// Package ccplatform 存放 Claude Code 平台的适配资产。
//
// 与 piplatform / ocplatform 同一思路：这里的文件是**给 Claude Code 读的**，
// 不是给 Go 读的，以真实文件形式存放并 go:embed 打包——编辑器能给它语法
// 高亮、能被 diff 阅读、能被单独打开。
//
// 与另两个平台的差别在宿主模型：Claude Code 没有「扩展常驻 + 宿主 API
// 注入」机制，装配物是声明式的——settings.json 里的事件 hook（spawn
// `specrune hook-claude` 一次性子进程，stdout 即注入块）、`.claude/agents/`
// 子代理定义（模型经 Task 工具按名派发）、`.claude/commands/` 斜杠命令、
// `.claude/skills/` 技能（SKILL.md 即 Agent Skills 开放标准，与共享根同
// 源单份直落）。子代理的任务上下文不走派发时注入（push），而是子代理
// 自己跑 `specrune context compile` 拉取（pull）——push 链路依赖的
// PreToolUse updatedInput 在宿主侧有未修复的静默丢弃 bug，pull 把确定性
// 留在自己的代码里（任务 prd D9 / design §6）。
package ccplatform

import (
	"embed"
	"io/fs"
	"sort"
	"strings"

	shassets "specrune/internal/trellis/assets"
)

//go:embed settings.json agents/*.md
var assets embed.FS

const (
	// PlatformDir 是 Claude Code 的仓库内配置目录。
	PlatformDir = ".claude"
	// SettingsPath 是 settings.json 的落盘路径（仓库内 POSIX 相对路径）。
	//
	// 它是混合所有权文件：用户往往有自己的 hooks 与 env，安装走键级合并、
	// 卸载走条目摘除，永远不整文件覆盖（任务 design §4）。
	SettingsPath = PlatformDir + "/settings.json"
	// AgentDir 是子代理定义的落盘目录。
	//
	// frontmatter 的 name 即派发名，与 Pi / OpenCode 侧按名匹配的约定一致
	// ——三平台的代理文件名必须相同，否则同一句「dispatch specrune-check」
	// 在一边能跑、另一边落空。
	AgentDir = PlatformDir + "/agents"
	// CommandDir 是斜杠命令的落盘目录。
	//
	// Claude Code 里**子目录不构成命名空间**（commands/trellis/start.md
	// 注册的是 /start，只带个描述标记），与用户自有命令撞名；所以命名空间
	// 靠文件名前缀：specrune-<name>.md → /specrune-<name>，与 Pi 侧同套路。
	CommandDir = PlatformDir + "/commands"
	// SkillsDir 是技能的落盘目录。
	//
	// Claude Code 不扫共享根 `.agents/skills/`（那是 OpenCode 的兼容路径），
	// 技能要在 `.claude/skills/` 落位才能被发现；正文与共享根同一份（SKILL.md
	// 是平台无关的开放标准），由安装器从 assets 单源拷贝，不在此包存副本。
	SkillsDir = PlatformDir + "/skills"
	// HookCommand 是 settings.json 里全部 hook 条目的 command 值。
	//
	// 裸命令名（不带路径、不引 shell 变量）：数据全走 stdin JSON，命令行
	// 本身必须在 bash 与 powershell 两种 hook shell 下都可执行；二进制定位
	// 依赖 PATH（与 Pi / OpenCode 的 locateSpecruneBinary 同一约束）。它同时
	// 是合并幂等判据与卸载摘除判据——settings 里认领 specrune 条目的唯一
	// 标识。
	HookCommand = "specrune hook-claude"
)

// SettingsJSON 返回默认的 settings.json 内容（全新安装后磁盘上的样子）。
//
// 与 piplatform.SettingsJSON 同一约定：默认值本身就带着全部 specrune 条目，
// update 拿它做比对基准时不会把刚装好的文件误判成「用户改过」。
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

// commandDescriptions 是斜杠命令的 / 菜单描述，按键名（与 assets.Commands
// 的 Name 同名空间）。
//
// Claude Code 的命令 frontmatter description 是可选的，但缺了它 / 菜单里
// 只剩光秃秃的命令名；三条描述写在这里而不是 assets 包，是因为 Pi 与
// OpenCode 的命令机制根本不消费 description（Pi 按文件名、OpenCode 按目录），
// 进 assets 会让另两个平台的正文无端多出一段死配置。
var commandDescriptions = map[string]string{
	"start":       "Start a SpecRune session: load context, pick or resume the active task",
	"next":        "Pick up the current task at the right step of the workflow",
	"finish-work": "Wrap up: verify the tree, archive finished tasks, record the session",
}

// CommandFile 拼出一条斜杠命令的完整落盘内容：description frontmatter +
// 平台无关正文。
//
// 落盘与模板表（managedpaths.PlatformTemplates）都走这一个函数，两边逐字
// 一致由构造保证，而不是靠「两处手抄别抄错」。
func CommandFile(name, body string) string {
	desc := commandDescriptions[name]
	if desc == "" {
		// 没登记描述的命令照常可用（frontmatter 可选），只是 / 菜单里没简介。
		return body
	}
	return "---\ndescription: " + desc + "\n---\n\n" + body
}

func readAsset(name string) string {
	b, err := assets.ReadFile(name)
	if err != nil {
		// 资产是编译期嵌进来的，读不到只可能是 embed 指令写错了。
		// 这时静默返回空串会让 init 落下一堆空文件，比直接 panic 难查得多。
		panic("ccplatform: 内嵌资产缺失 " + name + ": " + err.Error())
	}
	return string(b)
}

// TemplateEntries 返回 claude 平台的模板落位表——落位与安装器同走本包
// 资产函数（命令经 CommandFile 包装 frontmatter），逐字一致由构造保证。
// managedpaths.PlatformTemplates 聚合调用；update/uninstall 按落位认领。
func TemplateEntries() map[string]string {
	out := map[string]string{}
	out[SettingsPath] = SettingsJSON()
	for _, a := range Agents() {
		out[AgentDir+"/"+a.Name] = a.Content
	}
	for _, c := range shassets.Commands() {
		out[CommandDir+"/specrune-"+c.Name+".md"] = CommandFile(c.Name, c.Content)
	}
	for _, s := range shassets.Skills() {
		out[SkillsDir+"/"+s.Name+"/"+s.Rel] = s.Content
	}
	return out
}
