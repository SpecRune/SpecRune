package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune/dshplatform"
)

// dshplatform_install —— DSH 桌面宿主的平台注册与**旧安装清理**。
//
// 安装已迁到独立 npm 包 `specrune-dsh`（P3）：CLI 不再写 `~/.dsh/specrune/`
// 或 profile 受管块，`init --dsh` 只打印安装指引。这里保留的都是一个弃用窗口
// 内的卸载通道：
//
//   - `Templates()` 认领存量项目里旧 `.dsh/` 清单键（否则 uninstall 漏删、
//     prune 误当孤儿）；
//   - `HomeManagedFiles()` 申报旧 profile 受管块与中立目录，`uninstall` 擦块 /
//     整目录清场。
//
// 平台注册本身留到 P5 再删：现在摘掉会让存量项目的清单清理与 `platforms`
// 展示同时失效。

// ---- 旧 profile 受管块 ----

// DSH profile managed 块的标记行（旧版 `init --dsh` 写入）。
//
// 清理必须与既有标记逐字一致（含全角括注）：存量用户的块是旧版写的，标记行
// 对不上就认领不了它，uninstall 会留下悬空插件条目。
const (
	dshBlockStart = "# --- specrune managed（删除下面这条 insert 即可卸载）---"
	dshBlockEnd   = "# --- end specrune managed ---"
)

// dshDefaultProfile 是未设 DSH_PROFILE 时的 profile 名。
//
// DSH 自身会导出 DSH_PROFILE（已实证），桌面宿主的默认 profile 叫 desktop。
const dshDefaultProfile = "desktop"

// dshHomeDir 返回用户主目录。测试通过改 HOME 覆盖。
func dshHomeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	return os.Getenv("HOME")
}

// dshBaseDir 返回 DSH 领地目录（默认 ~/.dsh）。
//
// 对齐 dsh-home-paths 语义（DSH 自身解析 home 的权威顺序）：显式 $DSH_HOME
// **本身就是数据根**（整体替换 ~/.dsh，不是再叠一层 .dsh）。卸载时调用方可能
// 就在 DSH 会话里，DSH 会把 DSH_HOME 导出到 shell——清理必须落在 dsh 实际
// 在用的那个根，否则擦的是另一个 home 的旧安装。
func dshBaseDir() string {
	if v := strings.TrimSpace(os.Getenv("DSH_HOME")); v != "" {
		return v
	}
	return filepath.Join(dshHomeDir(), ".dsh")
}

// dshNeutralDir 返回旧版安装的机器级中立目录 `<dshBaseDir>/specrune`。
//
// 新版插件包不再写这里；保留路径只为 uninstall 整目录清场。
func dshNeutralDir() string {
	return filepath.Join(dshBaseDir(), "specrune")
}

// DshProfilePath 返回当前 profile 的 patch 文件路径（家目录，仓库外）。
func DshProfilePath() string {
	profile := strings.TrimSpace(os.Getenv("DSH_PROFILE"))
	if profile == "" {
		profile = dshDefaultProfile
	}
	return filepath.Join(dshBaseDir(), "profiles", profile, "cordis.patch.yml")
}

// ScrubDshProfile 擦除 DSH profile patch 文件里的旧 specrune managed 块。
//
// 卸载语义（design D2）：删块即卸载，块外内容一律保留。剩下的全是注释行与
// 空行时标 FullyEmpty——那种文件等价于空数组，整个删掉不丢任何用户配置。
func ScrubDshProfile(content string) ScrubResult {
	lines := strings.Split(content, "\n")
	start, end := -1, -1
	for i, line := range lines {
		if strings.TrimSpace(line) == dshBlockStart {
			start = i
		}
		if strings.TrimSpace(line) == dshBlockEnd {
			end = i
		}
	}
	if start < 0 || end < start {
		// 没有完整块（包括残块）：不知道边界，原样返回不动。
		return ScrubResult{Content: content, FullyEmpty: false}
	}
	kept := append(append([]string{}, lines[:start]...), lines[end+1:]...)
	onlyComments := true
	for _, line := range kept {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			onlyComments = false
			break
		}
	}
	out := strings.TrimRight(strings.Join(kept, "\n"), "\n")
	if out != "" {
		out += "\n"
	}
	return ScrubResult{Content: out, FullyEmpty: onlyComments}
}

