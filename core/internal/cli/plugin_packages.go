package cli

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// npxMissingHint 是找不到 npx 时写进日志与状态文件的原因。npx 随 Node.js 自带，
	// 用户的处置是装 Node，不是找路径。
	npxMissingHint = "找不到 npx（需要 Node.js）"
	// unknownPluginReason 对应 `.state/plugins/` 下名单外的 adapter。
	unknownPluginReason = "不是已知宿主，跳过"
)

// 宿主 adapter → npm 包名。这是 Go 侧唯一认得的宿主名单：`.specrune/.state/plugins/`
// 下的状态文件在项目目录内、内容不可信，只有名单内的 adapter 才会被拼进 npx 命令；
// 其余一律跳过。dsh 的包名带 `-host` 后缀，与其余四个不同构，所以用表而不是拼接。
var pluginPackages = map[string]string{
	"claude":   "specrune-claude",
	"codex":    "specrune-codex",
	"dsh":      "specrune-dsh-host",
	"opencode": "specrune-opencode",
	"pi":       "specrune-pi",
}

// pluginHostRoots 是 project scope 安装的宿主根（相对项目根）。状态文件的
// files[].path 相对这些根。dsh 只支持 global scope，没有 project 落点，故不在表内：
// 表外的 adapter 不做孤儿判定，沿用原来的版本比较行为。
var pluginHostRoots = map[string]string{
	"claude":   ".claude",
	"codex":    ".codex",
	"opencode": ".opencode",
	"pi":       ".pi",
}

// pluginStateFile 是安装器写进状态文件的一条自有文件记录。判孤儿只用到 path；
// 其余字段（sha256）不参与判定，也不在这里解析。
type pluginStateFile struct {
	Path string `json:"path"`
}

// pluginInstalledInProject 判断项目的 adapter 安装是否仍有实物对应：宿主根目录
// 存在，且状态文件登记的文件至少有一个还在（没有 files 的旧状态只认目录）。
//
// 状态文件在、宿主目录却被删，是 project → global 迁移后手工删目录留下的孤儿。
// 自动跟随与 upgrade 都不得据此把 project 级插件装回来
// （req:upgrade-contract#auto-update-trigger）。
func pluginInstalledInProject(repoRoot, adapter string, files []pluginStateFile) bool {
	hostDir, known := pluginHostRoots[adapter]
	if !known {
		return true
	}
	root := filepath.Join(repoRoot, filepath.FromSlash(hostDir))
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return false
	}
	if len(files) == 0 {
		return true
	}
	for _, file := range files {
		// 状态文件在项目目录内、内容不可信：反斜杠也当分隔符归一，越界与绝对路径
		// 都不算「安装还在」的证据。
		rel := path.Clean(strings.ReplaceAll(strings.TrimSpace(file.Path), `\`, "/"))
		if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			return true
		}
	}
	return false
}

// pluginPackageName 给出 adapter 对应的 npm 包名；名单外返回 false。
func pluginPackageName(adapter string) (string, bool) {
	pkg, ok := pluginPackages[adapter]
	return pkg, ok
}

// pluginPackageNames 把白名单里的包名按字典序列出，给帮助文案用：文案里的包名
// 清单只从这张表出，dsh 的 -host 后缀不再靠谁凭记忆抄对。
func pluginPackageNames() []string {
	return slices.Sorted(maps.Values(pluginPackages))
}

// manualNpxInstall 是写进状态文件与提示里的手工命令：取用契约的唯一形态
// `npx --yes <包名>@<版本> <子命令>`（req:npm/npm-distribution#install-awareness）。
// --yes 必须显式带上，脱离终端时 npx 没有 stdin 可问。
func manualNpxInstall(pkg, version, repoRoot string) string {
	return "npx --yes " + pkg + "@" + version + " install --scope project --dir " + quoteDisplayArg(repoRoot)
}

// manualNpxUninstall 是孤儿状态的清理命令：安装器的 uninstall 会连状态文件一起删。
func manualNpxUninstall(pkg, version, repoRoot string) string {
	return "npx --yes " + pkg + "@" + version + " uninstall --scope project --dir " + quoteDisplayArg(repoRoot)
}

// npxInstallArgs 是 npx 装插件的真实参数：旗标在位置参数之前。
func npxInstallArgs(pkg, version, repoRoot string) []string {
	return []string{"--yes", pkg + "@" + version, "install", "--scope", "project", "--dir", repoRoot}
}

// npxInstallCommand 组一条经 npx 重装宿主插件的命令，后台跟随链与 `specrune upgrade`
// 共用，保证两条路径跑的是同一句话。
func npxInstallCommand(adapter, pkg, version, repoRoot string, npx autoUpdateInstaller) autoUpdateCommand {
	return autoUpdateCommand{
		adapter: adapter,
		path:    npx.path,
		viaCmd:  npx.viaCmd,
		args:    npxInstallArgs(pkg, version, repoRoot),
		dir:     repoRoot,
		manual:  manualNpxInstall(pkg, version, repoRoot),
	}
}