// ---- 平台注册（platform.go registry） ----

// dshHomeDisplay 把家目录绝对路径折成 ~/ 前缀展示形态（折不动就原样返回）。
func dshHomeDisplay(p string) string {
	if home := dshHomeDir(); home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return p
}

// dshPlatform 把 DSH 的存量清理接线收进平台 registry。
type dshPlatform struct{}

func (dshPlatform) ID() string { return "dsh" }
func (dshPlatform) Desc() string {
	return "DSH 桌面宿主（已弃用）"
}
func (dshPlatform) DefaultOn() bool     { return false }
func (dshPlatform) DisplayName() string { return "DSH" }
func (dshPlatform) ConfigDir() string   { return dshplatform.PlatformDir }

// Install 拒绝安装：DSH 集成已迁到独立插件包。
//
// 保留该方法是因为 Platform 接口与注册表还在（P5 才删）；返回明确错误而不是
// 静默空操作，避免走 registry 的调用方误以为装上了。
func (dshPlatform) Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	return nil, fmt.Errorf("DSH 安装已迁到独立插件包：npx specrune-dsh install（CLI 不再写 ~/.dsh 或项目文件）")
}

// Templates 登记的是**历史落位**（旧版项目内四件）。
//
// 新装不再写项目 `.dsh/`，这张表只剩两个作用：uninstall/prune 认领存量清单
// 里仍指向项目内 `.dsh/` 的旧键；update 对未迁移的存量项目维持旧行为。等
// 弃用窗口结束、P5 删除注册表时一并下线。
func (dshPlatform) Templates() map[string]string {
	out := map[string]string{dshplatform.PluginRelPath: dshplatform.PluginSource()}
	for _, a := range dshplatform.Agents() {
		out[dshplatform.AgentDir+"/"+a.Name] = a.Content
	}
	return out
}

func (dshPlatform) StructuredFileSpec() *StructuredFileSpec {
	// 项目内没有混合所有权文件（plugin.js / agents 整文件都是我们的）。
	// profile patch 的擦除走 HomeManagedFiles（家目录能力接口，见下）。
	return nil
}

// HomeManagedFiles 申报旧版安装留下的家目录受管文件（dsh 是唯一实现者）：
// profile patch 的 specrune managed 块 + 机器级中立目录。uninstall 在仓库
// 清理后经 ScrubHomeManagedFiles 处理。路径取**当下**的 DSH_PROFILE：与旧版
// 安装时同环境卸载即同 profile；跨 profile 卸载留待用户按 managed 块标记行
// 自删（块首标记自带卸载指引）。
func (dshPlatform) HomeManagedFiles() []HomeManagedFile {
	neutral := dshNeutralDir()
	return []HomeManagedFile{
		{
			Path:    dshHomeDisplay(DshProfilePath()),
			AbsPath: DshProfilePath(),
			Reason:  "擦除旧版 DSH profile 的 specrune managed 块（块外内容保留）",
			Scrub:   ScrubDshProfile,
		},
		{
			// 中立目录整目录归旧版安装器（名字就是我们起的）：用户改过里面的
			// 文件不保护——那是我们的领地，卸载语义就是清场。
			Path:     dshHomeDisplay(neutral),
			AbsPath:  neutral,
			Reason:   "删除旧版机器级中立目录（plugin.js + agents）",
			WholeDir: true,
		},
	}
}

func init() { RegisterPlatform(dshPlatform{}) }
